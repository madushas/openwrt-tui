package wg

import "testing"

func TestParseDump(t *testing.T) {
	out := "wg0\tPRIVATEKEY\tSERVERPUB\t51820\toff\n" +
		"wg0\tPEERPUB\t(none)\t198.51.100.10:51820\t10.9.0.2/32\t1700000000\t1234\t5678\toff\n" +
		"wg1\tPRIVATEKEY2\tSERVERPUB2\t0\toff\n" +
		"wg1\tPEERPUB2\tPSK\t(none)\t0.0.0.0/0,::/0\t0\t0\t0\t25\n" +
		"broken line\n"
	got := ParseDump(out)
	if len(got) != 2 {
		t.Fatalf("got %d interfaces: %+v", len(got), got)
	}
	if got[0].Name != "wg0" || got[0].ListenPort != "51820" || len(got[0].Peers) != 1 {
		t.Fatalf("wg0: %+v", got[0])
	}
	p := got[0].Peers[0]
	if p.PublicKey != "PEERPUB" || p.HasPreshared || p.Endpoint != "198.51.100.10:51820" || len(p.AllowedIPs) != 1 || p.LastHandshake != 1700000000 || p.RxBytes != 1234 || p.TxBytes != 5678 {
		t.Fatalf("peer: %+v", p)
	}
	p2 := got[1].Peers[0]
	if !p2.HasPreshared || p2.Endpoint != "" || len(p2.AllowedIPs) != 2 || p2.Keepalive != "25" {
		t.Fatalf("peer2: %+v", p2)
	}
}

func TestParseDumpNoneAllowedIPs(t *testing.T) {
	out := "wg0\tPK\tPUB\t51820\toff\nwg0\tPEER\t(none)\t(none)\t(none)\t0\t0\t0\toff\n"
	got := ParseDump(out)
	if len(got) != 1 || len(got[0].Peers) != 1 {
		t.Fatalf("%+v", got)
	}
	if p := got[0].Peers[0]; len(p.AllowedIPs) != 0 || p.Endpoint != "" {
		t.Fatalf("%+v", p)
	}
}
