package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

// schema is a JSON Schema, as it is written to the client.
type schema = map[string]any

var (
	timeType      = reflect.TypeFor[time.Time]()
	marshalerType = reflect.TypeFor[json.Marshaler]()
)

// inputSchema is the schema of the arguments of a tool whose input is the
// struct t: an object that admits no other property.
func inputSchema(t reflect.Type) schema {
	s := schemaOf(t, nil)
	s["additionalProperties"] = false
	return s
}

// outputSchema is the schema of a document of type t.
func outputSchema(t reflect.Type) schema {
	s := schemaOf(t, nil)
	// A document is an object: its type is never null.
	s["type"] = "object"
	return s
}

// schemaOf is the JSON Schema of the values that encoding/json writes for
// type t. visiting holds the structs being described, to stop on a cycle.
func schemaOf(t reflect.Type, visiting []reflect.Type) schema {
	switch {
	case t == timeType:
		return schema{"type": "string"}
	case t.Kind() != reflect.Pointer && t.Kind() != reflect.Interface &&
		(t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType)):
		return schema{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(schemaOf(t.Elem(), visiting))
	case reflect.Bool:
		return schema{"type": "boolean"}
	case reflect.String:
		return schema{"type": "string"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return schema{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return schema{"type": "number"}
	case reflect.Slice:
		// A nil slice is written as null.
		return schema{"type": []string{"array", "null"}, "items": schemaOf(t.Elem(), visiting)}
	case reflect.Array:
		return schema{"type": "array", "items": schemaOf(t.Elem(), visiting)}
	case reflect.Map:
		return schema{"type": []string{"object", "null"}, "additionalProperties": schemaOf(t.Elem(), visiting)}
	case reflect.Struct:
		if slices.Contains(visiting, t) {
			return schema{}
		}
		props := schema{}
		var required []string
		addFields(t, append(visiting, t), props, &required)
		s := schema{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	default:
		// any, and kinds a document never has.
		return schema{}
	}
}

// addFields adds the properties of the fields of struct t to props, and the
// names of those without omitempty to required. An embedded struct without
// a json name adds its own fields, as encoding/json does.
func addFields(t reflect.Type, visiting []reflect.Type, props schema, required *[]string) {
	for i := range t.NumField() {
		f := t.Field(i)
		name, omit, skip := jsonName(f)
		if skip {
			continue
		}
		if f.Anonymous && name == "" {
			et := f.Type
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				addFields(et, visiting, props, required)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		p := schemaOf(f.Type, visiting)
		if d := f.Tag.Get("jsonschema"); d != "" {
			p["description"] = d
		}
		props[name] = p
		if !omit {
			*required = append(*required, name)
		}
	}
}

// jsonName reads the json tag of f: its name ("" for none), whether it has
// omitempty, and whether encoding/json skips it.
func jsonName(f reflect.StructField) (name string, omit, skip bool) {
	tag, ok := f.Tag.Lookup("json")
	if !ok {
		return "", false, !f.Anonymous && !f.IsExported()
	}
	if tag == "-" {
		return "", false, true
	}
	name, opts, _ := strings.Cut(tag, ",")
	return name, slices.Contains(strings.Split(opts, ","), "omitempty"), false
}

// nullable is s that also admits null.
func nullable(s schema) schema {
	switch typ := s["type"].(type) {
	case string:
		s["type"] = []string{typ, "null"}
	case []string:
		if !slices.Contains(typ, "null") {
			s["type"] = append(typ, "null")
		}
	}
	return s
}

// argField is an argument of a tool, as its input struct declares it.
type argField struct {
	name     string
	kind     reflect.Kind // of the value, past a pointer
	elem     reflect.Kind // of the elements, for a slice
	pointer  bool
	required bool
}

// argFields are the arguments of the input struct t.
func argFields(t reflect.Type) []argField {
	var out []argField
	for i := range t.NumField() {
		f := t.Field(i)
		name, omit, skip := jsonName(f)
		if skip || !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		a := argField{name: name, kind: f.Type.Kind(), required: !omit}
		if a.kind == reflect.Pointer {
			a.pointer, a.kind = true, f.Type.Elem().Kind()
		}
		if a.kind == reflect.Slice {
			a.elem = f.Type.Elem().Kind()
		}
		out = append(out, a)
	}
	return out
}

// checkArgs checks the arguments raw of a tool whose input is the struct t:
// an object, with every required argument, no other, and each of its type.
// It returns a usage error that names the argument.
func checkArgs(t reflect.Type, raw json.RawMessage) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		raw = json.RawMessage("{}")
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return usage("the arguments must be an object")
	}
	fields := argFields(t)
	for _, k := range slices.Sorted(mapKeys(args)) {
		if !slices.ContainsFunc(fields, func(f argField) bool { return f.name == k }) {
			return usage(fmt.Sprintf("unknown argument %q", k))
		}
	}
	for _, f := range fields {
		v, ok := args[f.name]
		if !ok {
			if f.required {
				return usage(fmt.Sprintf("missing argument %q", f.name))
			}
			continue
		}
		if !hasKind(v, f) {
			return usage(fmt.Sprintf("argument %q must be %s", f.name, kindName(f)))
		}
	}
	return nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// hasKind tells whether the JSON value v fits the argument f.
func hasKind(v json.RawMessage, f argField) bool {
	v = bytes.TrimSpace(v)
	if len(v) == 0 {
		return false
	}
	if string(v) == "null" {
		return f.pointer || f.kind == reflect.Slice
	}
	switch f.kind {
	case reflect.String:
		return v[0] == '"'
	case reflect.Bool:
		return string(v) == "true" || string(v) == "false"
	case reflect.Int, reflect.Int64:
		var n int64
		return json.Unmarshal(v, &n) == nil
	case reflect.Slice:
		var elems []json.RawMessage
		if v[0] != '[' || json.Unmarshal(v, &elems) != nil {
			return false
		}
		for _, e := range elems {
			if !hasKind(e, argField{kind: f.elem}) {
				return false
			}
		}
		return true
	default:
		return true
	}
}

func kindName(f argField) string {
	name := map[reflect.Kind]string{reflect.String: "a string", reflect.Bool: "a boolean", reflect.Int: "an integer", reflect.Int64: "an integer"}[f.kind]
	if f.kind == reflect.Slice {
		name = "an array"
		if elem := map[reflect.Kind]string{reflect.String: "strings", reflect.Bool: "booleans"}[f.elem]; elem != "" {
			name += " of " + elem
		}
	}
	if name == "" {
		name = "a value"
	}
	if f.pointer || f.kind == reflect.Slice {
		name += " or null"
	}
	return name
}
