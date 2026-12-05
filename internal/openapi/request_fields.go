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
	return compareRequestObjects(oldSchema, newSchema, "", make(map[requestSchemaPair]bool))
}

type requestSchemaPair struct {
	old, new *openapi3.Schema
}

func compareRequestObjects(oldSchema, newSchema *openapi3.Schema, prefix string, ancestors map[requestSchemaPair]bool) []string {
	pair := requestSchemaPair{old: oldSchema, new: newSchema}
	if ancestors[pair] {
		return nil
	}
	// Track ancestors only, so reused schemas are checked at each distinct path.
	ancestors[pair] = true
	defer delete(ancestors, pair)

	var fields []string
	for _, name := range newSchema.Required {
		property := newSchema.Properties[name]
		if property != nil && property.Value.ReadOnly {
			continue
		}
		oldProperty := oldSchema.Properties[name]
		wasReadOnly := oldProperty != nil && oldProperty.Value.ReadOnly
		if !slices.Contains(oldSchema.Required, name) || wasReadOnly {
			fields = append(fields, prefix+name)
		}
	}
	for name, oldProperty := range oldSchema.Properties {
		oldObject := requestObject(oldProperty)
		newObject := requestObject(newSchema.Properties[name])
		if oldObject == nil || newObject == nil || oldObject.ReadOnly || newObject.ReadOnly {
			continue
		}
		fields = append(fields, compareRequestObjects(oldObject, newObject, prefix+name+".", ancestors)...)
	}
	return fields
}

func jsonRequestObject(operation *openapi3.Operation) *openapi3.Schema {
	if operation.RequestBody == nil {
		return nil
	}
	media := operation.RequestBody.Value.Content["application/json"]
	if media == nil {
		return nil
	}
	return requestObject(media.Schema)
}

func requestObject(ref *openapi3.SchemaRef) *openapi3.Schema {
	if ref == nil || ref.Value == nil {
		return nil
	}
	schema := ref.Value
	if !schema.Type.Is("object") || len(schema.AllOf) != 0 || len(schema.AnyOf) != 0 || len(schema.OneOf) != 0 || schema.Not != nil {
		return nil
	}
	return schema
}
