package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/madushakv/owrt-tui/internal/transport"
	"github.com/madushakv/owrt-tui/internal/uci"
)

// A new secret must not be shown in clear text while it is typed.
func TestEditingASecretHidesIt(t *testing.T) {
	a := newApp(t, false)
	u := newUCI(a.env)
	u.cfgs = []uci.Config{{Name: "network", Sections: []uci.Section{{
		Type: "interface", Name: "vpn",
		Options: []uci.Option{
			{Key: "private_key", Values: []string{"abc"}},
			{Key: "mtu", Values: []string{"1420"}},
		},
	}}}}
	u.level = 2
	u.cur = [3]int{0, 0, 0}
	u.startEdit()
	if !u.editing {
		t.Fatal("edit did not start")
	}
	if u.input.EchoMode != textinput.EchoPassword {
		t.Fatal("a new secret is echoed in clear text")
	}
	u.cur = [3]int{0, 0, 1}
	u.startEdit()
	if u.input.EchoMode != textinput.EchoNormal {
		t.Fatal("a normal option must stay readable")
	}
}

// Switching a cron job off/on writes the crontab, so it must be confirmed
// like every other cron edit.
func TestCronToggleAsksFirst(t *testing.T) {
	a := writeApp(t)
	withStore(t)
	openTab(t, a, "Cron")
	c := scr(a, "Cron").(*cronScreen)
	if len(c.jobs) == 0 {
		t.Fatal("the demo crontab has no jobs")
	}
	f := a.env.S.T.(*transport.Fake)
	before := len(f.CallsMatching("crontab -"))
	press(t, a, "t")
	if a.ask == nil {
		t.Fatal("switching a job did not ask for confirmation")
	}
	if got := len(f.CallsMatching("crontab -")); got != before {
		t.Fatalf("the crontab was written before confirmation (%d -> %d)", before, got)
	}
	press(t, a, "y")
	if got := len(f.CallsMatching("crontab -")); got <= before {
		t.Fatal("confirming did not write the crontab")
	}
}

// A reload can reorder the client list while a form is open; saving must
// still target the client the form was opened for.
func TestClientFormStaysWithItsClient(t *testing.T) {
	a := writeApp(t)
	withStore(t)
	openTab(t, a, "Clients")
	c := scr(a, "Clients").(*clientsScreen)
	idx := -1
	for i, cl := range c.list {
		if cl.HostSec == "" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("no client without a host section in the demo")
	}
	c.cur = idx
	want := c.list[idx].MAC
	press(t, a, "e")
	if c.form == nil {
		t.Fatal("rename form did not open")
	}
	// the list is reloaded and reordered under the open form
	c.list[0], c.list[idx] = c.list[idx], c.list[0]
	press(t, a, "enter", "z", "enter", "s")
	items := a.env.Staged.Items()
	if len(items) == 0 {
		t.Fatal("nothing staged")
	}
	for _, it := range items {
		if it.Value == want {
			return
		}
	}
	t.Fatalf("staged changes belong to another client: %+v (wanted %s)", items, want)
}

func TestHeaderKeepsTheModeChipWhenNarrow(t *testing.T) {
	a := newApp(t, true)
	h := a.header(40)
	if !strings.Contains(plain(h), "READ-ONLY") {
		t.Fatalf("the safety chip was clipped: %q", plain(h))
	}
	if w := lipgloss.Width(h); w > 40 {
		t.Fatalf("header is %d cells wide", w)
	}
}

func TestFooterOmitsGlobalKeysWhileTyping(t *testing.T) {
	a := writeApp(t)
	withStore(t)
	openTab(t, a, "Clients")
	press(t, a, "e") // the rename form captures keys
	f := plain(a.footer(120))
	if strings.Contains(f, "q quit") || strings.Contains(f, ": palette") {
		t.Fatalf("global hints shown while a field captures keys: %q", f)
	}
}

func TestCompactTabClickMatchesTheScrolledStrip(t *testing.T) {
	a := newApp(t, true)
	a.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	a.goTo(10)
	labels, start := a.visibleTabs()
	if start == 0 || len(labels) < 2 {
		t.Fatalf("strip did not scroll: start=%d labels=%d", start, len(labels))
	}
	x := 0
	if start > 0 {
		x = 1 // the ‹ marker
	}
	second := x + lipgloss.Width(a.tabStyle(start).Render(labels[0])) + 1
	if _, _ = a.click(tea.Mouse{Button: tea.MouseLeft, X: second, Y: 1}); a.active != start+1 {
		t.Fatalf("click at %d selected %d, want %d", second, a.active, start+1)
	}
}

func TestSidebarKeepsTheActiveEntryVisible(t *testing.T) {
	a := newApp(t, true)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 14})
	a.goTo(len(a.screens) - 1)
	sb := plain(a.sidebar(sidebarW, a.h-2))
	if !strings.Contains(sb, "Add-ons") {
		t.Fatalf("the active entry is not in the menu:\n%s", sb)
	}
	if strings.Contains(sb, "Dashboard") || a.menuStart == 0 {
		t.Fatalf("the menu did not scroll (start=%d):\n%s", a.menuStart, sb)
	}
}

func TestEveryLineFitsANarrowTerminal(t *testing.T) {
	for _, w := range []int{40, 60, 80} {
		a := newApp(t, true)
		a.Update(tea.WindowSizeMsg{Width: w, Height: 12})
		press(t, a, "?")
		for _, l := range strings.Split(a.render(), "\n") {
			if lw := lipgloss.Width(l); lw > w {
				t.Fatalf("width %d: line is %d cells: %q", w, lw, plain(l))
			}
		}
	}
}

func TestLateScreensHaveNoFakeNumberKey(t *testing.T) {
	a := newApp(t, true)
	sb := plain(a.sidebar(sidebarW, 30))
	if strings.Contains(sb, "- History") || strings.Contains(sb, "- Services") {
		t.Fatalf("a fake key is shown for screens past the tenth:\n%s", sb)
	}
	if !strings.Contains(sb, "History") {
		t.Fatalf("History missing from the menu:\n%s", sb)
	}
}

func TestEmptyPackageSearchExplainsTheIndex(t *testing.T) {
	a := newApp(t, true)
	p := scr(a, "Packages").(*packagesScreen)
	p.mode, p.query, p.loading, p.list, p.err = "search", "zzz-no-such-package", false, nil, nil
	v := plain(p.View(100, 20))
	if !strings.Contains(v, "press U") {
		t.Fatalf("no hint for an empty list:\n%s", v)
	}
}

func TestPackageDetailWrapsAndScrolls(t *testing.T) {
	a := newApp(t, true)
	p := scr(a, "Packages").(*packagesScreen)
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "line %02d: %s\n", i, strings.Repeat("x", 30))
	}
	p.detail = b.String()
	p.loading, p.list = false, nil
	first := plain(p.View(60, 20))
	if !strings.Contains(first, "line 00") {
		t.Fatalf("detail not shown:\n%s", first)
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	after := plain(p.View(60, 20))
	if strings.Contains(after, "line 00") || !strings.Contains(after, "line 08") {
		t.Fatalf("detail did not scroll:\n%s", after)
	}
}
