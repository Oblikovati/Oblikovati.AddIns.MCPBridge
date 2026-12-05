// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"os"
	"strings"
)

// EnvToolsets is the environment variable controlling which MCP toolsets are
// exposed by a server instance. Empty or "all" exposes the full tool surface.
// Comma-separated profiles select focused subsets:
//   - surfacing (alias: unified-surfacing): compact ~55-tool Unified Hybrid CAD surfacing profile
//   - sketch: 2D and 3D sketch authoring plus core session/parameter helpers
//   - part: parametric features, bodies, B-Rep, work features, parameters, freeform, symmetry, collections, view reps
//   - assembly: occurrences, constraints, joints, interference, contact sets, representations
//   - drawing: drawing sheets, views, dimensions, annotations, styles
//   - inspect: continuity, measurement, mass/health analysis, NURBS read-back, evaluation, diagnostics
const EnvToolsets = "OBK_MCP_TOOLSETS"

type toolsetFilter struct {
	allowAll bool
	sets     map[string]bool
}

// parseToolsets parses a comma-separated OBK_MCP_TOOLSETS specification.
func parseToolsets(spec string) toolsetFilter {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return toolsetFilter{allowAll: true}
	}
	sets := make(map[string]bool)
	for _, raw := range strings.Split(trimmed, ",") {
		name := canonicalToolsetName(raw)
		if name == "" {
			continue
		}
		if name == "all" {
			return toolsetFilter{allowAll: true}
		}
		sets[name] = true
	}
	if len(sets) == 0 {
		return toolsetFilter{allowAll: true}
	}
	return toolsetFilter{sets: sets}
}

func canonicalToolsetName(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "unified-surfacing" {
		return "surfacing"
	}
	return name
}

func toolsetsFromEnv() toolsetFilter {
	return parseToolsets(os.Getenv(EnvToolsets))
}

// allows reports whether the tool (identified by MCP tool name and host wire
// method string) is enabled by this filter.
func (f toolsetFilter) allows(toolName, method string) bool {
	if f.allowAll {
		return true
	}
	if f.sets["surfacing"] && surfacingProfileTools[toolName] {
		return true
	}
	domain, _, _ := strings.Cut(method, ".")
	if f.sets["sketch"] && sketchDomains[domain] {
		return true
	}
	if f.sets["part"] && partDomains[domain] {
		return true
	}
	if f.sets["assembly"] && assemblyDomains[domain] {
		return true
	}
	if f.sets["drawing"] && drawingDomains[domain] {
		return true
	}
	if f.sets["inspect"] && (inspectDomains[domain] || inspectMethods[method]) {
		return true
	}
	return false
}

// surfacingProfileTools is the curated compact (~55-tool) Unified Hybrid CAD
// surfacing profile for OBK_MCP_TOOLSETS=surfacing (or unified-surfacing).
var surfacingProfileTools = map[string]bool{
	// Document, model tree & undoable session
	"create_document":    true,
	"list_documents":     true,
	"activate_document":  true,
	"save_document":      true,
	"update_document":    true,
	"rebuild_document":   true,
	"get_model_tree":     true,
	"get_reference_keys": true,
	"undo":               true,
	"redo":               true,
	// Parameters & Work Features
	"list_parameters":   true,
	"get_parameter":     true,
	"add_parameter":     true,
	"set_parameter":     true,
	"list_work_planes":  true,
	"create_work_plane": true,
	// Unified 2D/3D Sketch ↔ Surface bridge
	"create_sketch":              true,
	"add_sketch_entity":          true,
	"project_geometry":           true,
	"project_cut_edges":          true,
	"project_silhouette":         true,
	"create_sketch3d":            true,
	"add_sketch3d_entity":        true,
	"add_sketch3d_surface_curve": true,
	"include_sketch3d_geometry":  true,
	// Features, Edit Feature & Freeform ↔ NURBS bridge
	"list_feature_kinds":        true,
	"add_feature":               true,
	"features_get":              true,
	"features_edit":             true,
	"features_delete":           true,
	"features_rename":           true,
	"features_set_suppressed":   true,
	"features_reorder":          true,
	"features_dependencies":     true,
	"freeform_convert_to_nurbs": true,
	"freeform_get_cage":         true,
	"freeform_move_vertices":    true,
	// Unified Body & ADR-0044 NURBS read-back / evaluation
	"body_list":                   true,
	"body_edge_geometry":          true,
	"body_face_geometry":          true,
	"brep_to_definition":          true,
	"brep_create_from_definition": true,
	"body_edge_evaluate":          true,
	"body_face_evaluate":          true,
	"body_range_box":              true,
	"body_validate":               true,
	// Work-Plane Symmetry, Browser Collections & Part View Reps
	"symmetry_set":                               true,
	"symmetry_get":                               true,
	"symmetry_realize":                           true,
	"collections_list":                           true,
	"collections_create":                         true,
	"collections_rename":                         true,
	"collections_delete":                         true,
	"collections_assign_bodies":                  true,
	"collections_set_properties":                 true,
	"list_part_design_views":                     true,
	"copy_part_design_view":                      true,
	"activate_part_design_view":                  true,
	"set_part_design_view_body_visibility":       true,
	"set_part_design_view_collection_visibility": true,
	// Continuity, Measure & Non-Modal Viewport Diagnostics
	"analysis_continuity":            true,
	"analysis_measure":               true,
	"analysis_model_health":          true,
	"inspect_set_diagnostic_shading": true,
	"inspect_deviation_map":          true,
}

var sketchDomains = map[string]bool{
	"sketch":      true,
	"sketch3d":    true,
	"documents":   true,
	"parameters":  true,
	"model":       true,
	"workPlanes":  true,
	"transaction": true,
}

var partDomains = map[string]bool{
	"documents":       true,
	"document":        true,
	"parameters":      true,
	"units":           true,
	"model":           true,
	"features":        true,
	"body":            true,
	"brep":            true,
	"face":            true,
	"wire":            true,
	"workPlanes":      true,
	"workAxes":        true,
	"workPoints":      true,
	"workSurfaces":    true,
	"freeform":        true,
	"symmetry":        true,
	"collections":     true,
	"partDesignViews": true,
	"transaction":     true,
}

var assemblyDomains = map[string]bool{
	"documents":      true,
	"assembly":       true,
	"occurrences":    true,
	"contactSets":    true,
	"interference":   true,
	"designReps":     true,
	"positionalReps": true,
	"lodReps":        true,
	"modelStates":    true,
	"dsJoints":       true,
	"transaction":    true,
}

var drawingDomains = map[string]bool{
	"documents":          true,
	"drawing":            true,
	"drawingViews":       true,
	"drawingDimensions":  true,
	"drawingAnnotations": true,
	"drawingSketches":    true,
	"drawingStyles":      true,
	"transaction":        true,
}

var inspectDomains = map[string]bool{
	"analysis": true,
	"inspect":  true,
}

var inspectMethods = map[string]bool{
	"body.list":             true,
	"body.edgeGeometry":     true,
	"body.faceGeometry":     true,
	"body.edgeEvaluate":     true,
	"body.faceEvaluate":     true,
	"body.rangeBox":         true,
	"body.validate":         true,
	"body.minimumDistance":  true,
	"brep.toDefinition":     true,
	"model.tree":            true,
	"model.referenceKeys":   true,
	"features.get":          true,
	"features.dependencies": true,
	"logs.tail":             true,
}
