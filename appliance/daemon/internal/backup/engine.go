package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Errors the caller can tell apart.
var (
	ErrNoSpace    = errors.New("not enough free space on the backup drive")
	ErrSourceLost = errors.New("source is gone (card removed?)")
	ErrVerify     = errors.New("file does not match after copying")
)

// Options describes one run: copy the files below Src into DstRoot (the folder of this card or a mirror).
type Options struct {
	Src     string   // root of the card (or of the folder that is mirrored)
	DstRoot string   // folder the files go to (created when data is copied)
	Earlier []string // folders of earlier backups of the same card on the same drive (absolute)
	Deep    bool     // also re-hash the files that were found already in DstRoot
	Now     func() time.Time
	Free    func(path string) (int64, error)
	Chunk   int                          // bytes per read, default 1 MiB
	Hook    func(rel string, done int64) // called after every chunk (tests, live counters)
	Filter  func(rel string) bool        // only files for which it returns true are considered (nil = all)
}

func (o *Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// Item is a file that will be copied.
type Item struct {
	FileInfo
	Replace bool `json:"replace"` // a different version is at the destination: it is moved to _replaced first
}

// Plan is the result of the dry run. The total is fixed here and never changes.
type Plan struct {
	Opt          Options
	Files        []FileInfo        // everything on the source
	ToCopy       []Item            // new or changed
	Already      map[string]string // rel -> where it was found ("" = in DstRoot, else the earlier folder)
	TotalBytes   int64             // bytes to copy
	AlreadyBytes int64
	Replaces     int
}

// NewFiles is the number of files that will be copied.
func (p *Plan) NewFiles() int { return len(p.ToCopy) }

// MakePlan lists the source and decides, file by file, whether it has to be copied.
func MakePlan(ctx context.Context, o Options) (*Plan, error) {
	files, err := Scan(o.Src)
	if err != nil {
		return nil, fmt.Errorf("reading source: %w", err)
	}
	if o.Filter != nil {
		kept := files[:0:0]
		for _, f := range files {
			if o.Filter(f.Rel) {
				kept = append(kept, f)
			}
		}
		files = kept
	}
	p := &Plan{Opt: o, Files: files, Already: map[string]string{}}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 1. the folder of this backup (an interrupted run, or the same card shot further)
		if d, ok := statFile(filepath.Join(o.DstRoot, filepath.FromSlash(f.Rel))); ok {
			if Same(d, f.Size, f.MTime) {
				p.Already[f.Rel] = ""
				p.AlreadyBytes += f.Size
				continue
			}
			p.ToCopy = append(p.ToCopy, Item{FileInfo: f, Replace: true})
			p.TotalBytes += f.Size
			p.Replaces++
			continue
		}
		// 2. earlier folders of this card on the same drive
		found := false
		for _, e := range o.Earlier {
			if d, ok := statFile(filepath.Join(e, filepath.FromSlash(f.Rel))); ok && Same(d, f.Size, f.MTime) {
				p.Already[f.Rel] = e
				p.AlreadyBytes += f.Size
				found = true
				break
			}
		}
		if found {
			continue
		}
		p.ToCopy = append(p.ToCopy, Item{FileInfo: f})
		p.TotalBytes += f.Size
	}
	return p, nil
}

// Report is the per-backup report.
type Report struct {
	Started      time.Time `json:"started"`
	Finished     time.Time `json:"finished"`
	Folder       string    `json:"folder"`
	SourceFiles  int       `json:"source_files"`
	SourceBytes  int64     `json:"source_bytes"`
	Copied       int       `json:"copied"`
	CopiedBytes  int64     `json:"copied_bytes"`
	Already      int       `json:"already"` // not copied again: found unchanged on the drive
	Replaced     int       `json:"replaced"`
	Verified     int       `json:"verified"` // copied files read back and equal + files found unchanged
	Missing      []string  `json:"missing"`
	Errors       []string  `json:"errors"`
	Complete     bool      `json:"complete"` // every file of the source is on the drive and verified
	Full         bool      `json:"full"`     // nothing was left out because it was backed up before
	ReportFile   string    `json:"report_file,omitempty"`
	Interrupted  bool      `json:"interrupted,omitempty"`
	ReplacedPath string    `json:"replaced_path,omitempty"`
}

