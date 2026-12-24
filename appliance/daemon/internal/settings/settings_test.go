package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsAndPersist(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	s := Open(p)
	g := s.Get()
	if g.Language != "en" || g.ScreenOffMin != 5 || g.AfterBackup != "stay" || g.IdleOffMin != 0 || g.SSHEnabled || !g.HotspotFallback {
		t.Fatalf("%+v", g)
	}
	called := 0
	s.Subscribe(func(Settings) { called++ })
	if err := s.Update(func(x *Settings) { x.Language = "de"; x.AfterBackup = "off"; x.IdleOffMin = 60 }); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatal("subscriber")
	}
	g2 := Open(p).Get()
	if g2.Language != "de" || g2.AfterBackup != "off" || g2.IdleOffMin != 60 {
		t.Fatalf("%+v", g2)
	}
}

func TestValidation(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "s.json"))
	for name, fn := range map[string]func(*Settings){
		"name":     func(x *Settings) { x.BoxName = "  " },
		"longname": func(x *Settings) { x.BoxName = "a name that is much too long" },
		"logo":     func(x *Settings) { x.Logo = "x" },
		"theme":    func(x *Settings) { x.Theme = "pink" },
		"lang":     func(x *Settings) { x.Language = "xx" },
		"bright":   func(x *Settings) { x.BrightnessPct = 2 },
		"screen":   func(x *Settings) { x.ScreenOffMin = 3 },
		"after":    func(x *Settings) { x.AfterBackup = "explode" },
		"idle":     func(x *Settings) { x.IdleOffMin = 7 },
		"transfer": func(x *Settings) { x.AfterTransfer = "x" },
	} {
		if err := s.Update(fn); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if s.Get().Language != "en" {
		t.Fatal("a rejected update changed the settings")
	}
}

func TestDamagedFileFallsBackToDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte("{broken"), 0o644)
	if Open(p).Get().Language != "en" {
		t.Fatal("defaults expected")
	}
}
