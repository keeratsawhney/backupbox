package power

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fake struct{ calls []string }

func (f *fake) ScreenOff() { f.calls = append(f.calls, "screen_off") }
func (f *fake) ScreenOn()  { f.calls = append(f.calls, "screen_on") }
func (f *fake) Sleep()     { f.calls = append(f.calls, "sleep") }
func (f *fake) Wake()      { f.calls = append(f.calls, "wake") }
func (f *fake) PowerOff()  { f.calls = append(f.calls, "poweroff") }
func (f *fake) has(s string) bool {
	for _, c := range f.calls {
		if c == s {
			return true
		}
	}
	return false
}

var boot = time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)

func mk() (*Controller, *fake) {
	f := &fake{}
	c := New(f, boot)
	c.SetConfig(Config{ScreenOffMin: 5, LightSleep: true, AfterBackup: "stay", AfterTransfer: "stay"})
	return c, f
}

func TestNoSleepInFirst180SecondsEvenWithShortTimeout(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{ScreenOffMin: 1, LightSleep: true})
	c.Update(boot.Add(100*time.Second), Inputs{})
	if len(f.calls) != 0 {
		t.Fatalf("slept during the first 180 s: %v", f.calls)
	}
	// the time without touch counts from boot: after the grace time it sleeps at once
	c.Update(boot.Add(181*time.Second), Inputs{})
	if !f.has("screen_off") || !f.has("sleep") {
		t.Fatalf("%v", f.calls)
	}
}

func TestScreenOffThenLightSleepAfterTimeout(t *testing.T) {
	c, f := mk()
	c.Touch(boot.Add(200 * time.Second))
	c.Update(boot.Add(200*time.Second+4*time.Minute), Inputs{})
	if len(f.calls) != 0 {
		t.Fatal("too early")
	}
	st := c.Update(boot.Add(200*time.Second+5*time.Minute), Inputs{})
	if st.Screen != "off" || !st.Sleeping || strings.Join(f.calls, ",") != "screen_off,sleep" {
		t.Fatalf("%v %+v", f.calls, st)
	}
}

func TestNeverSleepsDuringBackupOrTransfer(t *testing.T) {
	for name, in := range map[string]Inputs{"backup": {BackupRunning: true}, "transfer": {TransferActive: true}, "task": {TaskRunning: true}} {
		c, f := mk()
		c.Update(boot.Add(time.Hour), in)
		if len(f.calls) != 0 {
			t.Errorf("%s: %v", name, f.calls)
		}
	}
}

func TestFirstTouchOnlyWakes(t *testing.T) {
	c, f := mk()
	c.Update(boot.Add(10*time.Minute), Inputs{})
	if !f.has("sleep") {
		t.Fatal("should sleep")
	}
	if !c.Touch(boot.Add(11 * time.Minute)) {
		t.Fatal("the first touch on a sleeping screen must be swallowed")
	}
	if c.Touch(boot.Add(11*time.Minute + time.Second)) {
		t.Fatal("the second touch is a real one")
	}
	if n := len(f.calls); n < 2 || f.calls[n-2] != "screen_on" || f.calls[n-1] != "wake" {
		t.Fatalf("%v", f.calls)
	}
}

func TestWakingByItselfLasts(t *testing.T) {
	c, f := mk()
	c.Update(boot.Add(time.Hour), Inputs{})
	c.Wake(boot.Add(time.Hour + time.Second)) // a card was put in, a backup ended
	st := c.Update(boot.Add(time.Hour+2*time.Second), Inputs{})
	if st.Screen != "on" || st.Sleeping {
		t.Fatalf("asleep again at once: %v", f.calls)
	}
}

func TestTransferStartedWhileAsleepEndsLightSleep(t *testing.T) {
	c, f := mk()
	c.Update(boot.Add(10*time.Minute), Inputs{})
	c.Update(boot.Add(10*time.Minute+time.Second), Inputs{TransferActive: true})
	if !f.has("wake") {
		t.Fatalf("a network copy needs all cores: %v", f.calls)
	}
}

func TestAfterBackupOffCountdownCancelableAndOnlyWhenComplete(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{AfterBackup: "off"})
	t0 := boot.Add(time.Hour)
	c.BackupFinished(t0, false)
	if st := c.Update(t0.Add(time.Second), Inputs{}); st.Countdown != 0 {
		t.Fatal("an incomplete backup must never power off")
	}
	c.BackupFinished(t0, true)
	st := c.Update(t0.Add(time.Second), Inputs{})
	if st.Countdown != 29 || st.Reason != "backup" {
		t.Fatalf("%+v", st)
	}
	c.CancelCountdown()
	c.Update(t0.Add(40*time.Second), Inputs{})
	if f.has("poweroff") {
		t.Fatal("cancelled countdown powered off")
	}
	c.BackupFinished(t0.Add(50*time.Second), true)
	c.Update(t0.Add(79*time.Second), Inputs{})
	if f.has("poweroff") {
		t.Fatal("too early")
	}
	c.Update(t0.Add(81*time.Second), Inputs{})
	if !f.has("poweroff") {
		t.Fatalf("expected power off: %v", f.calls)
	}
}

func TestAfterBackupSleep(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{AfterBackup: "sleep"})
	c.BackupFinished(boot.Add(time.Hour), true)
	if !f.has("sleep") || !f.has("screen_off") {
		t.Fatalf("%v", f.calls)
	}
}

func TestCountdownAbortedWhenSomethingStarts(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{AfterBackup: "off"})
	t0 := boot.Add(time.Hour)
	c.BackupFinished(t0, true)
	c.Update(t0.Add(10*time.Second), Inputs{BackupRunning: true})
	c.Update(t0.Add(60*time.Second), Inputs{})
	if f.has("poweroff") {
		t.Fatal("a new backup started: must not power off")
	}
}

