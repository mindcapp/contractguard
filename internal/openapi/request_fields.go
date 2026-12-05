package openapi

import (
	"slices"

	"github.com/getkin/kin-openapi/openapi3"
)

func newlyRequiredRequestFields(oldOperation, newOperation *openapi3.Operation) []string {
	oldSchema := jsonRequestObject(oldOperation)
	newSchema := jsonRequestObject(newOperation)
	if oldSchema == nil || newSchema == nil {
		return nil
	}

	var fields []string
	for _, name := range newSchema.Required {
		property := newSchema.Properties[name]
		if property != nil && property.Value.ReadOnly {
			continue
		}
		oldProperty := oldSchema.Properties[name]
		wasReadOnly := oldProperty != nil && oldProperty.Value.ReadOnly
		if !slices.Contains(oldSchema.Required, name) || wasReadOnly {
			fields = append(fields, name)
		}
	}
	return fields
}

func jsonRequestObject(operation *openapi3.Operation) *openapi3.Schema {
	if operation.RequestBody == nil {
		return nil
	}
	media := operation.RequestBody.Value.Content["application/json"]
	if media == nil || media.Schema == nil {
		return nil
	}
	schema := media.Schema.Value
	if !schema.Type.Is("object") || len(schema.AllOf) != 0 || len(schema.AnyOf) != 0 || len(schema.OneOf) != 0 || schema.Not != nil {
		return nil
	}
	return schema
}
