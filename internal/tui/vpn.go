package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/madushakv/owrt-tui/internal/uci"
	"github.com/madushakv/owrt-tui/internal/wg"
)

type vpnScreen struct {
	e       *env
	cfgs    []uci.Config
	live    []wg.InterfaceStatus
	liveErr error
	loading bool
	err     error
	scroll  int
}

func newVPN(e *env) *vpnScreen { return &vpnScreen{e: e, loading: true} }

func (v *vpnScreen) Title() string   { return "VPN" }
func (v *vpnScreen) Capturing() bool { return false }
func (v *vpnScreen) Keys() string    { return "r reload  up/down scroll  g/G top/bottom" }

type vpnMsg struct {
	cfgs []uci.Config
	live []wg.InterfaceStatus
	err  error
}

func (v *vpnScreen) Init() tea.Cmd { return v.load() }

func (v *vpnScreen) load() tea.Cmd {
	return v.e.call(func(ctx context.Context) tea.Msg {
		cfgs, err := v.e.loadUCI(ctx)
		if err != nil {
			return vpnMsg{err: err}
		}
		live, liveErr := v.e.S.WGStatus(ctx)
		return vpnMsg{cfgs: cfgs, live: live, err: liveErr}
	})
}

func (v *vpnScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case vpnMsg:
		v.loading = false
		v.err = m.err
		if m.cfgs != nil {
			v.cfgs = m.cfgs
			v.live = m.live
			if m.err != nil {
				v.liveErr = m.err // config still renders even when wg is unavailable
			} else {
				v.liveErr = nil
			}
		}
	case uciChangedMsg:
		return v, v.load()
	case tea.KeyPressMsg:
		return v.key(m.String())
	}
	return v, nil
}

func (v *vpnScreen) key(k string) (screen, tea.Cmd) {
	switch k {
	case "up", "k":
		v.scroll = max0(v.scroll - 1)
	case "down", "j":
		v.scroll++
	case "g", "home":
		v.scroll = 0
	case "G", "end":
		v.scroll = 1 << 20
	case "r":
		v.loading = true
		v.e.invalidate()
		return v, v.load()
	}
	return v, nil
}

type vpnConfigPeer struct {
	desc, pub, endpoint string
	allowed, keepalive  string
}

type vpnConfigIface struct {
	name, listenPort string
	disabled         bool
	addrs            []string
	peers            []vpnConfigPeer
}

func parseVPNConfig(cfgs []uci.Config) []vpnConfigIface {
	var cfg uci.Config
	for _, c := range cfgs {
		if c.Name == "network" {
			cfg = c
			break
		}
	}
	var out []vpnConfigIface
	index := map[string]int{}
	for _, s := range cfg.Sections {
		if s.Type == "interface" && opt(s, "proto") == "wireguard" {
			iface := vpnConfigIface{name: s.Name, listenPort: opt(s, "listen_port"), disabled: opt(s, "disabled") == "1"}
			o, _ := s.Option("addresses")
			iface.addrs = append(iface.addrs, o.Values...)
			index[s.Name] = len(out)
			out = append(out, iface)
		}
	}
	for _, s := range cfg.Sections {
		if !strings.HasPrefix(s.Type, "wireguard_") {
			continue
		}
		ifaceName := strings.TrimPrefix(s.Type, "wireguard_")
		i, ok := index[ifaceName]
		if !ok {
			continue
		}
		p := vpnConfigPeer{
			desc: opt(s, "description"), pub: opt(s, "public_key"),
			allowed: joinOpt(s, "allowed_ips"), keepalive: opt(s, "persistent_keepalive"),
		}
		if h, port := opt(s, "endpoint_host"), opt(s, "endpoint_port"); h != "" {
			p.endpoint = h
			if port != "" {
				p.endpoint += ":" + port
			}
		}
		out[i].peers = append(out[i].peers, p)
	}
	return out
}

