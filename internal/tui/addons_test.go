package tui

import (
	"strings"
	"testing"

	"github.com/madushakv/owrt-tui/internal/changes"
)

func TestAddonsScreenShowsSQMAndAdblock(t *testing.T) {
	a := newApp(t, true)
	openTab(t, a, "Add-ons")
	v := plain(a.render())
	for _, want := range []string{"SQM wan", "270000/130000 kbps", "cake", "Adblock global", "2 feeds"} {
		if !strings.Contains(v, want) {
			t.Fatalf("Add-ons screen missing %q:\n%s", want, v)
		}
	}
	// read-only refuses to stage a toggle
	press(t, a, "t")
	if a.env.Staged.Len() != 0 {
		t.Fatal("read-only mode staged an add-on toggle")
	}
}

func TestAddonsToggleStagesChanges(t *testing.T) {
	a := newApp(t, false)
	openTab(t, a, "Add-ons")
	press(t, a, "t")
	items := a.env.Staged.Items()
	if len(items) != 1 || items[0].Config != "sqm" || items[0].Option != "enabled" || items[0].Value != "0" {
		t.Fatalf("sqm toggle staged %+v", items)
	}
	a.env.Staged.Clear()
	press(t, a, "j", "t")
	items = a.env.Staged.Items()
	if len(items) != 1 || items[0].Config != "adblock" || items[0].Option != "adb_enabled" || items[0].Value != "0" || items[0].Op != changes.OpSet {
		t.Fatalf("adblock toggle staged %+v", items)
	}
}
