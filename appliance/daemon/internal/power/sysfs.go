package power

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Sys does the hardware side: backlight and light sleep through sysfs. Roots are movable for tests.
type Sys struct {
	CPU       string // /sys/devices/system/cpu
	LEDs      string // /sys/class/leds
	Backlight string // /sys/class/backlight
	State     string // file that remembers what was changed
}

// NewSys uses the real paths.
func NewSys() *Sys {
	return &Sys{CPU: "/sys/devices/system/cpu", LEDs: "/sys/class/leds", Backlight: "/sys/class/backlight", State: "/run/bbx-sleep.state"}
}

func writeFile(p, v string) error { return os.WriteFile(p, []byte(v), 0o644) }

func readTrim(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

// Sleep: governor powersave, cores 1..n offline, the ACT LED blinks slowly (100 ms every 3 s).
func (s *Sys) Sleep() error {
	if _, err := os.Stat(s.State); err == nil {
		return nil // asleep already
	}
	var st []string
	if gov := filepath.Join(s.CPU, "cpu0/cpufreq/scaling_governor"); readTrim(gov) != "" {
		st = append(st, "governor "+readTrim(gov))
		_ = writeFile(gov, "powersave")
	}
	cores, _ := filepath.Glob(filepath.Join(s.CPU, "cpu[1-9]*"))
	sort.Strings(cores)
	for _, c := range cores {
		if _, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(c), "cpu")); err != nil {
			continue
		}
		on := filepath.Join(c, "online")
		if readTrim(on) == "1" {
			st = append(st, "core "+c)
			_ = writeFile(on, "0")
		}
	}
	led := filepath.Join(s.LEDs, "ACT")
	if trig := readTrim(filepath.Join(led, "trigger")); trig != "" {
		cur := trig
		if i, j := strings.Index(trig, "["), strings.Index(trig, "]"); i >= 0 && j > i {
			cur = trig[i+1 : j]
		}
		st = append(st, "led "+cur)
		_ = writeFile(filepath.Join(led, "trigger"), "timer")
		_ = writeFile(filepath.Join(led, "delay_on"), "100")
		_ = writeFile(filepath.Join(led, "delay_off"), "2900")
	}
	return os.WriteFile(s.State, []byte(strings.Join(st, "\n")+"\n"), 0o644)
}

// Wake puts everything back; safe to call when not asleep.
func (s *Sys) Wake() error {
	b, err := os.ReadFile(s.State)
	if err != nil {
		return nil
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		kind, val, _ := strings.Cut(l, " ")
		switch kind {
		case "core":
			_ = writeFile(filepath.Join(val, "online"), "1")
		case "governor":
			_ = writeFile(filepath.Join(s.CPU, "cpu0/cpufreq/scaling_governor"), val)
		case "led":
			if val == "" {
				val = "mmc0"
			}
			_ = writeFile(filepath.Join(s.LEDs, "ACT/trigger"), val)
		}
	}
	return os.Remove(s.State)
}

// Asleep reports whether the light sleep is active.
func (s *Sys) Asleep() bool { _, err := os.Stat(s.State); return err == nil }

type backlightInfo struct {
	path string
	max  int
	cur  int
}

func (s *Sys) backlight() (backlightInfo, bool) {
	ds, _ := filepath.Glob(filepath.Join(s.Backlight, "*"))
	sort.Strings(ds)
	for _, d := range ds {
		mx, err := strconv.Atoi(readTrim(filepath.Join(d, "max_brightness")))
		if err != nil || mx <= 0 {
			continue
		}
		cur, _ := strconv.Atoi(readTrim(filepath.Join(d, "brightness")))
		return backlightInfo{filepath.Join(d, "brightness"), mx, cur}, true
	}
	return backlightInfo{}, false
}

// BrightnessAvailable reports whether the screen has an adjustable backlight (an HDMI monitor has none).
func (s *Sys) BrightnessAvailable() bool { _, ok := s.backlight(); return ok }

// SetBrightness sets the backlight to pct percent (5-100) and returns what was set.
func (s *Sys) SetBrightness(pct int) (int, error) {
	b, ok := s.backlight()
	if !ok {
		return 0, fmt.Errorf("no adjustable backlight")
	}
	if pct < 5 {
		pct = 5
	}
	if pct > 100 {
		pct = 100
	}
	v := (b.max*pct + 50) / 100
	if v < 1 {
		v = 1
	}
	return pct, writeFile(b.path, strconv.Itoa(v))
}

// Brightness returns the percentage now.
func (s *Sys) Brightness() int {
	b, ok := s.backlight()
	if !ok {
		return 100
	}
	return b.cur * 100 / b.max
}

// Off switches the backlight off.
func (s *Sys) Off() error {
	if b, ok := s.backlight(); ok {
		return writeFile(b.path, "0")
	}
	return nil
}

// SysActuator ties Sys and the saved brightness together for the Controller.
type SysActuator struct {
	S        *Sys
	Saved    func() int // saved brightness percent
	Poweroff func()
}

// ScreenOff switches the backlight off.
func (a SysActuator) ScreenOff() { _ = a.S.Off() }

// ScreenOn restores the saved brightness.
func (a SysActuator) ScreenOn() {
	p := 100
	if a.Saved != nil {
		p = a.Saved()
	}
	_, _ = a.S.SetBrightness(p)
}

// Sleep starts the light sleep.
func (a SysActuator) Sleep() { _ = a.S.Sleep() }

// Wake ends the light sleep.
func (a SysActuator) Wake() { _ = a.S.Wake() }

// PowerOff calls the power-off hook.
func (a SysActuator) PowerOff() {
	if a.Poweroff != nil {
		a.Poweroff()
	}
}
