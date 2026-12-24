package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bbxd/internal/sysinfo"
)

// watchFan looks after the fan every few seconds and writes to the log what it finds.
func (a *App) watchFan(ctx context.Context) {
	guard, told, n := &sysinfo.FanGuard{}, false, 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(4 * time.Second):
		}
		if n++; !a.Sys.Fan().Present {
			if n == 2 || n == 15 {
				_ = exec.Command("modprobe", "pwm-fan").Run()
			}
			if n == 20 {
				st, _ := os.ReadFile("/proc/device-tree/cooling_fan/status")
				_, drv := os.Stat("/sys/module/pwm_fan")
				zones, _ := filepath.Glob("/sys/class/thermal/cooling_device*")
				a.Log.Printf("fan: not found (switched on: %q, driver loaded: %v, cooling devices: %d)", strings.Trim(string(st), "\x00\n"), drv == nil, len(zones))
			}
			continue
		}
		if !told {
			told = true
			f := a.Sys.Fan()
			a.Log.Printf("fan: found, %d %%, %d rpm", f.Percent, f.RPM)
		}
		if t, ok := a.Sys.CPUTemp(); ok {
			if v := guard.Check(a.Sys, t); v >= 0 {
				a.Log.Printf("fan: set to %d %% at %.0f C", (v*100+127)/255, t)
			}
		}
	}
}
