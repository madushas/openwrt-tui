package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/madushakv/owrt-tui/internal/health"
	"github.com/madushakv/owrt-tui/internal/metrics"
	"github.com/madushakv/owrt-tui/internal/uci"
)

var modemProtos = map[string]bool{
	"qmi": true, "mbim": true, "ncm": true, "modemmanager": true, "3g": true, "wwan": true,
}

type cellularScreen struct {
	e       *env
	cfgs    []uci.Config
	live    []metrics.Iface
	facts   health.Facts
	loading bool
	err     error
	scroll  int
}

func newCellular(e *env) *cellularScreen { return &cellularScreen{e: e, loading: true} }

func (c *cellularScreen) Title() string   { return "Cellular" }
func (c *cellularScreen) Capturing() bool { return false }
func (c *cellularScreen) Keys() string {
	return "R reconnect  r reload  up/down scroll  g/G top/bottom"
}

type cellularMsg struct {
	cfgs  []uci.Config
	live  []metrics.Iface
	facts health.Facts
	err   error
}

type cellularDoneMsg struct {
	name string
	err  error
}

func (c *cellularScreen) Init() tea.Cmd { return c.load() }

func (c *cellularScreen) load() tea.Cmd {
	return c.e.call(func(ctx context.Context) tea.Msg {
		cfgs, err := c.e.loadUCI(ctx)
		if err != nil {
			return cellularMsg{err: err}
		}
		var live []metrics.Iface
		if s, err := c.e.S.Sample(ctx); err == nil {
			live = s.Ifaces
		}
		facts, _ := c.e.S.HealthFacts(ctx)
		return cellularMsg{cfgs: cfgs, live: live, facts: facts}
	})
}

func (c *cellularScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case cellularMsg:
		c.loading, c.err = false, m.err
		if m.err == nil {
			c.cfgs, c.live, c.facts = m.cfgs, m.live, m.facts
		}
	case cellularDoneMsg:
		if m.err != nil {
			return c, toastErr(fmt.Errorf("reconnect %s: %w", m.name, m.err))
		}
		return c, tea.Batch(toast("reconnect sent to "+m.name), c.load())
	case uciChangedMsg:
		return c, c.load()
	case tea.KeyPressMsg:
		return c.key(m.String())
	}
	return c, nil
}

type cellularIface struct {
	name, proto, device, metric string
	disabled                    bool
}

func cellularIfaces(cfgs []uci.Config) []cellularIface {
	var out []cellularIface
	for _, cfg := range cfgs {
		if cfg.Name != "network" {
			continue
		}
		for _, s := range cfg.Sections {
			if s.Type != "interface" || !modemProtos[opt(s, "proto")] {
				continue
			}
			out = append(out, cellularIface{
				name: s.Name, proto: opt(s, "proto"), device: opt(s, "device"),
				metric: opt(s, "metric"), disabled: opt(s, "disabled") == "1",
			})
		}
	}
	return out
}

func (c *cellularScreen) key(k string) (screen, tea.Cmd) {
	switch k {
	case "up", "k":
		c.scroll = max0(c.scroll - 1)
	case "down", "j":
		c.scroll++
	case "g", "home":
		c.scroll = 0
	case "G", "end":
		c.scroll = 1 << 20
	case "r":
		c.loading = true
		c.e.invalidate()
		return c, c.load()
	case "R":
		ifaces := cellularIfaces(c.cfgs)
		if len(ifaces) == 0 {
			return c, nil
		}
		if c.e.S.ReadOnly {
			return c, toast("read-only mode: start with -write to reconnect a modem")
		}
		name := ifaces[0].name
		// A single modem is the common case; choose the first iface present.
		return c, func() tea.Msg {
			return askMsg{Prompt: "Reconnect cellular interface " + name + "?", Danger: true, Yes: func() tea.Cmd {
				return c.e.call(func(ctx context.Context) tea.Msg {
					return cellularDoneMsg{name: name, err: c.e.S.InterfaceUp(ctx, name)}
				})
			}}
		}
	}
	return c, nil
}

func (c *cellularScreen) lines() []string {
	ifaces := cellularIfaces(c.cfgs)
	if len(ifaces) == 0 {
		return []string{"", "  " + sDim.Render("No cellular/modem interfaces configured.")}
	}
	live := map[string]metrics.Iface{}
	for _, i := range c.live {
		live[i.Name] = i
	}
	var out []string
	for _, in := range ifaces {
		lf, up := live[in.name]
		state := sDim.Render("DOWN")
		if up && lf.Up {
			state = chipGood.Render("UP")
		} else if in.disabled {
			state = sDim.Render("disabled")
		}
		meta := []string{in.proto}
		if in.device != "" {
			meta = append(meta, in.device)
		}
		if in.metric != "" {
			meta = append(meta, "metric "+in.metric)
		}
		if up {
			if len(lf.Addrs) > 0 {
				meta = append(meta, strings.Join(lf.Addrs, ","))
			}
			if lf.Uptime > 0 {
				meta = append(meta, "up "+uptime(lf.Uptime))
			}
		}
		out = append(out, fmt.Sprintf(" %s  %s  %s", state, sBold.Render(in.name), sDim.Render(strings.Join(meta, "  "))))
		if c.facts.UpDev != "" && (in.device == c.facts.UpDev || (up && lf.Device == c.facts.UpDev)) && c.facts.UpBytes > 0 {
			out = append(out, "    "+sDim.Render("data since boot: "+human(c.facts.UpBytes)))
		}
	}
	if l := c.facts.LTE; l != nil {
		var parts []string
		if l.Operator != "" {
			parts = append(parts, l.Operator)
		}
		if l.Tech != "" {
			parts = append(parts, strings.ToUpper(l.Tech))
		}
		if l.HasRSRP {
			parts = append(parts, fmt.Sprintf("RSRP %d dBm (%s)", l.RSRP, l.Quality()))
		}
		if l.HasSNR {
			parts = append(parts, fmt.Sprintf("SNR %.0f dB", l.SNR))
		}
		if l.RSSI != 0 {
			parts = append(parts, fmt.Sprintf("RSSI %d dBm", l.RSSI))
		}
		out = append(out, "", " "+sDim.Render("signal: ")+strings.Join(parts, sDim.Render("  ·  ")))
	} else {
		out = append(out, "", " "+sDim.Render("signal: not available (install uqmi or modemmanager for signal data)"))
	}
	if c.facts.WanIP != "" {
		out = append(out, " "+sDim.Render(fmt.Sprintf("internet address: %s via %s", c.facts.WanIP, orDash(c.facts.UpDev))))
	}
	return out
}

func (c *cellularScreen) View(w, h int) string {
	if c.loading && len(c.cfgs) == 0 {
		return "\n  loading cellular status..."
	}
	if c.err != nil {
		return "\n  " + sBad.Render("error: "+c.err.Error())
	}
	lines := c.lines()
	bodyH := max0(h - 1)
	maxScroll := max0(len(lines) - bodyH)
	c.scroll = clampInt(c.scroll, 0, maxScroll)
	hi := min(len(lines), c.scroll+bodyH)
	var b strings.Builder
	for _, l := range lines[c.scroll:hi] {
		b.WriteString(clip(l, w) + "\n")
	}
	return b.String()
}
