package thumbs

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Errors a caller can react to.
var (
	ErrBusy    = errors.New("another preview is being made, try again")
	ErrTimeout = errors.New("making the preview took too long")
)

// Service makes and caches previews. One worker process at a time for small pictures, one for the big one.
type Service struct {
	Self      string        // executable that understands "thumb-worker" (default: this binary)
	CacheDir  string        // where finished previews are kept
	Timeout   time.Duration // wall clock limit of one worker (default 40 s)
	QueueWait time.Duration // how long a request waits for its turn (default 25 s)
	MemLimit  int64         // bytes of data memory of a worker (default 1.5 GiB)
	CPULimit  int           // CPU seconds of a worker (default 40)
	CacheMax  int64         // bytes of cache kept (default 256 MiB)
	UID, GID  uint32        // run workers as this user when non-zero

	slot chan struct{} // small pictures
	big  chan struct{} // the picture somebody is looking at: never waits behind a folder full of small ones
	mu   sync.Mutex
	once sync.Once

	playing context.CancelFunc // the film that plays now
}

func (s *Service) init() {
	s.once.Do(func() {
		s.slot, s.big = make(chan struct{}, 1), make(chan struct{}, 1)
		if s.Self == "" {
			s.Self, _ = os.Executable()
		}
		if s.Timeout == 0 {
			s.Timeout = 40 * time.Second
		}
		if s.QueueWait == 0 {
			s.QueueWait = 25 * time.Second
		}
		if s.MemLimit == 0 {
			s.MemLimit = 3 << 29
		}
		if s.CPULimit == 0 {
			s.CPULimit = 40
		}
		if s.CacheMax == 0 {
			s.CacheMax = 256 << 20
		}
	})
}

func (s *Service) key(path string, st os.FileInfo, edge int) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%d", path, st.Size(), st.ModTime().UnixNano(), edge)))
	return hex.EncodeToString(h[:])
}

func (s *Service) cachePath(k string) string {
	return filepath.Join(s.CacheDir, k[:2], k+".jpg")
}

// Thumb returns a JPEG preview of the file with the longest side at most edge.
func (s *Service) Thumb(ctx context.Context, path string, edge int) ([]byte, error) {
	s.init()
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, ErrUnsupported
	}
	k := s.key(path, st, edge)
	if s.CacheDir != "" {
		if b, err := os.ReadFile(s.cachePath(k)); err == nil {
			return b, nil
		}
		// a small preview comes from the big one when that exists: the picture is decoded once
		if edge <= 480 {
			if big, err := os.ReadFile(s.cachePath(s.key(path, st, 1600))); err == nil {
				if b, err := Render(big, edge, 1, 80); err == nil {
					s.store(k, b)
					return b, nil
				}
			}
		}
	}
	// wait for our turn
	wait := time.NewTimer(s.QueueWait)
	defer wait.Stop()
	slot := s.slot
	if edge > 480 {
		slot = s.big
	}
	select {
	case slot <- struct{}{}:
	case <-wait.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-slot }()
	// someone else may have made it while we waited
	if s.CacheDir != "" {
		if b, err := os.ReadFile(s.cachePath(k)); err == nil {
			return b, nil
		}
	}
	b, err := s.runWorker(ctx, path, edge)
	if err != nil {
		return nil, err
	}
	s.store(k, b)
	return b, nil
}

func (s *Service) store(k string, b []byte) {
	if s.CacheDir == "" {
		return
	}
	p := s.cachePath(k)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, p)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trim()
}

// trim removes the oldest previews while the cache is larger than CacheMax.
func (s *Service) trim() {
	type f struct {
		p string
		t time.Time
		n int64
	}
	var all []f
	var total int64
	filepath.Walk(s.CacheDir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && filepath.Ext(p) == ".jpg" {
			all = append(all, f{p, i.ModTime(), i.Size()})
			total += i.Size()
		}
		return nil
	})
	if total <= s.CacheMax {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
	for _, x := range all {
		if total <= s.CacheMax*9/10 {
			break
		}
		os.Remove(x.p)
		total -= x.n
	}
}

func (s *Service) runWorker(ctx context.Context, path string, edge int) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	cmd := exec.Command(s.Self, "thumb-worker", path, strconv.Itoa(edge))
	cmd.Env = append(os.Environ(), "BBX_MEM="+strconv.FormatInt(s.MemLimit, 10), "BBX_CPU="+strconv.Itoa(s.CPULimit))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if s.UID != 0 {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: s.UID, Gid: s.GID}
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, n: 32 << 20}
	cmd.Stderr = &limitWriter{w: &errb, n: 4 << 10}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				switch ee.ExitCode() {
				case 3:
					return nil, ErrNoPreview
				case 5:
					return nil, ErrUnsupported
				}
			}
			return nil, fmt.Errorf("preview failed: %v: %s", err, bytes.TrimSpace(errb.Bytes()))
		}
	case <-cctx.Done():
		// kill the worker and everything it started
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrTimeout
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(out.Bytes())); err != nil {
		return nil, fmt.Errorf("worker returned no picture")
	}
	return out.Bytes(), nil
}

type limitWriter struct {
	w *bytes.Buffer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.w.Len()+len(p) > l.n {
		return len(p), nil // drop the excess, never block the worker
	}
	return l.w.Write(p)
}
