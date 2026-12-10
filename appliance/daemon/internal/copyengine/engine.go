// Package copyengine is the backup copy engine: it copies only files that are
// not yet known for a card, never overwrites anything, verifies every file
// with SHA-256 by re-reading the destination, can resume interrupted files,
// and writes a history log.
package copyengine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"backupbox.local/appliance/daemon/internal/registry"
)

// PartSuffix marks an unfinished destination file.
const PartSuffix = ".bbx-part"

// ErrNoSpace is returned before copying when the target is too small.
var ErrNoSpace = errors.New("not enough free space on backup drive")

// skipNames are never copied (OS/system junk and our own ID file).
var skipNames = map[string]bool{
	registry.IDFileName: true, "System Volume Information": true, "$RECYCLE.BIN": true,
	".Trashes": true, ".Spotlight-V100": true, ".fseventsd": true, "lost+found": true,
	".TemporaryItems": true, "Thumbs.db": true, ".DS_Store": true,
}

// Registry is the part of the card registry the engine needs.
type Registry interface {
	WasCopied(cardID string, k registry.FileKey) bool
	RecordFile(cardID string, k registry.FileKey, dest, sha string)
	Flush() error
}

// Job describes one copy run.
type Job struct {
	ID          string
	CardID      string
	CardName    string
	SourceRoot  string // mounted card
	TargetRoot  string // root of the backup drive
	DestRel     string // card folder relative to TargetRoot (client/event/crew/card)
	Registry    Registry
	History     HistoryWriter
	BufSize     int                          // default 1 MiB
	ReportEvery time.Duration                // min interval between progress reports (default 200ms)
	MaxBps      int64                        // DEV ONLY: limit copy speed in bytes/s, 0 = unlimited
	FreeBytes   func(string) (uint64, error) // default statfs
	Now         func() time.Time             // default time.Now
}

