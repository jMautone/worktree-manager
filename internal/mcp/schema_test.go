package mcp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type inner struct {
	Deep string `json:"deep"`
}

type embedded struct {
	Shared string `json:"shared"`
}

type sample struct {
	embedded
	Name    string            `json:"name" jsonschema:"the name"`
	Count   int               `json:"count,omitempty"`
	Ratio   float64           `json:"ratio"`
	On      bool              `json:"on"`
	Maybe   *string           `json:"maybe"`
	List    []inner           `json:"list"`
	Tags    map[string]string `json:"tags,omitempty"`
	Any     any               `json:"any"`
	When    time.Time         `json:"when"`
	Skipped string            `json:"-"`
	hidden  string
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSchemaOf(t *testing.T) {
	_ = sample{}.hidden
	got := jsonOf(t, schemaOf(reflect.TypeFor[sample](), nil))
	want := `{"properties":{` +
		`"any":{},` +
		`"count":{"type":"integer"},` +
		`"list":{"items":{"properties":{"deep":{"type":"string"}},"required":["deep"],"type":"object"},"type":["array","null"]},` +
		`"maybe":{"type":["string","null"]},` +
		`"name":{"description":"the name","type":"string"},` +
		`"on":{"type":"boolean"},` +
		`"ratio":{"type":"number"},` +
		`"shared":{"type":"string"},` +
		`"tags":{"additionalProperties":{"type":"string"},"type":["object","null"]},` +
		`"when":{"type":"string"}},` +
		`"required":["shared","name","ratio","on","maybe","list","any","when"],"type":"object"}`
	if got != want {
		t.Errorf("schema\n%s\nwant\n%s", got, want)
	}
	in := inputSchema(reflect.TypeFor[ListArgs]())
	if in["additionalProperties"] != false || in["type"] != "object" {
		t.Errorf("input %v", in)
	}
	if _, ok := in["required"]; ok {
		t.Errorf("list_sessions has required arguments: %v", in["required"])
	}
	out := outputSchema(reflect.TypeFor[doc]())
	if out["type"] != "object" {
		t.Errorf("output %v", out)
	}
	// A cycle stops.
	type node struct {
		Next *node `json:"next"`
	}
	if s := jsonOf(t, schemaOf(reflect.TypeFor[node](), nil)); !strings.Contains(s, `"next":{}`) {
		t.Errorf("cycle %s", s)
	}
}

func TestCheckArgs(t *testing.T) {
	for _, tc := range []struct {
		typ  reflect.Type
		args string
		err  string
	}{
		{reflect.TypeFor[TargetArgs](), `{"target":"feat"}`, ""},
		{reflect.TypeFor[NoArgs](), ``, ""},
		{reflect.TypeFor[NoArgs](), `null`, ""},
		{reflect.TypeFor[NoArgs](), `{}`, ""},
		{reflect.TypeFor[NoArgs](), `[]`, "the arguments must be an object"},
		{reflect.TypeFor[TargetArgs](), `{}`, `missing argument "target"`},
		{reflect.TypeFor[TargetArgs](), `{"target":"feat","x":1}`, `unknown argument "x"`},
		{reflect.TypeFor[TargetArgs](), `{"target":3}`, `argument "target" must be a string`},
		{reflect.TypeFor[TargetArgs](), `{"target":null}`, `argument "target" must be a string`},
		{reflect.TypeFor[ListArgs](), `{"full":"yes"}`, `argument "full" must be a boolean`},
		{reflect.TypeFor[ListArgs](), `{"full":true,"all_repos":false}`, ""},
		{reflect.TypeFor[StatusArgs](), `{"target":"feat","text":null}`, ""},
		{reflect.TypeFor[StatusArgs](), `{"target":"feat","text":1}`, `argument "text" must be a string or null`},
	} {
		err := checkArgs(tc.typ, json.RawMessage(tc.args))
		got := ""
		if err != nil {
			got = err.Error()
			if te, ok := err.(*ToolError); !ok || te.Code != 2 {
				t.Errorf("%s %s: %#v is not a usage error", tc.typ.Name(), tc.args, err)
			}
		}
		if got != tc.err {
			t.Errorf("%s %s: %q, want %q", tc.typ.Name(), tc.args, got, tc.err)
		}
	}
}
