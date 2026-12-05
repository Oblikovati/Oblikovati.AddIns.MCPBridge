// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"oblikovati.org/api/wire"
)

func listServerTools(t *testing.T, srv *Server) []*mcp.Tool {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.mcp.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.0"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	return res.Tools
}

func TestUnifiedSurfacingToolsRegisteredAndTyped(t *testing.T) {
	srv, err := NewServerWithToolsets(&fakeHost{reply: []byte("{}")}, "all")
	if err != nil {
		t.Fatalf("NewServerWithToolsets: %v", err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range listServerTools(t, srv) {
		byName[tool.Name] = tool
	}

	wantTools := []string{
		"body_edge_geometry", "body_face_geometry", "brep_to_definition",
		"body_edge_evaluate", "body_face_evaluate", "analysis_continuity",
		"features_dependencies", "freeform_convert_to_nurbs", "freeform_get_cage",
		"symmetry_set", "symmetry_get", "symmetry_realize",
		"collections_list", "collections_create", "collections_rename",
		"collections_delete", "collections_assign_bodies", "collections_set_properties",
		"list_part_design_views", "copy_part_design_view", "activate_part_design_view",
		"set_part_design_view_body_visibility", "set_part_design_view_collection_visibility",
		"sketch_get_coordinate_frame", "sketch_preview_coordinate_frame", "sketch_set_coordinate_frame",
		"inspect_set_diagnostic_shading", "inspect_deviation_map",
	}
	for _, name := range wantTools {
		tool, ok := byName[name]
		if !ok {
			t.Errorf("unified surfacing tool %q not registered", name)
			continue
		}
		if strings.Contains(tool.Description, "free-form JSON object") {
			t.Errorf("tool %q fell back to free-form JSON schema: %s", name, tool.Description)
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %q missing InputSchema", name)
		}
	}

	// G12: geometry tools explicitly state cm units; feature tools note ScalarParameter expressions.
	for _, geomTool := range []string{
		"body_edge_geometry", "body_face_geometry", "brep_to_definition",
		"body_edge_evaluate", "body_face_evaluate", "analysis_continuity",
		"inspect_deviation_map", "freeform_get_cage",
	} {
		if tool := byName[geomTool]; tool != nil && !strings.Contains(tool.Description, "cm") {
			t.Errorf("geometry tool %q description missing explicit cm unit note: %q", geomTool, tool.Description)
		}
	}
	for _, featTool := range []string{"add_feature", "features_edit"} {
		if tool := byName[featTool]; tool != nil && !strings.Contains(tool.Description, "ScalarParameter") {
			t.Errorf("feature tool %q description missing ScalarParameter note: %q", featTool, tool.Description)
		}
	}

	// Verify typed JSON schema exposes expected properties on a representative new tool.
	rawSchema, err := json.Marshal(byName["analysis_continuity"].InputSchema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	for _, prop := range []string{`"a"`, `"b"`, `"samples"`, `"tolerances"`, `"curvatureNormalization"`} {
		if !strings.Contains(string(rawSchema), prop) {
			t.Errorf("analysis_continuity schema missing property %s: %s", prop, rawSchema)
		}
	}
}

func TestUnifiedSurfacingToolsForwarding(t *testing.T) {
	cases := []struct {
		tool   string
		method string
		args   map[string]any
		expect string
	}{
		{"body_edge_geometry", wire.MethodBodyEdgeGeometry, map[string]any{"bodyKey": "b1", "edgeKey": "e1", "asNurbs": true}, `"asNurbs":true`},
		{"body_face_geometry", wire.MethodBodyFaceGeometry, map[string]any{"bodyKey": "b1", "faceKey": "f1", "asNurbs": true}, `"faceKey":"f1"`},
		{"brep_to_definition", wire.MethodBrepToDefinition, map[string]any{"bodyKey": "b1", "asNurbs": true}, `"bodyKey":"b1"`},
		{"body_edge_evaluate", wire.MethodBodyEdgeEvaluate, map[string]any{"bodyKey": "b1", "edgeKey": "e1", "mode": "curvature", "inputs": []float64{0.5}}, `"mode":"curvature"`},
		{"analysis_continuity", wire.MethodAnalysisContinuity, map[string]any{"a": map[string]any{"bodyKey": "b1", "edgeKey": "e1"}, "b": map[string]any{"bodyKey": "b2", "edgeKey": "e2"}, "curvatureNormalization": "max"}, `"curvatureNormalization":"max"`},
		{"features_dependencies", wire.MethodFeaturesDependencies, map[string]any{"id": 7}, `"id":7`},
		{"freeform_convert_to_nurbs", wire.MethodFreeformConvertToNurbs, map[string]any{"id": 4, "replace": true}, `"replace":true`},
		{"freeform_get_cage", wire.MethodFreeformGetCage, map[string]any{"id": 4}, `"id":4`},
		{"symmetry_set", wire.MethodSymmetrySet, map[string]any{"enabled": true, "workPlaneRef": "origin/plane/xz", "centerlineContinuity": "g2"}, `"workPlaneRef":"origin/plane/xz"`},
		{"symmetry_realize", wire.MethodSymmetryRealize, map[string]any{"stitch": true, "stitchTolerance": "0.01 mm"}, `"stitchTolerance":"0.01 mm"`},
		{"collections_create", wire.MethodCollectionsCreate, map[string]any{"name": "ClassA", "referenceLock": true}, `"referenceLock":true`},
		{"set_part_design_view_collection_visibility", wire.MethodPartDesignViewsSetCollectionVisibility, map[string]any{"id": 2, "collectionIds": []string{"c1"}, "visible": false}, `"collectionIds":["c1"]`},
		{"sketch_preview_coordinate_frame", wire.MethodSketchPreviewCoordinateFrame, map[string]any{"sketchIndex": 1, "origin": map[string]any{"datumRef": "point/17"}}, `"datumRef":"point/17"`},
		{"inspect_set_diagnostic_shading", wire.MethodInspectSetDiagnosticShading, map[string]any{"mode": "zebra", "stripeCount": 16}, `"mode":"zebra"`},
		{"inspect_deviation_map", wire.MethodInspectDeviationMap, map[string]any{"sourceBodyKey": "b1", "targetBodyKey": "b2", "sampleDensity": 64}, `"sampleDensity":64`},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			host := &fakeHost{reply: []byte(`{}`)}
			cs := connect(t, host)
			if _, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args}); err != nil {
				t.Fatalf("CallTool(%s): %v", tc.tool, err)
			}
			if host.lastMethod != tc.method {
				t.Errorf("method = %q, want %q", host.lastMethod, tc.method)
			}
			if !strings.Contains(string(host.lastReq), tc.expect) {
				t.Errorf("request = %s, want %s", host.lastReq, tc.expect)
			}
		})
	}
}

