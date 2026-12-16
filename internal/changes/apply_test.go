package changes

import (
	"strings"
	"testing"
)

func TestNewPlanIDsAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := NewPlan(CommitOnly, 0).ID
		if !idRe.MatchString(id) {
			t.Fatalf("invalid plan id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate plan id %q", id)
		}
		seen[id] = true
	}
}

func TestScriptDisarmsWatchdogOnCommitFailure(t *testing.T) {
	var s Set
	_ = s.Add(Change{Op: OpSet, Config: "network", Section: "lan", Option: "ipaddr", Value: "10.0.0.1"})
	sc, err := s.Script(Plan{ID: "chg-test-commit-fail", Mode: WithRollback, Timeout: 45})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sc, "uci -q revert network") {
		t.Fatalf("commit failure must revert staged changes:\n%s", sc)
	}
	if !strings.Contains(sc, `touch "$SNAP.confirm"`) {
		t.Fatalf("commit failure must disarm the watchdog:\n%s", sc)
	}
}

func TestConfirmRejectsRolledBackPlan(t *testing.T) {
	cmd, err := ConfirmCommand("chg-test-confirm")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, ".rolledback") || !strings.Contains(cmd, "exit 1") {
		t.Fatalf("ConfirmCommand must refuse a rolled-back plan: %s", cmd)
	}
}

func TestRestoreDisarmsWatchdog(t *testing.T) {
	cmd, err := RestoreCommand("chg-test-restore")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, ".confirm") {
		t.Fatalf("RestoreCommand must disarm the watchdog: %s", cmd)
	}
}

func TestScriptUsesPrivateStateFiles(t *testing.T) {
	var s Set
	_ = s.Add(Change{Op: OpSet, Config: "network", Section: "lan", Option: "ipaddr", Value: "10.0.0.1"})
	sc, err := s.Script(Plan{ID: "chg-test-private", Mode: WithRollback, Timeout: 45})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sc, "umask 077") || !strings.Contains(sc, "chmod 700") {
		t.Fatalf("snapshots and watchdog files must be private:\n%s", sc)
	}
}

func TestAnonymousSectionDeletesRunLastHighestFirst(t *testing.T) {
	var s Set
	for _, sec := range []string{"@host[0]", "@host[2]", "@host[1]"} {
		if err := s.Add(Change{Op: OpDelete, Config: "dhcp", Section: sec}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Add(Change{Op: OpSet, Config: "dhcp", Section: "@host[3]", Option: "ip", Value: "10.0.0.9"}); err != nil {
		t.Fatal(err)
	}
	got := s.ordered()
	want := []string{"@host[3]", "@host[2]", "@host[1]", "@host[0]"}
	for i, c := range got {
		if c.Section != want[i] {
			t.Fatalf("order %d = %s, want %s", i, c.Section, want[i])
		}
	}
}
