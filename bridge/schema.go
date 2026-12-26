// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"oblikovati.org/api/types"
)

// wireTypeSchemas overrides jsonschema reflection for wire types whose custom
// MarshalJSON/UnmarshalJSON encoding differs from their Go struct or slice shape:
//   - json.RawMessage encodes arbitrary JSON (not a byte array)
//   - geometry points, vectors, and matrices encode fixed-length float arrays
//   - types.Variant encodes a tagged {type, value, unit?} object
var wireTypeSchemas = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[json.RawMessage]():    {},
	reflect.TypeFor[types.Point]():        numberArraySchema(3),
	reflect.TypeFor[types.Vector]():       numberArraySchema(3),
	reflect.TypeFor[types.UnitVector]():   numberArraySchema(3),
	reflect.TypeFor[types.Point2d]():      numberArraySchema(2),
	reflect.TypeFor[types.Vector2d]():     numberArraySchema(2),
	reflect.TypeFor[types.UnitVector2d](): numberArraySchema(2),
	reflect.TypeFor[types.Matrix]():       numberArraySchema(16),
	reflect.TypeFor[types.Matrix2d]():     numberArraySchema(9),
	reflect.TypeFor[types.Variant]():      variantSchema(),
}

func numberArraySchema(n int) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:     "array",
		Items:    &jsonschema.Schema{Type: "number"},
		MinItems: &n,
		MaxItems: &n,
	}
}

func variantSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"type":  {Type: "string", Enum: []any{"integer", "double", "string", "bytes", "boolean"}},
			"value": {},
			"unit":  {Type: "string"},
		},
		Required: []string{"type", "value"},
	}
}

// newTool constructs an *mcp.Tool whose InputSchema respects wireTypeSchemas.
// On schema error (e.g. recursive wire DTOs), InputSchema is left nil so
// mcp.AddTool triggers the addToolSafe permissive fallback.
func newTool[In any](name, desc string) *mcp.Tool {
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{TypeSchemas: wireTypeSchemas})
	if err != nil {
		return &mcp.Tool{Name: name, Description: desc}
	}
	return &mcp.Tool{Name: name, Description: desc, InputSchema: schema}
}
