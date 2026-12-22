package tui

import (
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// On a light terminal the dark theme is barely readable, so the terminal's
// background picks the theme - unless the user already chose one.
func TestThemeFollowsTheTerminalBackground(t *testing.T) {
	old := themeSaved
	themeSaved = func() bool { return false }
	t.Cleanup(func() { themeSaved = old; applyTheme("dark") })
	a := newApp(t, true)
	a.Update(tea.BackgroundColorMsg{Color: color.White})
	if a.theme != "light" || curTheme.Name != "light" {
		t.Fatalf("a light terminal did not switch to the light theme: %q", a.theme)
	}
	a.Update(tea.BackgroundColorMsg{Color: color.Black})
	if a.theme != "dark" {
		t.Fatalf("a dark terminal did not switch back: %q", a.theme)
	}
}

func TestASavedThemeWinsOverTheBackground(t *testing.T) {
	old := themeSaved
	themeSaved = func() bool { return true }
	t.Cleanup(func() { themeSaved = old; applyTheme("dark") })
	a := newApp(t, true)
	a.Update(tea.BackgroundColorMsg{Color: color.White})
	if a.theme != "dark" {
		t.Fatalf("a saved theme was overridden: %q", a.theme)
	}
}
