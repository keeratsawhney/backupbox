package clock

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGetAndSuspect(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)
	s := Get(now, "Asia/Kolkata", true, false)
	if s.Offset != 19800 || s.Suspect || s.Now.Hour() != 0 {
		t.Fatalf("%+v", s)
	}
	if !Get(now, "UTC", false, false).Suspect {
		t.Fatal("not synchronised and never set: suspect")
	}
	if Get(now, "UTC", false, true).Suspect {
		t.Fatal("set by hand: trusted")
	}
	if !Get(time.Date(1970, 1, 2, 0, 0, 0, 0, time.UTC), "UTC", true, false).Suspect {
		t.Fatal("1970 is never right")
	}
	if Get(now, "Not/AZone", true, false).Timezone != "UTC" {
		t.Fatal("bad zone falls back")
	}
}

func TestSetter(t *testing.T) {
	var set time.Time
	rtc := 0
	zones := t.TempDir()
	os.MkdirAll(filepath.Join(zones, "Europe"), 0o755)
	os.WriteFile(filepath.Join(zones, "Europe/Berlin"), nil, 0o644)
	link := filepath.Join(t.TempDir(), "localtime")
	s := &Setter{Settimeofday: func(x time.Time) error { set = x; return nil }, WriteRTC: func() error { rtc++; return nil }, LocaltimeTo: link, ZoneDir: zones}
	want := time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)
	if err := s.SetTime(want); err != nil || !set.Equal(want) || rtc != 1 {
		t.Fatal(err, set, rtc)
	}
	if err := s.SetTimezone("Europe/Berlin"); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(link); to != filepath.Join(zones, "Europe/Berlin") {
		t.Fatal(to)
	}
	if s.SetTimezone("../../etc/passwd") == nil {
		t.Fatal("bad zone accepted")
	}
}
