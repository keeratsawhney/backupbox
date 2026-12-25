// Package files is the file browser: listing with sorting, paging and search, folder sizes,
// and file operations. Everything is confined to a root (a mounted drive); ".." and symlinks
// that lead out of the root are refused.
package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"bbxd/internal/backup"
)

// ErrOutside is returned for a path that leaves the root.
var ErrOutside = errors.New("path is outside of the drive")

// Jail resolves rel below root and makes sure the real path stays inside root.
func Jail(root, rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", ErrOutside
	}
	clean := filepath.Clean("/" + filepath.ToSlash(rel))
	abs := filepath.Join(root, filepath.FromSlash(clean))
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// resolve as far as the path exists
	probe := abs
	for {
		if r, err := filepath.EvalSymlinks(probe); err == nil {
			if r != realRoot && !strings.HasPrefix(r, realRoot+string(filepath.Separator)) {
				return "", ErrOutside
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	return abs, nil
}

// Kind classifies a file by extension.
func Kind(name string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp", "bmp", "tif", "tiff":
		return "image"
	case "heic", "heif", "hif", "avif":
		return "heif"
	case "cr2", "cr3", "crw", "nef", "nrw", "arw", "srf", "sr2", "dng", "orf", "rw2", "raw", "pef", "srw", "raf", "rwl", "3fr", "fff", "arq", "crm", "erf", "iiq", "mef", "mos", "x3f", "kdc", "dcr":
		return "raw"
	case "mp4", "mov", "m4v", "mts", "m2ts", "mxf", "mkv", "3gp", "mpg", "mpeg", "avi", "mxv", "webm":
		return "video"
	case "xmp", "xml", "txt", "log", "json":
		return "text"
	}
	return "other"
}

// Entry is one row of a folder listing.
type Entry struct {
	Name   string    `json:"name"`
	Dir    bool      `json:"dir"`
	Size   int64     `json:"size"`
	MTime  int64     `json:"mtime"`
	Kind   string    `json:"kind"`
	System bool      `json:"system,omitempty"` // _replaced, _reports
	New    bool      `json:"new,omitempty"`
	mt     time.Time `json:"-"`
}

// ListOpts controls a listing.
type ListOpts struct {
	Sort     string // name, date, size, type
	Desc     bool
	Offset   int
	Limit    int      // 0 = 400
	Find     string   // jump to the first name that contains it
	NewPaths []string // what the newest backup or copy made: it and its parents carry the NEW tag
}

// Listing is the answer.
type Listing struct {
	Path    string  `json:"path"`
	Total   int     `json:"total"`
	MTime   int64   `json:"mtime,omitempty"` // of the folder itself
	Offset  int     `json:"offset"`
	Entries []Entry `json:"entries"`
	Matches []int   `json:"matches,omitempty"` // positions of names containing Find
}

func hidden(name string) bool {
	return strings.HasPrefix(name, ".") || name == "tims" || backup.SkipName(name)
}

// List reads one folder.
func List(root, rel string, o ListOpts) (*Listing, error) {
	abs, err := Jail(root, rel)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	relClean := strings.Trim(filepath.ToSlash(filepath.Clean("/"+rel)), "/")
	all := make([]Entry, 0, len(des))
	for _, d := range des {
		if hidden(d.Name()) {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		isDir := d.IsDir()
		if d.Type()&fs.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(abs, d.Name())); err == nil {
				isDir = st.IsDir()
				info = st
			} else {
				continue
			}
		}
		e := Entry{Name: d.Name(), Dir: isDir, MTime: info.ModTime().Unix(), mt: info.ModTime(), Kind: "folder"}
		if !isDir {
			e.Size, e.Kind = info.Size(), Kind(d.Name())
		}
		e.System = isDir && (d.Name() == "_replaced" || d.Name() == "_reports")
		child := strings.Trim(relClean+"/"+d.Name(), "/")
		for _, p := range o.NewPaths {
			if p = strings.Trim(p, "/"); child == p || (isDir && strings.HasPrefix(p, child+"/")) {
				e.New = true
				break
			}
		}
		all = append(all, e)
	}
	sortEntries(all, o.Sort, o.Desc)
	l := &Listing{Path: relClean, Total: len(all)}
	if st, err := os.Stat(abs); err == nil {
		l.MTime = st.ModTime().Unix()
	}
	if o.Find != "" {
		f := strings.ToLower(o.Find)
		for i, e := range all {
			if strings.Contains(strings.ToLower(e.Name), f) {
				l.Matches = append(l.Matches, i)
			}
		}
		if len(l.Matches) > 0 {
			o.Offset = l.Matches[0]
		}
	}
	lim := o.Limit
	if lim <= 0 {
		lim = 400
	}
	if o.Offset < 0 {
		o.Offset = 0
	}
	if o.Offset > len(all) {
		o.Offset = len(all)
	}
	end := o.Offset + lim
	if end > len(all) {
		end = len(all)
	}
	l.Offset, l.Entries = o.Offset, all[o.Offset:end]
	return l, nil
}