func TestEnvToolsetsFiltering(t *testing.T) {
	allSrv, err := NewServerWithToolsets(&fakeHost{reply: []byte("{}")}, "all")
	if err != nil {
		t.Fatal(err)
	}
	allCount := allSrv.ToolCount()
	if allCount < 600 {
		t.Fatalf("all toolset count = %d, expected >= 600", allCount)
	}

	// Verify OBK_MCP_TOOLSETS env var integration and alias equivalence.
	t.Setenv(EnvToolsets, "surfacing")
	surfEnvSrv, err := NewServer(&fakeHost{reply: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	aliasSrv, err := NewServerWithToolsets(&fakeHost{reply: []byte("{}")}, " unified-surfacing ")
	if err != nil {
		t.Fatal(err)
	}
	if surfEnvSrv.ToolCount() != aliasSrv.ToolCount() {
		t.Fatalf("surfacing count %d != unified-surfacing count %d", surfEnvSrv.ToolCount(), aliasSrv.ToolCount())
	}
	if n := surfEnvSrv.ToolCount(); n < 45 || n > 75 {
		t.Fatalf("surfacing profile count = %d, expected compact 45..75 tools", n)
	}

	surfTools := listServerTools(t, surfEnvSrv)
	surfNames := make([]string, len(surfTools))
	for i, tool := range surfTools {
		surfNames[i] = tool.Name
	}
	for _, mustHave := range []string{
		"body_list", "body_edge_geometry", "body_face_geometry", "brep_to_definition",
		"body_edge_evaluate", "body_face_evaluate", "analysis_continuity",
		"add_feature", "features_get", "features_edit", "features_dependencies",
		"freeform_convert_to_nurbs", "symmetry_set", "symmetry_realize",
		"collections_create", "activate_part_design_view", "set_part_design_view_collection_visibility",
		"inspect_set_diagnostic_shading",
		"project_cut_edges", "add_sketch3d_surface_curve",
	} {
		if !slices.Contains(surfNames, mustHave) {
			t.Errorf("surfacing profile missing %q", mustHave)
		}
	}
	for _, mustExclude := range []string{"align_view", "add_mate_constraint"} {
		if slices.Contains(surfNames, mustExclude) {
			t.Errorf("surfacing profile should not include unrelated tool %q", mustExclude)
		}
	}

	// Comma-separated combination: sketch + inspect.
	comboSrv, err := NewServerWithToolsets(&fakeHost{reply: []byte("{}")}, "sketch, inspect")
	if err != nil {
		t.Fatal(err)
	}
	if comboSrv.ToolCount() >= allCount || comboSrv.ToolCount() == 0 {
		t.Fatalf("sketch,inspect count = %d (all=%d), expected strict non-empty subset", comboSrv.ToolCount(), allCount)
	}
	comboTools := listServerTools(t, comboSrv)
	comboNames := make([]string, len(comboTools))
	for i, tool := range comboTools {
		comboNames[i] = tool.Name
	}
	if !slices.Contains(comboNames, "create_sketch") || !slices.Contains(comboNames, "analysis_continuity") {
		t.Errorf("sketch,inspect missing expected tools")
	}
	if slices.Contains(comboNames, "add_mate_constraint") {
		t.Errorf("sketch,inspect should exclude assembly tools")
	}
}

func TestUnifiedSurfacingPlaybookResource(t *testing.T) {
	cs := connect(t, &fakeHost{reply: []byte("{}")})
	listRes, err := cs.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	found := false
	for _, r := range listRes.Resources {
		if r.URI == "oblikovati://playbooks/unified-surfacing" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("oblikovati://playbooks/unified-surfacing not listed in resources")
	}

	res, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{
		URI: "oblikovati://playbooks/unified-surfacing",
	})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(res.Contents) == 0 {
		t.Fatal("playbook resource returned empty contents")
	}
	text := res.Contents[0].Text
	for _, want := range []string{
		"ScalarParameter", "cvSculpt", "freeform_convert_to_nurbs",
		"analysis_continuity", "project_cut_edges", "OBK_MCP_TOOLSETS",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("playbook resource missing expected guidance %q", want)
		}
	}
}
