package app

import (
	"os"
	"time"
)

// leave ends everything that uses the drives, unmounts them one by one and then runs end (power off or restart), so
// that every drive can be unplugged afterwards as if it had been ejected. It returns at once.
func (a *App) leave(end func()) {
	if a.leaving.Swap(true) {
		return
	}
	go func() {
		_ = os.Remove(a.runningFile())
		a.keepOnLeave() // first: afterwards the box's own data is read-only and nothing can be noted any more
		a.closeDrives(10*time.Second, 4*time.Second)
		// the page on the box's own screen fades to black, then the power goes
		if a.Hub.Publish("power", map[string]any{"state": "bye"}); a.Cfg.RealPower && a.screenUp.Load() {
			time.Sleep(700 * time.Millisecond)
		}
		end()
	}()
}

// closeDrives gives running work up to work to stop, and every drive up to busy to be let go.
func (a *App) closeDrives(work, busy time.Duration) {
	// only a low battery gets here with a backup running: it stops after the file it is at, the next one continues
	a.Cloud.Hold(time.Hour)
	_ = a.StopBackup()
	for _, x := range a.Tasks.Running() {
		a.Tasks.Stop(x.ID)
	}
	a.FTP.stop()
	a.mu.Lock()
	up := a.xferUp
	a.xferUp = false
	a.mu.Unlock()
	if up && a.Xfer != nil {
		a.Xfer.Down()
	}
	for end := time.Now().Add(work); time.Now().Before(end) && (a.BackupRunning() || a.Tasks.Busy()); {
		time.Sleep(50 * time.Millisecond)
	}
	n, stuck := a.Media.Close(busy)
	if len(stuck) > 0 {
		a.Log.Printf("still in use, set to read-only instead of ejected: %v", stuck)
	}
	a.Log.Printf("drives ejected: %d", n)
	if a.Cfg.RealPower {
		// what is still mounted (the box's own data) is closed as well
		_ = os.WriteFile("/proc/sysrq-trigger", []byte("u"), 0o200)
		time.Sleep(300 * time.Millisecond)
	}
}
