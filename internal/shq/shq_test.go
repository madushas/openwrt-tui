package shq

import (
	"os/exec"
	"strings"
	"testing"
)

// Quote must survive a real shell for any value: this is the barrier between
// router data (SSIDs, hostnames, keys) and the commands built from it.
func TestQuoteRoundTripsThroughShell(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh available")
	}
	for _, in := range []string{
		"", "plain", "with space", "it's", `a"b`, "$HOME", "back\\slash",
		"line\nbreak", "tab\there", "; rm -rf /", "`id`", "$(id)", "*", "?",
		"[a]", "~user", "!", "a b\tc\nd", "'quoted'", `'\''`,
	} {
		c := exec.Command("sh", "-c", "printf %s "+Quote(in))
		got, err := c.Output()
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if string(got) != in {
			t.Errorf("Quote(%q) round-tripped as %q", in, got)
		}
	}
}

func TestQuoteKeepsTextInert(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh available")
	}
	c := exec.Command("sh", "-c", "echo "+Quote("; echo pwned"))
	got, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "; echo pwned" {
		t.Fatalf("injection executed: %q", got)
	}
}

func TestIdentifiers(t *testing.T) {
	long := strings.Repeat("a", 128)
	tooLong := strings.Repeat("a", 129)
	cases := []struct {
		name string
		fn   func(string) bool
		good []string
		bad  []string
	}{
		{"UCIName", UCIName,
			[]string{"network", "lan", "wireguard_eduvpn", "@zone[1]", "wifi-iface", "cfg_1-2", long},
			[]string{"", "a b", "a'b", "a;b", "$x", "a\nb", "-q", tooLong}},
		{"Unit", Unit,
			[]string{"network", "dropbear", "odhcpd", "uhttpd", "a.b_c@1"},
			[]string{"", "-a", "a b", "a/b", "a;b", tooLong}},
		{"PkgName", PkgName,
			[]string{"busybox", "luci-app-firewall", "kmod-nft-core", "libc", "a+b", "x~y", "p@1"},
			[]string{"", "-p", "a b", "a'b", "a;b", tooLong}},
		{"Host", Host,
			[]string{"1.1.1.1", "openwrt.org", "router", "fe80::1", "a-b", "x:y"},
			[]string{"", "-x", "a b", "a;b", "a'b", strings.Repeat("a", 254)}},
	}
	for _, c := range cases {
		for _, g := range c.good {
			if !c.fn(g) {
				t.Errorf("%s(%q) = false, want true", c.name, g)
			}
		}
		for _, b := range c.bad {
			if c.fn(b) {
				t.Errorf("%s(%q) = true, want false", c.name, b)
			}
		}
	}
}

func TestNoControl(t *testing.T) {
	for _, ok := range []string{"", "abc", "a b", "äöü"} {
		if !NoControl(ok) {
			t.Errorf("NoControl(%q) = false", ok)
		}
	}
	for _, bad := range []string{"a\nb", "a\rb", "a\x00b"} {
		if NoControl(bad) {
			t.Errorf("NoControl(%q) = true", bad)
		}
	}
}
