package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bbxd/internal/media"
)

// DriveAction is a request to rename, check, repair or format a drive.
type DriveAction struct {
	ID     string `json:"id"`
	Action string `json:"action"` // rename | check | repair | format
	Label  string `json:"label"`
	FSType string `json:"fstype"`
}

func (a *App) maint() *media.Maintenance {
	run := media.Runner(media.ExecRunner)
	if a.Cfg.DevRoot != "" { // development: folders stand in for drives, nothing real to run
		run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return []byte("simulated: " + name), nil
		}
	}
	if a.MaintRun != nil {
		run = a.MaintRun
	}
	return &media.Maintenance{M: a.Media, Run: run}
}

// DriveAction runs the action in the background as a task. It refuses while a backup or another
// task is running, so a drive is never pulled out from under a copy.
func (a *App) DriveAction(r DriveAction) (*Task, error) {
	if a.BackupRunning() || a.Tasks.Busy() {
		return nil, ErrBusy
	}
	d, ok := a.Media.Get(r.ID)
	if !ok {
		return nil, errors.New("no such drive")
	}
	a.Cloud.Hold(3 * time.Second) // by then the task runs and the uploads wait for it
	mt := a.maint()
	title := d.Label
	if title == "" {
		title = d.Dev
	}
	switch r.Action {
	case "rename":
		return a.Tasks.Start("drive", "Renaming "+title, true, func(t *Task, upd func(int64, int64)) (any, error) {
			return nil, mt.Rename(context.Background(), r.ID, r.Label)
		}), nil
	case "check", "repair":
		repair := r.Action == "repair"
		return a.Tasks.Start("drive", "Checking "+title, true, func(t *Task, upd func(int64, int64)) (any, error) {
			return mt.Check(context.Background(), r.ID, repair)
		}), nil
	case "format":
		return a.Tasks.Start("drive", "Formatting "+title, true, func(t *Task, upd func(int64, int64)) (any, error) {
			if err := mt.Format(context.Background(), r.ID, r.FSType, r.Label); err != nil {
				return nil, err
			}
			a.Log.Printf("formatted %s as %s", d.Dev, r.FSType)
			return nil, nil
		}), nil
	}
	return nil, fmt.Errorf("unknown action %q", r.Action)
}
