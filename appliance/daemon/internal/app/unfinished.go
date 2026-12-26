package app

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// A backup that was stopped, or cut short by a pulled card or lost power, is remembered with its names. When the same card
// is in again, Home offers to go on with it. The note is written when the copying starts, so that nothing has to be
// saved in the moment the power goes.

// Unfinished is a backup that did not get to its end.
type Unfinished struct {
	Drive  string `json:"drive"`
	Folder string `json:"folder"`
	Client string `json:"client"`
	Event  string `json:"event"`
	Crew   string `json:"crew"`
	Card   string `json:"card"`
}

func (a *App) unfinishedFile() string { return filepath.Join(a.Cfg.DataDir, "unfinished.json") }

func (a *App) unfinishedList() map[string]Unfinished {
	l := map[string]Unfinished{}
	if b, err := os.ReadFile(a.unfinishedFile()); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	return l
}

// noteUnfinished remembers a backup of a card, or forgets it (nil).
func (a *App) noteUnfinished(card string, u *Unfinished) {
	if card == "" {
		return
	}
	a.unfMu.Lock()
	defer a.unfMu.Unlock()
	l := a.unfinishedList()
	if _, ok := l[card]; !ok && u == nil {
		return
	}
	if delete(l, card); u != nil {
		l[card] = *u
	}
	b, _ := json.Marshal(l)
	if err := writeSynced(a.unfinishedFile(), b); err != nil {
		a.Log.Printf("could not note the running backup: %v", err)
	}
}

// writeSynced replaces a file so that it is whole even when the power goes in that moment.
func writeSynced(name string, b []byte) error {
	f, err := os.OpenFile(name+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

// unfinished returns the backup of this card that can go on: its folder must still be on the drive that is connected.
func (a *App) unfinished(card string) *Unfinished {
	if card == "" || a.BackupRunning() {
		return nil
	}
	a.unfMu.Lock()
	u, ok := a.unfinishedList()[card]
	a.unfMu.Unlock()
	drv, on := a.Media.BackupDrive()
	if !ok || !on || drv.ID != u.Drive {
		return nil
	}
	if st, err := os.Stat(filepath.Join(drv.Mount, filepath.FromSlash(u.Folder))); err != nil || !st.IsDir() {
		return nil
	}
	return &u
}
