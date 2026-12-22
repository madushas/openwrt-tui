# owrt-tui

A terminal UI for managing OpenWrt routers over SSH. Agentless: nothing is
installed on the router. It uses the `ssh` you already have, so your
`~/.ssh/config`, keys, agent and ProxyJump all apply.

![The dashboard of the demo router](docs/dashboard.png)

Current release: [v0.5.0](https://github.com/madushas/openwrt-tui/releases).
Works against OpenWrt 25.12 (apk) and 24.10 or older (opkg), with fw4 or fw3.

## Install

Download an archive for your platform from the
[releases page](https://github.com/madushas/openwrt-tui/releases), or build it:

```
go build -o owrt-tui ./cmd/owrt-tui
```

Run it on Linux, macOS, Windows or WSL. On Unix one SSH connection per router
is shared (ControlMaster); on Windows each command is its own `ssh` call.
The router needs nothing but SSH access as root.

## Quick start

```
owrt-tui -demo                          # the TUI with a built-in fake router
owrt-tui -target root@192.168.1.1        # read-only
owrt-tui -target root@192.168.1.1 -write # allow staged changes and apply
```

With no `-target` it opens a Connect screen: your last used router, your default
gateway (labelled as a guess) and the Hosts in `~/.ssh/config`. **Nothing is
contacted until you press enter**, and a failed connection is explained with
what to try next (unknown or changed host key, key not accepted with a key-setup
wizard, refused, timeout).

The command-line front end is read-only and useful on its own:

```
owrt-tui -target root@192.168.1.1 probe       # what the router is and can do
owrt-tui -target root@192.168.1.1 services
owrt-tui -target root@192.168.1.1 uci         # secrets masked; -reveal shows them
owrt-tui -target root@192.168.1.1 logs -level warn -n 200
owrt-tui -target root@192.168.1.1 pkg plan-add wireguard-tools   # dry run
owrt-tui -target root@192.168.1.1 ping 1.1.1.1
```

## What it does

- **Dashboard**: CPU, memory, flash, conntrack, temperature, interfaces, a
  traffic graph, per-device rates and clients with Wi-Fi signal.
- **Network and firewall editors**: interfaces, bridges, VLANs, IPv4 and IPv6
  routes, policy routing (pbr and ip rules), zones, forwardings, rules and
  port forwards.
- **Wi-Fi**: radio and network forms built from the hardware's real capabilities.
- **DHCP**: pools, reservations, and turning a live lease into a static one.
- **Clients**: one list per device - rename, reserve, block, route via VPN or
  WAN, kick from Wi-Fi, wake-on-LAN.
- **Tasks**: guest network, port forward, upstream DNS, WireGuard server, device
  or client (with a QR code), SIM routing, Wi-Fi schedule, scheduled reboot,
  backup, safe package upgrade and firmware image check.
- **Health**: configuration and runtime checks, with one-key fixes when safe.
- **Config**: raw UCI browser and editor, secrets masked.
- **Changes and History**: review a diff, apply it, confirm, undo, detect drift.
- **Services, Events, Logs, Packages, Diagnostics, VPN, Cellular, Add-ons.**

[docs/GUIDE.md](docs/GUIDE.md) has every screen and key.

## How changes stay safe

1. Nothing is written while you edit: changes are staged and shown as a diff.
2. Preflight judges the configuration as it would be *after* the change
   (management lock-out, subnet overlap, port conflicts, dangling references).
   A lock-out risk forces rollback mode.
3. Apply either commits directly, or starts a watchdog on the router that
   restores the old configuration unless you confirm in time. Smart confirm
   keeps the change automatically when gateway, DNS, WireGuard and key services
   stay healthy.
4. Every apply is recorded in History on your PC, with an exact undo.
5. A fingerprint per config detects changes made elsewhere (LuCI, ssh, scripts).

**Privacy.** History snapshots hold the real configuration - an undo needs the
Wi-Fi passwords and VPN keys - and stay on your PC in a 0700 directory with 0600
files. Secrets are masked everywhere they are displayed, and the optional git
export (`-export-dir`) only ever commits the masked configuration.

The write path is tested against a sandboxed apply script and the demo router,
but has not been run on a real device yet: use `-write` with rollback mode on a
lab router for changes that could cut your session.

## More

- [Guide](docs/GUIDE.md): every screen and key, and how changes stay safe
- [Roadmap](docs/ROADMAP.md): what is done and what is next
- [Several routers](docs/ROUTERS.md): saved profiles and `compare`
- [Troubleshooting](docs/TROUBLESHOOTING.md)
- [Security policy](SECURITY.md)

## Develop

```
make check        # vet, race-enabled tests, gofmt
make test-short   # skip the slow screen x size matrix
make coverage     # coverage floors for the safety-critical packages
```

Tests use a scripted fake transport, so no router is needed.

```
internal/transport   ssh / local / fake command execution
internal/shq         shell quoting and identifier validation
internal/device      capability probe
internal/uci         `uci export` parser and secret masking
internal/changes     staged changes, apply and rollback scripts
internal/session     the facade the UI calls; owns the read-only switch
internal/tui         the Bubble Tea interface
```

Releases are built by pushing a `v*` tag: GitHub Actions builds every platform
and publishes the archives with `SHA256SUMS`. Locally:
`make release VERSION=v0.5.0`.

MIT licensed.
