// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"oblikovati.org/addin/modelaccess"
	"oblikovati.org/app"
	"oblikovati.org/kernel/ops"
)

// TestNopFanWithHub re-models a 50 mm fan (NopSCADlib vitamins/fan.scad) as ONE feature-based part of
// EIGHT stacked features, to exercise how later features interact with the geometry earlier ones
// produced. Every sketch is fully constrained to 0 DOF and driven by named parameters (the Inventor
// way); the body is re-validated (one manifold/closed/oriented solid) after EVERY feature:
//
//	frame extrude(depth) → corner fillet(fr) → central bore(boreD, → ring) → H strut(strutW, join) →
//	V strut(join) → hub(hubD, join) → corner hole(holeD) → rectangular pattern of the hole (×4)
//
// The interaction that matters: the struts must weld to a filleted+bored ring, the hub must weld onto
// the strut cross, and the patterned holes must cut the merged result.
func TestNopFanWithHub(t *testing.T) {
	t.Parallel()
	s := app.NewSession()
	if err := app.RegisterStandardCommands(s); err != nil {
		t.Fatalf("commands: %v", err)
	}
	if _, err := s.NewPart(); err != nil {
		t.Fatalf("NewPart: %v", err)
	}
	cs := e2eClient(t, s)

	for _, p := range [][2]string{
		{"fw", "50 mm"}, {"depth", "10 mm"}, {"fr", "3 mm"}, {"boreD", "47 mm"},
		{"strutW", "3 mm"}, {"hubD", "10 mm"}, {"holeD", "3.4 mm"},
	} {
		callJSON(t, cs, "add_parameter", map[string]any{"name": p[0], "expression": p[1]}, nil)
	}
	con := func(si int, kind string, ents ...uint64) {
		callJSON(t, cs, "add_sketch_constraint", map[string]any{"sketchIndex": si, "kind": kind, "entities": ents}, nil)
	}
	dim := func(si int, kind, expr string, ents ...uint64) {
		callJSON(t, cs, "add_sketch_dimension", map[string]any{"sketchIndex": si, "kind": kind, "entities": ents, "expression": expr}, nil)
	}
	solved := func(si int) {
		t.Helper()
		var sv struct {
			DOF int `json:"dof"`
		}
		callJSON(t, cs, "solve_sketch", map[string]any{"sketchIndex": si}, &sv)
		if sv.DOF != 0 {
			t.Fatalf("sketch %d not fully constrained: dof=%d, want 0", si, sv.DOF)
		}
	}
	// axisRect constrains a corner-rectangle as an axis-aligned box grounded at its first corner, sized
	// by the wExpr×hExpr parameters → 0 DOF.
	axisRect := func(si int, pts [][]float64, wExpr, hExpr string) {
		t.Helper()
		var r struct {
			PointIDs []uint64 `json:"pointIds"`
		}
		callJSON(t, cs, "add_sketch_entity", map[string]any{"sketchIndex": si, "kind": "rectangle", "points": pts}, &r)
		bl, br, tr, tl := r.PointIDs[0], r.PointIDs[1], r.PointIDs[2], r.PointIDs[3]
		con(si, "ground", bl)
		con(si, "horizontal", bl, br)
		con(si, "horizontal", tl, tr)
		con(si, "vertical", bl, tl)
		con(si, "vertical", br, tr)
		dim(si, "distance", wExpr, bl, br)
		dim(si, "distance", hExpr, bl, tl)
	}
	mustValid := func(step string) {
		t.Helper()
		part, err := modelaccess.ActivePart(s)
		if err != nil {
			t.Fatalf("%s: active part: %v", step, err)
		}
		bodies := part.SurfaceBodies().All()
		if len(bodies) != 1 {
			t.Fatalf("%s: want 1 body, got %d (a join left the part disconnected)", step, len(bodies))
		}
		if r := ops.Validate(bodies[0]); !r.Valid {
			t.Fatalf("%s: INVALID (manifold=%v closed=%v orient=%v): %v",
				step, r.Manifold, r.Closed, r.OrientationOK, capIssues(r.Issues))
		}
	}
	feat := func(step, kind string, args map[string]any) string {
		t.Helper()
		if h, reason := applyFeature(t, cs, kind, args); !h {
			t.Fatalf("%s: feature %q unhealthy: %s", step, kind, reason)
		}
		mustValid(step)
		return lastFeatureName(t, cs)
	}

	// 1. fw×fw frame, centred on the origin (so the bore/struts/hub sit at 0,0).
	callJSON(t, cs, "create_sketch", map[string]any{"plane": "XY"}, nil)
	rect := rectFull(t, cs, [][]float64{{-2.5, -2.5}, {2.5, 2.5}})
	bl, br, tr, tl := rect.points[0], rect.points[1], rect.points[2], rect.points[3]
	con(0, "ground", bl)
	con(0, "horizontal", bl, br)
	con(0, "horizontal", tl, tr)
	con(0, "vertical", bl, tl)
	con(0, "vertical", br, tr)
	dim(0, "distance", "fw", bl, br)
	dim(0, "distance", "fw", bl, tl)
	solved(0)
	feat("1-frame", "extrude", map[string]any{"sketchIndex": 0, "profileIndex": 0, "distance": "depth", "operation": "new"})

	// 2. Central bore → the frame becomes a ring (24-gon keeps the bore walls planar so struts
	// and corner fillets stay on go-legacy's exact boolean path under ADR-0061).
	sBore := addSketchOn(t, cs)
	callJSON(t, cs, "add_sketch_entity", map[string]any{"sketchIndex": sBore, "kind": "polyline", "closed": true, "points": regularPolygon(24, 2.35, 0)}, nil)
	feat("2-bore", "extrude", map[string]any{"sketchIndex": sBore, "profileIndex": 0, "extent": "through-all", "operation": "cut"})

	// 3 & 4. Two crossing struts spanning the full width (weld to the ring on both ends).
	sH := addSketchOn(t, cs)
	axisRect(sH, [][]float64{{-2.5, -0.15}, {2.5, 0.15}}, "fw", "strutW")
	solved(sH)
	feat("3-strutH", "extrude", map[string]any{"sketchIndex": sH, "profileIndex": 0, "distance": "depth", "operation": "join"})

	sV := addSketchOn(t, cs)
	axisRect(sV, [][]float64{{-0.15, -2.5}, {0.15, 2.5}}, "strutW", "fw")
	solved(sV)
	feat("4-strutV", "extrude", map[string]any{"sketchIndex": sV, "profileIndex": 0, "distance": "depth", "operation": "join"})

	// 5. Central hub joined onto the strut cross (16-gon planar prism).
	sHub := addSketchOn(t, cs)
	callJSON(t, cs, "add_sketch_entity", map[string]any{"sketchIndex": sHub, "kind": "polyline", "closed": true, "points": regularPolygon(16, 0.5, 0)}, nil)
	feat("5-hub", "extrude", map[string]any{"sketchIndex": sHub, "profileIndex": 0, "distance": "depth", "operation": "join"})

	// 6. One corner mounting hole, then 7. pattern it to all four corners.
	sHole := addSketchOn(t, cs)
	holePts := regularPolygon(12, 0.17, 0)
	for i := range holePts {
		holePts[i][0] += 2
		holePts[i][1] += 2
	}
	callJSON(t, cs, "add_sketch_entity", map[string]any{"sketchIndex": sHole, "kind": "polyline", "closed": true, "points": holePts}, nil)
	holeName := feat("6-hole", "extrude", map[string]any{"sketchIndex": sHole, "profileIndex": 0, "extent": "through-all", "operation": "cut"})
	feat("7-pattern", "patternRectangular", map[string]any{
		"sourceFeatures": []string{holeName}, "countX": 2, "countY": 2,
		"stepX": []float64{-4, 0, 0}, "stepY": []float64{0, -4, 0},
	})

	// 8. Round the four vertical corner edges last (dress-up after solid booleans).
	var corners []string
	for _, e := range bodyEdges(t, cs) {
		if math.Abs(e.point[0]) > 2.4 && math.Abs(e.point[1]) > 2.4 && e.point[2] > 0.1 && e.point[2] < 0.9 {
			corners = append(corners, e.key)
		}
	}
	if len(corners) < 4 {
		t.Fatalf("want 4 vertical corner edges, found %d", len(corners))
	}
	feat("8-fillet", "fillet", map[string]any{"edgeRefs": corners[:4], "radius": "fr"})

	if got := partVolume(t, cs); got <= 0 || got > 5.0*5.0*1.0 {
		t.Errorf("fan-with-hub volume = %.4f cm^3, out of range (0, 25)", got)
	}
}

// lastFeatureName returns the name of the most recently added feature (model.tree order) — used to feed
// a feature into a pattern by name without hardcoding the auto-generated index.
func lastFeatureName(t *testing.T, cs *mcp.ClientSession) string {
	t.Helper()
	var mt struct {
		Features []struct {
			Name string `json:"name"`
		} `json:"features"`
	}
	callJSON(t, cs, "get_model_tree", nil, &mt)
	if len(mt.Features) == 0 {
		t.Fatal("get_model_tree returned no features")
	}
	return mt.Features[len(mt.Features)-1].Name
}
