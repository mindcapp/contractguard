package openapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRequiredRequestFields(t *testing.T) {
	const object = `{type: object, properties: {productId: {type: string}, quantity: {type: integer}}}`
	const required = `{type: object, properties: {productId: {type: string}, quantity: {type: integer}}, required: [quantity]}`
	const readOnly = `{type: object, properties: {quantity: {type: integer, readOnly: true}}, required: [quantity]}`
	const composed = `{allOf: [{type: object, properties: {quantity: {type: integer}}, required: [quantity]}]}`
	finding := Finding{Code: "required-request-field", Method: "POST", Path: "/orders", Subject: "quantity"}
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
