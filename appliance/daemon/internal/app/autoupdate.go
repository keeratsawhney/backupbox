package app

import (
	"context"
	"time"

	"bbxd/internal/settings"
)

// UpdateNote is what the top bar and the Update card show without asking the server again.
type UpdateNote struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest,omitempty"`
	Pending   bool   `json:"pending"` // installed in the other slot, waits for a restart
	Checked   int64  `json:"checked,omitempty"`
}

const updateEvery = 12 * time.Hour

func (a *App) updateNote() UpdateNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := a.updNote
	n.Pending = a.updPending
	return n
}

// autoUpdateTick is called every minute. It looks for a new version about twice a day and, only when
// the user turned that on and the box is idle, installs it into the other slot. It never restarts the
// box: a restart in the middle of a shoot day is the user's decision.
func (a *App) autoUpdateTick(ctx context.Context, now time.Time) {
	s := a.Settings.Get()
	if a.Cfg.ManifestURL == "" || !s.UpdateAutoCheck || a.UpdatePending() {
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
	a.updNote = UpdateNote{Available: st.Available, Latest: st.Latest, Checked: now.Unix()}
	a.mu.Unlock()
	a.Hub.Publish("status", nil)
	if !st.Available || !s.UpdateAutoInstall {
		return
	}
	a.Log.Printf("update %s found, installing it into the other slot", st.Latest)
	a.Tasks.Start("update", "Updating", true, func(t *Task, upd func(int64, int64)) (any, error) {
		err := a.Updater.Install(ctx, func(l string) { a.Log.Printf("update: %s", l) })
		if err == nil {
			a.MarkUpdateInstalled()
			a.Hub.Publish("status", nil)
		}
		return nil, err
	})
}

func (a *App) applyUpdateSettings(s settings.Settings) {
	if a.Updater != nil {
		a.Updater.Channel = s.UpdateChannel
	}
	a.mu.Lock()
	a.updChecked = time.Time{} // a changed channel is looked at again soon
	a.mu.Unlock()
}
