# Changelog

All notable changes to this project are documented here.

## [Unreleased]

### Added

- Windows support: on Windows the ssh transport uses plain ssh calls (no
  shared ControlMaster connection).
- The theme follows the terminal background (a saved choice still wins).
- IPv6 route editing and an ip-rule editor on the Network screen.
- The package detail pane wraps and scrolls (`pgup`/`pgdn`).

### Fixed

- A crontab line using another Unicode whitespace separator no longer panics.
- WireGuard checks ignore idle peers without keepalive.

### Changed

- `-short` test mode, a committed fuzz corpus, a CI fuzz step, and coverage
  floors for the safety-critical packages.

## [0.5.1] - 2026-12-22

### Fixed

- Windows: the ssh transport says it needs Linux, macOS or WSL instead of
  failing obscurely (it shares one connection through Unix control sockets).
- Packages: an empty list explains that the apk index may be missing and that
  `U` updates it.
- Health: every dropbear instance is checked for password login, and instances
  that are not running (or set to false/no/disabled) are no longer flagged.
- Router output is stripped of invisible zero-width and Unicode tag characters
  (ZWJ/ZWNJ are kept: emoji and Indic names use them).
- WireGuard checks only judge peers with persistent keepalive, so an idle
  tunnel is not reported as dead - in Health and in smart confirm.
- The non-streaming fallback keeps the command whole when it redirects stderr.
- A plan's configuration snapshot is deleted after confirm or rollback instead
  of staying in `/tmp` with the Wi-Fi and VPN keys.
- Two routers whose names sanitize alike (`router:1`, `router_1`) no longer
  share their history, backup and git-export directories.
- GUIDE: `R` pins the device role, `r` re-checks.

## [0.5.0] - 2026-12-22

### Added

- Cellular and Add-ons screens: modem interfaces with live state, data used
  and signal/operator when reported; SQM and adblock settings with
  enable/disable and service restart.
- VPN screen with live WireGuard handshake age, traffic, endpoints and
  allowed IPs; policy-routing (pbr) editing on the Network screen; a one-key
  network check on Diagnostics.
- Doctor: a router capability check, a device test checklist in docs, and a
  check for `etherwake` (wake-on-LAN).

### Fixed

- Rollback watchdog: paths are written into the watchdog itself, it is
  verified to be running before anything is committed, confirming and rolling
  back cannot race, a failed restore is reported instead of pretending to
  succeed, and a failed `uci commit` restores the snapshot. The countdown now
  starts when the apply is sent. The generated script is now executed by
  tests against a sandboxed configuration.
- Backup works on routers without `base64` (hexdump fallback), and the error
  names the real cause.
- The shared ssh control-socket directory must be private and owned by the
  user.
- CLI and profile targets are validated before they reach ssh.
- Split-tunnel WireGuard clients route the networks you give them and refuse
  a /32 that would route nothing; the peer allocator never uses network or
  broadcast addresses, and peer section names cannot collide.
- Health and preflight follow fw4's real semantics (defaults.input,
  wildcard zones, combined network lists, enterprise Wi-Fi, disabled zones)
  and no longer misread modem sentinel values or idle routes.
- Wi-Fi capability detection reads HE160 from iw's decoded output, so HE-only
  6 GHz radios offer it, and a phy's own regulatory country wins.
- TUI: bracketed paste reaches fields, a newly typed secret is hidden, switching
  a cron job asks first, the client form stays bound to its client, a failed
  undo snapshot is reported, and the layout holds up on narrow terminals.
- WPA passphrases are limited to 63 bytes, as hostapd counts them.
- Secrets named like `wpa_passphrase`, `pin` or `apikey` are masked.

## [0.4.0] - 2026-10-31

### Added

- Task wizards for guest networks, port forwards, upstream DNS, WireGuard,
  Wi-Fi schedules, scheduled reboots, backups, safe package upgrades, and
  firmware image checks.
- Advanced network, bridge, VLAN, route, firewall zone, rule, and port-forward
  editors.
- Event timeline, per-client traffic, temperature, cellular, and WireGuard
  health alerts.
- Router profiles, read-only configuration comparison, version reporting,
  cross-platform CI, release archives, checksums, and user documentation.

## [0.3.0] - 2026-10-30

### Added

- Shared model overlays, preflight validation, smart post-apply checks, history,
  undo, drift detection, and masked git export.
- Health checks and one-key fixes for common router configuration problems.
- A merged client view with staged naming, reservations, blocking, and routing
  actions.

## [0.2.0] - 2026-10-28

### Added

- Live dashboard metrics for CPU, memory, traffic, interfaces, clients, and Wi-Fi.
- DHCP pools, static leases, and validated staged lease forms.
- Wi-Fi radio and network configuration forms with staged changes.

## [0.1.0] - 2026-10-28

Initial MVP release with SSH transport, OpenWrt capability detection, UCI
editing, staged changes with rollback, services, logs, packages, diagnostics,
and the terminal UI.
