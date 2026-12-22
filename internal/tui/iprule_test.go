package tui

import (
	"testing"

	"github.com/madushakv/owrt-tui/internal/uci"
)

// OpenWrt keeps policy-routing rules in /etc/config/network as "config rule";
// they were only editable on the raw Config screen.
func TestIPRuleEditor(t *testing.T) {
	a := newApp(t, true)
	n := scr(a, "Network").(*netScreen)
	var spec secSpec
	for _, s := range n.subs {
		if s.spec.ID == "iprules" {
			spec = s.spec
		}
	}
	if spec.ID == "" {
		t.Fatal("no IP rules sub-tab")
	}
	found := false
	for _, tab := range netTabs {
		if tab == "IP rules" {
			found = true
		}
	}
	if !found {
		t.Fatal("no IP rules tab label")
	}
	ed := routeEditor(t)
	ed.spec = spec
	fs := ed.spec.Fields(ed, &uci.Section{Type: "rule"})
	src := fieldOf(fs, "src")
	if src == nil || src.Validate("10.0.0.0/8") != nil || src.Validate("nope") == nil {
		t.Fatalf("src validator: %+v", src)
	}
	if fieldOf(fs, "lookup") == nil || fieldOf(fs, "priority") == nil || fieldOf(fs, "invert") == nil {
		t.Fatal("missing fields")
	}
}
