// Package transfer implements the "file transfer" mode: while enabled, LAN
// clients may download from and upload to the backup drive over the API, and
// the daemon measures live MB/s. (SMB is a roadmap item; see docs.)
package transfer

import (
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"backupbox.local/appliance/daemon/internal/copyengine"
)

// Transfer keeps counters for the transfer screen.
type Transfer struct {
	enabled atomic.Bool
	up      atomic.Int64 // bytes received from clients (uploads)
	down    atomic.Int64 // bytes sent to clients (downloads)
	active  atomic.Int32

	mu       sync.Mutex
	upM      *copyengine.Meter
	downM    *copyengine.Meter
	lastIO   time.Time
	now      func() time.Time
	sessionB int64 // bytes moved since enabled
}

func New() *Transfer {
	return &Transfer{upM: copyengine.NewMeter(3*time.Second, nil), downM: copyengine.NewMeter(3*time.Second, nil), now: time.Now}
}

func (t *Transfer) Enabled() bool { return t.enabled.Load() }

func (t *Transfer) Enable(on bool) {
	t.enabled.Store(on)
	t.mu.Lock()
	if on {
		t.sessionB = 0
		t.lastIO = t.now()
	}
	t.mu.Unlock()
}

// Status is shown on the Transfer screen.
type Status struct {
	Enabled   bool    `json:"enabled"`
	UpBps     float64 `json:"up_bps"`
	DownBps   float64 `json:"down_bps"`
	TotalUp   int64   `json:"total_up"`
	TotalDown int64   `json:"total_down"`
	Active    int     `json:"active"`
	IdleSec   float64 `json:"idle_s"`
}

// Sample feeds the meters; call every ~500 ms.
func (t *Transfer) Sample() {
	t.upM.Add(t.up.Load())
	t.downM.Add(t.down.Load())
}

func (t *Transfer) Status() Status {
	t.mu.Lock()
	idle := t.now().Sub(t.lastIO).Seconds()
	t.mu.Unlock()
	return Status{Enabled: t.Enabled(), UpBps: t.upM.Rate(), DownBps: t.downM.Rate(),
		TotalUp: t.up.Load(), TotalDown: t.down.Load(), Active: int(t.active.Load()), IdleSec: idle}
}

// FinishedIdle reports "something was transferred and nothing has happened
// for d": used for the optional power-off after a file transfer.
func (t *Transfer) FinishedIdle(d time.Duration) bool {
	if !t.Enabled() || t.active.Load() > 0 {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessionB > 0 && t.now().Sub(t.lastIO) >= d
}

func (t *Transfer) touch(n int, up bool) {
	if up {
		t.up.Add(int64(n))
	} else {
		t.down.Add(int64(n))
	}
	t.mu.Lock()
	t.lastIO = t.now()
	t.sessionB += int64(n)
	t.mu.Unlock()
}

// Begin marks a request active; call the returned func when it ends.
func (t *Transfer) Begin() func() {
	t.active.Add(1)
	return func() {
		t.active.Add(-1)
		t.mu.Lock()
		t.lastIO = t.now()
		t.mu.Unlock()
	}
}

// CountingWriter counts bytes sent to a client.
func (t *Transfer) CountingWriter(w http.ResponseWriter) http.ResponseWriter {
	return &cw{ResponseWriter: w, t: t}
}

type cw struct {
	http.ResponseWriter
	t *Transfer
}

func (c *cw) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.t.touch(n, false)
	return n, err
}

// ReadFrom keeps io.Copy/ServeContent counted (they may bypass Write).
func (c *cw) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{c}, r)
}

func (c *cw) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// CountingReader counts bytes received from a client.
func (t *Transfer) CountingReader(r io.Reader) io.Reader { return &cr{r: r, t: t} }

type cr struct {
	r io.Reader
	t *Transfer
}

func (c *cr) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.t.touch(n, true)
	}
	return n, err
}
