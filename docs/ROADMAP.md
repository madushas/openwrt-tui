# Roadmap: 0.5.x patches and 0.6

This is the working plan and task log for the remaining review findings. One
task is one commit. The log at the bottom is updated in the same commit as the
task, so `git log` and this file always agree.

## Goal

Ship the remaining correctness and robustness fixes as small, tested patch
releases (0.5.1, 0.5.2), then the 0.6 minor with the platform and feature work
that needs a design decision first.

## Findings these tasks come from

- `internal/transport/ssh.go:48` builds a control directory from `os.Getuid()`
  although ControlMaster is Unix-only; on Windows it compiles but cannot work.
- `internal/tui/packages.go:68` searches the feeds; with no apk index cache the
  result is empty and the screen says nothing.
- `internal/health/health.go` (`ruleSSH`) checks only the first dropbear
  section and only `off`/`0` as "disabled".
- `internal/transport/sanitize.go:44-58` drops C0/C1 and bidi overrides but not
  zero-width characters or Unicode tag characters.
- `internal/postcheck/postcheck.go` treats any handshake older than 180 s as a
  failure, even for a peer without keepalive that is simply idle.
- `internal/health/facts.go:17` has no keepalive information for WireGuard.
- `internal/transport/stream.go:24` appends `2>&1` to an arbitrary command for
  the non-streaming fallback.
- `internal/changes/apply.go` never removes snapshots, and
  `history/backup/gitexport` sanitise router names that can collide.

## Version plan

### v0.5.1 - quick correctness and UX

**T1. Windows: refuse the SSH transport clearly** (commit `fix(transport): say
that ssh needs a Unix-like system`)
- [MODIFY] `internal/transport/ssh.go` - return an explicit error on Windows
  instead of building `/tmp/owrt-tui--1`.
- [NEW] `internal/transport/ssh_windows_test.go` - `//go:build windows`, asserts
  the error (runs on the Windows CI job).
- Verify: `go test ./internal/transport`, CI windows.

**T2. GUIDE: the role key** (commit `docs: R pins the device role, r re-checks`)
- [MODIFY] `docs/GUIDE.md:91` - "Press r to pin" is wrong.

**T3. Packages: say when there is no index** (commit `fix(tui): explain an
empty package list`)
- [MODIFY] `internal/tui/packages.go` - when a search returns nothing, say
  "no match (if the list is empty, press U to update the index)" in the view.
- [MODIFY] `internal/tui/packages` test - a demo search with no match shows
  the hint.

**T4. Health: every dropbear instance, real off values** (commit `fix(health):
check every dropbear instance for password login`)
- [MODIFY] `internal/health/health.go` - iterate all sections, skip
  `enable '0'`, treat 0/off/false/no/disabled as off (OpenWrt `config_get_bool`).
- [MODIFY] `internal/health/health_test.go` - cases for a second instance, an
  `enable 0` section and `PasswordAuth false`.

Release: update `CHANGELOG.md`, tag `v0.5.1` (PR to main, then tag).

### v0.5.2 - robustness

Shipped together with 0.5.1: all ten tasks were ready in one go, so there is
one patch release instead of two. The section stays as the record of the
grouping; the next patch picks up whatever remains.

**T5. Sanitize zero-width and tag characters** (commit `fix(transport): strip
invisible characters from router output`)
- [MODIFY] `internal/transport/sanitize.go` - U+200B-U+200D, U+2060, U+FEFF and
  U+E0000-U+E007F; keep ZWJ-safe text? (see open question).
- [MODIFY] `internal/transport/sanitize_test.go`.

**T6. Postcheck: judge only peers that should keep a handshake fresh**
(commit `fix(postcheck): ignore idle peers without keepalive`)
- [MODIFY] `internal/postcheck/postcheck.go` - use `wg show all dump`, only
  aggregate peers with `persistent-keepalive > 0`; keep `never` for them.
- [MODIFY] `internal/postcheck/postcheck_test.go` - the script test gains dump
  output.

