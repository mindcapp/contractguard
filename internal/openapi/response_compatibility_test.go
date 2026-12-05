package openapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResponseCompatibility(t *testing.T) {
	const integer = `{type: object, properties: {count: {type: integer}}}`
	const number = `{type: object, properties: {count: {type: number}}}`
	const required = `{type: object, required: [count], properties: {count: {type: integer}}}`
	const empty = `{type: object}`
	const writeOnly = `{type: object, required: [count], properties: {count: {type: integer, writeOnly: true}}}`
	const readOnly = `{type: object, required: [count], properties: {count: {type: integer, readOnly: true}}}`
	const composed = `{allOf: [{type: object, properties: {count: {type: integer}}}, {required: [count]}]}`
	const enum = `{type: object, properties: {state: {type: string, enum: [ready, sent]}}}`
	const expanded = `{type: object, properties: {state: {type: string, enum: [ready, sent, cancelled]}}}`
	const nullable = `{type: object, properties: {count: {type: [integer, 'null']}}}`
	cases := []struct {
		name, before, after string
		want                []string
	}{
		{"required property removed once", required, empty, []string{"response-field-removed count"}},
		{"optional property removed", integer, empty, []string{"response-field-removed count"}},
		{"property becomes optional", required, integer, []string{"response-field-optional count"}},
		{"property becomes required", integer, required, nil},
		{"integer widens to number", integer, number, []string{"response-type-changed count"}},
		{"number narrows to integer", number, integer, nil},
		{"new null type", integer, nullable, []string{"response-type-changed count"}},
		{"enum expansion", enum, expanded, []string{"response-enum-expanded state"}},
		{"enum narrows", expanded, enum, nil},
		{"enum reorder", enum, `{type: object, properties: {state: {type: string, enum: [sent, ready]}}}`, nil},
		{"numeric enum compares values", `{type: object, properties: {count: {type: number, enum: [1, 2]}}}`, `{type: object, properties: {count: {type: number, enum: [2.0, 1e0]}}}`, nil},
		{"allOf keeps enum intersection", enum, `{type: object, properties: {state: {allOf: [{type: string, enum: [ready, sent, cancelled]}, {enum: [ready, sent]}]}}}`, nil},
		{"read-only property removed", readOnly, empty, []string{"response-field-removed count"}},
		{"write-only property removed", writeOnly, empty, nil},
		{"visible property becomes write-only", required, writeOnly, []string{"response-field-removed count"}},
		{"required moves to allOf", required, composed, nil},
		{"allOf loses required", composed, integer, []string{"response-field-optional count"}},
		{"allOf narrows a number", integer, `{type: object, properties: {count: {allOf: [{type: number}, {type: integer}]}}}`, nil},
		{"nested property removed", `{type: object, properties: {shipping: {type: object, properties: {zipCode: {type: string}}}}}`, `{type: object, properties: {shipping: {type: object}}}`, []string{"response-field-removed shipping.zipCode"}},
		{"allOf splits a nested object across branches", `{type: object, allOf: [{properties: {shipping: {type: object, properties: {zipCode: {type: string}}}}}, {properties: {shipping: {required: [zipCode]}}}]}`, `{type: object, properties: {shipping: {type: object, properties: {zipCode: {type: string}}}}}`, []string{"response-field-optional shipping.zipCode"}},
		{"conditional schema left undecided", `{type: object, oneOf: [{required: [count]}, {required: [other]}], properties: {count: {type: integer}}}`, empty, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := responseContract("'200': " + jsonResponse(tc.before))
			after := responseContract("'200': " + jsonResponse(tc.after))
			findings := compareResponseContracts(t, before, after)
			var got []string
			for _, finding := range findings {
				got = append(got, finding.Code+" "+finding.Subject)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("findings = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResponseCompatibilityOpenAPI30Nullable(t *testing.T) {
	contract := func(schema string) string {
		return strings.Replace(responseContract("'200': "+jsonResponse(schema)), "3.1.0", "3.0.3", 1)
	}
	got := compareResponseContracts(t,
		contract(`{type: object, properties: {count: {type: integer}}}`),
		contract(`{type: object, properties: {count: {type: integer, nullable: true}}}`))
	want := []Finding{{Code: "response-type-changed", StatusCode: "200", Method: "GET", Path: "/orders", Subject: "count"}}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %+v, want %+v", got, want)
	}
}

func TestResponseStatusCompatibility(t *testing.T) {
	const noBody = `{description: OK}`
	oldJSON := jsonResponse(`{type: object, properties: {id: {type: integer}}}`)
	newJSON := jsonResponse(`{type: object, properties: {id: {type: number}}}`)
	change := Finding{Code: "response-type-changed", StatusCode: "200", Method: "GET", Path: "/orders", Subject: "id"}
	removed := Finding{Code: "response-status-removed", StatusCode: "201", Method: "GET", Path: "/orders"}
	cases := []struct {
		name, before, after string
		want                []Finding
	}{
		{"status removed", "'200': " + noBody + "\n        '201': " + noBody, "'200': " + noBody, []Finding{removed}},
		{"fallback range differs", "'200': " + oldJSON, "'2XX': " + newJSON, []Finding{change}},
		{"fallback default matches", "'200': " + oldJSON, "default: " + oldJSON, nil},
		{"exact match takes precedence", "'200': " + oldJSON, "'200': " + oldJSON + "\n        '2XX': " + newJSON + "\n        default: " + newJSON, nil},
		{"range precedes default", "'200': " + oldJSON, "'2XX': " + oldJSON + "\n        default: " + newJSON, nil},
		{"findings ordered by status", "'201': " + noBody + "\n        '200': " + oldJSON, "'200': " + newJSON, []Finding{change, removed}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compareResponseContracts(t, responseContract(tc.before), responseContract(tc.after))
			if !slices.Equal(got, tc.want) {
				t.Errorf("findings = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestResponseRecursiveSharedSchema(t *testing.T) {
	body := `'200': ` + jsonResponse(`{type: object, properties: {left: {$ref: '#/components/schemas/Node'}, right: {$ref: '#/components/schemas/Node'}}}`)
	contract := func(typ string) string {
		return responseContract(body) + fmt.Sprintf(`components:
  schemas:
    Node:
      type: object
      properties:
        value: {type: %s}
        child: {$ref: '#/components/schemas/Node'}
`, typ)
	}
	got := compareResponseContracts(t, contract("integer"), contract("number"))
	want := []Finding{
		{Code: "response-type-changed", StatusCode: "200", Method: "GET", Path: "/orders", Subject: "left.value"},
		{Code: "response-type-changed", StatusCode: "200", Method: "GET", Path: "/orders", Subject: "right.value"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %+v, want %+v", got, want)
	}
}

func jsonResponse(schema string) string {
	return `{description: OK, content: {application/json: {schema: ` + schema + `}}}`
}

func responseContract(responses string) string {
	return fmt.Sprintf(`openapi: 3.1.0
info: {title: Orders API, version: 1.0.0}
paths:
  /orders:
    get:
      responses:
        %s
`, responses)
}

func compareResponseContracts(t *testing.T, before, after string) []Finding {
	t.Helper()
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.yaml")
	newPath := filepath.Join(dir, "new.yaml")
	if err := os.WriteFile(oldPath, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	findings, err := CompareFiles(context.Background(), oldPath, newPath)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}
