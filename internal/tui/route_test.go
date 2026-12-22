package tui

import (
	"testing"

	"github.com/madushakv/owrt-tui/internal/uci"
)

func routeEditor(t *testing.T) *secEditor {
	t.Helper()
	cfgs, err := uci.ParseExport("package network\n\nconfig interface 'lan'\n\toption proto 'static'\n\toption ipaddr '192.168.1.1'\n")
	if err != nil {
		t.Fatal(err)
	}
	return &secEditor{spec: routeSpec(), all: cfgs}
}

func fieldOf(fs []*field, key string) *field {
	for _, f := range fs {
		if f.Key == key {
			return f
		}
	}
	return nil
}

// IPv6 routes are ordinary route6 sections; they used to be refused with
// "edit it on the Config screen".
func TestRouteEditorEditsIPv6(t *testing.T) {
	ed := routeEditor(t)
	s6 := uci.Section{Type: "route6", Name: "r6"}
	if msg := ed.spec.CanEdit(s6); msg != "" {
		t.Fatalf("route6 refused: %s", msg)
	}
	target := fieldOf(ed.spec.Fields(ed, &s6), "target")
	if target == nil || target.Validate("2001:db8::/32") != nil {
		t.Fatalf("IPv6 target rejected: %+v", target)
	}
	if target.Validate("10.0.0.0/8") == nil {
		t.Fatal("an IPv4 target was accepted for a route6")
	}
	// A new route takes either family; the family is chosen from the target.
	target = fieldOf(ed.spec.Fields(ed, nil), "target")
	if target.Validate("2001:db8::/32") != nil || target.Validate("10.0.0.0/16") != nil {
		t.Fatal("a new route must accept both families")
	}
	f := newForm("new", &field{Key: "target", Value: "2001:db8::/32"})
	if got := ed.spec.NewTypeFor(f); got != "route6" {
		t.Fatalf("type = %q", got)
	}
	f = newForm("new", &field{Key: "target", Value: "10.0.0.0/16"})
	if got := ed.spec.NewTypeFor(f); got != "route" {
		t.Fatalf("type = %q", got)
	}
}
