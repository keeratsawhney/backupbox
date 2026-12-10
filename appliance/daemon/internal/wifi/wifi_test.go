package wifi

import (
	"net"
	"testing"
	"time"
)

const sample = "\x1b[0m                               Available networks\n" +
	"--------------------------------------------------------------------------------\n" +
	"    Network name                      Security            Signal\n" +
	"--------------------------------------------------------------------------------\n" +
	"\x1b[1;90m  > \x1b[0mStudio 5G                          psk                 ****\n" +
	"    Cafe Guest                        open                **\n" +
	"    Neighbour                         psk                 *\n"

func TestParseNetworks(t *testing.T) {
	n := ParseNetworks(sample)
	if len(n) != 3 {
		t.Fatalf("%+v", n)
	}
	if n[0].SSID != "Studio 5G" || !n[0].Connected || n[0].Signal != 4 || n[0].Security != "psk" {
		t.Fatalf("%+v", n[0])
	}
	if n[1].SSID != "Cafe Guest" || n[1].Security != "open" || n[1].Signal != 2 || n[1].Connected {
		t.Fatalf("%+v", n[1])
	}
}

func TestHotspotDecide(t *testing.T) {
	cases := []struct {
		name string
		in   HotspotInput
		want HotspotAction
	}{
		{"auto: offline but still in grace", HotspotInput{Mode: "auto", SinceChange: 10 * time.Second}, Nothing},
		{"auto: offline past grace -> start", HotspotInput{Mode: "auto", SinceChange: 41 * time.Second}, Start},
		{"auto: ethernet up -> no hotspot", HotspotInput{Mode: "auto", EthernetUp: true, SinceChange: time.Hour}, Nothing},
		{"auto: wifi joined -> no hotspot", HotspotInput{Mode: "auto", WifiConnected: true, SinceChange: time.Hour}, Nothing},
		{"auto: network back, hotspot idle -> stop", HotspotInput{Mode: "auto", EthernetUp: true, HotspotActive: true, SinceChange: 20 * time.Second}, Stop},
		{"auto: network back but phone connected -> keep", HotspotInput{Mode: "auto", EthernetUp: true, HotspotActive: true, ClientsSeen: true, SinceChange: time.Hour}, Nothing},
		{"on: start", HotspotInput{Mode: "on"}, Start},
		{"on: running", HotspotInput{Mode: "on", HotspotActive: true}, Nothing},
		{"off: stop if running", HotspotInput{Mode: "off", HotspotActive: true}, Stop},
		{"off: never start", HotspotInput{Mode: "off", SinceChange: time.Hour}, Nothing},
	}
	for _, c := range cases {
		if got := Decide(c.in); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func query(name string, qtype byte) []byte {
	q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range splitLabels(name) {
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	return append(q, 0, 0, qtype, 0, 1)
}

func splitLabels(n string) []string {
	var out []string
	cur := ""
	for _, c := range n {
		if c == '.' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(c)
		}
	}
	return append(out, cur)
}

func TestCaptiveDNSOverUDP(t *testing.T) {
	d, err := ListenCaptiveDNS("127.0.0.1:0", net.ParseIP("192.168.50.1"))
	if err != nil {
		t.Skip("cannot listen on udp:", err)
	}
	defer d.Close()
	c, _ := net.Dial("udp", d.Addr().String())
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	c.Write(query("connectivitycheck.gstatic.com", 1))
	buf := make([]byte, 512)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	r := buf[:n]
	if r[0] != 0x12 || r[1] != 0x34 || r[2]&0x80 == 0 || r[7] != 1 {
		t.Fatalf("bad header % x", r[:12])
	}
	if got := net.IP(r[n-4:]); !got.Equal(net.ParseIP("192.168.50.1")) {
		t.Fatalf("answer %v", got)
	}
	// AAAA gets an empty NOERROR answer so clients fall back to IPv4 quickly
	c.Write(query("example.com", 28))
	n, _ = c.Read(buf)
	if buf[7] != 0 || buf[3]&0x0f != 0 || n < 12 {
		t.Fatal("AAAA must be empty NOERROR")
	}
	if BuildDNSReply([]byte{1, 2, 3}, nil) != nil {
		t.Fatal("garbage must be dropped")
	}
}
