package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/madushakv/owrt-tui/internal/changes"
)

// The UI countdown must use the router's clock: the watchdog starts inside the
// apply script, before uci commit and reload_config, so a deadline measured
// from the reply would overstate the time left.
func TestRollbackDeadlineCountsFromApplyStart(t *testing.T) {
	a := newApp(t, false)
	c := scr(a, "Changes").(*changesScreen)
	start := time.Now().Add(-50 * time.Second)
	c.applied(applyDoneMsg{plan: changes.NewPlan(changes.WithRollback, 60), started: start})
	if c.phase != phasePending {
		t.Fatal("not pending")
	}
	if left := time.Until(c.deadline); left > 11*time.Second || left < 5*time.Second {
		t.Fatalf("deadline should be about 10s away, got %v", left)
	}
}

func TestRollbackFailedStatusIsReported(t *testing.T) {
	_, c := pending(t, healthy)
	c.Update(statusMsg{id: c.planID, status: "rollback-failed"})
	if c.phase != phaseIdle {
		t.Fatal("still pending after a failed rollback")
	}
	if !strings.Contains(c.note, "could not restore") {
		t.Fatalf("note = %q", c.note)
	}
}

// A change that was applied but could not be snapshotted has no undo entry;
// the user must be told instead of finding out when they need it.
func TestApplyReportsAMissingUndoEntry(t *testing.T) {
	a := newApp(t, false)
	c := scr(a, "Changes").(*changesScreen)
	c.applied(applyDoneMsg{plan: changes.NewPlan(changes.CommitOnly, 0), histErr: errors.New("disk full")})
	if c.phase != phaseIdle || !strings.Contains(c.note, "undo") || !strings.Contains(c.note, "disk full") {
		t.Fatalf("phase %v note %q", c.phase, c.note)
	}
}