// PlanFile is one file that will be copied.
type PlanFile struct {
	Rel   string `json:"rel"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
}

// Plan lists what a run would copy.
type Plan struct {
	Files       []PlanFile `json:"-"`
	NewFiles    int        `json:"new_files"`
	NewBytes    int64      `json:"new_bytes"`
	KnownFiles  int        `json:"known_files"`
	KnownBytes  int64      `json:"known_bytes"`
	TotalOnCard int        `json:"total_on_card"`
}

// Progress is reported periodically while running.
type Progress struct {
	FilesDone  int     `json:"files_done"`
	FilesTotal int     `json:"files_total"`
	BytesDone  int64   `json:"bytes_done"`
	BytesTotal int64   `json:"bytes_total"`
	Current    string  `json:"current"`
	Phase      string  `json:"phase"` // copying | verifying
	Rate       float64 `json:"rate_bps"`
	ETA        float64 `json:"eta_s"`
}

// FileError is a failed file.
type FileError struct {
	Rel string `json:"rel"`
	Err string `json:"error"`
}

// Result summarises a run.
type Result struct {
	Copied    int         `json:"copied"`
	Identical int         `json:"identical"` // already on target with same content
	Failed    int         `json:"failed"`
	Renamed   int         `json:"renamed"` // collision: stored under another name
	Bytes     int64       `json:"bytes"`
	Errors    []FileError `json:"errors,omitempty"`
	Cancelled bool        `json:"cancelled"`
}

func (j *Job) defaults() {
	if j.BufSize <= 0 {
		j.BufSize = 1 << 20
	}
	if j.ReportEvery <= 0 {
		j.ReportEvery = 200 * time.Millisecond
	}
	if j.FreeBytes == nil {
		j.FreeBytes = freeBytes
	}
	if j.Now == nil {
		j.Now = time.Now
	}
}

func freeBytes(p string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// BuildPlan scans the card and decides which files are new. It reads only
// directory metadata, never file contents.
func BuildPlan(ctx context.Context, j *Job) (*Plan, error) {
	j.defaults()
	p := &Plan{}
	err := filepath.WalkDir(j.SourceRoot, func(fp string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil // unreadable entry: skip, do not abort the scan
		}
		if skipNames[d.Name()] && fp != j.SourceRoot {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // dirs recursed by WalkDir; symlinks/devices ignored
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(j.SourceRoot, fp)
		rel = filepath.ToSlash(rel)
		p.TotalOnCard++
		k := registry.FileKey{Rel: rel, Size: info.Size(), MTime: info.ModTime().Unix()}
		if j.Registry.WasCopied(j.CardID, k) {
			p.KnownFiles++
			p.KnownBytes += info.Size()
			return nil
		}
		p.Files = append(p.Files, PlanFile{Rel: rel, Size: info.Size(), MTime: k.MTime})
		p.NewFiles++
		p.NewBytes += info.Size()
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(p.Files, func(a, b int) bool { return p.Files[a].Rel < p.Files[b].Rel })
	return p, nil
}

// Run executes the plan. Cancelling ctx stops promptly and leaves resumable
// partial files; it is not an error (Result.Cancelled is set).
func Run(ctx context.Context, j *Job, plan *Plan, report func(Progress)) (Result, error) {
	j.defaults()
	var res Result
	if err := validateRel(j.DestRel); err != nil {
		return res, err
	}
	free, err := j.FreeBytes(j.TargetRoot)
	if err != nil {
		return res, fmt.Errorf("target not available: %w", err)
	}
	// Partial files already on disk count towards what is already written.
	if uint64(plan.NewBytes) > free {
		return res, fmt.Errorf("%w: need %d bytes, %d free", ErrNoSpace, plan.NewBytes, free)
	}
	destBase := filepath.Join(j.TargetRoot, filepath.FromSlash(j.DestRel))
	if err := os.MkdirAll(destBase, 0o755); err != nil {
		return res, err
	}
	meter := NewMeter(4*time.Second, nil)
	prog := Progress{FilesTotal: len(plan.Files), BytesTotal: plan.NewBytes, Phase: "copying"}
	lastReport := time.Time{}
	emit := func(force bool) {
		if report == nil {
			return
		}
		now := time.Now()
		if !force && now.Sub(lastReport) < j.ReportEvery {
			return
		}
		lastReport = now
		meter.Add(prog.BytesDone)
		prog.Rate = meter.Rate()
		prog.ETA = meter.ETA(prog.BytesTotal - prog.BytesDone)
		report(prog)
	}
	emit(true)

	for _, pf := range plan.Files {
		if ctx.Err() != nil {
			res.Cancelled = true
			break
		}
		prog.Current = pf.Rel
		before := prog.BytesDone
		out, err := copyOne(ctx, j, destBase, pf, &prog, emit)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				res.Cancelled = true
				break
			}
			res.Failed++
			res.Errors = append(res.Errors, FileError{pf.Rel, err.Error()})
			j.writeHistory(Record{Rel: pf.Rel, Size: pf.Size, Status: "failed", Error: err.Error()})
			// account the file as handled so progress reaches 100%
			prog.BytesDone = before + pf.Size
			prog.FilesDone++
			if errors.Is(err, syscall.ENOSPC) {
				res.Cancelled = true
				res.Errors = append(res.Errors, FileError{"", "backup drive is full"})
				break
			}
			continue
		}
		prog.BytesDone = before + pf.Size
		prog.FilesDone++
		switch {
		case out.identical:
			res.Identical++
		default:
			res.Copied++
			res.Bytes += pf.Size
		}
		if out.renamed {
			res.Renamed++
		}
		emit(false)
	}
	j.History.Sync()
	_ = j.Registry.Flush()
	emit(true)
	return res, nil
}

type outcome struct{ identical, renamed bool }

func (j *Job) writeHistory(r Record) {
	if j.History == nil {
		return
	}
	r.Time = j.Now().UTC()
	r.JobID, r.CardID, r.CardName = j.ID, j.CardID, j.CardName
	_ = j.History.Write(r)
}

func copyOne(ctx context.Context, j *Job, destBase string, pf PlanFile, prog *Progress, emit func(bool)) (outcome, error) {
	var out outcome
	srcPath := filepath.Join(j.SourceRoot, filepath.FromSlash(pf.Rel))
	src, err := os.Open(srcPath)
	if err != nil {
		return out, err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return out, err
	}
	size := st.Size()
	mtime := st.ModTime()

	finalPath := filepath.Join(destBase, filepath.FromSlash(pf.Rel))
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return out, err
	}

	// Pick a destination name. Never overwrite: an existing file with the same
	// content means "already there"; different content gets a numbered name.
	var srcSum string // computed lazily
	candidate := finalPath
	for n := 0; ; n++ {
		if n > 0 {
			candidate = numbered(finalPath, n)
		}
		di, err := os.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return out, err
		}
		if di.Mode().IsRegular() && di.Size() == size {
			if srcSum == "" {
				if srcSum, err = hashFile(ctx, srcPath); err != nil {
					return out, err
				}
			}
			ds, err := hashFile(ctx, candidate)
			if err != nil {
				return out, err
			}
			if ds == srcSum {
				out.identical = true
				j.Registry.RecordFile(j.CardID, registry.FileKey{Rel: pf.Rel, Size: pf.Size, MTime: pf.MTime}, relDest(j, candidate), srcSum)
				j.writeHistory(Record{Rel: pf.Rel, Dest: relDest(j, candidate), Size: size, SHA256: srcSum, Status: "identical"})
				return out, nil
			}
		}
		if n > 10000 {
			return out, errors.New("too many name collisions")
		}
	}
	out.renamed = candidate != finalPath
	final := candidate
	part := final + PartSuffix

	// Resume if a verified prefix exists.
	h := sha256.New()
	var offset int64
	if pi, err := os.Stat(part); err == nil && pi.Mode().IsRegular() && pi.Size() > 0 && pi.Size() <= size {
		if ok := prefixMatches(ctx, src, part, pi.Size(), h); ok {
			offset = pi.Size()
		} else {
			h.Reset()
		}
	}
	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	dst, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return out, err
	}
	closed := false
	defer func() {
		if !closed {
			dst.Close()
		}
	}()
	if _, err := src.Seek(offset, io.SeekStart); err != nil {
		return out, err
	}
	if _, err := dst.Seek(offset, io.SeekStart); err != nil {
		return out, err
	}
	prog.BytesDone += offset // resumed bytes count as done

	buf := make([]byte, j.BufSize)
	written := offset
	for {
		if err := ctx.Err(); err != nil {
			dst.Sync()
			return out, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return out, werr
			}
			written += int64(n)
			prog.BytesDone += int64(n)
			if j.MaxBps > 0 {
				time.Sleep(time.Duration(float64(n) / float64(j.MaxBps) * float64(time.Second)))
			}
			emit(false)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return out, rerr
		}
	}
	if err := dst.Sync(); err != nil {
		return out, err
	}
	dropCache(dst)
	if err := dst.Close(); err != nil {
		return out, err
	}
	closed = true
	srcSum = hex.EncodeToString(h.Sum(nil))

	// Verify: re-read the destination and compare checksums.
	prog.Phase = "verifying"
	// verification re-reads bytes; do not move BytesDone again
	got, err := hashFile(ctx, part)
	prog.Phase = "copying"
	if err != nil {
		return out, err
	}
	if got != srcSum || written != size {
		os.Remove(part)
		return out, fmt.Errorf("verify failed (source changed or write error)")
	}
	_ = os.Chtimes(part, mtime, mtime)
	if err := os.Rename(part, final); err != nil {
		return out, err
	}
	syncDir(filepath.Dir(final))
	// Source file may have changed while we copied: key on what we copied.
	j.Registry.RecordFile(j.CardID, registry.FileKey{Rel: pf.Rel, Size: size, MTime: mtime.Unix()}, relDest(j, final), srcSum)
	j.writeHistory(Record{Rel: pf.Rel, Dest: relDest(j, final), Size: size, SHA256: srcSum, Status: "copied", Resumed: offset, Renamed: out.renamed})
	return out, nil
}

func relDest(j *Job, abs string) string {
	r, err := filepath.Rel(j.TargetRoot, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(r)
}

func numbered(p string, n int) string {
	ext := path.Ext(p)
	return fmt.Sprintf("%s_%d%s", strings.TrimSuffix(p, ext), n, ext)
}

func validateRel(rel string) error {
	if rel == "" {
		return errors.New("empty destination")
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid destination %q", rel)
		}
	}
	return nil
}

// prefixMatches checks that the first n bytes of src equal those of part, and
// leaves h holding the hash state of those n source bytes so hashing can
// continue from there.
func prefixMatches(ctx context.Context, src *os.File, part string, n int64, h hash.Hash) bool {
	pf, err := os.Open(part)
	if err != nil {
		return false
	}
	defer pf.Close()
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return false
	}
	ha := sha256.New()
	if _, err := io.Copy(ha, io.LimitReader(&ctxReader{ctx, pf}, n)); err != nil {
		return false
	}
	if _, err := io.Copy(h, io.LimitReader(&ctxReader{ctx, src}, n)); err != nil {
		return false
	}
	return bytes.Equal(ha.Sum(nil), h.Sum(nil))
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func hashFile(ctx context.Context, p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, &ctxReader{ctx, f}); err != nil {
		return "", err
	}
	dropCache(f)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func syncDir(d string) {
	if f, err := os.Open(d); err == nil {
		f.Sync()
		f.Close()
	}
}

// dropCache asks the kernel to forget cached pages so verification re-reads
// from the device instead of RAM (best effort, Linux only).
func dropCache(f *os.File) {
	syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 4 /* POSIX_FADV_DONTNEED */, 0, 0)
}
