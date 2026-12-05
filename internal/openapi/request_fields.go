package openapi

import "github.com/getkin/kin-openapi/openapi3"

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

	oldObject := describeRequestObject(oldSchema)
	newObject := describeRequestObject(newSchema)
	if oldObject == nil || newObject == nil || oldObject.readOnly || newObject.readOnly {
		return nil
	}

	var fields []string
	for name := range newObject.required {
		if newObject.properties[name].readOnly {
			continue
		}
		if !oldObject.required[name] || oldObject.properties[name].readOnly {
			fields = append(fields, prefix+name)
		}
	}
	for name, oldProperty := range oldObject.properties {
		newProperty := newObject.properties[name]
		if oldProperty.schema == nil || newProperty.schema == nil || oldProperty.readOnly || newProperty.readOnly {
			continue
		}
		fields = append(fields, compareRequestObjects(oldProperty.schema, newProperty.schema, prefix+name+".", ancestors)...)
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
	return media.Schema.Value
}

type requestProperty struct {
	schema   *openapi3.Schema
	readOnly bool
}

type requestObject struct {
	isObject   bool
	readOnly   bool
	required   map[string]bool
	properties map[string]requestProperty
}

func describeRequestObject(schema *openapi3.Schema) *requestObject {
	object := &requestObject{required: make(map[string]bool), properties: make(map[string]requestProperty)}
	if !object.collect(schema, make(map[*openapi3.Schema]bool)) || !object.isObject {
		return nil
	}
	return object
}

// Every allOf branch applies, so a field required by any branch is required.
func (object *requestObject) collect(schema *openapi3.Schema, visited map[*openapi3.Schema]bool) bool {
	if complete, seen := visited[schema]; seen {
		return complete
	}
	if schema == nil || len(schema.AnyOf) != 0 || len(schema.OneOf) != 0 || schema.Not != nil {
		return false
	}
	if !schema.Type.IsEmpty() && !schema.Type.Is("object") {
		return false
	}
	visited[schema] = false
	object.isObject = object.isObject || schema.Type.Is("object")
	object.readOnly = object.readOnly || schema.ReadOnly
	for _, name := range schema.Required {
		object.required[name] = true
	}
	for name, ref := range schema.Properties {
		property, exists := object.properties[name]
		if !exists {
			property.schema = ref.Value
		} else if property.schema != ref.Value {
			// Comparing children would require intersecting multiple property schemas.
			property.schema = nil
		}
		property.readOnly = property.readOnly || (ref.Value != nil && ref.Value.ReadOnly)
		object.properties[name] = property
	}
	for _, branch := range schema.AllOf {
		if !object.collect(branch.Value, visited) {
			return false
		}
	}
	visited[schema] = true
	return true
}
