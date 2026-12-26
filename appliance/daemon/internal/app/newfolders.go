package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// The NEW badge in Files: everything a backup, a camera, a copy or a person has made since somebody looked at it. The
// folders above carry the badge too, so it leads the way: client, event, crew, card. It goes when the folder is opened.

const maxNew = 300

// NewItem is something on a drive that nobody has opened yet.
type NewItem struct {
	Medium string `json:"medium"`
	Path   string `json:"path"`
	Seen   int64  `json:"seen,omitempty"` // a single file: when it was first shown
}

func (a *App) newFile() string { return filepath.Join(a.Cfg.DataDir, "new-folders.json") }

// newList needs newMu.
func (a *App) newList() []NewItem {
	if !a.newRead {
		a.newRead = true
		if b, err := os.ReadFile(a.newFile()); err == nil {
			_ = json.Unmarshal(b, &a.newItems)
		}
	}
	return a.newItems
}

func (a *App) saveNew(l []NewItem) {
	if len(l) > maxNew {
		l = l[len(l)-maxNew:]
	}
	a.newItems = l
	b, _ := json.Marshal(l)
	if err := writeSynced(a.newFile(), b); err != nil {
		a.Log.Printf("could not note what is new: %v", err)
	}
}

// markNew gives the badge to paths on a drive. Nothing is written when they have it already.
func (a *App) markNew(medium string, paths ...string) {
	a.newMu.Lock()
	defer a.newMu.Unlock()
	l := append([]NewItem{}, a.newList()...)
	n := len(l)
next:
	for _, p := range paths {
		if p = strings.Trim(filepath.ToSlash(p), "/"); p == "" {
			continue
		}
		for _, x := range l {
			if x.Medium == medium && x.Path == p {
				continue next
			}
		}
		l = append(l, NewItem{Medium: medium, Path: p})
	}
	if len(l) != n {
		a.saveNew(l)
	}
}

// NewPaths is what carries the badge on a drive. What was deleted or renamed meanwhile is forgotten.
func (a *App) NewPaths(medium string) []string {
	d, ok := a.Media.Get(medium)
	if !ok || d.Mount == "" {
		return nil
	}
	a.newMu.Lock()
	defer a.newMu.Unlock()
	var keep []NewItem
	var out []string
	for _, x := range a.newList() {
		if x.Medium == medium {
			if _, err := os.Lstat(filepath.Join(d.Mount, filepath.FromSlash(x.Path))); os.IsNotExist(err) {
				continue
			}
			out = append(out, x.Path)
		}
		keep = append(keep, x)
	}
	if len(keep) != len(a.newItems) {
		a.saveNew(keep)
	}
	return out
}

// OpenedFolder takes the badge from a folder that somebody opens. Single files lose it the next time their folder is
// opened, two minutes later at the earliest.
func (a *App) OpenedFolder(medium, folder string) {
	folder = strings.Trim(filepath.ToSlash(filepath.Clean("/"+folder)), "/")
	d, ok := a.Media.Get(medium)
	if !ok || d.Mount == "" {
		return
	}
	a.newMu.Lock()
	defer a.newMu.Unlock()
	var keep []NewItem
	now, changed := a.Now().Unix(), false
	for _, x := range a.newList() {
		if x.Medium == medium {
			if x.Path == folder {
				changed = true
				continue
			}
			up := ""
			if i := strings.LastIndex(x.Path, "/"); i >= 0 {
				up = x.Path[:i]
			}
			if up == folder {
				if st, err := os.Lstat(filepath.Join(d.Mount, filepath.FromSlash(x.Path))); err == nil && !st.IsDir() {
					if x.Seen != 0 && (now-x.Seen > 120 || now < x.Seen) {
						changed = true
						continue
					}
					if x.Seen == 0 {
						x.Seen, changed = now, true
					}
				}
			}
		}
		keep = append(keep, x)
	}
	if changed {
		a.saveNew(keep)
	}
}
