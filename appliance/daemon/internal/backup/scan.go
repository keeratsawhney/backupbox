// Package backup is the copy engine: it plans what has to be copied (a dry run that fixes the
// total), copies resumably with a SHA-256 of every file, never overwrites (a changed file moves
// the older version to "_replaced"), and verifies by reading the destination back.
//
// The engine has no delete path for sources at all: a backup is copy-only.
package backup

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FileInfo is one file of a source or destination tree.
type FileInfo struct {
	Rel   string    `json:"rel"` // slash separated, relative to the tree root
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

var junkNames = map[string]bool{
	".Trashes": true, ".Spotlight-V100": true, "System Volume Information": true, "$RECYCLE.BIN": true,
	".fseventsd": true, ".TemporaryItems": true, ".DS_Store": true, "Thumbs.db": true, "lost+found": true,
	"FOUND.000": true, ".bbx-id": true, ".bbx-uuid": true, "desktop.ini": true,
}

// PartSuffix marks a file that is being copied.
const PartSuffix = ".bbx-part"

// SkipName reports whether a file or folder name is system junk that is never copied.
func SkipName(name string) bool {
	if junkNames[name] {
		return true
	}
	return strings.HasPrefix(name, "._") || strings.HasSuffix(name, PartSuffix)
}

// Scan lists all regular files below root (junk and symlinks skipped), sorted by path.
// Legacy ID files ("*.lbbid", "*.id") at the root are skipped as well.
func Scan(root string) ([]FileInfo, error) {
	var out []FileInfo
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil // unreadable entry: skipped here, found missing by the final check
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if SkipName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if !strings.Contains(rel, string(filepath.Separator)) && (strings.HasSuffix(name, ".lbbid") || strings.HasSuffix(name, ".id")) {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, FileInfo{Rel: filepath.ToSlash(rel), Size: st.Size(), MTime: st.ModTime()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, err
}

// SameTime compares modification times with the tolerance FAT/exFAT cards need:
// 2 s rounding, and an hour of daylight saving time.
func SameTime(a, b time.Time) bool {
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	for _, off := range []time.Duration{0, time.Hour} {
		x := d - off
		if x < 0 {
			x = -x
		}
		if x <= 2*time.Second {
			return true
		}
	}
	return false
}

// Same reports whether a file found on the destination is the same file as the source one
// (size AND date, the name alone is not enough: cameras reuse file numbers).
func Same(a FileInfo, size int64, mtime time.Time) bool {
	return a.Size == size && SameTime(a.MTime, mtime)
}

func statFile(p string) (FileInfo, bool) {
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() {
		return FileInfo{}, false
	}
	return FileInfo{Size: st.Size(), MTime: st.ModTime()}, true
}
