package power

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"backupbox.local/appliance/daemon/internal/settings"
)

type fakeBL struct{ levels []int }

func (f *fakeBL) Set(p int) error { f.levels = append(f.levels, p); return nil }

func TestDimSleepWake(t *testing.T) {
	bl := &fakeBL{}
	cfg := settings.Screen{Brightness: 80, DimAfterSec: 30, SleepAfterSec: 90, DimLevel: 10}
	s := NewScreen(bl, func() settings.Screen { return cfg }, nil)
	now := time.Unix(1000, 0)
	s.now = func() time.Time { return now }
	s.last = now

	now = now.Add(29 * time.Second)
	s.Tick()
	if s.State() != ScreenOn {
		t.Fatal("too early")
	}
	now = now.Add(2 * time.Second)
	s.Tick()
	if s.State() != ScreenDim {
		t.Fatalf("state %s", s.State())
	}
	now = now.Add(60 * time.Second)
	s.Tick()
	if s.State() != ScreenOff {
		t.Fatalf("state %s", s.State())
	}
	if prev := s.Activity(); prev != ScreenOff {
		t.Fatalf("Activity must report the state before waking (so the UI swallows the first touch): %s", prev)
	}
	if s.State() != ScreenOn {
		t.Fatal("touch must wake")
	}
	want := []int{80, 10, 0, 80}
	if len(bl.levels) != len(want) {
		t.Fatalf("levels %v", bl.levels)
	}
	for i := range want {
		if bl.levels[i] != want[i] {
			t.Fatalf("levels %v want %v", bl.levels, want)
		}
	}
}

func TestNeverSleepWhenDisabled(t *testing.T) {
	cfg := settings.Screen{Brightness: 80}
	s := NewScreen(nil, func() settings.Screen { return cfg }, nil)
	now := time.Unix(0, 0)
	s.now = func() time.Time { return now }
	s.last = now
	now = now.Add(24 * time.Hour)
	s.Tick()
	if s.State() != ScreenOn {
		t.Fatal("0 means never")
	}
}

func TestSysfsBacklight(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "max_brightness"), []byte("31\n"), 0o644)
	b := &Sysfs{Dir: d}
	if err := b.Set(50); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(d, "brightness"))
	if string(got) != "15" {
		t.Fatalf("brightness %q", got)
	}
	b.Set(0)
	bp, _ := os.ReadFile(filepath.Join(d, "bl_power"))
	if string(bp) != "4" {
		t.Fatalf("bl_power %q", bp)
	}
}
