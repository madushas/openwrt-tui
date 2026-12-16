package tui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/madushakv/owrt-tui/internal/session"
	"github.com/madushakv/owrt-tui/internal/transport"
)

type blockingTransport struct {
	started chan struct{}
	stopped chan struct{}
}

func (b *blockingTransport) Run(ctx context.Context, _ string, _ io.Reader) (transport.Result, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	select {
	case b.stopped <- struct{}{}:
	default:
	}
	return transport.Result{}, ctx.Err()
}
func (b *blockingTransport) Describe() string { return "blocking" }
func (b *blockingTransport) Close() error     { return nil }

func TestDiagFullNetworkCheck(t *testing.T) {
	a := newApp(t, true)
	openTab(t, a, "Diagnostics")
	press(t, a, "a")
	v := plain(a.render())
	for _, want := range []string{"Network check", "gateway", "internet", "dns", "ok"} {
		if !strings.Contains(v, want) {
			t.Fatalf("network check missing %q:\n%s", want, v)
		}
	}
}

func TestDiagCancelStopsPing(t *testing.T) {
	b := &blockingTransport{started: make(chan struct{}, 1), stopped: make(chan struct{}, 1)}
	e := &env{ctx: context.Background(), S: &session.Session{T: b}, Timeout: 500 * time.Millisecond}
	d := newDiag(e)

	_, cmd := d.key(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if cmd == nil || d.busy != "ping" {
		t.Fatalf("ping did not start: busy=%q", d.busy)
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-b.started:
	case <-time.After(time.Second):
		t.Fatal("ping command never reached the transport")
	}
	d.key(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if d.busy != "" {
		t.Fatal("cancel did not clear the busy state")
	}
	select {
	case <-b.stopped:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("cancel did not stop the running ping")
	}
	msg := <-done
	d.Update(msg) // a stale result must not resurrect the cancelled operation
	if d.busy != "" {
		t.Fatalf("stale result changed state: busy=%q", d.busy)
	}
}
