package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bbxd/internal/wifi"
)

type fakeRadio struct{ log []string }

func (r *fakeRadio) RadioOff()                         { r.log = append(r.log, "off") }
func (r *fakeRadio) RadioOn()                          { r.log = append(r.log, "on") }
func (r *fakeRadio) StartHotspot(string, string) error { r.log = append(r.log, "own"); return nil }
func (r *fakeRadio) StopHotspot() error                { r.log = append(r.log, "own off"); return nil }
func (r *fakeRadio) Renew()                            { r.log = append(r.log, "address") }
func (r *fakeRadio) Settle() time.Duration             { return time.Millisecond }

func TestWifiComesBackAfterFileTransfer(t *testing.T) {
	e := newEnv(t)
	joined := true
	e.a.Wifi = &wifi.WPA{Pause: time.Millisecond, Run: func(a ...string) (string, error) {
		switch {
		case a[0] == "list_networks":
			return "h\n0\tHome\tany\t[CURRENT]\n", nil
		case a[0] == "status" && joined:
			return "id=0\nssid=Home\nwpa_state=COMPLETED\nip_address=10.0.0.5\n", nil
		}
		return "OK\n", nil
	}}
	r := &fakeRadio{}
	e.a.Radio = r
	now := time.Now()
	cable := func(on bool) { e.a.mu.Lock(); e.a.transferNow.Link = on; e.a.mu.Unlock() }
	step := func(want string) {
		t.Helper()
		r.log = nil
		for i := 0; i < 3; i++ {
			now = now.Add(time.Second)
			e.a.WifiTick(now, r)
		}
		if got := strings.Join(r.log, ","); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	step("address")
	cable(true)
	joined = false
	step("off") // once, not every second
	if n := e.a.WifiNow(); !n.Off || !n.Cable {
		t.Fatalf("%+v", n)
	}
	cable(false)
	if !e.a.WifiSoon(now) {
		t.Fatal("must look at once")
	}
	step("on")
	joined = true
	step("address") // the routes went with the radio
	// Connect beside a cable switches the radio on and it stays on
	cable(true)
	step("off")
	r.log = nil
	if err := e.a.JoinWifi("Home", ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.log, ","); got != "on,address" {
		t.Fatal(got)
	}
	step("")
	// by hand
	e.a.SetWifi(false)
	if n := e.a.WifiNow(); !n.Off || n.Cable {
		t.Fatalf("%+v", n)
	}
	cable(false)
	step("")
	e.a.SetWifi(true)
	if e.a.WifiNow().Off {
		t.Fatal("not on")
	}
}

func TestMessageAfterTheUpdate(t *testing.T) {
	a := newEnv(t).a
	start := func(v string) UpdateNote { // a restart into version v
		a.Cfg.Version, a.updNote = v, UpdateNote{}
		a.noteVersion()
		return a.updateNote()
	}
	if n := start("2026.12.7"); n.Updated || n.Back {
		t.Fatalf("first start: %+v", n)
	}
	if n := start("2026.12.8"); !n.Updated || n.Other != "2026.12.7" {
		t.Fatalf("%+v", n)
	}
	if n := start("2026.12.8"); !n.Updated {
		t.Fatal("nobody has read it yet")
	}
	a.UpdateSeen(true)
	if n := start("2026.12.8"); n.Updated || n.Back {
		t.Fatalf("read: %+v", n)
	}
	// the next version starts but does not stay
	start("2026.12.9")
	if n := start("2026.12.8"); !n.Back || n.Updated || n.Other != "2026.12.9" {
		t.Fatalf("%+v", n)
	}
	a.UpdateSeen(true)
	// it never came as far as this program
	a.updNote.Latest = "2026.12.9"
	a.MarkUpdateInstalled()
	if err := a.PowerAction("reboot"); err != nil {
		t.Fatal(err)
	}
	if n := start("2026.12.8"); !n.Back || n.Other != "2026.12.9" {
		t.Fatalf("%+v", n)
	}
}

func TestClockKeptThroughARestart(t *testing.T) {
	a := newEnv(t).a
	now := time.Now()
	a.Now = func() time.Time { return now }
	rtc := func(at time.Time) {
		d := filepath.Join(a.Cfg.SysRoot, "class/rtc/rtc0")
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "since_epoch"), []byte(fmt.Sprintln(at.Unix())), 0o644)
		a.clockKept.Store(false)
		a.trustClock()
	}
	rtc(now)
	if a.clockKept.Load() {
		t.Fatal("never known to be right")
	}
	a.clockManual = true
	a.rememberClock()
	now = now.Add(time.Hour)
	if rtc(now); !a.clockKept.Load() {
		t.Fatal("kept, but not trusted")
	}
	if rtc(time.Unix(40, 0)); a.clockKept.Load() {
		t.Fatal("lost its power, but trusted")
	}
}

// The first start after an update, the way the box really starts.
func TestFirstStartAfterAnUpdate(t *testing.T) {
	a := newEnv(t).a
	os.WriteFile(filepath.Join(a.Cfg.DataDir, "last-version"), []byte("2026.1.1"), 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	got := make(chan bool)
	go func() {
		for !a.Status().Update.Updated {
			time.Sleep(10 * time.Millisecond)
		}
		close(got)
	}()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the program hangs, or says nothing about the update")
	}
}

// The clock with the battery is the second one: the system started in 1970 and is set from it.
func TestTheClockWithABatteryIsUsed(t *testing.T) {
	a := newEnv(t).a
	right := time.Now()
	now := right
	a.Now = func() time.Time { return now }
	a.clockManual = true
	a.rememberClock()
	a.clockManual = false
	put := func(n string, at time.Time) {
		d := filepath.Join(a.Cfg.SysRoot, "class/rtc", n)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "since_epoch"), []byte(fmt.Sprintln(at.Unix())), 0o644)
	}
	later := right.Add(8 * time.Hour)
	now = time.Unix(5, 0)
	put("rtc0", now)
	var set time.Time
	a.setSystem = func(v time.Time) error { set, now = v, v; return nil }
	a.trustClock()
	if a.clockKept.Load() || set.Unix() != right.Unix() {
		t.Fatal("no clock kept the time: it must go on from the last right time, but not count as right", set)
	}
	now = time.Unix(5, 0)
	put("rtc1", later)
	if a.trustClock(); !a.clockKept.Load() || set.Unix() != later.Unix() {
		t.Fatal(set)
	}
	// one that never was set right does not count
	a.clockKept.Store(false)
	now = time.Unix(5, 0)
	put("rtc1", right.AddDate(-1, 0, 0))
	if a.trustClock(); a.clockKept.Load() {
		t.Fatal("a year behind")
	}
}
