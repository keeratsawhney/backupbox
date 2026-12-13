// Package power handles screen dimming/sleep and system power actions.
package power

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"backupbox.local/appliance/daemon/internal/settings"
)

// Backlight sets panel brightness in percent; 0 turns the panel off.
type Backlight interface{ Set(percent int) error }

// Sysfs drives /sys/class/backlight/<x>/brightness (+ bl_power for off).
type Sysfs struct{ Dir string }

// FindBacklight returns the first backlight, or nil if the panel has none
// (the daemon then runs without screen control and says so in the log).
func FindBacklight(root string) *Sysfs {
	m, _ := filepath.Glob(filepath.Join(root, "*"))
	if len(m) == 0 {
		return nil
	}
	return &Sysfs{Dir: m[0]}
}

func (s *Sysfs) Set(p int) error {
	max := 255
	if b, err := os.ReadFile(filepath.Join(s.Dir, "max_brightness")); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v > 0 {
			max = v
		}
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "brightness"), []byte(strconv.Itoa(p*max/100)), 0o644); err != nil {
		return err
	}
	// bl_power: 0 = on, 4 = off (FB_BLANK_POWERDOWN). Ignore if absent.
	bp := "0"
	if p == 0 {
		bp = "4"
	}
	_ = os.WriteFile(filepath.Join(s.Dir, "bl_power"), []byte(bp), 0o644)
	return nil
}

// ScreenState is on, dim or off.
type ScreenState string

const (
	ScreenOn  ScreenState = "on"
	ScreenDim ScreenState = "dim"
	ScreenOff ScreenState = "off"
)

// Screen implements idle dimming and sleep. Touch wakes it: the UI calls
// Activity() on every touch; the first touch while dim/off only wakes.
type Screen struct {
	mu     sync.Mutex
	bl     Backlight
	cfg    func() settings.Screen
	now    func() time.Time
	last   time.Time
	state  ScreenState
	onChg  func(ScreenState)
	forced bool // keep awake (e.g. first-boot password screen)
}

func NewScreen(bl Backlight, cfg func() settings.Screen, onChange func(ScreenState)) *Screen {
	s := &Screen{bl: bl, cfg: cfg, now: time.Now, state: ScreenOn, onChg: onChange}
	s.last = s.now()
	s.apply(ScreenOn)
	return s
}

// Activity registers user input and returns the state BEFORE the wake-up.
func (s *Screen) Activity() ScreenState {
	s.mu.Lock()
	prev := s.state
	s.last = s.now()
	if prev != ScreenOn {
		s.applyLocked(ScreenOn)
	}
	s.mu.Unlock()
	return prev
}

// SetBrightness re-applies after a settings change.
func (s *Screen) Refresh() {
	s.mu.Lock()
	s.applyLocked(s.state)
	s.mu.Unlock()
}

func (s *Screen) State() ScreenState { s.mu.Lock(); defer s.mu.Unlock(); return s.state }

// Tick advances the idle timers; call about once a second.
func (s *Screen) Tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg()
	idle := s.now().Sub(s.last)
	want := ScreenOn
	switch {
	case c.SleepAfterSec > 0 && idle >= time.Duration(c.SleepAfterSec)*time.Second:
		want = ScreenOff
	case c.DimAfterSec > 0 && idle >= time.Duration(c.DimAfterSec)*time.Second:
		want = ScreenDim
	}
	if want != s.state {
		s.applyLocked(want)
	}
}

func (s *Screen) apply(st ScreenState) { s.mu.Lock(); s.applyLocked(st); s.mu.Unlock() }

func (s *Screen) applyLocked(st ScreenState) {
	c := s.cfg()
	pct := c.Brightness
	switch st {
	case ScreenDim:
		pct = c.DimLevel
	case ScreenOff:
		pct = 0
	}
	if s.bl != nil {
		if err := s.bl.Set(pct); err != nil {
			log.Printf("screen: backlight: %v", err)
		}
	}
	changed := st != s.state
	s.state = st
	if changed && s.onChg != nil {
		go s.onChg(st)
	}
}

// Actions are system power operations.
type Actions interface {
	PowerOff() error
	Reboot() error
}

// System uses systemd (falls back to the reboot syscall).
type System struct{}

func (System) PowerOff() error { return run("poweroff", syscall.LINUX_REBOOT_CMD_POWER_OFF) }
func (System) Reboot() error   { return run("reboot", syscall.LINUX_REBOOT_CMD_RESTART) }

func run(verb string, cmd int) error {
	syscall.Sync()
	if err := exec.Command("systemctl", verb).Run(); err == nil {
		return nil
	}
	return syscall.Reboot(cmd)
}

// Fake records requests (development and tests).
type Fake struct {
	mu    sync.Mutex
	Calls []string
}

func (f *Fake) PowerOff() error { f.add("poweroff"); return nil }
func (f *Fake) Reboot() error   { f.add("reboot"); return nil }
func (f *Fake) add(s string) {
	f.mu.Lock()
	f.Calls = append(f.Calls, s)
	f.mu.Unlock()
	log.Printf("power(fake): %s", s)
}
func (f *Fake) Got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Calls...)
}
