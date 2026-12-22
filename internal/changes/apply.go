package changes

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/madushakv/owrt-tui/internal/shq"
)

// Mode selects how a change set is applied.
type Mode int

const (
	// CommitOnly stages, commits and reloads with no safety net.
	CommitOnly Mode = iota
	// WithRollback also starts a detached watchdog on the router that restores
	// the pre-change /etc/config unless a confirm marker appears in time.
	WithRollback
)

// StateDir is where snapshots and markers live on the router (RAM-backed).
const StateDir = "/tmp/owrt-tui"

// configDir and stateDir are the paths the generated scripts use. They are
// variables only so tests can run a real script against a temporary directory
// instead of /etc/config; nothing in the program changes them.
var (
	configDir = "/etc/config"
	stateDir  = StateDir
)

var idRe = regexp.MustCompile(`^[a-z0-9-]{4,40}$`)

// Plan describes one apply operation.
type Plan struct {
	ID      string
	Mode    Mode
	Timeout int // seconds before rollback, WithRollback only
}

// NewPlanID returns a unique id for a plan and its history entry.
func NewPlanID() string {
	suffix := ""
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		suffix = hex.EncodeToString(b[:])
	} else {
		suffix = strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "chg-" + time.Now().UTC().Format("20060102-150405") + "-" + suffix
}

// NewPlan creates a plan with a unique time-based id.
func NewPlan(mode Mode, timeout int) Plan {
	if timeout <= 0 {
		timeout = 60
	}
	return Plan{ID: NewPlanID(), Mode: mode, Timeout: timeout}
}

// Script builds the shell script that applies the set. It is meant to be fed to
// "sh -s". Exit codes: 3 snapshot failed, 4 staging failed (reverted), 0 ok.
func (s *Set) Script(p Plan) (string, error) {
	if !idRe.MatchString(p.ID) {
		return "", fmt.Errorf("invalid plan id")
	}
	if s.Len() == 0 {
		return "", fmt.Errorf("nothing staged")
	}
	cfgs := s.Configs()
	for _, c := range cfgs {
		if !shq.UCIName(c) {
			return "", fmt.Errorf("invalid config name %q", c)
		}
	}
	list := strings.Join(cfgs, " ")
	d := stateDir + "/" + p.ID
	q := shq.Quote

	var b strings.Builder
	b.WriteString("umask 077\n")
	b.WriteString("D=" + shq.Quote(stateDir) + "\n")
	b.WriteString("SNAP=" + shq.Quote(d) + "\n")
	b.WriteString("mkdir -p \"$SNAP\" || exit 3\n")
	b.WriteString("chmod 700 \"$SNAP\" || exit 3\n")
	b.WriteString("cp -a " + shq.Quote(configDir) + "/. \"$SNAP\"/ || exit 3\n")
	for _, c := range s.ordered() {
		if err := c.Validate(); err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(&b, "%s || { uci -q revert %s; echo 'owrt-tui: staging failed' >&2; exit 4; }\n", c.Command(), list)
	}
	if p.Mode == WithRollback {
		// The watchdog is a separate file started in the background so it
		// survives the ssh session dropping when network settings change.
		//
		// It must not depend on the parent's variables: a quoted heredoc does
		// not expand them and the child shell does not inherit SNAP, so every
		// path is written out literally here. The .act directory is an atomic
		// (mkdir) lock shared with the confirm command: either the user
		// confirms first and the watchdog keeps the change, or the watchdog
		// starts restoring first and the confirm is refused.
		_, _ = fmt.Fprintf(&b, "cat > \"$SNAP.wd.sh\" <<'OWRT_TUI_WD'\n")
		_, _ = fmt.Fprintf(&b, "echo $$ > %s\n", q(d+".wd.pid"))
		_, _ = fmt.Fprintf(&b, "sleep %d\n", p.Timeout)
		_, _ = fmt.Fprintf(&b, "if mkdir %s 2>/dev/null; then\n", q(d+".act"))
		_, _ = fmt.Fprintf(&b, "  if [ ! -e %s ]; then\n", q(d+".confirm"))
		_, _ = fmt.Fprintf(&b, "    if cp -a %s/. %s/; then\n", q(d), q(configDir))
		b.WriteString("      reload_config\n")
		_, _ = fmt.Fprintf(&b, "      echo rolled-back > %s\n", q(d+".rolledback"))
		_, _ = fmt.Fprintf(&b, "      rm -rf %s\n", q(d))
		b.WriteString("    else\n")
		_, _ = fmt.Fprintf(&b, "      echo rollback-failed > %s\n", q(d+".rollback-failed"))
		b.WriteString("    fi\n")
		b.WriteString("  fi\n")
		_, _ = fmt.Fprintf(&b, "  rmdir %s\n", q(d+".act"))
		b.WriteString("fi\n")
		b.WriteString("OWRT_TUI_WD\n")
		// nohup is not on every OpenWrt build; plain background works over ssh
		// (no tty, so no SIGHUP), and the pid check below is what actually
		// proves the watchdog is running.
		b.WriteString("if command -v nohup >/dev/null 2>&1; then\n")
		b.WriteString("  nohup sh \"$SNAP.wd.sh\" </dev/null >/dev/null 2>&1 &\n")
		b.WriteString("else\n")
		b.WriteString("  sh \"$SNAP.wd.sh\" </dev/null >/dev/null 2>&1 &\n")
		b.WriteString("fi\n")
		b.WriteString("i=0; while [ ! -s \"$SNAP.wd.pid\" ] && [ $i -lt 10 ]; do sleep 1; i=$((i+1)); done\n")
		b.WriteString("if [ ! -s \"$SNAP.wd.pid\" ] || ! kill -0 \"$(cat \"$SNAP.wd.pid\")\" 2>/dev/null; then\n")
		_, _ = fmt.Fprintf(&b, "  uci -q revert %s\n", list)
		b.WriteString("  echo 'owrt-tui: the rollback watchdog did not start; nothing was changed' >&2\n")
		b.WriteString("  exit 6\n")
		b.WriteString("fi\n")
	}
	_, _ = fmt.Fprintf(&b, "if ! uci commit %s; then\n", list)
	_, _ = fmt.Fprintf(&b, "  uci -q revert %s\n", list)
	if p.Mode == WithRollback {
		// commit writes configs one at a time, so a failure can leave a mix of
		// old and new. Restore the snapshot; only then disarm the watchdog.
		_, _ = fmt.Fprintf(&b, "  if cp -a %s/. %s/; then\n", q(d), q(configDir))
		b.WriteString("    reload_config\n")
		b.WriteString("    touch \"$SNAP.confirm\"\n")
		b.WriteString("  fi\n")
	}
	b.WriteString("  exit 5\n")
	b.WriteString("fi\n")
	b.WriteString("reload_config\n")
	b.WriteString("echo owrt-tui: applied\n")
	return b.String(), nil
}

