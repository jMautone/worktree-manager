package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Each revision, with the SDK's client as the reference.
func TestRevisions(t *testing.T) {
	for _, version := range Revisions {
		t.Run(version, func(t *testing.T) {
			ctxRes := Resource{Repo: "app", Name: "feat", Kind: KindContext}
			f := &fake{resources: []Resource{ctxRes}, files: map[string]string{ctxRes.URI(): "## Goal\n"}}
			cs := connectWith(t, f, version, Groups...)
			ctx := context.Background()
			init := cs.InitializeResult()
			if init.ProtocolVersion != version || init.ServerInfo.Name != "wt" {
				t.Errorf("initialize %s %+v", init.ProtocolVersion, init.ServerInfo)
			}
			if version == Revision20260728 {
				d, err := cs.Discover(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(d.SupportedVersions, Revisions) || d.Instructions != Instructions || d.Capabilities.Tools == nil {
					t.Errorf("discover %+v", d)
				}
			}
			if got := toolNames(t, cs); len(got) != 10 {
				t.Errorf("tools %v", got)
			}
			res := callTool(t, cs, "get_session", map[string]any{"target": "feat"})
			if res.IsError || structured(t, res)["name"] != "GetSession" {
				t.Errorf("get_session %v", structured(t, res))
			}
			if _, err := cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: ctxRes.URI()}); err != nil {
				t.Error(err)
			}
			_, err := cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: "wt://session/app/feat/journal"})
			var werr *jsonrpc.Error
			want := int64(-32002)
			if version == Revision20260728 {
				want = -32602
			}
			if !errors.As(err, &werr) || werr.Code != want {
				t.Errorf("not found: %v, want code %d", err, want)
			}
			if _, err := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "feat"}}); err != nil {
				t.Error(err)
			}
		})
	}
}

// exchange writes lines to a server of groups and returns its answers by
// id, and the lines it wrote.
func exchange(t *testing.T, f *fake, lines ...string) (map[string]map[string]any, []string) {
	t.Helper()
	srv, err := New(f, Options{Version: "1.2.3", Groups: Groups, Documents: allDocuments})
	if err != nil {
		t.Fatal(err)
	}
	var out syncBuffer
	if err := Run(context.Background(), srv, strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	written := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if out.String() == "" {
		written = nil
	}
	for _, l := range written {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil || m["jsonrpc"] != "2.0" {
			t.Fatalf("not a protocol message: %q", l)
		}
		byID[fmt.Sprint(m["id"])] = m
	}
	return byID, written
}

const (
	initLegacy = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
)

func errCode(m map[string]any) float64 {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(float64)
	return c
}

func TestProtocolErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		id    string
		code  float64
	}{
		{"not JSON", []string{`{"jsonrpc":`}, "<nil>", -32700},
		{"batch", []string{`[` + initLegacy + `]`}, "<nil>", -32600},
		{"not 2.0", []string{`{"jsonrpc":"1.0","id":1,"method":"ping"}`}, "1", -32600},
		{"before initialize", []string{`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`}, "1", -32600},
		{"discover without _meta", []string{initLegacy, `{"jsonrpc":"2.0","id":1,"method":"server/discover"}`}, "1", -32601},
		{"unknown method", []string{initLegacy, `{"jsonrpc":"2.0","id":1,"method":"tools/frobnicate"}`}, "1", -32601},
		{"unknown version in _meta", []string{`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`}, "1", -32022},
		{"no client capabilities", []string{`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`}, "1", -32602},
		{"ping in 2026-07-28", []string{`{"jsonrpc":"2.0","id":1,"method":"ping","params":{` + modernMeta + `}}`}, "1", -32601},
		{"initialize in 2026-07-28", []string{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + modernMeta + `}}`}, "1", -32601},
		{"unknown tool", []string{initLegacy, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"rm_rf","arguments":{}}}`}, "1", -32602},
		{"unknown prompt", []string{initLegacy, `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"x"}}`}, "1", -32602},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fake{}
			got, _ := exchange(t, f, tc.lines...)
			if c := errCode(got[tc.id]); c != tc.code {
				t.Errorf("answer %v, want code %v", got[tc.id], tc.code)
			}
			if len(f.calls) != 0 {
				t.Errorf("calls %v", f.calls)
			}
		})
	}
	t.Run("unknown version data", func(t *testing.T) {
		got, _ := exchange(t, &fake{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`)
		data := got["1"]["error"].(map[string]any)["data"].(map[string]any)
		if !reflect.DeepEqual(data["supported"], []any{"2026-07-28", "2025-11-25", "2025-06-18"}) || data["requested"] != "2099-01-01" {
			t.Errorf("data %v", data)
		}
	})
}

