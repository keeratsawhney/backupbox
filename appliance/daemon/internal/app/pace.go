package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// pace limits the clock of the processor. Work (backup, copy, file transfer, drive tasks) always gets the full clock.
// While somebody only looks around, 1.8 GHz are enough on battery: the last steps up to 2.4 GHz need a higher voltage.
// When the box is hot although nothing big runs, it goes down to 1.5 GHz until it has cooled down. The fan and the
// firmware's own protection work as before, whatever happens here.
type pace struct {
	sys string
	max int // kHz, what the processor can do
	now int
	hot bool
}

const (
	paceBattery = 1800000
	paceHot     = 1500000
	hotOn       = 68.0
	hotOff      = 60.0
)

func (p *pace) file(n string) string {
	return filepath.Join(p.sys, "devices/system/cpu/cpu0/cpufreq", n)
}

// Set is called every second and returns a line for the log when the heat changes something.
func (p *pace) Set(working, onBattery bool, temp float64) string {
	if p.max == 0 {
		if p.max, _ = strconv.Atoi(read1(p.file("cpuinfo_max_freq"))); p.max == 0 {
			p.max = -1 // no such control here
		}
		p.now, _ = strconv.Atoi(read1(p.file("scaling_max_freq")))
	}
	if p.max < 0 {
		return ""
	}
	line := ""
	if !p.hot && temp >= hotOn {
		p.hot = true
		line = fmt.Sprintf("processor: %.0f C, slower until it is cooler (not while copying)", temp)
	} else if p.hot && temp <= hotOff {
		p.hot = false
		line = fmt.Sprintf("processor: %.0f C, normal speed again", temp)
	}
	want := p.max
	switch {
	case working:
	case p.hot:
		want = min(want, paceHot)
	case onBattery:
		want = min(want, paceBattery)
	}
	if want != p.now && os.WriteFile(p.file("scaling_max_freq"), []byte(strconv.Itoa(want)), 0o644) == nil {
		p.now = want
	}
	return line
}

// noteStart tells in the log when the box was not switched off properly before: a cut in power, a freeze or a crash.
// The number is what the hardware says about its last reset, where the Pi passes it on.
func (a *App) noteStart() {
	f := a.runningFile()
	if _, err := os.Stat(f); err == nil {
		why := ""
		if b, err := os.ReadFile(filepath.Join(a.Cfg.ProcRoot, "device-tree/chosen/bootloader/rsts")); err == nil && len(b) == 4 {
			why = fmt.Sprintf(" (reset register %x)", b)
		}
		a.Log.Printf("the last run ended without switching off: power cut, freeze or crash%s", why)
	}
	_ = os.WriteFile(f, []byte(a.Cfg.Version+"\n"), 0o600)
	if b, err := os.ReadFile(filepath.Join(a.Cfg.ProcRoot, "version")); err == nil {
		a.Log.Printf("kernel: %s", strings.TrimSpace(string(b)))
	}
}

func (a *App) runningFile() string { return filepath.Join(a.Cfg.DataDir, "running") }
