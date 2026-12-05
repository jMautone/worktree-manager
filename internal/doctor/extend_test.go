package doctor

import (
	"testing"

	"github.com/jMautone/worktree-manager/internal/extend"
)

func TestAliasesCheck(t *testing.T) {
	builtin := func(n string) bool { return n == "list" }
	checks := Aliases(map[string]string{"list": "ls", "dev": "npm run dev"}, builtin)
	if len(checks) != 2 {
		t.Fatalf("checks = %+v", checks)
	}
	dev, list := checks[0], checks[1]
	if dev.Subject != "dev" || dev.Status != OK || dev.Message != "npm run dev" || dev.Section != SectionAliases {
		t.Errorf("dev = %+v", dev)
	}
	if list.Subject != "list" || list.Status != Warning || len(list.Hints) != 1 {
		t.Errorf("list = %+v", list)
	}
	contains(t, "hint", list.Hints[0], "[aliases]")
	if Aliases(nil, builtin) != nil {
		t.Error("checks without aliases")
	}
}

func TestExternalCheck(t *testing.T) {
	builtin := func(n string) bool { return n == "list" }
	found := []extend.ExternalCommand{{Name: "doc", Path: "/b/wt-doc"}, {Name: "list", Path: "/b/wt-list"}, {Name: "pr", Path: "/b/wt-pr"}}
	checks := External(found, builtin, map[string]string{"pr": "gh pr view"})
	if len(checks) != 3 {
		t.Fatalf("checks = %+v", checks)
	}
	if c := checks[0]; c.Status != OK || c.Message != "/b/wt-doc" || c.Section != SectionExternal {
		t.Errorf("doc = %+v", c)
	}
	if c := checks[1]; c.Status != Warning {
		t.Errorf("list = %+v", c)
	} else {
		contains(t, "message", c.Message, "command of wt", "/b/wt-list")
	}
	if c := checks[2]; c.Status != Warning {
		t.Errorf("pr = %+v", c)
	} else {
		contains(t, "message", c.Message, "alias", "/b/wt-pr")
	}
}