// natural comparison: "IMG_2" < "IMG_10"
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if unicode.IsDigit(rune(a[i])) && unicode.IsDigit(rune(b[j])) {
			si := i
			for i < len(a) && unicode.IsDigit(rune(a[i])) {
				i++
			}
			sj := j
			for j < len(b) && unicode.IsDigit(rune(b[j])) {
				j++
			}
			na, nb := strings.TrimLeft(a[si:i], "0"), strings.TrimLeft(b[sj:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	return len(a)-i < len(b)-j
}

func sortEntries(es []Entry, by string, desc bool) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Dir != b.Dir {
			return a.Dir // folders first, always
		}
		if a.System != b.System {
			return b.System // the box's own _replaced / _reports folders after the photographer's folders
		}
		var less, eq bool
		switch by {
		case "date":
			less, eq = a.mt.Before(b.mt), a.mt.Equal(b.mt)
		case "size":
			less, eq = a.Size < b.Size, a.Size == b.Size
		case "type":
			x, y := strings.ToLower(filepath.Ext(a.Name)), strings.ToLower(filepath.Ext(b.Name))
			less, eq = x < y, x == y || a.Dir
		default:
			less, eq = naturalLess(a.Name, b.Name), false
		}
		if eq {
			return naturalLess(a.Name, b.Name)
		}
		if desc {
			return !less
		}
		return less
	})
}

// ---------- folder size ----------

// SizeInfo is the answer of a folder size count.
type SizeInfo struct {
	Bytes    int64 `json:"bytes"`
	Files    int   `json:"files"`
	Folders  int   `json:"folders"`
	Free     int64 `json:"free"`
	Partial  bool  `json:"partial"` // stopped by the time limit, counted so far
	Computed int64 `json:"computed"`
}

// Sizer counts folder sizes lazily and remembers the result for a while.
type Sizer struct {
	mu    sync.Mutex
	cache map[string]SizeInfo
	TTL   time.Duration
	Limit time.Duration
	Now   func() time.Time
}

// NewSizer returns a Sizer with 5 minutes of cache and a 60 s limit.
func NewSizer() *Sizer {
	return &Sizer{cache: map[string]SizeInfo{}, TTL: 5 * time.Minute, Limit: 60 * time.Second, Now: time.Now}
}

// Size counts everything below abs (hidden files and thumbnail folders excluded, like in the list).
func (s *Sizer) Size(ctx context.Context, abs string, refresh bool) SizeInfo {
	if !refresh {
		s.mu.Lock()
		if c, ok := s.cache[abs]; ok && s.Now().Unix()-c.Computed < int64(s.TTL.Seconds()) {
			s.mu.Unlock()
			return c
		}
		s.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(ctx, s.Limit)
	defer cancel()
	var si SizeInfo
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			si.Partial = true
			return ctx.Err()
		}
		if err != nil || p == abs {
			return nil
		}
		if hidden(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			si.Folders++
		} else if d.Type().IsRegular() {
			si.Files++
			if info, err := d.Info(); err == nil {
				si.Bytes += info.Size()
			}
		}
		return nil
	})
	if f, err := backup.FreeBytes(abs); err == nil {
		si.Free = f
	}
	si.Computed = s.Now().Unix()
	if !si.Partial {
		s.mu.Lock()
		s.cache[abs] = si
		s.mu.Unlock()
	}
	return si
}

// ---------- operations ----------

// Mkdir creates a folder.
func Mkdir(root, rel, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	// exFAT, Windows and Macs do not take these; with a dot in front the folder would be invisible here
	if strings.ContainsAny(name, `:*?"<>|`) || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.TrimSpace(name) != name {
		return errors.New("not a valid name")
	}
	parent, err := Jail(root, rel)
	if err != nil {
		return err
	}
	return os.Mkdir(filepath.Join(parent, name), 0o755)
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return errors.New("not a valid name")
	}
	return nil
}

// Rename renames a file or folder inside its folder. It never replaces something that exists.
func Rename(root, rel, newName string) error {
	if err := validName(newName); err != nil {
		return err
	}
	abs, err := Jail(root, rel)
	if err != nil {
		return err
	}
	if abs == filepath.Clean(root) {
		return errors.New("the drive itself cannot be renamed here")
	}
	dst := filepath.Join(filepath.Dir(abs), newName)
	if _, err := os.Lstat(dst); err == nil {
		return errors.New("a file with this name exists already")
	}
	return os.Rename(abs, dst)
}

// DeleteResult is what a delete task reports.
type DeleteResult struct {
	Deleted  int      `json:"deleted"`
	Bytes    int64    `json:"bytes"`
	FreeFrom int64    `json:"free_before"`
	FreeTo   int64    `json:"free_after"`
	NotGone  []string `json:"not_deleted"`
}

