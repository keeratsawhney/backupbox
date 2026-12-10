package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsAndPersistence(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c", "settings.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().Wifi.Hotspot != "auto" || !s.Get().Backup.WriteCardID {
		t.Fatalf("defaults %+v", s.Get())
	}
	called := 0
	s.OnChange(func(Settings) { called++ })
	if _, err := s.Update(func(x *Settings) { x.Screen.Brightness = 55; x.Power.OffAfterBackup = true }); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(p)
	if s2.Get().Screen.Brightness != 55 || !s2.Get().Power.OffAfterBackup || called != 1 {
		t.Fatalf("not persisted: %+v called=%d", s2.Get(), called)
	}
}

func TestValidation(t *testing.T) {
	s := Defaults()
	s.Screen.Brightness = 3
	s.Screen.DimAfterSec = 100
	s.Screen.SleepAfterSec = 50
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.Screen.Brightness != 10 || s.Screen.SleepAfterSec != 100 {
		t.Fatalf("not normalised: %+v", s.Screen)
	}
	s.Wifi.Hotspot = "banana"
	if s.Validate() == nil {
		t.Fatal("bad hotspot mode accepted")
	}
}

func TestCorruptFileFallsBackToDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte("{{{"), 0o644)
	s, err := Open(p)
	if err != nil || s.Get().Screen.Brightness != 80 {
		t.Fatalf("expected defaults, got %v %+v", err, s.Get())
	}
}
