// Package power decides when the screen goes off, when the box sleeps and when it powers off,
// and does the sysfs work of the light sleep.
//
// Rules (all tested): nothing sleeps during the first 180 s after boot or while a backup or a
// network transfer runs; the first touch on a sleeping screen only wakes it; "after backup" acts
// only on a complete, verified backup; power off always shows a 30 s countdown that can be
// cancelled; the idle power-off never fires while a backup or a network copy runs or when a
// phone or computer has used the box.
package power

import (
	"sync"
	"time"
)

// Actuator does the real thing.
type Actuator interface {
	ScreenOff()
	ScreenOn()
	Sleep() // light sleep: powersave, slow LED
	Wake()
	PowerOff()
}

// Inputs is what the controller needs to know about the box right now.
type Inputs struct {
	BackupRunning  bool
	TaskRunning    bool // copy / delete / drive task
	TransferActive bool // files are moving over the network cable
	Online         bool // a cloud upload or a camera sending photos: no idle power-off, nothing else changes
}

// Config is the part of the settings that matters here.
type Config struct {
	ScreenOffMin  int
	LightSleep    bool
	AfterBackup   string // stay, sleep, off
	AfterTransfer string
	IdleOffMin    int
}

// State of the box as seen by the UI.
type State struct {
	Screen    string `json:"screen"` // on, off
	Sleeping  bool   `json:"sleeping"`
	Countdown int    `json:"countdown"` // seconds left until power off, 0 = none
	Reason    string `json:"reason,omitempty"`
}

// Controller is the state machine. All times come in through the methods, so tests drive a fake clock.
type Controller struct {
	mu        sync.Mutex
	act       Actuator
	boot      time.Time
	lastUse   time.Time // touch, API use by a phone or computer, backup, transfer
	lastTouch time.Time
	screenOff bool
	sleeping  bool
	cdEnd     time.Time
	cdReason  string
	cfg       Config
	in        Inputs

	Grace        time.Duration // no sleep after boot (180 s)
	CountdownLen time.Duration // 30 s
	prevTransfer bool
}

// New starts a controller; boot is the time the box started.
func New(a Actuator, boot time.Time) *Controller {
	return &Controller{act: a, boot: boot, lastUse: boot, lastTouch: boot, Grace: 180 * time.Second, CountdownLen: 30 * time.Second}
}

// SetConfig updates the settings.
func (c *Controller) SetConfig(cfg Config) {
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
}

func (c *Controller) busy() bool {
	return c.in.BackupRunning || c.in.TaskRunning || c.in.TransferActive
}

// Touch is called for every touch on the box's own screen. It returns true when the touch only woke
// the screen and must not reach the UI (no accidental taps).
func (c *Controller) Touch(now time.Time) (swallow bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastTouch, c.lastUse = now, now
	if c.screenOff || c.sleeping {
		c.wakeLocked()
		return true
	}
	return false
}

// Activity marks use of the box by a phone, the app or a computer (counts against idle power-off).
func (c *Controller) Activity(now time.Time) {
	c.mu.Lock()
	c.lastUse = now
	c.mu.Unlock()
}

func (c *Controller) wakeLocked() {
	// the light first: the cores need a moment, and nothing they do may keep the screen dark
	if c.screenOff {
		c.act.ScreenOn()
		c.screenOff = false
	}
	if c.sleeping {
		c.act.Wake()
		c.sleeping = false
	}
}

// SleepNow turns the screen off by hand; the box itself sleeps too when nothing is running.
func (c *Controller) SleepNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.busy() {
		c.sleepLocked()
	} else if !c.screenOff {
		c.act.ScreenOff()
		c.screenOff = true
	}
}

// Wake wakes everything (a message the user has to see, a started backup).
func (c *Controller) Wake(now time.Time) {
	c.mu.Lock()
	c.lastTouch, c.lastUse = now, now // else it would fall asleep again at once
	c.wakeLocked()
	c.mu.Unlock()
}

// CancelCountdown stops a running power-off countdown.
func (c *Controller) CancelCountdown() {
	c.mu.Lock()
	c.cdEnd, c.cdReason = time.Time{}, ""
	c.mu.Unlock()
}

// BackupFinished is called when a backup ends. complete is true only when every file is verified
// (and the second copy too, if one is switched on): only then "after backup" acts.
func (c *Controller) BackupFinished(now time.Time, complete bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastUse = now
	if !complete {
		return
	}
	c.afterLocked(now, c.cfg.AfterBackup, "backup")
}

func (c *Controller) afterLocked(now time.Time, what, why string) {
	switch what {
	case "sleep":
		c.sleepLocked()
	case "off":
		c.cdEnd, c.cdReason = now.Add(c.CountdownLen), why
	}
}

func (c *Controller) sleepLocked() {
	if !c.screenOff {
		c.act.ScreenOff()
		c.screenOff = true
	}
	if !c.sleeping {
		c.act.Sleep()
		c.sleeping = true
	}
}

// Update is called about once a second with the current inputs; it does everything that is due.
func (c *Controller) Update(now time.Time, in Inputs) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.in = in
	if in.Online {
		c.lastUse = now
	}
	if c.busy() {
		c.lastUse = now
		if c.sleeping {
			// something started while asleep (a transfer begins): the light sleep ends, the screen stays off
			c.act.Wake()
			c.sleeping = false
		}
	}
	// transfer finished: act on the setting
	if c.prevTransfer && !in.TransferActive && c.cfg.AfterTransfer != "stay" && c.cfg.AfterTransfer != "" {
		c.afterLocked(now, c.cfg.AfterTransfer, "transfer")
	}
	c.prevTransfer = in.TransferActive

	// a countdown that runs
	if !c.cdEnd.IsZero() {
		if in.BackupRunning || in.TaskRunning {
			c.cdEnd = time.Time{} // never power off in the middle of something
		} else if !now.Before(c.cdEnd) {
			c.cdEnd = time.Time{}
			c.act.PowerOff()
		}
	}

	up := now.Sub(c.boot) >= c.Grace
	if up && !c.busy() && c.cdEnd.IsZero() {
		idle := now.Sub(c.lastTouch)
		if c.cfg.ScreenOffMin > 0 && !c.screenOff && idle >= time.Duration(c.cfg.ScreenOffMin)*time.Minute {
			c.act.ScreenOff()
			c.screenOff = true
		}
		if c.screenOff && c.cfg.LightSleep && !c.sleeping {
			c.act.Sleep()
			c.sleeping = true
		}
		// power off when left alone: touch, phone, computer, transfer and backup all count as use
		if c.cfg.IdleOffMin > 0 && now.Sub(c.lastUse) >= time.Duration(c.cfg.IdleOffMin)*time.Minute {
			c.cdEnd, c.cdReason = now.Add(c.CountdownLen), "idle"
		}
	}
	return c.stateLocked(now)
}

// Shutdown powers off at once (low battery safety shutdown).
func (c *Controller) Shutdown() { c.act.PowerOff() }

func (c *Controller) stateLocked(now time.Time) State {
	s := State{Screen: "on", Sleeping: c.sleeping}
	if c.screenOff {
		s.Screen = "off"
	}
	if !c.cdEnd.IsZero() {
		left := int(c.cdEnd.Sub(now).Seconds() + 0.999)
		if left < 0 {
			left = 0
		}
		s.Countdown, s.Reason = left, c.cdReason
	}
	return s
}

// State returns the current state.
func (c *Controller) State(now time.Time) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked(now)
}
