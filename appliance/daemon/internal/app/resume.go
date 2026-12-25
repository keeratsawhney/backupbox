package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bbxd/internal/update"
)

// An installed update must survive every way of switching the box off. Only a restart by the box itself starts the
// other slot, a normal power-on starts the old one. So the file update-ready remembers what is installed there and how
// often it was started; the old version then starts it at the next power-on.

const resumeTries = 2 // a cut in power during the first start is not the fault of the new version, a second one may be

func (a *App) readyFile() string { return filepath.Join(a.Cfg.DataDir, "update-ready") }

func (a *App) saveReady(v string, starts int) error {
	if v == "" {
		return nil
	}
	f, err := os.Create(a.readyFile())
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "%s %d\n", v, starts); err != nil {
		return err
	}
	return f.Sync()
}

func (a *App) bootState(n string) string {
	b, _ := os.ReadFile(filepath.Join(a.Cfg.DataDir, "rauc/boot-state", n))
	return strings.TrimSpace(string(b))
}

// resumeUpdate runs at every start. It returns true when the box now restarts into the update.
func (a *App) resumeUpdate() bool {
	b, err := os.ReadFile(a.readyFile())
	if err != nil {
		return false
	}
	v, starts := "", 0
	if _, err := fmt.Sscan(string(b), &v, &starts); err != nil {
		_ = os.Remove(a.readyFile())
		return false
	}
	if v == a.Cfg.Version {
		if !a.onTrial() {
			_ = os.Remove(a.readyFile())
		}
		return false // it runs; the file goes when it is marked good
	}
	good, next := a.bootState("good"), a.bootState("primary")
	if good == "" {
		good = "A"
	}
	// bbx-trial leaves the file "failed" when the new version ran and was not good
	if next == "" || next == good || a.onTrial() || a.bootState("failed") != "" || starts >= resumeTries || update.CompareVersions(v, a.Cfg.Version) <= 0 {
		_ = os.Remove(a.readyFile())
		return false
	}
	if err := a.saveReady(v, starts+1); err != nil {
		a.Log.Printf("update: cannot write to the data partition, not starting %s: %v", v, err)
		return false // without the count this could go on for ever
	}
	_ = os.WriteFile(filepath.Join(a.Cfg.DataDir, "update-started"), []byte(v), 0o600)
	a.Log.Printf("update %s is installed and was not kept yet, restarting into it (start %d)", v, starts+1)
	a.restart(true)
	return true
}

func (a *App) restart(tryboot bool) {
	if a.Cfg.RealPower {
		a.leave(func() { doReboot(tryboot) })
	}
}

// keepOnLeave: somebody used the new version: read its message, or switches the box off before the trial time is over. That it got this
// far shows that it works. A version the box started by itself has to prove more, see trialPassed.
func (a *App) keepOnLeave() {
	if a.Cfg.RealPower && a.keepNow() {
		a.markGood()
	}
}

func (a *App) keepNow() bool {
	return a.onTrial() && a.triedVersion() != a.Cfg.Version && (a.screenUp.Load() || !a.hasScreen())
}

func (a *App) markGood() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second) // switching off must not wait for ever
	defer cancel()
	if out, err := exec.CommandContext(ctx, "rauc", "status", "mark-good").CombinedOutput(); err != nil {
		a.Log.Printf("rauc mark-good: %v: %s", err, strings.TrimSpace(string(out)))
		return
	}
	if b, _ := os.ReadFile(a.readyFile()); strings.HasPrefix(string(b), a.Cfg.Version+" ") {
		_ = os.Remove(a.readyFile())
	}
	a.Log.Printf("this version is marked good")
}
