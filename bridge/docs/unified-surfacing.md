# Unified Hybrid CAD & Class-A Surfacing Playbook

Oblikovati treats Class-A NURBS surfacing, SubD Freeform, and parametric solid
modeling as **one unified Part workflow** — never a detached sidecar. Every
surface, curve wire, and solid shares one body index space, one persistent
`(featureId, referenceKey)` identity contract, one Parameters table, and one
undoable feature history.

## 1. Units Contract (ADR-0044 / G12)

- **Geometry & NURBS wire APIs use database units (`cm`)**: `body_edge_geometry`,
  `body_face_geometry`, `brep_to_definition`, `brep_create_from_definition`,
  `body_edge_evaluate`, `body_face_evaluate`, `body_range_box`,
  `analysis_continuity`, `inspect_deviation_map`, `freeform_get_cage`, and raw
  3D point arrays (`10 mm = 1.0 cm`).
- **Parametric feature args use `ScalarParameter` expressions**: dimensional,
  angular, radius, crown, draft, offset, and tolerance fields in `add_feature`
  and `features_edit` accept unit-bearing expressions such as `"15 mm"`,
  `"0.5 * panel_width"`, or `"3 deg"` linked to the Part `Parameters` table.
- **`analysis_measure` reports an explicit `unit`**: `"mm"` for lengths and
  distances, `"mm²"` for areas, `"deg"` for angles. Always check `result.unit`.

## 2. Compact Agent Toolset (`OBK_MCP_TOOLSETS`)

To load a compact ~60-tool Unified Surfacing profile instead of the full 700+
tool catalog, start the bridge with:

```sh
OBK_MCP_TOOLSETS=surfacing            # alias: unified-surfacing
# Or combine profiles:
OBK_MCP_TOOLSETS=surfacing,sketch
```

Supported toolsets: `all` (default), `surfacing` (`unified-surfacing`),
`sketch`, `part`, `assembly`, `drawing`, `inspect`.

## 3. Core Hybrid Workflow

### A. Skeleton: `2D/3D Sketch` + `Parameters` + `Work Planes`
1. Create driving `Parameters` (`add_parameter`) and datum `Work Planes`
   (`create_work_plane`) — the same planes drive 2D sketches, `trim`, `mirror`,
   and live `symmetry_set`.
2. Author curves in `2D Sketch` (`create_sketch`, `add_sketch_entity`),
   `3D Sketch` (`create_sketch3d`, `add_sketch3d_entity`), or canonical
   surfacing features (`add_feature` with `cvCurve`, `editPointCurve`,
   `blendCurve` — always specifying `parametrization`: `"uniform"|"chord"|"centripetal"`
   when matching exact edit-point curves).
3. Reference existing geometry via immutable `(featureId, referenceKey)` from
   `body_list` / `get_reference_keys` / `features_get` outputs — never mutable
   display names.

### B. Primary & Transition Surfaces
Use canonical `add_feature` kinds (check schemas via `list_feature_kinds`):
- `loft` (with optional Class-A `crownMode`, `crownValue`, `flowStart`/`flowEnd`,
  `explicitControl`, `degreeU`/`degreeV`, `rebuild`, `topology`)
- `sweep` (single or bi-rail via `rail2`, `boundaryContinuity`, `parallel`)
- `boundaryPatch` (with optional `crown` and per-edge `boundaryContinuities`)
- `ruledSurface` (with optional `flangeMode`, `pullDirection`, `draftAngle`, `filletRadius`)
- `surfaceFillet` (`setA`, `setB`, `radius`/`chordalWidth`, `sectionMode`, `continuity`, `trimType`)
- `alignSurface`, `rebuildSurface`, `fairSurface`, `trim`, `extend`, `deform`
- Analytic faces (`Plane`, `Cylinder`, `Cone`, `Sphere`, `Torus`) are
  losslessly promoted to rational NURBS on demand when fed to Class-A tools.

### C. Dual-Mode CV Sculpting & Freeform ↔ NURBS
- **Procedural surfaces:** Use `add_feature` with `kind: "cvSculpt"` to store
  non-destructive UVN-frame `(du, dv, dn)` or world deltas so upstream sketch
  and parameter changes replay cleanly without discarding manual sculpting.
- **Explicit history baking:** Use `convertToBaseFeature` only when you
  intentionally want to bake a body into a `nonParametricBaseFeature`.
- **SubD Freeform:** Inspect cage state with `freeform_get_cage`, sculpt cage
  vertices with `freeform_move_vertices`, and promote to exact NURBS patches
  with `freeform_convert_to_nurbs`.

### D. Symmetry, Collections & Design Views
- Bind live mirroring to a Part Work Plane: `symmetry_set { enabled: true, workPlaneRef: "origin/plane/xz", centerlineContinuity: "g2" }`.
- Commit associative history: `symmetry_realize { stitch: true, stitchTolerance: "0.01 mm" }` (creates undoable `Mirror` + optional `Stitch`).
- Organize quilts/reference geometry via `collections_*` (`visible`, `color`,
  `referenceLock`) and `*_part_design_view*` (`list_part_design_views`,
  `copy_part_design_view`, `activate_part_design_view`,
  `set_part_design_view_body_visibility`, `set_part_design_view_collection_visibility`).

### E. Bidirectional Solidify & Sketch Projection
- **Surface → Solid:** `stitch` quilts into watertight solids, `thicken`
  surfaces into stamped/molded walls, or `sculpt` enclosed volumes.
- **Surface → Sketch:** Slice associative cross-sections with
  `project_cut_edges`, project boundaries with `project_silhouette` /
  `project_geometry`, or create Curves-on-Surface via `add_sketch3d_surface_curve`.

## 4. Verification & Completion Criteria

Never fit tessellation to guess curve/surface math when exact read-back exists:
1. **Unified Body Inventory:** Call `body_list` to get every wire, surface,
   solid, and composite body with its `bodyIndex`, persistent `key`,
   `featureId`, `faceKeys`, and `edgeKeys`.
2. **Exact NURBS Read-Back (ADR-0044):** Call `body_edge_geometry`,
   `body_face_geometry`, or `brep_to_definition` (pass `asNurbs: true` to
   inspect analytic faces as exact rational NURBS).
3. **Differential & Curvature Evaluation:** Call `body_edge_evaluate`
   (`point`, `tangent`, `secondDerivative`, `curvature`, `closestPoint`) and
   `body_face_evaluate` (`curvature`, `secondDerivatives`).
4. **Continuity Gate:** Verify every transition seam or blend curve endpoint
   with `analysis_continuity` (setting explicit `curvatureNormalization`:
   `"max"|"sum"|"relative"` and `tolerances`). A Class-A fillet or alignment is
   done when `passG0`, `passG1` (and `passG2` for curvature targets) are `true`.
5. **Tight Bounds, History & Diagnostics:** Use `body_range_box { precise: true }`
   for tight extrema, `features_dependencies` to confirm associativity,
   `features_get` / `features_edit { args: {...} }` for inspect/patch cycles,
   and `inspect_set_diagnostic_shading` / `inspect_deviation_map` for visual
   and numeric surface quality checks.
