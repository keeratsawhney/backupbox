package copyengine

import (
	"sync"
	"time"
)

// Meter computes a smoothed transfer rate (bytes/s) over a sliding window.
type Meter struct {
	mu     sync.Mutex
	window time.Duration
	now    func() time.Time
	pts    []pt
}

type pt struct {
	t time.Time
	b int64
}

// NewMeter creates a meter; window<=0 means 4s.
func NewMeter(window time.Duration, now func() time.Time) *Meter {
	if window <= 0 {
		window = 4 * time.Second
	}
	if now == nil {
		now = time.Now
	}
	return &Meter{window: window, now: now}
}

// Add records the cumulative byte count.
func (m *Meter) Add(total int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.now()
	m.pts = append(m.pts, pt{t, total})
	cut := t.Add(-m.window)
	i := 0
	for i < len(m.pts)-2 && m.pts[i+1].t.Before(cut) {
		i++
	}
	m.pts = m.pts[i:]
}

// Rate returns bytes per second over the window (0 if unknown).
func (m *Meter) Rate() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.pts) < 2 {
		return 0
	}
	a, b := m.pts[0], m.pts[len(m.pts)-1]
	dt := b.t.Sub(a.t).Seconds()
	if dt <= 0 {
		return 0
	}
	// If the stream stalled, decay towards 0 instead of freezing.
	if idle := m.now().Sub(b.t).Seconds(); idle > 1 {
		dt += idle
	}
	return float64(b.b-a.b) / dt
}

// ETA returns remaining seconds for remaining bytes at the current rate (-1 unknown).
func (m *Meter) ETA(remaining int64) float64 {
	r := m.Rate()
	if r < 1 {
		return -1
	}
	return float64(remaining) / r
}