var anonRef = regexp.MustCompile(`^@([A-Za-z0-9_]+)\[(-?\d+)\]$`)

// ordered returns the changes in the order they must run on the router.
//
// Sections that have no name are addressed by position, "@host[2]". Deleting
// one renumbers the ones after it, so a delete that ran early would make every
// later "@host[n]" in the same batch point at the wrong section. Edits and
// additions therefore run first, in the order they were staged, and whole
// section deletes run last, highest position first, so each delete leaves the
// positions of the remaining ones unchanged.
// Ordered returns the changes in the order the apply script runs them.
func (s *Set) Ordered() []Change { return s.ordered() }

func (s *Set) ordered() []Change {
	var first, deletes, moves []Change
	for _, c := range s.items {
		if c.Op == OpDelete && c.Option == "" {
			deletes = append(deletes, c)
		} else if c.Op == OpReorder {
			moves = append(moves, c)
		} else {
			first = append(first, c)
		}
	}
	pos := func(c Change) int {
		if m := anonRef.FindStringSubmatch(c.Section); m != nil {
			n, _ := strconv.Atoi(m[2])
			return n
		}
		return -1
	}
	sort.SliceStable(deletes, func(i, j int) bool {
		a, b := deletes[i], deletes[j]
		if a.Config != b.Config {
			return a.Config < b.Config
		}
		return pos(a) > pos(b)
	})
	return append(append(first, deletes...), moves...)
}

// ConfirmCommand returns the command that cancels a pending rollback.
func ConfirmCommand(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", fmt.Errorf("invalid plan id")
	}
	base := shq.Quote(stateDir + "/" + id)
	// The .act lock is shared with the watchdog: if it holds the lock, the
	// restore has already started and confirming would be a lie. The snapshot
	// is no longer needed once the change is kept, so it is removed (the
	// markers beside it stay for the status).
	return fmt.Sprintf("if [ -e %[1]s.rolledback ] || [ -e %[1]s.rollback-failed ]; then echo 'the router already rolled back' >&2; exit 1; fi; "+
		"if mkdir %[1]s.act 2>/dev/null; then touch %[1]s.confirm; rm -rf %[1]s; rmdir %[1]s.act; echo confirmed; "+
		"else echo 'the router is rolling back; too late to confirm' >&2; exit 2; fi", base), nil
}

// StatusCommand reports "confirmed", "rolledback", "rollback-failed" or
// "pending" for a plan.
func StatusCommand(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", fmt.Errorf("invalid plan id")
	}
	base := shq.Quote(stateDir + "/" + id)
	// 'path'.suffix is valid shell: a quoted word followed by a bare suffix.
	return fmt.Sprintf("if [ -e %[1]s.rollback-failed ]; then echo rollback-failed; elif [ -e %[1]s.rolledback ]; then echo rolledback; elif [ -e %[1]s.confirm ]; then echo confirmed; else echo pending; fi", base), nil
}

// RestoreCommand copies a snapshot back and reloads (manual undo after apply).
// It also writes the confirm marker so a still-running watchdog cannot restore
// the snapshot again later.
func RestoreCommand(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", fmt.Errorf("invalid plan id")
	}
	d := shq.Quote(stateDir + "/" + id)
	return fmt.Sprintf("[ -d %[1]s ] && cp -a %[1]s/. %[2]s/ && touch %[1]s.confirm && reload_config && rm -rf %[1]s && echo restored", d, shq.Quote(configDir)), nil
}
