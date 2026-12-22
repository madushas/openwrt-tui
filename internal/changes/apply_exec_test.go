package changes

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests execute the generated script with /bin/sh and a sandboxed
// /etc/config, so the rollback watchdog is tested by its behaviour (does the
// configuration come back?) instead of by matching strings in the script.
//
// A stub `cp` refuses to copy anywhere outside the sandbox: if the watchdog
// ever resolves to the real /etc/config (or to "/"), the test fails instead of
// damaging the machine running it.

type execEnv struct {
	root, config, state, bin, log string
	env                           []string
}

func newExecEnv(t *testing.T, failCommit bool) *execEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the apply script is POSIX sh; exercised on Unix CI")
	}
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh available")
	}
	root := t.TempDir()
	e := &execEnv{
		root:   root,
		config: filepath.Join(root, "etc", "config"),
		state:  filepath.Join(root, "state"),
		bin:    filepath.Join(root, "bin"),
		log:    filepath.Join(root, "log"),
	}
	for _, d := range []string{e.config, e.state, e.bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(e.config, "network"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.env = append(os.Environ(),
		"PATH="+e.bin+":"+os.Getenv("PATH"),
		"LOG="+e.log,
		"CONFIG_DIR="+e.config,
		"SANDBOX="+root,
	)
	if failCommit {
		e.env = append(e.env, "FAIL_COMMIT=1")
	}

	// uci: records every call; commit persists something so a restore is visible.
	e.stub(t, "uci", `#!/bin/sh
echo "uci $*" >> "$LOG"
if [ "$1" = commit ]; then
  for f in "$CONFIG_DIR"/*; do echo committed >> "$f"; done
  if [ "${FAIL_COMMIT:-0}" = 1 ]; then exit 1; fi
fi
exit 0
`)
	e.stub(t, "reload_config", "#!/bin/sh\necho reload_config >> \"$LOG\"\n")
	// cp: only inside the sandbox; anything else is a test failure, not a copy.
	e.stub(t, "cp", `#!/bin/sh
for last; do :; done
case "$last" in
"$SANDBOX"/*) exec /bin/cp "$@" ;;
*) echo "UNSAFE cp $*" >> "$LOG"; exit 1 ;;
esac
`)
	return e
}

func (e *execEnv) stub(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(e.bin, name), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// use points the generated scripts at the sandbox for the duration of the test.
func (e *execEnv) use(t *testing.T) {
	t.Helper()
	oldCfg, oldState := configDir, stateDir
	configDir, stateDir = e.config, e.state
	t.Cleanup(func() { configDir, stateDir = oldCfg, oldState })
}

// run executes script with /bin/sh, like "sh -s" on the router.
func (e *execEnv) run(t *testing.T, script string) (string, int) {
	t.Helper()
	c := exec.Command("/bin/sh")
	c.Dir = e.root // any relative path the script creates lands in the sandbox
	c.Env = e.env
	c.Stdin = strings.NewReader(script)
	out, err := c.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("running the script: %v", err)
		}
	}
	return string(out), code
}

func (e *execEnv) logText() string {
	b, _ := os.ReadFile(e.log)
	return string(b)
}

