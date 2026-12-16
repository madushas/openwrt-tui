package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestChoiceWithNoChoicesDoesNotPanic(t *testing.T) {
	f := newForm("empty", &field{Label: "Pick", Key: "pick", Kind: kChoice})
	f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if f.fields[0].Value != "" {
		t.Fatalf("empty choice list changed the value to %q", f.fields[0].Value)
	}
}

func TestBoolZeroValueIsOff(t *testing.T) {
	f := newForm("flags", &field{Label: "Off", Key: "disabled", Kind: kBool, Value: "0"})
	if out := plain(f.View(60, 10)); !strings.Contains(out, "[ ]") || strings.Contains(out, "[x]") {
		t.Fatalf("'0' must render as unchecked:\n%s", out)
	}
	f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if f.fields[0].Value != "1" || !f.dirty() {
		t.Fatalf("toggling an off value must turn it on: %+v", f.fields[0])
	}
}
