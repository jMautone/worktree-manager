package integration

import (
	"strings"
	"testing"
)

func TestParseAndFormatKeepOrder(t *testing.T) {
	in := `{"zeta": 1, "alpha": {"b": 1.0, "a": 1e3}, "list": [true, false, null, "x"], "s": "a\"b\\c ñ <&>", "e": {}, "f": []}`
	o, err := parseObject([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got := string(format(o))
	want := `{
  "zeta": 1,
  "alpha": {
    "b": 1.0,
    "a": 1e3
  },
  "list": [
    true,
    false,
    null,
    "x"
  ],
  "s": "a\"b\\c ñ <&>",
  "e": {},
  "f": []
}
`
	if got != want {
		t.Errorf("format =\n%s\nwant\n%s", got, want)
	}
	// Formatting what was formatted changes nothing.
	o2, err := parseObject([]byte(got))
	if err != nil || string(format(o2)) != got {
		t.Errorf("second round: %v\n%s", err, format(o2))
	}
}

func TestParseObjectErrors(t *testing.T) {
	for _, in := range []string{"", "   ", "[]", `"x"`, "1", `{ "model": `, `{"a": 1} {"b": 2}`, `{"a": 1,}`, "{// c\n}"} {
		if _, err := parseObject([]byte(in)); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestObjectEdits(t *testing.T) {
	o := object{{"a", "1"}, {"b", "2"}}
	o = o.set("b", "3").set("c", "4").without("a")
	if got := strings.TrimSpace(string(format(o))); got != "{\n  \"b\": \"3\",\n  \"c\": \"4\"\n}" {
		t.Errorf("got %s", got)
	}
	if v, ok := o.get("c"); !ok || v != "4" {
		t.Errorf("get c = %v, %v", v, ok)
	}
}
