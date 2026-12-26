package app

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	lastAddr, quick := "", 0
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
		// Again after 15 seconds, or at once when the box gets another address: then there is a new connection. The first
		// tries after that come quickly, a router needs a moment.
		addr := strings.Join(Addresses(), " ")
		if addr != lastAddr {
			lastAddr, quick = addr, 10
		}
		n := 15
		if quick > 0 && addr != "" && !timeDone {
			quick--
			n = 2
		}
		for ; n > 0; n-- {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			if strings.Join(Addresses(), " ") != lastAddr {
				break
			}
		}
	}
}

func (a *App) clockSet() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.clockManual }

// The box's own clocks keep the time through a restart, and without power too when they have a battery. The Pi has one
// inside, a battery board often brings a second one, and either may be the one with a battery. A clock can be trusted when
// it is not behind the last time that was right: without power and battery it starts in 1970.
func (a *App) trustClock() {
	good, err := strconv.ParseInt(read1(a.clockFile()), 10, 64)
	if err != nil {
		return // it never was right
	}
	fs, _ := filepath.Glob(filepath.Join(a.Cfg.SysRoot, "class/rtc/rtc*/since_epoch"))
	now, best, said := a.Now().Unix(), int64(0), []string{}
	for _, f := range fs {
		t, err := strconv.ParseInt(read1(f), 10, 64)
		if err != nil {
			continue
		}
		said = append(said, filepath.Base(filepath.Dir(f))+" "+time.Unix(t, 0).UTC().Format("2006-01-02 15:04:05"))
		// a few minutes behind is a clock that runs slow, not one that lost the time
		if t >= good-600 && t < good+5*365*86400 && (best == 0 || abs64(t-now) < abs64(best-now)) {
			best = t
		}
	}
	if best == 0 {
		// The last right time is nearer to the truth than 1970. The page shows it with "Check clock" until the right one is known.
		if now < good && a.setSystem != nil {
			_ = a.setSystem(time.Unix(good, 0))
		}
		a.Log.Printf("clock: waiting for the internet, no clock in the box kept the time (%s; last right %s)", strings.Join(said, ", "), time.Unix(good, 0).UTC().Format("2006-01-02 15:04:05"))
		return
	}
	if abs64(best-now) >= 120 { // the system started with the clock that has no battery
		if a.setSystem == nil || a.setSystem(time.Unix(best, 0)) != nil {
			return
		}
		a.Log.Printf("clock: taken from the clock with a battery (%s)", strings.Join(said, ", "))
	} else {
		a.Log.Printf("clock: kept through the restart")
	}
	a.clockKept.Store(true)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) clockFile() string { return filepath.Join(a.Cfg.DataDir, "clock-good") }

// rememberClock notes every minute that the time was right.
func (a *App) rememberClock() {
	if !a.ClockStatus().Suspect {
		// the kernel keeps only the first clock right; the one with the battery may be another
		if a.Cfg.RealPower && (clock.KernelSynced() || a.clockSet()) && a.Now().After(a.rtcNext) {
			a.rtcNext = a.Now().Add(6 * time.Hour)
			_ = clock.HwclockWrite()
		}
		_ = writeSynced(a.clockFile(), []byte(strconv.FormatInt(a.Now().Unix(), 10)))
	}
}
