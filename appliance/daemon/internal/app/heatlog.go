package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// heatLog writes where the heat comes from: ten minutes after the start and then every half hour one line with the
// temperatures, the fan, and what the processor did since the last line.
type heatLog struct {
	next        time.Time
	busy, total uint64
	procs       map[string]uint64
}

func readMilli(glob string) (float64, bool) {
	fs, _ := filepath.Glob(glob)
	for _, f := range fs {
		if v, err := strconv.Atoi(read1(f)); err == nil {
			return float64(v) / 1000, true
		}
	}
	return 0, false
}

// cpuTimes returns the used and the whole time of all cores.
func cpuTimes(proc string) (busy, total uint64) {
	b, _ := os.ReadFile(filepath.Join(proc, "stat"))
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	for i := 1; i < len(f) && i <= 8; i++ {
		v, _ := strconv.ParseUint(f[i], 10, 64)
		total += v
		if i != 4 && i != 5 { // idle, waiting for a drive
			busy += v
		}
	}
	return
}

// procTimes returns the time each program used, by name.
func procTimes(proc string) map[string]uint64 {
	out := map[string]uint64{}
	fs, _ := filepath.Glob(filepath.Join(proc, "[0-9]*", "stat"))
	for _, p := range fs {
		b, err := os.ReadFile(p)
		s := string(b)
		i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if err != nil || i < 0 || j < i {
			continue
		}
		f := strings.Fields(s[j+1:])
		if len(f) < 13 {
			continue
		}
		u, _ := strconv.ParseUint(f[11], 10, 64)
		k, _ := strconv.ParseUint(f[12], 10, 64)
		out[s[i+1:j]] += u + k
	}
	return out
}

func (a *App) heatTick(now time.Time) {
	h := &a.heat
	if h.next.IsZero() {
		h.next = now.Add(10 * time.Minute)
		h.busy, h.total = cpuTimes(a.Cfg.ProcRoot)
		h.procs = procTimes(a.Cfg.ProcRoot)
		return
	}
	if now.Before(h.next) {
		return
	}
	h.next = now.Add(30 * time.Minute)
	busy, total := cpuTimes(a.Cfg.ProcRoot)
	procs := procTimes(a.Cfg.ProcRoot)
	defer func() { h.busy, h.total, h.procs = busy, total, procs }()
	if total <= h.total {
		return
	}
	all := float64(total - h.total)
	top, most := "", uint64(0)
	for n, v := range procs {
		if d := v - min(v, h.procs[n]); d > most || d == most && d > 0 && n < top {
			top, most = n, d
		}
	}
	l := []string{}
	if t, ok := a.Sys.CPUTemp(); ok {
		l = append(l, fmt.Sprintf("processor %.0f C", t))
	}
	if t, ok := readMilli(filepath.Join(a.Cfg.SysRoot, "class/nvme/nvme*/hwmon*/temp1_input")); ok {
		l = append(l, fmt.Sprintf("SSD %.0f C", t))
	}
	if f := a.Sys.Fan(); f.Present {
		l = append(l, fmt.Sprintf("fan %d %%", f.Percent))
	} else {
		l = append(l, "fan not found")
	}
	l = append(l, fmt.Sprintf("processor busy %.1f %%", 100*float64(busy-min(busy, h.busy))/all))
	if most > 0 {
		l = append(l, fmt.Sprintf("most of it %s %.1f %%", top, math.Round(1000*float64(most)/all)/10))
	}
	a.Log.Printf("heat: %s", strings.Join(l, ", "))
}
