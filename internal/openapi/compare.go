package openapi

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Finding describes one breaking change in an operation.
type Finding struct {
	Code       string
	Method     string
	Path       string
	Subject    string
	StatusCode string // Empty for changes that do not refer to an HTTP response.
}

// CompareFiles compares two standalone OpenAPI documents, from old to new.
func CompareFiles(ctx context.Context, oldPath, newPath string) ([]Finding, error) {
	oldDoc, err := load(ctx, oldPath)
	if err != nil {
		return nil, fmt.Errorf("old contract %q: %w", oldPath, err)
	}
	newDoc, err := load(ctx, newPath)
	if err != nil {
		return nil, fmt.Errorf("new contract %q: %w", newPath, err)
	}
	return compare(oldDoc, newDoc), nil
}

func load(ctx context.Context, path string) (*openapi3.T, error) {
	loader := openapi3.NewLoader()
	loader.Context = ctx
	doc, err := loader.LoadFromFile(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.0.") && !strings.HasPrefix(doc.OpenAPI, "3.1.") {
		return nil, fmt.Errorf("expected OpenAPI 3.0 or 3.1 (got %q)", doc.OpenAPI)
	}
	if err := doc.Validate(ctx); err != nil {
		return nil, err
	}
	return doc, nil
}

func compare(oldDoc, newDoc *openapi3.T) []Finding {
	var findings []Finding
	newPaths := newDoc.Paths.Map()
	for path, oldPath := range oldDoc.Paths.Map() {
		newPath := newPaths[path]
		var newOperations map[string]*openapi3.Operation
		if newPath != nil {
			newOperations = newPath.Operations()
		}
		for method, oldOperation := range oldPath.Operations() {
			add := func(code, subject string) {
				findings = append(findings, Finding{Code: code, Method: method, Path: path, Subject: subject})
			}
			newOperation := newOperations[method]
			if newOperation == nil {
				add("operation-removed", "")
				continue
			}

			oldParameters := effectiveParameters(oldPath.Parameters, oldOperation.Parameters)
			for key, parameter := range effectiveParameters(newPath.Parameters, newOperation.Parameters) {
				oldParameter := oldParameters[key]
				if parameter.Required && (oldParameter == nil || !oldParameter.Required) {
					add("required-parameter", parameter.In+" "+parameter.Name)
				}
			}
			if requiresBody(newOperation) && !requiresBody(oldOperation) {
				add("required-request-body", "")
			}
			for _, field := range newlyRequiredRequestFields(oldOperation, newOperation) {
				add("required-request-field", field)
			}
			for _, change := range compareResponses(oldOperation, newOperation) {
				findings = append(findings, Finding{
					Code: change.Code, Method: method, Path: path, Subject: change.Subject, StatusCode: change.StatusCode,
				})
			}
		}
	}
	// Use a stable report order regardless of map iteration order.
	slices.SortFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Method, b.Method),
			cmp.Compare(a.StatusCode, b.StatusCode), cmp.Compare(a.Code, b.Code), cmp.Compare(a.Subject, b.Subject))
	})
	return findings
}

type parameterKey struct {
	location string
	name     string
}

func effectiveParameters(path, operation openapi3.Parameters) map[parameterKey]*openapi3.Parameter {
	result := make(map[parameterKey]*openapi3.Parameter)
	// Operation parameters override parameters inherited from the path.
	for _, parameters := range []openapi3.Parameters{path, operation} {
		for _, ref := range parameters {
			parameter := ref.Value
			name := parameter.Name
			if parameter.In == openapi3.ParameterInHeader {
				name = strings.ToLower(name)
			}
			result[parameterKey{location: parameter.In, name: name}] = parameter
		}
	}
	return result
}

func requiresBody(operation *openapi3.Operation) bool {
	return operation.RequestBody != nil && operation.RequestBody.Value.Required
}
