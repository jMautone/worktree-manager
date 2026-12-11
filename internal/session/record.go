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

// SourceMCP is the source of a marker that the MCP server's
// set_session_status set.
const SourceMCP = "mcp"

// Marker is a worktree's marker.
type Marker struct {
	Text   string
	Source string    // who set it; SourceUser for wt mark
	Time   time.Time // when, in UTC
}

// State is what a record says of its worktree: its marker, nil when it has
// none, its variables, never nil, and what the session keeps to resume it:
// its agent, "" for none, and when it was created and last used, zero when
// not set.
type State struct {
	Marker   *Marker
	Vars     map[string]string
	Agent    string
	Profile  string // the profile named with --profile, "" for none
	Created  time.Time
	LastUsed time.Time
	// AgentState is what the hooks of an agent wrote (see AgentEvent), nil
	// when no hook ran.
	AgentState *AgentState
	// Run is the session's run file as it was read, with whether its
	// process is alive, nil when it has none or it was not read. It is not
	// part of the record: writing a State never writes it.
	Run *RunState
}

// AgentState is the table agent_state of a record: the agent whose hooks
// wrote it, its state while its session is open ("" once it closed), when
// the table last changed, and the agent's own id of its conversation.
type AgentState struct {
	Agent     string
	State     string // AgentWorking, AgentWaiting or ""
	Time      time.Time
	ResumeRef string
	// LooseEnd is what the agent's session left open, nil for nothing (see
	// Classify).
	LooseEnd *LooseEnd
}

// The states of an agent's session.
const (
	AgentWorking = "working"
	AgentWaiting = "waiting"
)

// Clone returns a copy of s that shares nothing with it.
func (s State) Clone() State {
	c := State{Vars: maps.Clone(s.Vars), Agent: s.Agent, Profile: s.Profile, Created: s.Created, LastUsed: s.LastUsed, Run: s.Run}
	if c.Vars == nil {
		c.Vars = map[string]string{}
	}
	if s.Marker != nil {
		m := *s.Marker
		c.Marker = &m
	}
	if s.AgentState != nil {
		a := *s.AgentState
		if a.LooseEnd != nil {
			l := *a.LooseEnd
			a.LooseEnd = &l
		}
		c.AgentState = &a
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
	if v, ok := raw["agent"]; ok {
		if s.Agent, ok = v.(string); !ok {
			return Record{}, State{}, errors.New("agent is not a string")
		}
	}
	if v, ok := raw["profile"]; ok {
		if s.Profile, ok = v.(string); !ok {
			return Record{}, State{}, errors.New("profile is not a string")
		}
	}
	for _, f := range []struct {
		key string
		dst *time.Time
	}{{"created", &s.Created}, {"last_used", &s.LastUsed}} {
		if v, ok := raw[f.key]; ok {
			t, ok := v.(time.Time)
			if !ok {
				return Record{}, State{}, fmt.Errorf("%s is not an offset date-time", f.key)
			}
			*f.dst = t.UTC()
		}
	}
	if v, ok := raw["agent_state"]; ok {
		a, err := decodeAgentState(v)
		if err != nil {
			return Record{}, State{}, err
		}
		s.AgentState = a
	}
	return Record{raw: raw}, s, nil
}

// decodeAgentState reads the table agent_state.
func decodeAgentState(v any) (*AgentState, error) {
	t, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("agent_state is not a table")
	}
	a := &AgentState{}
	for _, f := range []struct {
		key string
		dst *string
	}{{"agent", &a.Agent}, {"state", &a.State}, {"resume_ref", &a.ResumeRef}} {
		if v, ok := t[f.key]; ok {
			if *f.dst, ok = v.(string); !ok {
				return nil, fmt.Errorf("agent_state.%s is not a string", f.key)
			}
		}
	}
	if v, ok := t["time"]; ok {
		if a.Time, ok = v.(time.Time); !ok {
			return nil, errors.New("agent_state.time is not an offset date-time")
		}
		a.Time = a.Time.UTC()
	}
	if v, ok := t["loose_end"]; ok {
		l, err := decodeLooseEnd(v)
		if err != nil {
			return nil, err
		}
		a.LooseEnd = l
	}
	return a, nil
}