func TestHandshake(t *testing.T) {
	for asked, want := range map[string]string{
		"2025-11-25": "2025-11-25",
		"2025-06-18": "2025-06-18",
		"2026-07-28": "2025-11-25",
		"2024-11-05": "2025-11-25",
		"":           "2025-11-25",
	} {
		got, _ := exchange(t, &fake{},
			`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"`+asked+`","capabilities":{}}}`,
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
		res := got["init"]["result"].(map[string]any)
		if res["protocolVersion"] != want {
			t.Errorf("initialize %q answered %v, want %s", asked, res["protocolVersion"], want)
		}
		if info := res["serverInfo"].(map[string]any); info["name"] != "wt" || info["version"] != "1.2.3" {
			t.Errorf("serverInfo %v", info)
		}
		if res["instructions"] != Instructions || res["resultType"] != nil {
			t.Errorf("initialize %v", res)
		}
		if got["1"]["result"] == nil {
			t.Errorf("ping %v", got["1"])
		}
	}
	// ping is answered before initialize.
	got, _ := exchange(t, &fake{}, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if got["1"]["result"] == nil {
		t.Errorf("ping before initialize %v", got["1"])
	}
}

func TestModernAnnotations(t *testing.T) {
	call := func(id int, method, params string) string {
		if params != "" {
			params = "," + params
		}
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s%s}}`, id, method, modernMeta, params)
	}
	got, _ := exchange(t, &fake{},
		call(1, "server/discover", ""),
		call(2, "tools/list", ""),
		call(3, "tools/call", `"name":"get_session","arguments":{"target":"feat"}`),
		call(4, "resources/list", ""),
		call(5, "resources/templates/list", ""),
		call(6, "prompts/list", ""),
	)
	for id := 1; id <= 6; id++ {
		res, _ := got[fmt.Sprint(id)]["result"].(map[string]any)
		if res == nil {
			t.Fatalf("%d: %v", id, got[fmt.Sprint(id)])
		}
		meta, _ := res["_meta"].(map[string]any)
		info, _ := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
		if res["resultType"] != "complete" || info["name"] != "wt" {
			t.Errorf("%d: %v", id, res)
		}
		cacheable := id != 3
		if (res["cacheScope"] == "private" && res["ttlMs"] == float64(0)) != cacheable {
			t.Errorf("%d: ttlMs %v cacheScope %v", id, res["ttlMs"], res["cacheScope"])
		}
	}
	d := got["1"]["result"].(map[string]any)
	if !reflect.DeepEqual(d["supportedVersions"], []any{"2026-07-28", "2025-11-25", "2025-06-18"}) {
		t.Errorf("discover %v", d)
	}
	// A legacy session gets no annotation.
	legacy, _ := exchange(t, &fake{}, initLegacy, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if r := legacy["1"]["result"].(map[string]any); r["resultType"] != nil || r["_meta"] != nil || r["ttlMs"] != nil {
		t.Errorf("legacy %v", r)
	}
}

// blocking is a fake whose GetSession waits until released.
type blocking struct {
	fake
	release chan struct{}
}

func (b *blocking) GetSession(ctx context.Context, target string) (any, error) {
	select {
	case <-b.release:
	case <-ctx.Done():
	}
	return b.fake.GetSession(ctx, target)
}

func TestCancelled(t *testing.T) {
	b := &blocking{release: make(chan struct{})}
	srv, err := New(b, Options{Groups: Groups, Documents: allDocuments})
	if err != nil {
		t.Fatal(err)
	}
	inR, inW := io.Pipe()
	var out syncBuffer
	done := make(chan error, 1)
	go func() { done <- Run(context.Background(), srv, inR, &out) }()
	for _, l := range []string{
		initLegacy,
		`{"jsonrpc":"2.0","id":"slow","method":"tools/call","params":{"name":"get_session","arguments":{"target":"feat"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"slow"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
	} {
		io.WriteString(inW, l+"\n")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), `"id":2`) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"slow"`) {
		t.Errorf("the cancelled call was answered:\n%s", out.String())
	}
}

func TestCRLFAndBlankLines(t *testing.T) {
	got, written := exchange(t, &fake{}, initLegacy+"\r", "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\r")
	if len(written) != 2 || got["1"]["result"] == nil {
		t.Errorf("written %q", written)
	}
}
