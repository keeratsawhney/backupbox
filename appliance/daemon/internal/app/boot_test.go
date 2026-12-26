package app

import (
	"os"
	"path/filepath"
	"testing"

	"bbxd/internal/settings"
)

func TestBootLogoIsKeptReady(t *testing.T) {
	e := newEnv(t)
	e.a.Cfg.SysRoot = t.TempDir()
	fb := filepath.Join(e.a.Cfg.SysRoot, "class/graphics/fb0")
	_ = os.MkdirAll(fb, 0o755)
	for n, v := range map[string]string{"virtual_size": "800,480", "bits_per_pixel": "32", "stride": "3200"} {
		_ = os.WriteFile(filepath.Join(fb, n), []byte(v+"\n"), 0o644)
	}
	f := filepath.Join(e.a.Cfg.DataDir, "boot-logo.raw")
	e.a.keepBootLogo()
	one, err := os.ReadFile(f)
	if err != nil || len(one) != 3200*480 {
		t.Fatalf("%d bytes, %v", len(one), err)
	}
	if err := e.a.Settings.Update(func(s *settings.Settings) { s.Logo, s.BoxName = "none", "Studio" }); err != nil {
		t.Fatal(err)
	}
	e.a.keepBootLogo()
	if two, _ := os.ReadFile(f); string(two) == string(one) {
		t.Fatal("the picture did not follow the settings")
	}
}

func TestScreenIsNoticed(t *testing.T) {
	a := &App{}
	a.Cfg.SysRoot = t.TempDir()
	if a.hasScreen() {
		t.Fatal("no screen here")
	}
	d := filepath.Join(a.Cfg.SysRoot, "class/drm/card1-DSI-1")
	_ = os.MkdirAll(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "status"), []byte("connected\n"), 0o644)
	if !a.hasScreen() {
		t.Fatal("the screen is not seen")
	}
}

func TestBootChipIsOnlyReadInParts(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "bus/nvmem/devices/rmem0")
	_ = os.MkdirAll(filepath.Join(p, "of_node"), 0o755)
	_ = os.WriteFile(filepath.Join(p, "of_node/compatible"), []byte("raspberrypi,bootloader-config\x00nvmem-rmem\x00"), 0o644)
	_ = os.WriteFile(filepath.Join(p, "nvmem"), []byte("[all]\nBOOT_UART=1\nBOOT_ORDER=0xf461\nSECRET=x\n\x00\x00"), 0o644)
	if got := bootChip(d); got != "BOOT_UART=1, BOOT_ORDER=0xf461" {
		t.Fatal(got)
	}
	if bootChip(t.TempDir()) != "" {
		t.Fatal("none")
	}
}