// Run copies the planned files. progress is called often; the numbers are already smoothed.
func Run(ctx context.Context, p *Plan, progress func(Progress)) (*Report, error) {
	o := p.Opt
	start := o.now()
	rep := &Report{Started: start, SourceFiles: len(p.Files), Missing: []string{}, Errors: []string{}}
	for _, f := range p.Files {
		rep.SourceBytes += f.Size
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	free := o.Free
	if free == nil {
		free = FreeBytes
	}
	if len(p.ToCopy) > 0 {
		base := o.DstRoot
		for {
			if _, err := os.Stat(base); err == nil {
				break
			}
			if parent := filepath.Dir(base); parent != base {
				base = parent
			} else {
				break
			}
		}
		if fb, err := free(base); err == nil && fb < p.TotalBytes+p.TotalBytes/100 {
			return rep, fmt.Errorf("%w: %d MB needed, %d MB free", ErrNoSpace, p.TotalBytes>>20, fb>>20)
		}
	}

	est := NewEstimator(p.TotalBytes, start)
	stamp := start.Format("2006-01-02_150405")
	var done int64
	var doneFiles int
	var lastEmit time.Time
	emit := func(phase, cur string, force bool) {
		now := o.now()
		if !force && now.Sub(lastEmit) < 250*time.Millisecond {
			return
		}
		lastEmit = now
		pct, speed, eta := est.Update(now, done)
		progress(Progress{Phase: phase, TotalBytes: p.TotalBytes, DoneBytes: done, TotalFiles: len(p.ToCopy), DoneFiles: doneFiles,
			Percent: pct, Speed: speed, ETA: eta, Elapsed: int(now.Sub(start).Seconds()), Current: cur})
	}
	emit("copying", "", true)

	copied := map[string]bool{}
	var runErr error
	waits := 3
	for _, it := range p.ToCopy {
		if err := ctx.Err(); err != nil {
			runErr = err
			rep.Interrupted = true
			break
		}
		before := done
		err := copyFile(ctx, o, it, stamp, &done, func() {
			if o.Hook != nil {
				o.Hook(it.Rel, done)
			}
			emit("copying", it.Rel, false)
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				runErr = err
				rep.Interrupted = true
				break
			}
			done = before + it.Size // keep the bar honest: this file is accounted for (and reported missing)
			if gone(ctx, o.Src, &waits) {
				runErr = ErrSourceLost
				rep.Errors = append(rep.Errors, ErrSourceLost.Error())
				break
			}
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", it.Rel, err))
			continue
		}
		copied[it.Rel] = true
		rep.Copied++
		rep.CopiedBytes += it.Size
		if it.Replace {
			rep.Replaced++
		}
		doneFiles++
		emit("copying", it.Rel, true)
	}
	if rep.Replaced > 0 {
		rep.ReplacedPath = filepath.Join(o.DstRoot, "_replaced", stamp)
	}

	// the check of the backup: every file of the source must be on the drive and verified
	if runErr == nil {
		emit("verifying", "", true)
		for _, f := range p.Files {
			if err := ctx.Err(); err != nil {
				runErr = err
				rep.Interrupted = true
				break
			}
			switch {
			case copied[f.Rel]:
				rep.Verified++ // hashed while copying and again after reading the copy back
			case p.Already[f.Rel] == "" && alreadyHere(p, f):
				if o.Deep {
					ok, _ := sameContent(filepath.Join(o.Src, filepath.FromSlash(f.Rel)), filepath.Join(o.DstRoot, filepath.FromSlash(f.Rel)))
					if !ok {
						rep.Missing = append(rep.Missing, f.Rel)
						continue
					}
				}
				rep.Verified++
				rep.Already++
			case p.Already[f.Rel] != "":
				if d, ok := statFile(filepath.Join(p.Already[f.Rel], filepath.FromSlash(f.Rel))); ok && Same(d, f.Size, f.MTime) {
					rep.Verified++
					rep.Already++
				} else {
					rep.Missing = append(rep.Missing, f.Rel)
				}
			default:
				rep.Missing = append(rep.Missing, f.Rel)
			}
		}
	}
	sort.Strings(rep.Missing)
	rep.Complete = runErr == nil && len(rep.Missing) == 0 && len(rep.Errors) == 0
	rep.Full = rep.Already == 0 || allHere(p)
	rep.Finished = o.now()
	if runErr == nil {
		done = p.TotalBytes
		emit("done", "", true)
	}
	if runErr == nil || len(p.ToCopy) > 0 {
		writeReport(o, rep, stamp)
	}
	return rep, runErr
}

// gone tells whether the card was pulled out. Its folder disappears a moment after the first read error, so the first
// errors wait for that; a card with a damaged file goes on after the wait.
func gone(ctx context.Context, src string, waits *int) bool {
	for n := 0; ; n++ {
		if _, err := os.Stat(src); err != nil {
			return true
		}
		if *waits <= 0 || n >= 30 || ctx.Err() != nil {
			*waits--
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func alreadyHere(p *Plan, f FileInfo) bool {
	d, ok := statFile(filepath.Join(p.Opt.DstRoot, filepath.FromSlash(f.Rel)))
	return ok && Same(d, f.Size, f.MTime)
}

func allHere(p *Plan) bool {
	for _, w := range p.Already {
		if w != "" {
			return false
		}
	}
	return true
}

// copyFile copies one file: to "<name>.bbx-part", resuming a verified prefix, hashing the source,
// reading the copy back with the page cache dropped, then an atomic rename.
func copyFile(ctx context.Context, o Options, it Item, stamp string, done *int64, tick func()) error {
	chunk := o.Chunk
	if chunk <= 0 {
		chunk = 1 << 20
	}
	src := filepath.Join(o.Src, filepath.FromSlash(it.Rel))
	dst := filepath.Join(o.DstRoot, filepath.FromSlash(it.Rel))
	part := dst + PartSuffix
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if st.Size() != it.Size || !SameTime(st.ModTime(), it.MTime) {
		// the card changed under us since the plan: take what it is now
		it.Size, it.MTime = st.Size(), st.ModTime()
	}
	out, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	h := sha256.New()
	var offset int64
	// resume: the part file is only trusted as far as it is byte-identical to the source
	if pst, err := out.Stat(); err == nil && pst.Size() > 0 && pst.Size() <= it.Size {
		offset, err = verifyPrefix(in, out, h, pst.Size(), chunk)
		if err != nil {
			return err
		}
	}
	if err := out.Truncate(offset); err != nil {
		return err
	}
	if _, err := in.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if _, err := out.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	*done += offset
	buf := make([]byte, chunk)
	for offset < it.Size {
		if err := ctx.Err(); err != nil {
			return err // the part file stays for the next run
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			offset += int64(n)
			*done += int64(n)
			tick()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if offset != it.Size {
		return fmt.Errorf("short read: %d of %d bytes", offset, it.Size)
	}
	want := h.Sum(nil)
	if err := out.Sync(); err != nil {
		return err
	}
	dropCache(out)
	// read back from the destination and compare
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	rh := sha256.New()
	if _, err := io.CopyBuffer(rh, io.LimitReader(out, it.Size), buf); err != nil {
		return err
	}
	if !bytes.Equal(rh.Sum(nil), want) {
		out.Close()
		os.Remove(part)
		return ErrVerify
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(part, it.MTime, it.MTime); err != nil {
		return err
	}
	if it.Replace {
		if err := moveToReplaced(o.DstRoot, it.Rel, stamp); err != nil {
			return err
		}
	} else if _, err := os.Lstat(dst); err == nil {
		// never overwrite: something appeared at the destination since the plan
		if err := moveToReplaced(o.DstRoot, it.Rel, stamp); err != nil {
			return err
		}
	}
	return os.Rename(part, dst)
}

// verifyPrefix compares the first n bytes of out with in, hashing them into h. It returns the
// length that matches (0 when the part file is not a prefix of the source).
func verifyPrefix(in, out *os.File, h io.Writer, n int64, chunk int) (int64, error) {
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	a, b := make([]byte, chunk), make([]byte, chunk)
	var pos int64
	for pos < n {
		want := int64(chunk)
		if n-pos < want {
			want = n - pos
		}
		na, err := io.ReadFull(in, a[:want])
		if err != nil {
			return 0, nil
		}
		nb, err := io.ReadFull(out, b[:want])
		if err != nil || na != nb || !bytes.Equal(a[:na], b[:nb]) {
			return 0, nil
		}
		pos += int64(na)
	}
	// the prefix is good: replay it into the caller's hash
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	if _, err := io.CopyN(h, in, n); err != nil {
		return 0, err
	}
	return n, nil
}

func moveToReplaced(root, rel, stamp string) error {
	from := filepath.Join(root, filepath.FromSlash(rel))
	to := filepath.Join(root, "_replaced", stamp, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	cand := to
	for i := 1; ; i++ {
		if _, err := os.Lstat(cand); os.IsNotExist(err) {
			break
		}
		cand = fmt.Sprintf("%s.%d", to, i)
	}
	return os.Rename(from, cand)
}

func sameContent(a, b string) (bool, error) {
	ha, err := hashFile(a)
	if err != nil {
		return false, err
	}
	hb, err := hashFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(ha, hb), nil
}

func hashFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func writeReport(o Options, r *Report, stamp string) {
	dir := filepath.Join(o.DstRoot, "_reports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Backup report\n=============\n")
	fmt.Fprintf(&sb, "Folder:      %s\n", filepath.Base(o.DstRoot))
	fmt.Fprintf(&sb, "Started:     %s\nFinished:    %s\n", r.Started.Format(time.RFC3339), r.Finished.Format(time.RFC3339))
	fmt.Fprintf(&sb, "Card files:  %d (%d MB)\n", r.SourceFiles, r.SourceBytes>>20)
	fmt.Fprintf(&sb, "Copied:      %d (%d MB), %d replaced older versions kept in _replaced\n", r.Copied, r.CopiedBytes>>20, r.Replaced)
	fmt.Fprintf(&sb, "Already on the drive, not copied again: %d\n", r.Already)
	fmt.Fprintf(&sb, "Verified:    %d of %d\n", r.Verified, r.SourceFiles)
	if r.Complete {
		sb.WriteString("Result:      COMPLETE. Every file of the card is on the backup drive and verified.\n")
	} else {
		sb.WriteString("Result:      INCOMPLETE. Do not format the card.\n")
	}
	for _, m := range r.Missing {
		fmt.Fprintf(&sb, "  MISSING: %s\n", m)
	}
	for _, e := range r.Errors {
		fmt.Fprintf(&sb, "  ERROR: %s\n", e)
	}
	p := filepath.Join(dir, stamp+".txt")
	if os.WriteFile(p, []byte(sb.String()), 0o644) == nil {
		r.ReportFile = p
	}
}
