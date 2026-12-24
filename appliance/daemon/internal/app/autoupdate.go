package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bbxd/internal/settings"
)

// UpdateNote is what the top bar and the Update card show without asking the server again.
type UpdateNote struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest,omitempty"`
	Pending   bool   `json:"pending"` // installed in the other slot, waits for a restart
	Checked   int64  `json:"checked,omitempty"`
	Error     string `json:"error,omitempty"`   // why the last try to install failed
	Updated   bool   `json:"updated,omitempty"` // this version runs for the first time
}

const (
	updateEvery = 12 * time.Hour
	updateRetry = 5 * time.Minute
)

func (a *App) updateNote() UpdateNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := a.updNote
	n.Pending = a.updPending
	return n
}

// autoUpdateTick is called every minute. It looks for a new version about twice a day and, only when
// the user turned that on and the box is idle, installs it into the other slot. It restarts only when
// that is turned on too, see autoRestart.
func (a *App) autoUpdateTick(ctx context.Context, now time.Time) {
	s := a.Settings.Get()
	if a.UpdatePending() {
		a.autoRestart(now, s)
		return
	}
	if a.Cfg.ManifestURL == "" || !s.UpdateAutoCheck {
		return
	}
	a.mu.Lock()
	due := a.updChecked.IsZero() || now.Sub(a.updChecked) >= updateEvery
	a.mu.Unlock()
	if !due || a.BackupRunning() || a.Tasks.Busy() {
		return
	}
	a.mu.Lock()
	a.updChecked = now
	a.mu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	st := a.Updater.Check(cctx)
	cancel()
	a.mu.Lock()
	if !st.Online {
		a.updChecked = now.Add(updateRetry - updateEvery) // offline: not another half day
	}
	a.updNote.Available, a.updNote.Latest, a.updNote.Checked = st.Available, st.Latest, now.Unix()
	a.mu.Unlock()
	a.Hub.Publish("status", nil)
	if !st.Available || !s.UpdateAutoInstall {
		return
	}
	if st.Latest == a.triedVersion() {
		return // this version was started once and the box came back with the old one: wait for a newer version
	}
	a.Log.Printf("update %s found, installing it into the other slot", st.Latest)
	a.StartUpdate(ctx)
}

// StartUpdate downloads and installs the newest version into the other slot, and tells the screen how far it is.
// There is only ever one at a time: a second call gets the one that runs.
func (a *App) StartUpdate(ctx context.Context) *Task {
	a.updStart.Lock()
	defer a.updStart.Unlock()
	if t := a.Tasks.Find("update"); t != nil {
		return t
	}
	a.mu.Lock()
	a.updNote.Error = ""
	a.mu.Unlock()
	task := a.Tasks.Start("update", "Updating", true, func(t *Task, _ func(int64, int64)) (any, error) {
		var last time.Time
		stage := ""
		a.Updater.Progress = func(s string, done, total int64) {
			a.Tasks.Stage(t, s, done, total)
			if s != stage || time.Since(last) >= 700*time.Millisecond {
				stage, last = s, time.Now()
				a.Hub.Publish("task", map[string]any{"id": t.ID, "kind": "update", "state": TaskRunning})
			}
		}
		err := a.Updater.Install(ctx, func(l string) { a.Log.Printf("update: %s", l) })
		if err == nil {
			a.MarkUpdateInstalled()
			return nil, nil
		}
		a.Log.Printf("update failed: %v", err)
		a.mu.Lock()
		a.updNote.Error = err.Error()
		a.updChecked = time.Now().Add(time.Hour - updateEvery) // a lost connection: again in an hour
		a.mu.Unlock()
		return nil, err
	})
	a.Hub.Publish("status", nil)
	return task
}

