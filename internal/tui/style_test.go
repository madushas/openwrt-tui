package tui

import "testing"

func TestClipEllipsis(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello world", 8, "hello w…"},
		{"hello", 1, "…"},
		{"hello", 0, ""},
	}
	for _, c := range cases {
		if got := clipEllipsis(c.in, c.w); got != c.want {
			t.Errorf("clipEllipsis(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}
