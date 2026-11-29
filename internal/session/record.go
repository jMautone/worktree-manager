package session

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// Schema is the value of a record's schema key.
const Schema = "wt.session.v1"

// SourceUser is the source of a marker that "wt mark" set.
const SourceUser = "user"

// Marker is a worktree's marker.
type Marker struct {
	Text   string
	Source string    // who set it; SourceUser for wt mark
	Time   time.Time // when, in UTC
}

// State is what a record says of its worktree: its marker, nil when it has
// none, and its variables, never nil.
type State struct {
	Marker *Marker
	Vars   map[string]string
}

// Clone returns a copy of s that shares nothing with it.
func (s State) Clone() State {
	c := State{Vars: maps.Clone(s.Vars)}
	if c.Vars == nil {
		c.Vars = map[string]string{}
	}
	if s.Marker != nil {
		m := *s.Marker
		c.Marker = &m
	}
	return c
}

// Record is a whole record: every key it holds, the ones State does not
// name included, so that writing it back keeps them.
type Record struct {
	raw map[string]any
}

// Decode reads a record. The error, when it is not wt.session.v1 or a key
// that State names has the wrong type, says why in a few words; the caller
// names the file.
func Decode(data []byte) (Record, State, error) {
	raw := map[string]any{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		var derr *toml.DecodeError
		if errors.As(err, &derr) {
			row, col := derr.Position()
			return Record{}, State{}, fmt.Errorf("invalid TOML at line %d, column %d: %s", row, col, derr.Error())
		}
		return Record{}, State{}, fmt.Errorf("invalid TOML: %v", err)
	}
	switch v, ok := raw["schema"]; {
	case !ok:
		return Record{}, State{}, fmt.Errorf("no schema (want %s)", Schema)
	case v != Schema:
		return Record{}, State{}, fmt.Errorf("schema is %s, not %s", tomlValue(v), Schema)
	}

	s := State{Vars: map[string]string{}}
	if v, ok := raw["marker"]; ok {
		t, ok := v.(map[string]any)
		if !ok {
			return Record{}, State{}, errors.New("marker is not a table")
		}
		m := Marker{}
		text, ok := t["text"].(string)
		if !ok {
			return Record{}, State{}, errors.New("marker.text is missing or not a string")
		}
		m.Text = text
		if v, ok := t["source"]; ok {
			if m.Source, ok = v.(string); !ok {
				return Record{}, State{}, errors.New("marker.source is not a string")
			}
		}
		if v, ok := t["time"]; ok {
			if m.Time, ok = v.(time.Time); !ok {
				return Record{}, State{}, errors.New("marker.time is not an offset date-time")
			}
			m.Time = m.Time.UTC()
		}
		s.Marker = &m
	}
	if v, ok := raw["vars"]; ok {
		t, ok := v.(map[string]any)
		if !ok {
			return Record{}, State{}, errors.New("vars is not a table")
		}
		for k, v := range t {
			str, ok := v.(string)
			if !ok {
				return Record{}, State{}, fmt.Errorf("vars.%s is not a string", k)
			}
			s.Vars[k] = str
		}
	}
	return Record{raw: raw}, s, nil
}

// tomlValue writes a decoded value for a message: strings quoted.
func tomlValue(v any) string {
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%v", v)
}

// With returns r with its marker and variables replaced by s's, every other
// key kept, and whether the result is empty: no key left but schema. A
// marker table keeps the keys of the old one that Marker does not name.
func (r Record) With(s State) (Record, bool) {
	raw := maps.Clone(r.raw)
	if raw == nil {
		raw = map[string]any{}
	}
	raw["schema"] = Schema

	if s.Marker == nil {
		delete(raw, "marker")
	} else {
		t := map[string]any{}
		if old, ok := raw["marker"].(map[string]any); ok {
			t = maps.Clone(old)
		}
		t["text"] = s.Marker.Text
		t["source"] = s.Marker.Source
		t["time"] = s.Marker.Time.UTC().Truncate(time.Second)
		raw["marker"] = t
	}

	if len(s.Vars) == 0 {
		delete(raw, "vars")
	} else {
		t := make(map[string]any, len(s.Vars))
		for k, v := range s.Vars {
			t[k] = v
		}
		raw["vars"] = t
	}
	return Record{raw: raw}, len(raw) == 1
}

// Encode is the contents of the file for r.
func (r Record) Encode() ([]byte, error) {
	return toml.Marshal(r.raw)
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// ValidKey reports whether k may name a variable: a lowercase ASCII letter
// first, then lowercase ASCII letters, digits, _ and -, 64 at most.
func ValidKey(k string) error {
	if !keyPattern.MatchString(k) {
		return fmt.Errorf("invalid variable name %q: use lowercase letters, digits, _ and -, starting with a letter, at most 64", k)
	}
	return nil
}

// ValidText reports whether s may be a marker's text or a variable's
// value: valid UTF-8 without control characters (C0, DEL and C1), so that
// it fits on one line of the table and of "wt var".
func ValidText(s string) error {
	if !utf8.ValidString(s) {
		return errors.New("not valid UTF-8")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return fmt.Errorf("contains the control character %U", r)
		}
	}
	return nil
}
