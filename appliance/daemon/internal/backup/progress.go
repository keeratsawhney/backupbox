package backup

import "time"

// Progress is what the UI shows.
type Progress struct {
	Phase      string  `json:"phase"` // planning, copying, verifying, done
	TotalBytes int64   `json:"total_bytes"`
	DoneBytes  int64   `json:"done_bytes"`
	TotalFiles int     `json:"total_files"`
	DoneFiles  int     `json:"done_files"`
	Percent    float64 `json:"percent"`
	Speed      float64 `json:"speed"`   // bytes per second, smoothed
	ETA        int     `json:"eta"`     // seconds, -1 while unknown
	Elapsed    int     `json:"elapsed"` // seconds
	Current    string  `json:"current,omitempty"`
}

// Estimator turns raw byte counts into numbers that do not jump around: the percentage only
// ever grows, the speed is the average of the last few seconds, and the time left moves at a
// bounded rate (it counts down with the clock and corrects slowly).
type Estimator struct {
	total   int64
	start   time.Time
	samples []sample
	pct     float64
	eta     float64
	etaAt   time.Time
	haveETA bool
	Window  time.Duration
}

type sample struct {
	t time.Time
	b int64
}

// NewEstimator starts an estimator for a copy of total bytes.
func NewEstimator(total int64, now time.Time) *Estimator {
	return &Estimator{total: total, start: now, Window: 10 * time.Second, samples: []sample{{now, 0}}}
}

// Update records that done bytes are copied at time now and returns the smoothed numbers.
func (e *Estimator) Update(now time.Time, done int64) (pct float64, speed float64, eta int) {
	if done < 0 {
		done = 0
	}
	if done > e.total {
		done = e.total
	}
	// percentage: never goes back, 100 only when everything is copied
	p := 100.0
	if e.total > 0 {
		p = float64(done) / float64(e.total) * 100
	}
	if p < e.pct {
		p = e.pct
	}
	e.pct = p

	// speed: bytes over the last Window (monotonic samples only)
	if last := e.samples[len(e.samples)-1]; done >= last.b && now.After(last.t) {
		e.samples = append(e.samples, sample{now, done})
	}
	for len(e.samples) > 2 && now.Sub(e.samples[1].t) > e.Window {
		e.samples = e.samples[1:]
	}
	first, last := e.samples[0], e.samples[len(e.samples)-1]
	if dt := last.t.Sub(first.t).Seconds(); dt > 0.5 {
		speed = float64(last.b-first.b) / dt
	}

	if done >= e.total {
		e.eta, e.etaAt, e.haveETA = 0, now, true
		return e.pct, speed, 0
	}
	if speed <= 0 {
		if e.haveETA {
			return e.pct, speed, int(e.eta + 0.5)
		}
		return e.pct, speed, -1
	}
	target := float64(e.total-done) / speed
	if !e.haveETA {
		e.eta, e.etaAt, e.haveETA = target, now, true
		return e.pct, speed, int(e.eta + 0.5)
	}
	dt := now.Sub(e.etaAt).Seconds()
	e.etaAt = now
	next := e.eta - dt // counts down with the clock
	if next < 0 {
		next = 0
	}
	corr := (target - next) * 0.2
	if corr > dt*1.5 {
		corr = dt * 1.5 // a slower copy raises the time left slowly
	}
	if corr < -dt*0.5 {
		corr = -dt * 0.5
	}
	e.eta = next + corr
	if e.eta < 0 {
		e.eta = 0
	}
	return e.pct, speed, int(e.eta + 0.5)
}
