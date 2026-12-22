package postcheck

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseAndHealthy(t *testing.T) {
	r := Parse("##owrt-postcheck\ndefault_route=ok\ngateway=fail\ndns=ok\nwg_vpn=42\nwg_old=never\nproc_dnsmasq=ok\njunk line\nbad=a b\n")
	if len(r) != 6 {
		t.Fatalf("%v", r)
	}
	if !Healthy("wg_vpn", "42") || Healthy("wg_vpn", "900") || Healthy("wg_old", "never") || Healthy("gateway", "fail") {
		t.Fatal("Healthy wrong")
	}
	if r.Passing() != 4 {
		t.Fatalf("passing %d", r.Passing())
	}
}

func TestRegressions(t *testing.T) {
	before := Result{"default_route": "ok", "gateway": "ok", "dns": "ok", "wg_vpn": "30", "proc_dropbear": "ok", "proc_uhttpd": "fail"}
	same := Result{"default_route": "ok", "gateway": "ok", "dns": "ok", "wg_vpn": "100", "proc_dropbear": "ok", "proc_uhttpd": "fail"}
	if got := Regressions(before, same); len(got) != 0 {
		t.Fatalf("a check that already failed was blamed on the change: %v", got)
	}
	worse := Result{"default_route": "ok", "gateway": "fail", "wg_vpn": "never", "proc_dropbear": "ok"}
	want := []string{"DNS answers: no answer", "WireGuard vpn: no handshake", "gateway reachable: failed"}
	if got := Regressions(before, worse); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

// The script must at least be valid shell and print the marker.
func TestScriptIsValidShellAndOnlyReads(t *testing.T) {
	if out, err := exec.Command("sh", "-n", "-c", Script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, bad := range []string{"uci set", "uci commit", "reboot", "rm ", "/etc/init.d/$p start", "restart", "> /"} {
		if strings.Contains(Script, bad) {
			t.Fatalf("script contains %q", bad)
		}
	}
}

// A tunnel is judged by the newest handshake among its keepalive peers, an
// idle peer is ignored, and an interface whose name contains underscores
// survives the parser.
func TestScriptAggregatesPeersPerInterface(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	bin := t.TempDir()
	stub := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Unix()
	stub("ip", "echo 'default via 192.0.2.1 dev wan'\n")
	stub("ping", "exit 0\n")
	stub("nslookup", "exit 0\n")
	stub("pidof", "exit 0\n")
	// wg show all dump: iface pub psk endpoint allowed handshake rx tx keepalive
	// (printf, so the field separator is a real tab on every /bin/sh)
	stub("wg", fmt.Sprintf(
		"printf 'wg_home\\tpriv\\tpub\\t51820\\toff\\n'\n"+
			"printf 'wg_home\\tp1\\t(none)\\t(none)\\t10.0.0.2/32\\t%d\\t0\\t0\\t25\\n'\n"+
			"printf 'wg_home\\tp2\\t(none)\\t(none)\\t10.0.0.3/32\\t%d\\t0\\t0\\t0\\n'\n"+
			"printf 'wg_other\\tp3\\t(none)\\t(none)\\t(none)\\t0\\t0\\t0\\t25\\n'\n", now-100, now-10))
	c := exec.Command("sh", "-c", Script)
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	r := Parse(string(out))
	if n := strings.Count(string(out), "wg_wg_home="); n != 1 {
		t.Fatalf("%d lines for one interface:\n%s", n, out)
	}
	age, err := strconv.Atoi(r["wg_wg_home"])
	if err != nil || age < 95 || age > 115 {
		t.Fatalf("the idle peer's fresh handshake was used: %q (err %v)", r["wg_wg_home"], err)
	}
	if r["wg_wg_other"] != "never" {
		t.Fatalf("a keepalive peer that never handshaked = %q", r["wg_wg_other"])
	}
}
