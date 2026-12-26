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

// ScreenIsUp: the page on the box's own screen has been open since the start.
func (a *App) ScreenIsUp() bool { return a.screenUp.Load() }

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
	// The processor's counter only starts when the Pi's own start program has done part of its work: on the real box it said
	// 0.2 s where seconds had gone by. So this is not the time from power on.
	a.Log.Printf("start, without the seconds the Pi itself needs first: system %.1f s, logo %s, app %.1f s", before, logo, before+up)
	if c := bootChip(a.Cfg.SysRoot); c != "" {
		a.Log.Printf("start chip of the Pi: %s", c)
	}
}

// bootChip reads the settings of the Pi's start chip that decide how long it searches for a system. It only reads.
func bootChip(sys string) string {
	fs, _ := filepath.Glob(filepath.Join(sys, "bus/nvmem/devices/*/nvmem"))
	for _, f := range fs {
		if !strings.Contains(read1(filepath.Join(filepath.Dir(f), "of_node/compatible")), "bootloader-config") && !strings.Contains(read1(filepath.Join(filepath.Dir(f), "device/of_node/compatible")), "bootloader-config") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var out []string
		for _, l := range strings.Split(strings.Trim(string(b), "\x00"), "\n") {
			l = strings.TrimSpace(l)
			switch k, _, _ := strings.Cut(l, "="); k { // the rest is nobody's business in a log
			case "BOOT_ORDER", "BOOT_UART", "PCIE_PROBE", "NET_INSTALL_AT_POWER_ON", "HDMI_DELAY", "POWER_OFF_ON_HALT", "SD_BOOT_MAX_RETRIES", "USB_MSD_PWR_OFF_TIME":
				out = append(out, l)
			}
		}
		return strings.Join(out, ", ")
	}
	return ""
}