// noteVersion remembers the version that ran last, to say once that the box was updated.
func (a *App) noteVersion() {
	p := filepath.Join(a.Cfg.DataDir, "last-version")
	b, err := os.ReadFile(p)
	if old := strings.TrimSpace(string(b)); err == nil && old != a.Cfg.Version {
		a.updNote.Updated = true
		a.Log.Printf("updated from %s to %s", old, a.Cfg.Version)
	}
	if err != nil || strings.TrimSpace(string(b)) != a.Cfg.Version {
		_ = os.WriteFile(p, []byte(a.Cfg.Version), 0o600)
	}
}

// restartWait is how long an installed update waits before the box restarts by itself.
const restartWait = 10 * time.Minute

// autoRestart starts an installed update when the user allowed it and nobody can be using the box: no
// backup, no task and no card in it for restartWait.
func (a *App) autoRestart(now time.Time, s settings.Settings) {
	idle := s.UpdateAutoRestart && !a.BackupRunning() && !a.Tasks.Busy() && len(a.Media.Cards()) == 0
	a.mu.Lock()
	if !idle {
		a.updReadyAt = time.Time{}
	} else if a.updReadyAt.IsZero() {
		a.updReadyAt = now
	}
	due := idle && now.Sub(a.updReadyAt) >= restartWait
	latest := a.updNote.Latest
	if due {
		a.updReadyAt = time.Time{}
	}
	a.mu.Unlock()
	if !due {
		return
	}
	cctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	st := a.Updater.Check(cctx)
	cancel()
	if !st.Online {
		return // the new version has to prove that it gets online, so only start it while the box is
	}
	// Remembered first: if this version does not start, the box must not install it again and again.
	if err := os.WriteFile(a.triedFile(), []byte(latest+"\n"), 0o600); err != nil {
		a.Log.Printf("update: not restarting, cannot write to the data partition: %v", err)
		return
	}
	a.Log.Printf("restarting into update %s", latest)
	if err := a.PowerAction("reboot"); err != nil {
		a.Log.Printf("update: restart: %v", err)
	}
}

// trialPassed tells whether a freshly started update may stay. The box restarted into it by itself while
// it was online, so the new version has to get online as well: a version that breaks the network could
// never be repaired from afar. The page must also have opened on the box's own screen, when there is one. Everything else (a manual restart, later starts) passes.
func (a *App) trialPassed(ctx context.Context) bool {
	if a.Cfg.ManifestURL == "" || a.triedVersion() != a.Cfg.Version || !a.onTrial() {
		return true
	}
	for i := 0; i < 14; i++ { // about 7 minutes; bbx-trial restarts the box after 10
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		st := a.Updater.Check(cctx)
		cancel()
		if st.Online && (a.screenUp.Load() || !a.hasScreen()) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(a.trialPause()):
		}
	}
	return false
}

func (a *App) trialPause() time.Duration {
	if a.Cfg.RealPower {
		return 25 * time.Second
	}
	return time.Millisecond
}

// onTrial compares the running slot with the last one that was marked good.
func (a *App) onTrial() bool {
	good := "A"
	if b, err := os.ReadFile(filepath.Join(a.Cfg.DataDir, "rauc/boot-state/good")); err == nil {
		good = strings.TrimSpace(string(b))
	}
	b, err := os.ReadFile(filepath.Join(a.Cfg.ProcRoot, "cmdline"))
	if err != nil {
		return false
	}
	return strings.Contains(string(b), "root=/dev/mmcblk0p6") == (good == "A")
}

func (a *App) triedFile() string { return filepath.Join(a.Cfg.DataDir, "update-tried") }

// triedVersion is the last version the box restarted into by itself.
func (a *App) triedVersion() string {
	b, _ := os.ReadFile(a.triedFile())
	return strings.TrimSpace(string(b))
}

func (a *App) applyUpdateSettings(s settings.Settings) {
	if a.Updater != nil {
		a.Updater.Channel = s.UpdateChannel
	}
	a.mu.Lock()
	a.updChecked = time.Time{} // a changed channel is looked at again soon
	a.mu.Unlock()
}
