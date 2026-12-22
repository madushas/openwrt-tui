package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestVPNScreenShowsWireGuardStatus(t *testing.T) {
	a := newApp(t, true)
	openTab(t, a, "VPN")
	v := plain(a.render())
	for _, want := range []string{"wg0", "phone", "handshake", "allowed", "10.9.0.2/32"} {
		if !strings.Contains(v, want) {
			t.Fatalf("VPN screen missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "DEMOpriv") || strings.Contains(v, "DEMOdemo") {
		t.Fatalf("private key leaked on VPN screen:\n%s", v)
	}
}

func TestVPNScreenFitsAndScrolls(t *testing.T) {
	a := newApp(t, true)
	openTab(t, a, "VPN")
	for _, sz := range [][2]int{{100, 30}, {60, 12}, {41, 9}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		lines := strings.Split(view(a), "\n")
		if len(lines) != sz[1] {
			t.Fatalf("VPN at %dx%d: %d lines", sz[0], sz[1], len(lines))
		}
	}
}
