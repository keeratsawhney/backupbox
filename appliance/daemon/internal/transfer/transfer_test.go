package transfer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProcNetDev(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dev")
	os.WriteFile(p, []byte(`Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo:  1000 10 0 0 0 0 0 0  1000 10 0 0 0 0 0 0
  eth0: 123456789 100 0 0 0 0 0 0 987654 50 0 0 0 0 0 0
`), 0o644)
	rx, tx, err := ProcNetDev(p)("eth0")
	if err != nil || rx != 123456789 || tx != 987654 {
		t.Fatal(rx, tx, err)
	}
	if _, _, err := ProcNetDev(p)("wlan0"); err == nil {
		t.Fatal("missing interface must be an error")
	}
}

func TestMeterSpeedDirectionAndHold(t *testing.T) {
	var rx, tx uint64
	m := NewMeter("eth0", func(string) (uint64, uint64, error) { return rx, tx, nil })
	m.Alpha = 1 // no smoothing: easy numbers
	t0 := time.Unix(1000, 0)
	m.Sample(t0)
	// a computer copies to the box at 85 MB/s
	for i := 1; i <= 10; i++ {
		rx += 85_000_000
		tx += 100_000
		m.Sample(t0.Add(time.Duration(i) * time.Second))
	}
	var info Info
	m.Fill(&info)
	if !info.Active || info.Direction != "to" || info.MBps != 85 || info.RxMBps != 85 {
		t.Fatalf("%+v", info)
	}
	// idle chatter below the threshold ends the transfer after the hold-over, not at once
	m.Sample(t0.Add(11 * time.Second))
	if !m.Active() {
		t.Fatal("must hold over a short gap between files")
	}
	for i := 12; i < 20; i++ {
		m.Sample(t0.Add(time.Duration(i) * time.Second))
	}
	if m.Active() {
		t.Fatal("should be idle now")
	}
	if !m.TakeFinished() || m.TakeFinished() {
		t.Fatal("finished must be reported exactly once")
	}
	m.Fill(&info)
	if info.Active || info.MBps != 0 {
		t.Fatalf("%+v", info)
	}
}

func TestSmallChatterIsNoTransferAndNoFinishedEvent(t *testing.T) {
	var rx uint64
	m := NewMeter("eth0", func(string) (uint64, uint64, error) { return rx, 0, nil })
	t0 := time.Unix(0, 0)
	for i := 0; i < 60; i++ {
		rx += 20_000 // 20 kB/s: ARP, mDNS, SMB keep-alive
		m.Sample(t0.Add(time.Duration(i) * time.Second))
	}
	if m.Active() || m.TakeFinished() {
		t.Fatal("background chatter is not a transfer")
	}
}

func TestShortTransferBetweenAsksIsStillSeen(t *testing.T) {
	// the old box only measured when the screen asked; a 3 s copy between two asks was missed
	var rx uint64
	m := NewMeter("eth0", func(string) (uint64, uint64, error) { return rx, 0, nil })
	m.Alpha = 1
	t0 := time.Unix(0, 0)
	m.Sample(t0)
	for i := 1; i <= 3; i++ {
		rx += 100_000_000
		m.Sample(t0.Add(time.Duration(i) * time.Second))
	}
	for i := 4; i < 15; i++ {
		m.Sample(t0.Add(time.Duration(i) * time.Second))
	}
	if !m.TakeFinished() {
		t.Fatal("transfer not noticed")
	}
}

func TestLink(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "eth0"), 0o755)
	os.WriteFile(filepath.Join(d, "eth0/carrier"), []byte("1\n"), 0o644)
	os.WriteFile(filepath.Join(d, "eth0/speed"), []byte("1000\n"), 0o644)
	if up, s := Link(d, "eth0"); !up || s != 1000 {
		t.Fatal(up, s)
	}
	os.WriteFile(filepath.Join(d, "eth0/carrier"), []byte("0\n"), 0o644)
	if up, _ := Link(d, "eth0"); up {
		t.Fatal("no cable")
	}
}

func TestSambaConfHasNoPasswordNoGuestAndOldTuning(t *testing.T) {
	c := SambaConf("bbx", "/run/media", "bbx-ab12", "eth0", false)
	if strings.Contains(c, "fruit") || !strings.Contains(SambaConf("bbx", "/m", "b", "eth0", true), "vfs objects = fruit") {
		t.Error("the Mac mode")
	}
	for _, must := range []string{"server min protocol = SMB2_10", "use sendfile = yes", "aio read size = 1", "ea support = no", "store dos attributes = no", "server multi channel support = no", "map to guest = Never", "valid users = bbx", "path = /run/media", "interfaces = lo eth0", "bind interfaces only = yes"} {
		if !strings.Contains(c, must) {
			t.Errorf("missing %q", must)
		}
	}
	if strings.Contains(strings.ToLower(c), "guest ok = yes") || strings.Contains(c, "password") && !strings.Contains(c, "passdb") {
		t.Error("no guest access, no password in the file")
	}
}

func TestShareStrings(t *testing.T) {
	var i Info
	i.SetShare("bbx-ab12", "192.168.1.20", "bbx")
	if i.Share != `\\192.168.1.20\media` || i.SMBURL != "smb://192.168.1.20/media" || i.User != "bbx" {
		t.Fatalf("%+v", i)
	}
}

func TestResultOfATransfer(t *testing.T) {
	var tx uint64
	m := NewMeter("eth0", func(string) (uint64, uint64, error) { return 0, tx, nil })
	now := time.Unix(1000, 0)
	// MB in each second: a partial first one, steady, one dip, then the end
	for _, mb := range []uint64{0, 40, 110, 116, 60, 110, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0} {
		tx += mb * 1e6
		now = now.Add(time.Second)
		m.Sample(now)
	}
	r := m.Last()
	if !m.TakeFinished() || r.Direction != "from" || r.Bytes != 436e6 || r.Seconds != 5 || r.Fastest != 116e6 || r.Slowest != 60e6 {
		t.Fatalf("%+v", r)
	}
}
