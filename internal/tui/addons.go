package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/madushakv/owrt-tui/internal/changes"
	"github.com/madushakv/owrt-tui/internal/services"
	"github.com/madushakv/owrt-tui/internal/uci"
)

type addonsScreen struct {
	e       *env
	cfgs    []uci.Config
	svcs    map[string]services.Service
	loading bool
	err     error
	cur     int
}

func newAddons(e *env) *addonsScreen { return &addonsScreen{e: e, loading: true} }

func (a *addonsScreen) Title() string   { return "Add-ons" }
func (a *addonsScreen) Capturing() bool { return false }
func (a *addonsScreen) Keys() string {
	return "t enable/disable  R restart service  r reload  up/down move"
}

type addonsMsg struct {
	cfgs []uci.Config
	svcs []services.Service
	err  error
}

func (a *addonsScreen) Init() tea.Cmd { return a.load() }

func (a *addonsScreen) load() tea.Cmd {
	return a.e.call(func(ctx context.Context) tea.Msg {
		cfgs, err := a.e.loadUCI(ctx)
		if err != nil {
			return addonsMsg{err: err}
		}
		svcs, _ := a.e.S.Services(ctx)
		return addonsMsg{cfgs: cfgs, svcs: svcs}
	})
}

func (a *addonsScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case addonsMsg:
		a.loading, a.err = false, m.err
		if m.err != nil {
			return a, nil
		}
		a.cfgs = m.cfgs
		a.svcs = map[string]services.Service{}
		for _, s := range m.svcs {
			a.svcs[s.Name] = s
		}
		a.cur = clampInt(a.cur, 0, len(addonRows(a.cfgs))-1)
	case serviceDoneMsg:
		if m.err != nil {
			return a, toastErr(fmt.Errorf("%s %s: %w", m.action, m.name, m.err))
		}
		return a, tea.Batch(toast(fmt.Sprintf("%s %s: done", m.action, m.name)), a.load())
	case uciChangedMsg:
		return a, a.load()
	case tea.KeyPressMsg:
		return a.key(m.String())
	}
	return a, nil
}

type addonRow struct {
	cfg, section, option string
	title, summary       string
	service              string
	enabled              bool
	old                  string
}

func addonRows(cfgs []uci.Config) []addonRow {
	var out []addonRow
	for _, c := range cfgs {
		switch c.Name {
		case "sqm":
			for _, s := range c.Sections {
				if s.Type != "queue" {
					continue
				}
				iface := opt(s, "interface")
				if iface == "" {
					iface = s.Name
				}
				enabled := opt(s, "enabled") != "0"
				summary := fmt.Sprintf("%s/%s kbps", orDash(opt(s, "download")), orDash(opt(s, "upload")))
				if q := opt(s, "qdisc"); q != "" {
					summary += " · " + q
				}
				if sc := opt(s, "script"); sc != "" {
					summary += " · " + sc
				}
				old := "0"
				if enabled {
					old = "1"
				}
				out = append(out, addonRow{
					cfg: "sqm", section: s.Ref(), option: "enabled", title: "SQM " + orDash(iface),
					summary: summary, service: "sqm", enabled: enabled, old: old,
				})
			}
		case "adblock":
			for _, s := range c.Sections {
				if s.Type != "adblock" {
					continue
				}
				enabled := opt(s, "adb_enabled") != "0"
				o, _ := s.Option("adb_feed")
				feeds := len(o.Values)
				summary := "dnsmasq"
				if feeds > 0 {
					summary += fmt.Sprintf(" · %d feeds", feeds)
				}
				name := s.Name
				if name == "" {
					name = "global"
				}
				old := "0"
				if enabled {
					old = "1"
				}
				out = append(out, addonRow{
					cfg: "adblock", section: s.Ref(), option: "adb_enabled", title: "Adblock " + name,
					summary: summary, service: "adblock", enabled: enabled, old: old,
				})
			}
		}
	}
	return out
}

func (a *addonsScreen) key(k string) (screen, tea.Cmd) {
	rows := addonRows(a.cfgs)
	switch k {
	case "up", "k":
		a.cur = clampInt(a.cur-1, 0, len(rows)-1)
	case "down", "j":
		a.cur = clampInt(a.cur+1, 0, len(rows)-1)
	case "g", "home":
		a.cur = 0
	case "G", "end":
		a.cur = clampInt(len(rows)-1, 0, len(rows)-1)
	case "r":
		a.loading = true
		a.e.invalidate()
		return a, a.load()
	case "t":
		if len(rows) == 0 {
			return a, nil
		}
		if a.e.S.ReadOnly {
			return a, toast("read-only mode: start with -write to change add-ons")
		}
		row := rows[a.cur]
		val := "1"
		if row.enabled {
			val = "0"
		}
		c := changes.Change{Op: changes.OpSet, Config: row.cfg, Section: row.section, Option: row.option, Value: val, Old: row.old}
		if err := a.e.Staged.Add(c); err != nil {
			return a, toastErr(err)
		}
		return a, toast("staged; review and apply on the Changes screen")
	case "R":
		if len(rows) == 0 {
			return a, nil
		}
		if a.e.S.ReadOnly {
			return a, toast("read-only mode: start with -write to restart add-ons")
		}
		row := rows[a.cur]
		return a, func() tea.Msg {
			return askMsg{Prompt: "Restart " + row.service + "?", Danger: false, Yes: func() tea.Cmd {
				return a.e.call(func(ctx context.Context) tea.Msg {
					out, err := a.e.S.ServiceDo(ctx, row.service, services.Restart)
					return serviceDoneMsg{name: row.service, action: services.Restart, out: out, err: err}
				})
			}}
		}
	}
	return a, nil
}

func (a *addonsScreen) Commands() []paletteItem {
	return []paletteItem{
		item(a, "Add-ons: enable/disable selected", "t", "t"),
		item(a, "Add-ons: restart selected service", "R", "R"),
		item(a, "Add-ons: reload", "r", "r"),
	}
}

func (a *addonsScreen) stateText(row addonRow) string {
	state := ""
	if sv, ok := a.svcs[row.service]; ok {
		state = " · " + sv.State.String()
	}
	if row.enabled {
		return sGood.Render("on") + sDim.Render(state)
	}
	return sDim.Render("off" + state)
}

func (a *addonsScreen) View(w, h int) string {
	if a.loading && len(a.cfgs) == 0 {
		return "\n  loading add-ons..."
	}
	if a.err != nil {
		return "\n  " + sBad.Render("error: "+a.err.Error())
	}
	rows := addonRows(a.cfgs)
	if len(rows) == 0 {
		return "\n  " + sDim.Render("No SQM queues or adblock configuration found. Install packages from Packages.") + "\n"
	}
	var b strings.Builder
	b.WriteString(sDim.Render(fmt.Sprintf("  %-24s %-18s %s", "ADD-ON", "STATE", "SETTINGS")) + "\n")
	lo, hi := window(len(rows), a.cur, max0(h-1))
	for i := lo; i < hi; i++ {
		r := rows[i]
		line := fmt.Sprintf("  %-24s %-18s %s", clip(r.title, 24), padVisible(a.stateText(r), 18), r.summary)
		if i == a.cur {
			b.WriteString(sSel.Render(clip(line, w)) + "\n")
		} else {
			b.WriteString(clip(line, w) + "\n")
		}
	}
	return b.String()
}