**T7. Health: WireGuard staleness only for keepalive peers** (commit
`fix(health): do not warn about idle WireGuard peers`)
- [MODIFY] `internal/health/facts.go` - the `##wg` section prints
  `iface peer handshake keepalive` from `wg show all dump`.
- [MODIFY] `internal/health/rules9.go` + tests.

**T8. Quote the non-streaming fallback** (commit `fix(transport): keep the
non-streaming fallback a single command`)
- [MODIFY] `internal/transport/stream.go:24` - `{ cmd; } 2>&1` instead of
  `cmd+" 2>&1"`.
- [MODIFY] `internal/transport/stream_test.go`.

**T9. Remove plan snapshots once they are settled** (commit `fix(changes):
delete a plan's snapshot after confirm or rollback`)
- [MODIFY] `internal/changes/apply.go` - `rm -rf` the snapshot directory after a
  successful restore and after a confirm (the markers live beside it and stay).
- [MODIFY] `internal/changes/apply_exec_test.go` - the directory is gone after
  confirm and after rollback, the markers still exist.

**T10. Unique per-router state directories** (commit `fix: keep two routers
with similar names apart`)
- [MODIFY] `internal/history/history.go`, `internal/backup/backup.go`,
  `internal/gitexport/gitexport.go` - append a short hash of the raw name, and
  read the legacy directory when the new one does not exist yet.
- Tests in each package.

Release: `CHANGELOG.md`, tag `v0.5.2`.

### v0.6.0 - platform and features

These need a design decision, so they are not started as patches:

- **Windows**: real support (plain `ssh` calls, no ControlMaster) or an
  explicit "Unix only" in the docs. Default after T1: decide with a prototype.
- **Network**: IPv6 route editing - [MODIFY] `internal/tui/network.go`,
  `internal/netedit`.
- **Network**: an ip-rule editor (policy routing outside pbr) - same files.
- **Theme**: follow the terminal background (`tea.RequestBackgroundColor`) so
  the light theme also paints a background where the terminal allows it.
- **Packages**: a wrapping, scrolling detail pane (`internal/tui/packages.go`).
- **Test infrastructure**: `-short` mode for the 80 s TUI suite, a committed
  fuzz corpus, a short `-fuzz` job in CI, and a coverage floor for
  `changes`, `session` and `transport`.
- **Device test**: run `docs/DEVICE-TEST.md` on real hardware (needs the
  router and a lab change); the write path has not been exercised on a device.

## Open questions (with the default I will take)

- Windows ssh transport: support vs refuse? Default: refuse clearly now (T1),
  prototype real support for 0.6.
- Zero-width characters: some are legitimate in names (emoji ZWJ, Indic ZWNJ).
  Default: drop only U+200B and Unicode tag characters, keep ZWJ/ZWNJ.
- Snapshot pruning: delete after confirm/rollback? Default: yes - History on
  the PC is the undo; the router copy holds secrets and is not needed.
- Legacy state directories: migrate or read-through? Default: read the old
  directory when the new one is absent, never move files.

## Small-commit policy

- One task per commit, conventional message, code and tests together.
- `go test ./...` before each commit; `go test -race -count=1 ./...` before
  each release.
- The task log is updated in the same commit as the task.
- If a task turns out bigger than planned, split it and record the split here.

## Task log

- [x] T1 Windows ssh refusal
- [x] T2 GUIDE role key
- [x] T3 Packages empty-index hint
- [x] T4 Health dropbear instances
- [x] T5 Sanitize zero-width characters
- [x] T6 Postcheck keepalive-aware
- [x] T7 Health WireGuard idle peers
- [x] T8 Stream fallback quoting
- [x] T9 Prune plan snapshots
- [x] T10 Unique per-router directories
- [ ] Release v0.5.1
- [ ] Release v0.5.2
- [ ] 0.6 scope decision (Windows, IPv6 routes, ip rules, theme, tests)
