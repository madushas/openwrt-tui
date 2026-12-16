package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

type diagScreen struct {
	e      *env
	input  textinput.Model
	vp     viewport.Model
	typing bool
	out    []string
	busy   string
	cancel context.CancelFunc
	feed   chan string
	gen    int
}

func newDiag(e *env) *diagScreen {
	in := textinput.New()
	in.Prompt = "host: "
	in.Placeholder = "1.1.1.1 or example.org"
	in.SetValue("1.1.1.1")
	return &diagScreen{e: e, input: in, vp: viewport.New(viewport.WithWidth(80), viewport.WithHeight(10))}
}

func (d *diagScreen) Title() string   { return "Diagnostics" }
func (d *diagScreen) Init() tea.Cmd   { return nil }
func (d *diagScreen) Capturing() bool { return d.typing }
func (d *diagScreen) Keys() string {
	return "h edit host  p ping  t traceroute  n nslookup  a full check  d router check  c cancel"
}

type diagDoneMsg struct {
	gen   int
	title string
	text  string
	err   error
}
type traceLineMsg struct {
	gen  int
	line string
}
type traceEndMsg struct {
	gen int
	err error
}

func (d *diagScreen) set(lines ...string) {
	d.out = lines
	d.vp.SetContent(strings.Join(lines, "\n"))
	d.vp.GotoTop()
}

func (d *diagScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case diagDoneMsg:
		if m.gen != d.gen {
			return d, nil
		}
		d.busy, d.cancel = "", nil
		if m.err != nil {
			d.set(sBad.Render("error: " + m.err.Error()))
		} else {
			d.set(m.title, "", m.text)
		}
	case traceLineMsg:
		if m.gen != d.gen || d.busy == "" {
			return d, nil
		}
		d.out = append(d.out, m.line)
		d.vp.SetContent(strings.Join(d.out, "\n"))
		d.vp.GotoBottom()
		return d, d.wait(d.feed, m.gen)
	case traceEndMsg:
		if m.gen != d.gen {
			return d, nil
		}
		d.busy, d.feed, d.cancel = "", nil, nil
		if m.err != nil {
			d.out = append(d.out, sBad.Render("error: "+m.err.Error()))
			d.vp.SetContent(strings.Join(d.out, "\n"))
		}
	case tea.KeyPressMsg:
		return d.key(m)
	}
	return d, nil
}

func (d *diagScreen) wait(ch chan string, gen int) tea.Cmd {
	return func() tea.Msg {
		l, ok := <-ch
		if !ok {
			return traceEndMsg{gen: gen}
		}
		return traceLineMsg{gen: gen, line: l}
	}
}

// run starts a cancellable operation and tags its result with the current
// generation, so a cancelled command cannot overwrite a later one.
func (d *diagScreen) run(op string, f func(context.Context) diagDoneMsg) tea.Cmd {
	d.gen++
	gen := d.gen
	ctx, cancel := context.WithCancel(d.e.ctx)
	d.cancel = cancel
	d.busy = op
	return func() tea.Msg {
		defer cancel()
		cctx, stop := context.WithTimeout(ctx, d.e.Timeout)
		defer stop()
		m := f(cctx)
		m.gen = gen
		return m
	}
}

func (d *diagScreen) key(m tea.KeyPressMsg) (screen, tea.Cmd) {
	if d.typing {
		switch m.String() {
		case "enter", "esc":
			d.typing = false
			d.input.Blur()
			return d, nil
		}
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(m)
		return d, cmd
	}
	host := strings.TrimSpace(d.input.Value())
	switch m.String() {
	case "h", "/":
		d.typing = true
		return d, d.input.Focus()
	case "c":
		if d.cancel != nil {
			d.cancel()
			d.cancel = nil
		}
		d.gen++
		d.busy = ""
		d.feed = nil
	case "g", "home":
		d.vp.GotoTop()
	case "G", "end":
		d.vp.GotoBottom()
	case "a":
		if d.busy != "" {
			return d, toast("busy: press c to cancel")
		}
		d.set("checking gateway, internet and DNS ...")
		return d, d.run("network check", func(ctx context.Context) diagDoneMsg {
			checks, err := d.e.S.NetCheck(ctx, "1.1.1.1", "openwrt.org")
			if err != nil {
				return diagDoneMsg{err: err}
			}
			var lines []string
			for _, c := range checks {
				mark := "ok  "
				if !c.OK {
					mark = "FAIL"
				}
				lines = append(lines, fmt.Sprintf("%s  %-8s  %s", mark, c.Name, c.Summary))
			}
			return diagDoneMsg{title: "Network check", text: strings.Join(lines, "\n")}
		})
	case "p":
		if d.busy != "" {
			return d, toast("busy: press c to cancel")
		}
		d.set("pinging " + host + " ...")
		return d, d.run("ping", func(ctx context.Context) diagDoneMsg {
			r, err := d.e.S.Ping(ctx, host, 4)
			if err != nil {
				return diagDoneMsg{err: err}
			}
			txt := fmt.Sprintf("%d sent, %d received, %d%% loss", r.Sent, r.Received, r.LossPct)
			if r.Received > 0 {
				txt += fmt.Sprintf("\nrtt min/avg/max = %.1f/%.1f/%.1f ms", r.Min, r.Avg, r.Max)
			}
			return diagDoneMsg{title: "ping " + host, text: txt + "\n\n" + r.Raw}
		})
	case "d":
		if d.busy != "" {
			return d, toast("busy: press c to cancel")
		}
		d.set("checking what this router has ...")
		return d, d.run("doctor", func(ctx context.Context) diagDoneMsg {
			r, err := d.e.S.Doctor(ctx)
			return diagDoneMsg{title: "Router check: what each feature needs", text: r.Text(), err: err}
		})
	case "n":
		if d.busy != "" {
			return d, toast("busy: press c to cancel")
		}
		d.set("resolving " + host + " ...")
		return d, d.run("lookup", func(ctx context.Context) diagDoneMsg {
			out, err := d.e.S.Nslookup(ctx, host, "")
			return diagDoneMsg{title: "nslookup " + host, text: out, err: err}
		})
	case "t":
		if d.busy != "" {
			return d, toast("busy: press c to cancel")
		}
		d.busy = "trace"
		d.set("traceroute to " + host)
		d.gen++
		gen := d.gen
		ctx, cancel := context.WithCancel(d.e.ctx)
		d.cancel = cancel
		ch := make(chan string, 32)
		d.feed = ch
		go func() {
			defer close(ch)
			if err := d.e.S.Traceroute(ctx, host, func(l string) {
				select {
				case ch <- l:
				case <-ctx.Done():
				}
			}); err != nil && ctx.Err() == nil {
				select {
				case ch <- "error: " + err.Error():
				case <-ctx.Done():
				}
			}
		}()
		return d, d.wait(ch, gen)
	default:
		var cmd tea.Cmd
		d.vp, cmd = d.vp.Update(m)
		return d, cmd
	}
	return d, nil
}

func (d *diagScreen) View(w, h int) string {
	d.vp.SetWidth(w)
	d.vp.SetHeight(h - 2)
	state := ""
	if d.busy != "" {
		state = "  " + sWarn.Render("running "+d.busy+" (c cancels)")
	}
	return " " + d.input.View() + state + "\n" + sDim.Render(strings.Repeat("─", w)) + "\n" + d.vp.View()
}