func TestIdlePowerOffNeverDuringTransferAndPhoneCountsAsUse(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{IdleOffMin: 30})
	t0 := boot.Add(10 * time.Minute)
	c.Activity(t0.Add(20 * time.Minute)) // a phone uses the box
	c.Update(t0.Add(35*time.Minute), Inputs{})
	if st := c.State(t0.Add(35 * time.Minute)); st.Countdown != 0 {
		t.Fatal("phone use must postpone power off")
	}
	// a 2 hour network copy
	for m := 36; m < 160; m += 4 {
		c.Update(t0.Add(time.Duration(m)*time.Minute), Inputs{TransferActive: true})
	}
	if f.has("poweroff") || c.State(t0.Add(160*time.Minute)).Countdown != 0 {
		t.Fatalf("power off during a network copy: %v", f.calls)
	}
	// the transfer ends; 30 minutes later the countdown starts, 30 s after that the box powers off
	c.Update(t0.Add(160*time.Minute), Inputs{})
	c.Update(t0.Add(191*time.Minute), Inputs{})
	if st := c.State(t0.Add(191 * time.Minute)); st.Countdown == 0 || st.Reason != "idle" {
		t.Fatalf("%+v", st)
	}
	c.Update(t0.Add(192*time.Minute), Inputs{})
	if !f.has("poweroff") {
		t.Fatalf("%v", f.calls)
	}
}

func TestAfterTransferActs(t *testing.T) {
	c, f := mk()
	c.SetConfig(Config{AfterTransfer: "off"})
	t0 := boot.Add(time.Hour)
	c.Update(t0, Inputs{TransferActive: true})
	c.Update(t0.Add(time.Second), Inputs{})
	if st := c.State(t0.Add(time.Second)); st.Countdown == 0 || st.Reason != "transfer" {
		t.Fatalf("%+v %v", st, f.calls)
	}
}

// ---- sysfs ----

func writeT(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeSys(t *testing.T) *Sys {
	root := t.TempDir()
	s := &Sys{CPU: filepath.Join(root, "cpu"), LEDs: filepath.Join(root, "leds"), Backlight: filepath.Join(root, "bl"), State: filepath.Join(root, "state")}
	writeT(t, s.CPU+"/cpu0/cpufreq/scaling_governor", "ondemand\n")
	for _, n := range []string{"1", "2", "3"} {
		writeT(t, s.CPU+"/cpu"+n+"/online", "1\n")
	}
	writeT(t, s.CPU+"/cpufreq/ignored", "x")
	writeT(t, s.LEDs+"/ACT/trigger", "none rfkill-any [mmc0] timer\n")
	writeT(t, s.Backlight+"/rpi_backlight/max_brightness", "255\n")
	writeT(t, s.Backlight+"/rpi_backlight/brightness", "255\n")
	return s
}

func TestLightSleepSysfsRoundTrip(t *testing.T) {
	s := fakeSys(t)
	if err := s.Sleep(); err != nil {
		t.Fatal(err)
	}
	if readTrim(s.CPU+"/cpu0/cpufreq/scaling_governor") != "powersave" || readTrim(s.CPU+"/cpu1/online") != "1" || readTrim(s.CPU+"/cpu3/online") != "1" {
		t.Fatal("governor not set, or a core was switched off")
	}
	if readTrim(s.LEDs+"/ACT/trigger") != "timer" || readTrim(s.LEDs+"/ACT/delay_on") != "100" || readTrim(s.LEDs+"/ACT/delay_off") != "2900" {
		t.Fatal("LED not blinking slowly")
	}
	if !s.Asleep() {
		t.Fatal("state")
	}
	s.Sleep() // idempotent
	if err := s.Wake(); err != nil {
		t.Fatal(err)
	}
	if readTrim(s.CPU+"/cpu0/cpufreq/scaling_governor") != "ondemand" || readTrim(s.CPU+"/cpu1/online") != "1" || readTrim(s.LEDs+"/ACT/trigger") != "mmc0" || s.Asleep() {
		t.Fatal("not restored")
	}
	if err := s.Wake(); err != nil {
		t.Fatal("wake when awake must be safe")
	}
}

func TestBrightness(t *testing.T) {
	s := fakeSys(t)
	if !s.BrightnessAvailable() {
		t.Fatal("available")
	}
	if p, _ := s.SetBrightness(50); p != 50 || readTrim(s.Backlight+"/rpi_backlight/brightness") != "128" {
		t.Fatal(readTrim(s.Backlight + "/rpi_backlight/brightness"))
	}
	if p, _ := s.SetBrightness(1); p != 5 {
		t.Fatal("minimum 5 %")
	}
	s.Off()
	if readTrim(s.Backlight+"/rpi_backlight/brightness") != "1" {
		t.Fatal("off")
	}
	none := &Sys{Backlight: t.TempDir()}
	if none.BrightnessAvailable() {
		t.Fatal("an HDMI monitor has no backlight")
	}
}

func TestSleepByHand(t *testing.T) {
	t0 := time.Now()
	f := &fake{}
	c := New(f, t0)
	c.Update(t0, Inputs{BackupRunning: true})
	c.SleepNow() // only the screen while files are copied
	if !f.has("screen_off") || f.has("sleep") {
		t.Fatal(f.calls)
	}
	if !c.Touch(t0) {
		t.Fatal("the first touch only wakes")
	}
	c.Update(t0, Inputs{})
	c.SleepNow()
	if st := c.State(t0); !st.Sleeping || st.Screen != "off" {
		t.Fatalf("%+v", st)
	}
}