func handshakeAge(unix int64, now time.Time) string {
	if unix <= 0 {
		return "never"
	}
	d := now.Sub(time.Unix(unix, 0))
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm ago", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func (v *vpnScreen) lines(now time.Time) []string {
	configs := parseVPNConfig(v.cfgs)
	live := map[string]wg.InterfaceStatus{}
	for _, l := range v.live {
		live[l.Name] = l
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range configs {
		seen[c.name] = true
		l, up := live[c.name]
		state := sDim.Render("inactive")
		if up {
			state = chipGood.Render("UP")
		} else if c.disabled {
			state = sDim.Render("disabled")
		}
		meta := []string{c.name}
		if c.listenPort != "" {
			meta = append(meta, "listen "+c.listenPort)
		} else {
			meta = append(meta, "client tunnel")
		}
		if len(c.addrs) > 0 {
			meta = append(meta, strings.Join(c.addrs, ","))
		}
		out = append(out, fmt.Sprintf(" %s  %s  %s", state, sBold.Render(c.name), sDim.Render(strings.Join(meta[1:], "  "))))

		byPub := map[string]wg.PeerStatus{}
		if up {
			for _, p := range l.Peers {
				byPub[p.PublicKey] = p
			}
		}
		for _, p := range c.peers {
			name := p.desc
			if name == "" {
				name = clipKey(p.pub)
			}
			lp, has := byPub[p.pub]
			if has {
				delete(byPub, p.pub)
			}
			out = append(out, "    "+peerLine(name, p.endpoint, p.allowed, lp, has, now))
		}
		if up {
			for _, lp := range l.Peers {
				if _, still := byPub[lp.PublicKey]; still {
					out = append(out, "    "+peerLine("(unlisted), "+clipKey(lp.PublicKey), lp.Endpoint, strings.Join(lp.AllowedIPs, ","), lp, true, now))
				}
			}
		}
		if len(c.peers) == 0 && (!up || len(l.Peers) == 0) {
			out = append(out, "    "+sDim.Render("no peers configured"))
		}
	}
	for _, l := range v.live {
		if seen[l.Name] {
			continue
		}
		out = append(out, fmt.Sprintf(" %s  %s  %s", chipGood.Render("UP"), sBold.Render(l.Name), sDim.Render("live only (not in UCI)")))
		for _, lp := range l.Peers {
			out = append(out, "    "+peerLine(clipKey(lp.PublicKey), lp.Endpoint, strings.Join(lp.AllowedIPs, ","), lp, true, now))
		}
	}
	if len(out) == 0 {
		if v.liveErr != nil {
			return []string{"", "  " + sWarn.Render("no WireGuard interfaces found ("+v.liveErr.Error()+")")}
		}
		return []string{"", "  " + sDim.Render("No WireGuard interfaces configured or active.")}
	}
	if v.liveErr != nil {
		out = append(out, "", " "+sWarn.Render("live WireGuard status unavailable: "+v.liveErr.Error()))
	}
	return append([]string{""}, out...)
}

func clipKey(k string) string {
	if len(k) > 12 {
		return k[:12] + "…"
	}
	return k
}

func peerLine(name, endpoint, allowed string, p wg.PeerStatus, live bool, now time.Time) string {
	var parts []string
	if live {
		age := handshakeAge(p.LastHandshake, now)
		st := chipGood
		if p.LastHandshake == 0 {
			st = sDim
		} else if now.Sub(time.Unix(p.LastHandshake, 0)) > 3*time.Minute {
			st = sWarn
		}
		parts = append(parts, st.Render("handshake "+age))
		if p.RxBytes+p.TxBytes > 0 {
			parts = append(parts, sDim.Render("↓"+human(p.RxBytes)+" ↑"+human(p.TxBytes)))
		}
	} else {
		parts = append(parts, sDim.Render("not connected"))
	}
	if endpoint != "" {
		parts = append(parts, sDim.Render("→ "+endpoint))
	}
	if allowed != "" {
		parts = append(parts, sDim.Render("allowed "+allowed))
	}
	return sBold.Render(name) + "  " + strings.Join(parts, "  ")
}

func (v *vpnScreen) View(w, h int) string {
	if v.loading && v.cfgs == nil {
		return "\n  loading VPN status..."
	}
	if len(v.cfgs) == 0 && v.err != nil && v.liveErr == nil {
		return "\n  " + sBad.Render("error: "+v.err.Error())
	}
	lines := v.lines(time.Now())
	bodyH := max0(h - 1)
	maxScroll := max0(len(lines) - bodyH)
	v.scroll = clampInt(v.scroll, 0, maxScroll)
	hi := min(len(lines), v.scroll+bodyH)
	var b strings.Builder
	for _, l := range lines[v.scroll:hi] {
		b.WriteString(clip(l, w) + "\n")
	}
	return b.String()
}