// Delete removes files and folders (symlinks are removed, never what they point to), then looks
// again: whatever is still there is deleted once more and reported when it stays.
func Delete(ctx context.Context, root string, rels []string, progress func(done, total int)) (DeleteResult, error) {
	var res DeleteResult
	var paths []string
	for _, r := range rels {
		abs, err := Jail(root, r)
		if err != nil {
			return res, err
		}
		if abs == filepath.Clean(root) {
			return res, errors.New("refusing to delete a whole drive")
		}
		paths = append(paths, abs)
	}
	res.FreeFrom, _ = backup.FreeBytes(root)
	total := 0
	for _, p := range paths {
		filepath.WalkDir(p, func(_ string, d fs.DirEntry, _ error) error { total++; return nil })
	}
	done := 0
	for _, p := range paths {
		var files []string
		filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files = append(files, q)
			}
			return nil
		})
		for _, f := range files {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			if st, err := os.Lstat(f); err == nil && st.Mode().IsRegular() {
				res.Bytes += st.Size()
			}
			if err := os.Remove(f); err == nil {
				res.Deleted++
			}
			done++
			if progress != nil {
				progress(done, total)
			}
		}
		// folders, deepest first
		var dirs []string
		filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				dirs = append(dirs, q)
			}
			return nil
		})
		sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
		for _, d := range dirs {
			_ = os.Remove(d)
			done++
		}
		// look again
		if _, err := os.Lstat(p); err == nil {
			_ = os.RemoveAll(p)
			if _, err := os.Lstat(p); err == nil {
				res.NotGone = append(res.NotGone, p)
			}
		}
	}
	res.FreeTo, _ = backup.FreeBytes(root)
	return res, nil
}

// CopyResult is the result of copying a selection.
type CopyResult struct {
	Reports  []*backup.Report `json:"reports"`
	Complete bool             `json:"complete"`
}

// Copy copies the selected files and folders (relative to srcRoot) into the folder destRel of
// destRoot, with the backup engine: every file is verified, a different file of the same name
// moves the older one to _replaced, nothing is overwritten. Copying a folder into itself is refused.
func Copy(ctx context.Context, srcRoot string, rels []string, destRoot, destRel string, progress func(backup.Progress)) (*CopyResult, error) {
	dest, err := Jail(destRoot, destRel)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	res := &CopyResult{Complete: true}
	// first check everything, then copy
	type job struct{ opt backup.Options }
	var jobs []job
	for _, r := range rels {
		abs, err := Jail(srcRoot, r)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(abs)
		if err != nil {
			return nil, err
		}
		if st.IsDir() {
			target := filepath.Join(dest, filepath.Base(abs))
			if ra, e1 := filepath.EvalSymlinks(abs); e1 == nil {
				if rd, e2 := filepath.EvalSymlinks(dest); e2 == nil && (rd == ra || strings.HasPrefix(rd+string(filepath.Separator), ra+string(filepath.Separator))) {
					return nil, errors.New("cannot copy a folder into itself")
				}
			}
			jobs = append(jobs, job{backup.Options{Src: abs, DstRoot: target}})
		} else {
			name := filepath.Base(abs)
			jobs = append(jobs, job{backup.Options{Src: filepath.Dir(abs), DstRoot: dest, Filter: func(rel string) bool { return rel == name }}})
		}
	}
	// one count for everything that was selected, not a new one for each item
	var plans []*backup.Plan
	var all backup.Progress
	for _, j := range jobs {
		p, err := backup.MakePlan(ctx, j.opt)
		if err != nil {
			return res, err
		}
		plans = append(plans, p)
		all.TotalBytes += p.TotalBytes
		all.TotalFiles += p.NewFiles()
	}
	for _, p := range plans {
		plan := p
		rep, err := backup.Run(ctx, plan, func(x backup.Progress) {
			if progress == nil {
				return
			}
			sum := all
			sum.Phase, sum.Current, sum.Speed, sum.Elapsed, sum.ETA = x.Phase, x.Current, x.Speed, x.Elapsed, -1
			sum.DoneBytes, sum.DoneFiles = all.DoneBytes+x.DoneBytes, all.DoneFiles+x.DoneFiles
			if all.TotalBytes > 0 {
				sum.Percent = (float64(all.DoneBytes)*100 + x.Percent*float64(plan.TotalBytes)) / float64(all.TotalBytes)
			}
			if x.Speed > 0 {
				sum.ETA = int(float64(all.TotalBytes-sum.DoneBytes) / x.Speed)
			}
			progress(sum)
		})
		all.DoneBytes += plan.TotalBytes
		all.DoneFiles += plan.NewFiles()
		res.Reports = append(res.Reports, rep)
		if rep != nil && !rep.Complete {
			res.Complete = false
		}
		if err != nil {
			res.Complete = false
			return res, err
		}
	}
	return res, nil
}
