package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bbxd/internal/settings"
	"bbxd/internal/update"
)

// UpdateNote is what the top bar and the Update card show without asking the server again.
type UpdateNote struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest,omitempty"`
	Pending   bool   `json:"pending"` // installed in the other slot, waits for a restart
	Checked   int64  `json:"checked,omitempty"`
	Error     string `json:"error,omitempty"`   // why the last try to install failed
	Updated   bool   `json:"updated,omitempty"` // this version is new here, until somebody has read it
	Back      bool   `json:"back,omitempty"`    // the new version did not stay, the old one runs again
	Other     string `json:"other,omitempty"`   // the version before, or the one that did not stay
	Eyes      bool   `json:"eyes,omitempty"`    // it stays only after OK on the box's own screen
}

const (
	updateEvery = 12 * time.Hour
	updateRetry = 5 * time.Minute
)

func (a *App) updateNote() UpdateNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := a.updNote
	n.Eyes = n.Updated && a.needsEyes()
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
			a.mu.Lock()
			a.updNote.Latest = a.Updater.Ready
			a.mu.Unlock()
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

// noteVersion compares with the version that ran last, for the message after a restart: updated, or the new version did
// not start and the old one is back. The message stays until somebody has read it.
func (a *App) noteVersion() {
	read := func(n string) string {
		b, _ := os.ReadFile(filepath.Join(a.Cfg.DataDir, n))
		return strings.TrimSpace(string(b))
	}
	now, old, want := a.Cfg.Version, read("last-version"), read("update-started")
	msg := read("update-message")
	switch {
	case old == "" && want == "":
	case want != "" && want != now, old != "" && update.CompareVersions(now, old) < 0:
		if want == "" || want == now {
			want = old
		}
		msg = "back " + want
		a.Log.Printf("version %s did not stay, %s runs again", want, now)
	case old != now && old != "":
		msg = "from " + old
		a.Log.Printf("updated from %s to %s", old, now)
	}
	if kind, v, ok := strings.Cut(msg, " "); ok {
		a.mu.Lock()
		a.updNote.Updated, a.updNote.Back = kind == "from", kind == "back"
		a.updNote.Other = v
		a.mu.Unlock()
		_ = os.WriteFile(filepath.Join(a.Cfg.DataDir, "update-message"), []byte(msg), 0o600)
	}
	_ = os.Remove(filepath.Join(a.Cfg.DataDir, "update-started"))
	if old != now {
		_ = os.WriteFile(filepath.Join(a.Cfg.DataDir, "last-version"), []byte(now), 0o600)
	}
}

// UpdateSeen: the message about the update was read.
func (a *App) UpdateSeen(onTheBox bool) {
	if a.needsEyes() {
		if !onTheBox {
			return // a phone does not show whether the box's screen works
		}
		if err := os.WriteFile(a.screenFile(), []byte(screenDrivers), 0o600); err != nil {
			a.Log.Printf("screen: %v", err)
		}
		a.Log.Printf("screen: seen and tapped, this version may stay")
	}
	a.keepOnLeave() // somebody read it on the screen and tapped: no need to wait for the trial time
	_ = os.Remove(filepath.Join(a.Cfg.DataDir, "update-message"))
	a.mu.Lock()
	a.updNote.Updated, a.updNote.Back, a.updNote.Other = false, false, ""
	a.mu.Unlock()
	a.Hub.Publish("status", nil)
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

// trialPassed tells whether a freshly started update may stay. When the box restarted into it by itself, while it was
// online, the new version has to get online as well: a version that breaks the network could never be repaired from
// afar. The screen has to work in every case, see screenProven.
func (a *App) trialPassed(ctx context.Context) bool {
	if !a.onTrial() {
		return true
	}
	online := a.Cfg.ManifestURL == "" || a.triedVersion() != a.Cfg.Version
	for i := 0; i < 17; i++ { // about 8 minutes; bbx-trial restarts the box after 10
		if !online {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			online = a.Updater.Check(cctx).Online
			cancel()
		}
		if online && a.screenProven() {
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

// screenDrivers is raised when a version starts the screen in another way. Such a version stays only when somebody taps
// OK on the box's own screen: the software cannot see that a screen is dark.
const screenDrivers = "2"

func (a *App) screenFile() string { return filepath.Join(a.Cfg.DataDir, "screen-seen") }

// hadScreen: this box has shown its start picture before, so no screen at all is a fault and not a box without one.
func (a *App) hadScreen() bool {
	st, err := os.Stat(filepath.Join(a.Cfg.DataDir, "boot-logo.raw"))
	return err == nil && st.Size() > 0
}

// needsEyes: the update waits for a tap on the box's own screen.
func (a *App) needsEyes() bool {
	return a.hadScreen() && read1(a.screenFile()) != screenDrivers && a.onTrial()
}

func (a *App) screenProven() bool {
	if a.needsEyes() {
		return false
	}
	return a.screenUp.Load() || !a.hasScreen() && !a.hadScreen()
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
