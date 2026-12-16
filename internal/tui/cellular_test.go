package tui

import (
	"strings"
	"testing"

	"github.com/madushakv/owrt-tui/internal/health"
	"github.com/madushakv/owrt-tui/internal/metrics"
	"github.com/madushakv/owrt-tui/internal/uci"
)

func TestCellularScreenLines(t *testing.T) {
	cfgs, err := uci.ParseExport(`package network

config interface 'wwan'
	option proto 'ncm'
	option device 'usb0'
	option metric '500'

package firewall

config zone
	option name 'wan'
	list network 'wwan'
`)
	if err != nil {
		t.Fatal(err)
	}
	c := &cellularScreen{
		cfgs: cfgs,
		live: []metrics.Iface{{Name: "wwan", Proto: "ncm", Device: "usb0", Up: true, Addrs: []string{"10.0.0.2"}, Uptime: 3600}},
		facts: health.Facts{
			WanIP: "10.0.0.2", UpDev: "usb0", UpBytes: 3 << 30,
			LTE: &health.LTE{RSRP: -100, HasRSRP: true, SNR: 12, HasSNR: true, Tech: "lte", Operator: "ExampleNet"},
		},
	}
	out := plain(c.View(100, 20))
	for _, want := range []string{"wwan", "ncm", "usb0", "10.0.0.2", "3 GB", "ExampleNet", "LTE", "RSRP -100 dBm", "good"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cellular screen missing %q:\n%s", want, out)
		}
	}
}
