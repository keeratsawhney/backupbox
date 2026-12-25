package app

import (
	"fmt"
	"strings"
	"time"

	"bbxd/internal/battery"
)

// powerLog measures on battery what the box really uses, apart for each thing it does. It writes a line to the log every
// half hour: the only honest way to tell whether a change saves power.
type powerLog struct {
	began, last time.Time
	sum         map[string]float64 // watt seconds
	secs        map[string]float64
}

const powerLogEvery = 30 * time.Minute

var powerKinds = []string{"screen on", "copying", "asleep"}

// add takes one reading and returns a line when it is time for one.
func (p *powerLog) add(now time.Time, b battery.Status, kind string) string {
	step := now.Sub(p.last)
	p.last = now
	if b.State != "discharging" { // on the charger the sensor shows the charging, not the use
		return p.flush(now)
	}
	if step <= 0 || step > time.Minute || b.Watts == 0 {
		return "" // the first reading, or the clock was set
	}
	if p.sum == nil {
		p.sum, p.secs, p.began = map[string]float64{}, map[string]float64{}, now
	}
	w := b.Watts
	if w < 0 {
		w = -w
	}
	p.sum[kind] += w * step.Seconds()
	p.secs[kind] += step.Seconds()
	if now.Sub(p.began) >= powerLogEvery {
		return p.flush(now)
	}
	return ""
}

func (p *powerLog) flush(time.Time) string {
	var l []string
	for _, k := range powerKinds {
		if p.secs[k] >= 60 {
			l = append(l, fmt.Sprintf("%s %.1f W (%.0f min)", k, p.sum[k]/p.secs[k], p.secs[k]/60))
		}
	}
	p.sum = nil
	p.secs = nil
	if len(l) == 0 {
		return ""
	}
	return "power used on battery: " + strings.Join(l, ", ")
}
