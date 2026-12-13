// Package files provides safe, read-only browsing of the backup drive.
package files

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var ErrOutside = errors.New("path outside backup drive")

// SafeJoin resolves rel under root and refuses anything that escapes it,
// including through symlinks.
func SafeJoin(root, rel string) (string, error) {
	clean := filepath.Join("/", filepath.FromSlash(rel))
	full := filepath.Join(root, clean)
	rr, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// Evaluate as much of the path as exists.
	probe := full
	for {
		if rp, err := filepath.EvalSymlinks(probe); err == nil {
			if rp != rr && !strings.HasPrefix(rp, rr+string(filepath.Separator)) {
				return "", ErrOutside
			}
			break
		}
		next := filepath.Dir(probe)
		if next == probe {
			break
		}
		probe = next
	}
	return full, nil
}

// Entry is one directory entry.
type Entry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
}

// Hidden entries are internal bookkeeping, not user data.
func hidden(name string) bool {
	return name == ".backupbox" || strings.HasSuffix(name, ".bbx-part") || name == "lost+found" || strings.HasPrefix(name, ".")
}

// List returns directories first, then files, each sorted by name.
func List(root, rel string) ([]Entry, error) {
	dir, err := SafeJoin(root, rel)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, d := range des {
		if hidden(d.Name()) {
			continue
		}
		info, err := d.Info()
		if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		out = append(out, Entry{Name: d.Name(), Dir: info.IsDir(), Size: info.Size(), MTime: info.ModTime().Unix()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}