func (e *execEnv) configText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.config, "network"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func waitFile(t *testing.T, path string, d time.Duration) bool {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func stageOne(t *testing.T) *Set {
	t.Helper()
	var s Set
	if err := s.Add(Change{Op: OpSet, Config: "network", Section: "lan", Option: "ipaddr", Value: "10.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	return &s
}

// The watchdog must bring the old configuration back when nobody confirms.
func TestApplyScriptRollsBackUnlessConfirmed(t *testing.T) {
	e := newExecEnv(t, false)
	e.use(t)
	plan := Plan{ID: "chg-test-rollback", Mode: WithRollback, Timeout: 2}
	script, err := stageOne(t).Script(plan)
	if err != nil {
		t.Fatal(err)
	}
	if out, code := e.run(t, script); code != 0 {
		t.Fatalf("apply exited %d:\n%s\n%s", code, out, e.logText())
	}
	if !waitFile(t, filepath.Join(e.state, plan.ID+".rolledback"), 8*time.Second) {
		t.Fatalf("the watchdog did not roll back; log:\n%s", e.logText())
	}
	if got := e.configText(t); got != "old\n" {
		t.Fatalf("configuration after rollback = %q, want the snapshot %q", got, "old\n")
	}
	if _, err := os.Stat(filepath.Join(e.state, plan.ID)); err == nil {
		t.Fatal("the snapshot was kept after a rollback")
	}
	if l := e.logText(); strings.Contains(l, "UNSAFE") {
		t.Fatalf("the watchdog copied outside the sandbox:\n%s", l)
	}
}

// Confirming before the deadline must stop the watchdog, and the watchdog must
// really be running (its pid file exists) for that to mean anything.
func TestApplyScriptConfirmPreventsRollback(t *testing.T) {
	e := newExecEnv(t, false) // nohup present: isolate the $SNAP bug
	e.use(t)
	plan := Plan{ID: "chg-test-confirm", Mode: WithRollback, Timeout: 2}
	script, err := stageOne(t).Script(plan)
	if err != nil {
		t.Fatal(err)
	}
	if out, code := e.run(t, script); code != 0 {
		t.Fatalf("apply exited %d:\n%s\n%s", code, out, e.logText())
	}
	if !waitFile(t, filepath.Join(e.state, plan.ID+".wd.pid"), time.Second) {
		t.Fatal("the watchdog is not running after a rollback-mode apply")
	}
	cmd, err := ConfirmCommand(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	out, code := e.run(t, cmd)
	if code != 0 || !strings.Contains(out, "confirmed") {
		t.Fatalf("confirm exited %d: %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(e.state, plan.ID)); err == nil {
		t.Fatal("the snapshot was kept after confirm")
	}
	time.Sleep(3 * time.Second) // past the watchdog's sleep
	if _, err := os.Stat(filepath.Join(e.state, plan.ID+".rolledback")); err == nil {
		t.Fatal("the watchdog rolled back after the change was confirmed")
	}
	if got := e.configText(t); !strings.Contains(got, "committed") {
		t.Fatalf("configuration was not kept after confirm: %q", got)
	}
	if l := e.logText(); strings.Contains(l, "UNSAFE") {
		t.Fatalf("the watchdog copied outside the sandbox:\n%s", l)
	}
}

// If the watchdog cannot be started, the apply must refuse instead of
// pretending there is a safety net.
func TestApplyScriptRefusesWithoutWatchdog(t *testing.T) {
	e := newExecEnv(t, false)
	e.use(t)
	e.stub(t, "sh", "#!/bin/sh\nexit 1\n") // the watchdog "dies" at once
	plan := Plan{ID: "chg-test-nowd", Mode: WithRollback, Timeout: 30}
	script, err := stageOne(t).Script(plan)
	if err != nil {
		t.Fatal(err)
	}
	out, code := e.run(t, script)
	if code != 6 {
		t.Fatalf("apply exited %d, want 6 (no watchdog):\n%s\n%s", code, out, e.logText())
	}
	if l := e.logText(); strings.Contains(l, "uci commit") {
		t.Fatalf("the apply committed without a watchdog:\n%s", l)
	}
	if got := e.configText(t); got != "old\n" {
		t.Fatalf("configuration changed without a watchdog: %q", got)
	}
}

// A failed commit must restore the snapshot: uci commit writes configs one by
// one, so a partial commit can leave a mix behind.
func TestApplyScriptRestoresOnCommitFailure(t *testing.T) {
	e := newExecEnv(t, true)
	e.use(t)
	plan := Plan{ID: "chg-test-commitfail", Mode: WithRollback, Timeout: 30}
	script, err := stageOne(t).Script(plan)
	if err != nil {
		t.Fatal(err)
	}
	out, code := e.run(t, script)
	if code != 5 {
		t.Fatalf("apply exited %d, want 5:\n%s\n%s", code, out, e.logText())
	}
	if got := e.configText(t); got != "old\n" {
		t.Fatalf("configuration after a failed commit = %q, want the snapshot", got)
	}
	if _, err := os.Stat(filepath.Join(e.state, plan.ID+".confirm")); err != nil {
		t.Fatalf("after restoring, the watchdog must be disarmed: %v", err)
	}
}
