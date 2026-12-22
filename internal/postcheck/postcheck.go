// Package postcheck measures whether the router still works after a change, so
// an apply can be kept or rolled back on evidence instead of on a timer the
// user has to beat. The checks are read-only.
package postcheck

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Script prints one "name=value" line per check.
const Script = `echo '##owrt-postcheck'
r=$(ip route show default 2>/dev/null | head -n 1)
if [ -n "$r" ]; then echo default_route=ok; else echo default_route=fail; fi
gw=$(echo "$r" | awk '{for(i=1;i<NF;i++) if($i=="via"){print $(i+1); exit}}')
if [ -n "$gw" ]; then
  if ping -c 1 -W 2 "$gw" >/dev/null 2>&1; then echo gateway=ok; else echo gateway=fail; fi
fi
if command -v nslookup >/dev/null 2>&1; then
  if nslookup openwrt.org 127.0.0.1 >/dev/null 2>&1; then echo dns=ok; else echo dns=fail; fi
fi
if command -v wg >/dev/null 2>&1; then
  now=$(date +%s)
  # Only peers with persistent keepalive are expected to keep a handshake
  # fresh; an idle peer without it is healthy with an old one. One line per
  # interface, using the newest handshake among those peers, so one idle peer
  # can neither hide a dead tunnel nor make a live one look dead.
  wg show all dump 2>/dev/null | awk -v now="$now" '
    function flush() { if (cur != "" && seen) printf "wg_%s=%s\n", cur, (best < 0 ? "never" : best) }
    NF == 9 {
      if ($1 != cur) { flush(); cur = $1; best = -1; seen = 0 }
      if ($9 + 0 > 0) {
        seen = 1
        if ($6 + 0 > 0) { age = now - $6; if (best < 0 || age < best) best = age }
      }
    }
    END { flush() }'
fi
for p in dnsmasq dropbear uhttpd; do
  [ -x /etc/init.d/$p ] || continue
  if pidof $p >/dev/null 2>&1; then echo proc_$p=ok; else echo proc_$p=fail; fi
done
`

// Result maps a check name to its value.
type Result map[string]string

// Interface names may contain more than one underscore (wg_wg_home), so the
// key is everything before the first "=".
var lineRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)=([A-Za-z0-9]+)$`)

// Parse reads the script's output; unknown or malformed lines are ignored.
func Parse(out string) Result {
	r := Result{}
	for _, l := range strings.Split(out, "\n") {
		if m := lineRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			r[m[1]] = m[2]
		}
	}
	return r
}

// WireGuardMaxAge is how old a handshake may be and still count as connected.
// WireGuard re-handshakes about every two minutes while traffic flows.
const WireGuardMaxAge = 180

// Healthy reports whether one check passes.
func Healthy(name, val string) bool {
	if strings.HasPrefix(name, "wg_") {
		n, err := strconv.Atoi(val)
		return err == nil && n >= 0 && n <= WireGuardMaxAge
	}
	return val == "ok"
}

// Passing counts the checks that currently pass.
func (r Result) Passing() int {
	n := 0
	for k, v := range r {
		if Healthy(k, v) {
			n++
		}
	}
	return n
}

// Regressions lists checks that passed before the change and fail now, or
// have disappeared, in a stable order.
func Regressions(before, after Result) []string {
	var out []string
	for k, v := range before {
		if !Healthy(k, v) {
			continue
		}
		av, ok := after[k]
		if !ok {
			out = append(out, Describe(k)+": no answer")
		} else if !Healthy(k, av) {
			out = append(out, Describe(k)+": "+Detail(k, av))
		}
	}
	sort.Strings(out)
	return out
}

// Describe is the plain-language name of a check.
func Describe(name string) string {
	switch {
	case name == "default_route":
		return "default route"
	case name == "gateway":
		return "gateway reachable"
	case name == "dns":
		return "DNS answers"
	case strings.HasPrefix(name, "wg_"):
		return "WireGuard " + strings.TrimPrefix(name, "wg_")
	case strings.HasPrefix(name, "proc_"):
		return strings.TrimPrefix(name, "proc_") + " running"
	}
	return name
}

// Detail explains a failing value.
func Detail(name, val string) string {
	if strings.HasPrefix(name, "wg_") {
		if val == "never" {
			return "no handshake"
		}
		return fmt.Sprintf("last handshake %ss ago", val)
	}
	return "failed"
}
