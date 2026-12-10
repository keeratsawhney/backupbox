package wifi

import (
	"encoding/binary"
	"net"
	"os"
	"strings"
	"time"
)

// HotspotAction is what the controller should do next.
type HotspotAction int

const (
	Nothing HotspotAction = iota
	Start
	Stop
)

// HotspotInput is the observed network situation.
type HotspotInput struct {
	Mode          string // auto | off | on  (settings)
	WifiConnected bool   // joined a Wi-Fi network
	EthernetUp    bool   // wired link has carrier
	HotspotActive bool
	SinceChange   time.Duration // how long this situation has persisted
	ClientsSeen   bool          // someone is connected to the hotspot
}

// Grace is how long "auto" waits at boot for a known network before opening
// the setup hotspot.
const Grace = 40 * time.Second

// Decide is the hotspot state machine (pure, unit-tested).
//
//	off:  never run the hotspot
//	on:   always run it
//	auto: run it only as a fallback — when neither Wi-Fi nor Ethernet gives a
//	      network after Grace — and stop it when a network appears and nobody
//	      is using the hotspot.
func Decide(in HotspotInput) HotspotAction {
	switch in.Mode {
	case "off":
		if in.HotspotActive {
			return Stop
		}
	case "on":
		if !in.HotspotActive {
			return Start
		}
	default: // auto
		online := in.WifiConnected || in.EthernetUp
		if !in.HotspotActive && !online && in.SinceChange >= Grace {
			return Start
		}
		if in.HotspotActive && online && !in.ClientsSeen && in.SinceChange >= 10*time.Second {
			return Stop
		}
	}
	return Nothing
}

// EthernetUp reports carrier on the given interface.
func EthernetUp(iface string) bool {
	b, err := os.ReadFile("/sys/class/net/" + iface + "/carrier")
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

// CaptiveDNS answers every A query with ip so that phones that join the
// hotspot are sent to the setup page. Only used while the hotspot is on.
type CaptiveDNS struct {
	conn net.PacketConn
	IP   net.IP
}

// ListenCaptiveDNS starts the responder on addr (e.g. "192.168.50.1:53").
func ListenCaptiveDNS(addr string, ip net.IP) (*CaptiveDNS, error) {
	c, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return nil, err
	}
	d := &CaptiveDNS{conn: c, IP: ip.To4()}
	go d.serve()
	return d, nil
}

func (d *CaptiveDNS) Addr() net.Addr { return d.conn.LocalAddr() }
func (d *CaptiveDNS) Close() error   { return d.conn.Close() }

func (d *CaptiveDNS) serve() {
	buf := make([]byte, 1500)
	for {
		n, from, err := d.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if resp := BuildDNSReply(buf[:n], d.IP); resp != nil {
			d.conn.WriteTo(resp, from)
		}
	}
}

// BuildDNSReply answers a standard query: A -> ip, everything else -> empty
// NOERROR. Returns nil for malformed packets.
func BuildDNSReply(q []byte, ip net.IP) []byte {
	if len(q) < 12 || q[2]&0x80 != 0 || binary.BigEndian.Uint16(q[4:6]) != 1 {
		return nil
	}
	i := 12
	for i < len(q) && q[i] != 0 {
		l := int(q[i])
		if l&0xC0 != 0 {
			return nil
		}
		i += l + 1
	}
	if i+5 > len(q) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(q[i+1 : i+3])
	end := i + 5
	r := make([]byte, 0, end+16)
	r = append(r, q[:end]...)
	r[2] = 0x80 | (q[2] & 0x01) // QR, keep RD
	r[3] = 0x80                 // RA, RCODE 0
	r[6], r[7], r[8], r[9], r[10], r[11] = 0, 0, 0, 0, 0, 0
	if qtype == 1 && ip != nil {
		r[7] = 1
		r = append(r, 0xC0, 0x0C, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4)
		r = append(r, ip.To4()...)
	}
	return r
}
