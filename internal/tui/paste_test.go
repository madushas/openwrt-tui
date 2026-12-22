package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Bracketed paste arrives as tea.PasteMsg. It must reach the focused text
// input (the palette here) instead of being dropped.
func TestPasteGoesToTheFocusedInput(t *testing.T) {
	a := newApp(t, false)
	a.Update(tea.KeyPressMsg{Code: ':', Text: ":"})
	if a.pal == nil {
		t.Fatal("palette did not open")
	}
	a.Update(tea.PasteMsg{Content: "wifi"})
	if got := a.pal.input.Value(); got != "wifi" {
		t.Fatalf("palette input = %q, want the pasted text", got)
	}
}

// With nothing focused, a paste must not act like a burst of shortcut keys.
func TestPasteDoesNotActLikeShortcutKeys(t *testing.T) {
	a := newApp(t, false)
	_, cmd := a.Update(tea.PasteMsg{Content: "q"})
	if cmd != nil {
		t.Fatal("a paste with nothing focused acted like a key press")
	}
}
