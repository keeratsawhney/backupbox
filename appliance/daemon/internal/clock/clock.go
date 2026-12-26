// Package clock reports and sets the time and time zone, and says when the clock may be wrong
// (the date of a new event comes from it).
package clock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Status of the clock.
type Status struct {
	Now      time.Time `json:"now"`
	Unix     int64     `json:"unix"`
	Timezone string    `json:"timezone"`
	Offset   int       `json:"offset"` // seconds east of UTC
	Synced   bool      `json:"synced"`
	Suspect  bool      `json:"suspect"` // not synchronised and not set: the date may be wrong
	Asking   bool      `json:"asking"`  // just started: the box is still getting the time from the internet
}

// Earliest is the oldest plausible date (the build date of this software).
var Earliest = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Get returns the status; synced comes from the kernel (adjtimex) or from a manual set.
func Get(now time.Time, tz string, synced, manual bool) Status {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
		tz = "UTC"
	}
	l := now.In(loc)
	_, off := l.Zone()
	return Status{Now: l, Unix: now.Unix(), Timezone: tz, Offset: off, Synced: synced, Suspect: !synced && !manual || now.Before(Earliest)}
}

// ValidTimezone checks an IANA name.
func ValidTimezone(tz string) error {
	if tz == "" {
		return errors.New("no time zone")
	}
	_, err := time.LoadLocation(tz)
	return err
}

// Setter changes the system clock.
type Setter struct {
	Settimeofday func(t time.Time) error
	WriteRTC     func() error
	LocaltimeTo  string // /data/localtime: symlink to the zone file
	ZoneDir      string // /usr/share/zoneinfo
}

// SetTime sets the system clock and writes the battery-backed clock when there is one.
func (s *Setter) SetTime(t time.Time) error {
	if err := s.Settimeofday(t); err != nil {
		return err
	}
	if s.WriteRTC != nil {
		_ = s.WriteRTC() // a box without RTC just has none
	}
	return nil
}

// SetTimezone points the local time at a zone.
func (s *Setter) SetTimezone(tz string) error {
	if err := ValidTimezone(tz); err != nil {
		return err
	}
	if s.LocaltimeTo == "" {
		return nil
	}
	tmp := s.LocaltimeTo + ".tmp"
	os.Remove(tmp)
	if err := os.Symlink(filepath.Join(s.ZoneDir, tz), tmp); err != nil {
		return err
	}
	return os.Rename(tmp, s.LocaltimeTo)
}

// HwclockWrite writes the time to every clock chip of the box.
func HwclockWrite() error {
	p, err := exec.LookPath("hwclock")
	if err != nil {
		return err
	}
	fs, _ := filepath.Glob("/dev/rtc[0-9]*")
	if len(fs) == 0 {
		return exec.Command(p, "-w", "-u").Run()
	}
	for _, f := range fs {
		if e := exec.Command(p, "-w", "-u", "-f", f).Run(); e != nil {
			err = e
		}
	}
	return err
}
