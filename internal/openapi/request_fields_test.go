package openapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestRequiredRequestFields(t *testing.T) {
	const object = `{type: object, properties: {productId: {type: string}, quantity: {type: integer}}}`
	const required = `{type: object, properties: {productId: {type: string}, quantity: {type: integer}}, required: [quantity]}`
	const readOnly = `{type: object, properties: {quantity: {type: integer, readOnly: true}}, required: [quantity]}`
	const composed = `{allOf: [{type: object, properties: {quantity: {type: integer}}, required: [quantity]}]}`
	const noShipping = `{type: object, properties: {productId: {type: string}}}`
	const shipping = `{type: object, properties: {shipping: {type: object, properties: {address: {type: object, properties: {zipCode: {type: string}}}}}}}`
	const requiredZip = `{type: object, properties: {shipping: {type: object, properties: {address: {type: object, properties: {zipCode: {type: string}}, required: [zipCode]}}}}}`
	finding := Finding{Code: "required-request-field", Method: "POST", Path: "/orders", Subject: "quantity"}
	nested := Finding{Code: "required-request-field", Method: "POST", Path: "/orders", Subject: "shipping.address.zipCode"}
	cases := []struct {
		name, before, after string
		want                []Finding
	}{
		{"new required field", `{type: object, properties: {productId: {type: string}}}`, required, []Finding{finding}},
		{"optional becomes required", object, required, []Finding{finding}},
		{"new optional field", `{type: object, properties: {productId: {type: string}}}`, object, nil},
		{"already required", required, required, nil},
		{"read-only field", object, readOnly, nil},
		{"old composite schema", composed, required, nil},
		{"new required field in existing object", shipping, requiredZip, []Finding{nested}},
		{"new optional parent with required field", noShipping, requiredZip, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			before := writeRequestContract(t, dir, "before.yaml", tc.before)
			after := writeRequestContract(t, dir, "after.yaml", tc.after)
			got, err := CompareFiles(context.Background(), before, after)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("findings = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCompareRequestObjectsWithRecursiveSharedSchemas(t *testing.T) {
	oldNode := &openapi3.Schema{Type: &openapi3.Types{"object"}}
	newNode := &openapi3.Schema{Type: &openapi3.Types{"object"}, Required: []string{"label"}}
	oldRef := &openapi3.SchemaRef{Value: oldNode}
	newRef := &openapi3.SchemaRef{Value: newNode}
	oldNode.Properties = openapi3.Schemas{"child": oldRef}
	newNode.Properties = openapi3.Schemas{"child": newRef}
	oldRoot := &openapi3.Schema{Properties: openapi3.Schemas{"left": oldRef, "right": oldRef}}
	newRoot := &openapi3.Schema{Properties: openapi3.Schemas{"left": newRef, "right": newRef}}

	got := compareRequestObjects(oldRoot, newRoot, "", make(map[requestSchemaPair]bool))
	slices.Sort(got)
	if want := []string{"left.label", "right.label"}; !slices.Equal(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}
}

func writeRequestContract(t *testing.T, dir, name, schema string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	doc := fmt.Sprintf(`openapi: 3.0.3
info: {title: Orders API, version: 1.0.0}
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema: %s
      responses:
        '201': {description: Created}
`, schema)
	if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