// decodeLooseEnd reads the table agent_state.loose_end.
func decodeLooseEnd(v any) (*LooseEnd, error) {
	t, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("agent_state.loose_end is not a table")
	}
	l := &LooseEnd{}
	for _, f := range []struct {
		key string
		dst *string
	}{{"kind", &l.Kind}, {"text", &l.Text}} {
		if v, ok := t[f.key]; ok {
			if *f.dst, ok = v.(string); !ok {
				return nil, fmt.Errorf("agent_state.loose_end.%s is not a string", f.key)
			}
		}
	}
	if v, ok := t["time"]; ok {
		if l.Time, ok = v.(time.Time); !ok {
			return nil, errors.New("agent_state.loose_end.time is not an offset date-time")
		}
		l.Time = l.Time.UTC()
	}
	return l, nil
}

// Touch is s used at now: LastUsed is now, in UTC, truncated to the second.
func Touch(s State, now time.Time) State {
	s = s.Clone()
	s.LastUsed = now.UTC().Truncate(time.Second)
	return s
}

// Born is s for a worktree wt create just created at now, with agent and
// profile ("" for none): created and last used at now.
func Born(s State, now time.Time, agent, profile string) State {
	s = Touch(s, now)
	s.Created = s.LastUsed
	s.Agent = agent
	s.Profile = profile
	return s
}

// tomlValue writes a decoded value for a message: strings quoted.
func tomlValue(v any) string {
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%v", v)
}

// With returns r with its marker, variables, agent, profile, times and
// agent state replaced by s's, every other key kept, and whether the result is empty: no key left
// but schema. A marker table keeps the keys of the old one that Marker does
// not name.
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

	for _, f := range []struct{ key, v string }{{"agent", s.Agent}, {"profile", s.Profile}} {
		if f.v == "" {
			delete(raw, f.key)
		} else {
			raw[f.key] = f.v
		}
	}
	for _, f := range []struct {
		key string
		t   time.Time
	}{{"created", s.Created}, {"last_used", s.LastUsed}} {
		if f.t.IsZero() {
			delete(raw, f.key)
		} else {
			raw[f.key] = f.t.UTC().Truncate(time.Second)
		}
	}
	if s.AgentState == nil {
		delete(raw, "agent_state")
	} else {
		t := map[string]any{}
		if old, ok := raw["agent_state"].(map[string]any); ok {
			t = maps.Clone(old)
		}
		a := s.AgentState
		for _, f := range []struct{ key, v string }{{"agent", a.Agent}, {"state", a.State}, {"resume_ref", a.ResumeRef}} {
			if f.v == "" {
				delete(t, f.key)
			} else {
				t[f.key] = f.v
			}
		}
		if a.Time.IsZero() {
			delete(t, "time")
		} else {
			t["time"] = a.Time.UTC().Truncate(time.Second)
		}
		if a.LooseEnd == nil {
			delete(t, "loose_end")
		} else {
			lt := map[string]any{}
			if old, ok := t["loose_end"].(map[string]any); ok {
				lt = maps.Clone(old)
			}
			l := a.LooseEnd
			for _, f := range []struct{ key, v string }{{"kind", l.Kind}, {"text", l.Text}} {
				if f.v == "" {
					delete(lt, f.key)
				} else {
					lt[f.key] = f.v
				}
			}
			if l.Time.IsZero() {
				delete(lt, "time")
			} else {
				lt["time"] = l.Time.UTC().Truncate(time.Second)
			}
			t["loose_end"] = lt
		}
		raw["agent_state"] = t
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
