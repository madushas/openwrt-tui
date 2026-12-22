package wg

import "strings"

// InterfaceStatus is one live WireGuard interface from `wg show all dump`.
type InterfaceStatus struct {
	Name       string
	ListenPort string
	Peers      []PeerStatus
}

// PeerStatus is one live WireGuard peer. Keys are kept only as opaque
// identifiers; the preshared key itself is never stored or displayed.
type PeerStatus struct {
	PublicKey     string
	HasPreshared  bool
	Endpoint      string
	AllowedIPs    []string
	LastHandshake int64 // Unix seconds; 0 means never
	RxBytes       int64
	TxBytes       int64
	Keepalive     string
}

// ParseDump parses `wg show all dump`. It tolerates an empty output and skips
// malformed lines. The private key on the interface line is ignored.
func ParseDump(out string) []InterfaceStatus {
	var list []InterfaceStatus
	idx := map[string]int{}
	get := func(name string) int {
		if i, ok := idx[name]; ok {
			return i
		}
		idx[name] = len(list)
		list = append(list, InterfaceStatus{Name: name})
		return idx[name]
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 2 || f[0] == "" {
			continue
		}
		switch len(f) {
		case 5: // interface: name, private-key, public-key, listen-port, fwmark
			i := get(f[0])
			list[i].ListenPort = f[3]
		case 9: // peer: interface, public-key, preshared-key, endpoint, allowed-ips, latest-handshake, rx, tx, keepalive
			i := get(f[0])
			peer := PeerStatus{
				PublicKey:    f[1],
				HasPreshared: f[2] != "" && f[2] != "(none)" && f[2] != "off",
				Endpoint:     cleanNone(f[3]),
				AllowedIPs:   splitList(cleanNone(f[4])),
				Keepalive:    cleanNone(f[8]),
			}
			peer.LastHandshake = parseInt(f[5])
			peer.RxBytes = parseInt(f[6])
			peer.TxBytes = parseInt(f[7])
			list[i].Peers = append(list[i].Peers, peer)
		}
	}
	return list
}

func cleanNone(s string) string {
	if s == "(none)" || s == "off" {
		return ""
	}
	return s
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseInt(s string) int64 {
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int64(r-'0')
	}
	return n
}
