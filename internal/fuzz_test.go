package internal_test

import (
	"testing"
	"time"

	"github.com/madushakv/owrt-tui/internal/clients"
	"github.com/madushakv/owrt-tui/internal/cron"
	"github.com/madushakv/owrt-tui/internal/events"
	"github.com/madushakv/owrt-tui/internal/health"
	"github.com/madushakv/owrt-tui/internal/logs"
	"github.com/madushakv/owrt-tui/internal/metrics"
	"github.com/madushakv/owrt-tui/internal/postcheck"
	"github.com/madushakv/owrt-tui/internal/traffic"
	"github.com/madushakv/owrt-tui/internal/uci"
	"github.com/madushakv/owrt-tui/internal/wificaps"
)

// Everything the program parses comes from a router, which may be broken,
// truncated or hostile. None of these may panic whatever they are given.
func FuzzParsers(f *testing.F) {
	for _, s := range []string{
		"", "##overlay\n##temp\nabc\n##wg\nwgok\nx\t\t\n", "config interface 'lan'\n\toption proto 'static'\n",
		"package network\nconfig\n", "Sun Oct 25 09:13:02 2026 daemon.info hostapd: phy0-ap0: AP-STA-CONNECTED aa:bb:cc:dd:ee:ff",
		"##acct\n1\n##ct\nipv4 2 tcp 6 5 src=1 bytes=x bytes=", "##leases\n1 aa 1.1.1.1\n##neigh\n##sta wlan0\nStation\n",
		"* * * * * cmd\n#x\n@reboot y", "\x00\xff\xfe", "'\"\\`$(", "##owrt-metrics\ncpu 1 2\n",
		// Real shapes from a live router.
		"package network\n\nconfig interface 'lan'\n\toption device 'br-lan'\n\toption proto 'static'\n\toption ipaddr '192.168.10.1'\n\toption netmask '255.255.255.0'\n\nconfig interface 'wwan'\n\toption device '/dev/ttyUSB0'\n\toption proto 'ncm'\n",
		"eduvpn\tPRIVATE\tPUBLIC\toff\neduvpn\tPEERKEY\t(none)\t198.51.100.1:51820\t10.7.74.0/24\t1797961851\t1234\t5678\t25\n",
		"phy0-ap0 ESSID: \"Home\"\n\tAccess Point: 98:a9:42:1a:b7:2c\nAA:BB:CC:DD:EE:FF  -55 dBm / -95 dBm (SNR 40)  1000 ms ago\n\tRX: 1.2 MBytes  TX: 3.4 MBytes\n",
		"1797961851 aa:bb:cc:dd:ee:ff 192.168.10.100 phone 01:aa:bb:cc:dd:ee:ff\n",
		"ipv4 2 tcp 6 431999 ESTABLISHED src=192.168.10.50 dst=1.1.1.1 sport=51234 dport=443 src=1.1.1.1 dst=192.168.10.50 sport=443 dport=51234 [ASSURED] mark=0 use=1\n",
		"Tue Dec 22 17:45:04 2026 authpriv.info dropbear[11312]: Child connection from 192.168.10.199:41116\n",
		"##owrt-metrics\n##load\n1.04 1.68 1.30 2/123 4567\n##uptime\n12345.67 54321.00\n##cores\n4\n##stat\ncpu  1 2 3 4 5 6 7 8\n##mem\nMemTotal:         248604 kB\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = uci.ParseExport(s)
		clients.ParseRaw(s)
		logs.ParseLine(s)
		health.ParseFacts(s)
		health.ParseLTE(s)
		traffic.Parse(s, time.Unix(0, 0))
		events.Build([]logs.Entry{logs.ParseLine(s), {Proc: "hostapd", Msg: s}, {Proc: "dropbear", Msg: s}, {Proc: "netifd", Msg: s}}, nil)
		_, _ = metrics.Parse(s)
		cron.Parse(s)
		wificaps.Parse(s)
		postcheck.Parse(s)
	})
}
