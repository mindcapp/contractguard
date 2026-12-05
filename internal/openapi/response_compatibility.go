package openapi

import (
	"encoding/json"
	"math/big"
	"slices"
	"strconv"

	"github.com/getkin/kin-openapi/openapi3"
)

type responseChange struct {
	Code       string
	StatusCode string
	Subject    string
}

func compareResponses(oldOperation, newOperation *openapi3.Operation) []responseChange {
	var changes []responseChange
	for status, oldResponse := range oldOperation.Responses.Map() {
		code, err := strconv.Atoi(status)
		if err != nil || len(status) != 3 || code < 100 || code >= 600 {
			// A range or default can cover different concrete codes in each version.
			continue
		}
		newResponse := newOperation.Responses.Status(code)
		if newResponse == nil {
			newResponse = newOperation.Responses.Default()
		}
		if newResponse == nil {
			changes = append(changes, responseChange{Code: "response-status-removed", StatusCode: status})
			continue
		}

		oldSchema, newSchema := jsonResponseSchema(oldResponse), jsonResponseSchema(newResponse)
		if oldSchema == nil || newSchema == nil {
			continue
		}
		add := func(code, subject string) {
			changes = append(changes, responseChange{Code: code, StatusCode: status, Subject: subject})
		}
		compareResponseSchemas([]*openapi3.Schema{oldSchema}, []*openapi3.Schema{newSchema}, "", nil, add)
	}
	return changes
}

func jsonResponseSchema(ref *openapi3.ResponseRef) *openapi3.Schema {
	if ref == nil || ref.Value == nil {
		return nil
	}
	media := ref.Value.Content["application/json"]
	if media == nil || media.Schema == nil {
		return nil
	}
	return media.Schema.Value
}

type responseSchemaPair struct {
	old, new []*openapi3.Schema
}

func compareResponseSchemas(old, new []*openapi3.Schema, path string, ancestors []responseSchemaPair, add func(code, subject string)) {
	for _, pair := range ancestors {
		if slices.Equal(pair.old, old) && slices.Equal(pair.new, new) {
			return
		}
	}
	ancestors = append(ancestors, responseSchemaPair{old: old, new: new})
	before, comparableBefore := describeResponse(old)
	after, comparableAfter := describeResponse(new)
	if !comparableBefore || !comparableAfter {
		return
	}

	if before.types != anyJSONType && after.types != anyJSONType && after.valueTypes()&^before.types != 0 {
		add("response-type-changed", path)
	}
	if before.enum != nil && after.enum != nil {
		for value := range after.enum {
			if _, ok := before.enum[value]; !ok {
				add("response-enum-expanded", path)
				break
			}
		}
	}
	if before.types&objectType == 0 || after.types&objectType == 0 {
		return
	}
	for name, oldProperty := range before.properties {
		if responseWriteOnly(oldProperty) {
			continue
		}
		field := name
		if path != "" {
			field = path + "." + name
		}
		newProperty, exists := after.properties[name]
		if !exists || responseWriteOnly(newProperty) {
			add("response-field-removed", field)
			continue
		}
		if before.required[name] && !after.required[name] {
			add("response-field-optional", field)
		}
		if len(oldProperty) > 0 && len(newProperty) > 0 {
			compareResponseSchemas(oldProperty, newProperty, field, ancestors, add)
		}
	}
}

// writeOnly applies to the whole property, including annotations in its allOf branches.
func responseWriteOnly(schemas []*openapi3.Schema) bool {
	seen := make(map[*openapi3.Schema]bool)
	var visit func(*openapi3.Schema) bool
	visit = func(schema *openapi3.Schema) bool {
		if seen[schema] {
			return false
		}
		seen[schema] = true
		if schema.WriteOnly {
			return true
		}
		for _, branch := range schema.AllOf {
			if branch != nil && branch.Value != nil && visit(branch.Value) {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(schemas, visit)
}

type responseShape struct {
	types      responseType
	properties map[string][]*openapi3.Schema
	required   map[string]bool
	enum       map[string]responseType // nil means no finite enum was declared
}

func describeResponse(schemas []*openapi3.Schema) (responseShape, bool) {
	shape := responseShape{
		types: anyJSONType, properties: make(map[string][]*openapi3.Schema), required: make(map[string]bool),
	}
	visited := make(map[*openapi3.Schema]bool)
	for _, schema := range schemas {
		if !shape.collect(schema, visited) {
			return responseShape{}, false
		}
	}
	for key, typ := range shape.enum {
		if typ&shape.types == 0 {
			delete(shape.enum, key)
		}
	}
	return shape, shape.valueTypes() != 0
}

func (shape *responseShape) collect(schema *openapi3.Schema, visited map[*openapi3.Schema]bool) bool {
	if complete, seen := visited[schema]; seen {
		return complete
	}
	if schema == nil || len(schema.AnyOf) > 0 || len(schema.OneOf) > 0 || schema.Not != nil ||
		schema.If != nil || len(schema.DependentSchemas) > 0 || len(schema.DependentRequired) > 0 ||
		schema.DynamicRef != "" || schema.Const != nil || (schema.Always != nil && !*schema.Always) {
		return false
	}
	visited[schema] = false
	if types := schema.Type.Slice(); len(types) > 0 {
		var allowed responseType
		for _, typ := range types {
			allowed |= jsonResponseTypes[typ]
		}
		if schema.Nullable {
			allowed |= nullType
		}
		shape.types &= allowed
	}
	if len(schema.Enum) > 0 {
		values := make(map[string]responseType, len(schema.Enum))
		for _, value := range schema.Enum {
			key, typ, ok := responseEnumValue(value)
			if !ok {
				return false
			}
			if _, present := shape.enum[key]; shape.enum == nil || present {
				values[key] = typ
			}
		}
		shape.enum = values
	}
	for _, field := range schema.Required {
		shape.required[field] = true
		if _, declared := shape.properties[field]; !declared {
			shape.properties[field] = nil
		}
	}
	for field, property := range schema.Properties {
		if property != nil && property.Value != nil && !slices.Contains(shape.properties[field], property.Value) {
			shape.properties[field] = append(shape.properties[field], property.Value)
		}
	}
	for _, branch := range schema.AllOf {
		if branch == nil || !shape.collect(branch.Value, visited) {
			return false
		}
	}
	visited[schema] = true
	return true
}

func (shape responseShape) valueTypes() responseType {
	if shape.enum == nil {
		return shape.types
	}
	var types responseType
	for _, typ := range shape.enum {
		types |= typ
	}
	return types
}

type responseType uint8

const (
	objectType responseType = 1 << iota
	arrayType
	stringType
	booleanType
	integerType
	fractionalType
	nullType
	anyJSONType = objectType | arrayType | stringType | booleanType | integerType | fractionalType | nullType
)

var jsonResponseTypes = map[string]responseType{
	"object": objectType, "array": arrayType, "string": stringType, "boolean": booleanType,
	"integer": integerType, "number": integerType | fractionalType, "null": nullType,
}

func responseEnumValue(value any) (string, responseType, bool) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", 0, false
	}
	key := string(encoded)
	switch encoded[0] {
	case '"':
		return key, stringType, true
	case 't', 'f':
		return key, booleanType, true
	case 'n':
		return key, nullType, true
	case '{', '[':
		return "", 0, false
	default:
		// JSON numbers with the same mathematical value represent the same enum member.
		num, ok := new(big.Rat).SetString(key)
		if !ok {
			return "", 0, false
		}
		if num.IsInt() {
			return num.RatString(), integerType, true
		}
		return num.RatString(), fractionalType, true
	}
}
