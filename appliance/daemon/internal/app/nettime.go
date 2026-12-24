package app

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"bbxd/internal/clock"
	"bbxd/internal/settings"
)

// netTime gets the date from the internet as soon as there is a connection. The time servers do this too, but they
// can take long to notice a Wi-Fi that was set up after the start, and some networks block them. Until the date is
// right no secure connection works, so no update either.
func (a *App) netTime(ctx context.Context) {
	zoneFile := filepath.Join(a.Cfg.DataDir, "timezone-found")
	_, err := os.Stat(zoneFile)
	zoneDone, timeDone := err == nil, false
	for !zoneDone || !timeDone {
		if !timeDone {
			if clock.KernelSynced() || a.clockSet() {
				timeDone = true
			} else if t, err := clock.NetTime(ctx); err == nil {
				if d := time.Since(t).Abs(); d < 5*time.Second {
					timeDone = true
				} else if err := (&clock.Setter{Settimeofday: clock.SetSystemTime, WriteRTC: clock.HwclockWrite}).SetTime(t); err == nil {
					a.Log.Printf("clock set from the internet: %s", t.Format(time.RFC3339))
					timeDone = true
				} else {
					a.Log.Printf("clock: %v", err)
				}
				if timeDone {
					a.mu.Lock()
					a.clockManual = true       // good enough until the time servers answer
					a.updChecked = time.Time{} // and now the update check can work: at once
					a.mu.Unlock()
				}
			}
			a.Hub.Publish("status", nil)
		}
		// the time zone, once, and only when nobody has chosen one
		if timeDone && !zoneDone {
			if a.Settings.Get().Timezone != "UTC" {
				zoneDone = true
			} else if c, err := clock.Country(ctx); err == nil {
				if z := clock.ZoneOf("/usr/share/zoneinfo/zone.tab", c); z != "" && clock.ValidTimezone(z) == nil {
					if a.Settings.Update(func(s *settings.Settings) { s.Timezone = z }) == nil {
						a.Log.Printf("time zone from the internet connection: %s", z)
						a.Hub.Publish("status", nil)
					}
				}
				zoneDone = true
			}
			if zoneDone {
				_ = os.WriteFile(zoneFile, nil, 0o600)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

func (a *App) clockSet() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.clockManual }

// The box's own clock keeps the time through a restart, and without power too when it has a battery. What it shows can be
// trusted when it was right before and has not lost the time since: without power and battery it starts in 1970.
func (a *App) trustClock() {
	rtc, err := strconv.ParseInt(read1(filepath.Join(a.Cfg.SysRoot, "class/rtc/rtc0/since_epoch")), 10, 64)
	if err != nil {
		return
	}
	good, err := strconv.ParseInt(read1(a.clockFile()), 10, 64)
	if err != nil {
		return // it never was right
	}
	if d := a.Now().Unix() - rtc; rtc >= good && d > -120 && d < 120 {
		a.clockKept.Store(true)
		a.Log.Printf("clock: kept through the restart")
	}
}

func (a *App) clockFile() string { return filepath.Join(a.Cfg.DataDir, "clock-good") }

// rememberClock notes every minute that the time was right.
func (a *App) rememberClock() {
	if !a.ClockStatus().Suspect {
		_ = os.WriteFile(a.clockFile(), []byte(strconv.FormatInt(a.Now().Unix(), 10)), 0o600)
	}
}
