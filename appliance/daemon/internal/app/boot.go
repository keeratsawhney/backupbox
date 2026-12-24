package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"bbxd/internal/splash"
	"bbxd/internal/sysinfo"
)

// keepBootLogo keeps the first picture of the next start ready on the disk, so that it can be shown before any program
// is loaded. It is drawn again when the name, the logo or the screen changed.
func (a *App) keepBootLogo() {
	s := a.Settings.Get()
	look := splash.Look{Name: s.BoxName, Logo: s.Logo}
	if look == a.bootLook {
		return
	}
	if _, err := splash.Save(filepath.Join(a.Cfg.DataDir, "boot-logo.raw"), filepath.Join(a.Cfg.SysRoot, "class/graphics/fb0"), look, "Starting", 5); err == nil {
		a.bootLook = look
	}
}

// hasScreen: a screen is connected.
func (a *App) hasScreen() bool {
	fs, _ := filepath.Glob(filepath.Join(a.Cfg.SysRoot, "class/drm/card*-*/status"))
	for _, f := range fs {
		if b, err := os.ReadFile(f); err == nil && strings.TrimSpace(string(b)) == "connected" {
			return true
		}
	}
	return false
}

// ScreenOpened is called when the page on the box's own screen is there. The first time it logs how long the start took.
func (a *App) ScreenOpened() {
	if a.screenUp.Swap(true) || !a.Cfg.RealPower {
		return
	}
	up := a.Sys.Uptime().Seconds()
	before := sysinfo.SincePower() - up // what the Pi itself needs before the system starts
	if before < 0 || before > 120 {
		before = 0
	}
	logo := "not shown"
	if b, err := os.ReadFile("/run/bbx/logo-at"); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
			logo = strconv.FormatFloat(before+v, 'f', 1, 64) + " s"
		}
	}
	a.Log.Printf("start, counted from power on: system %.1f s, logo %s, app %.1f s", before, logo, before+up)
}
