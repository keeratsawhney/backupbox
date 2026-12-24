package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"bbxd/internal/transfer"
)

// speed keeps the box out of the way of a copy over the cable: while files move the processor stays at its full
// clock (it would drop between two files and take time to come back) and more may wait in memory to be written.
type speed struct {
	sys, proc, iface string
	on               bool
	governor         string
	dirty            map[string]string
	start            counters
	began            time.Time
}

type counters struct {
	resent, errors uint64
	busy           map[string]uint64 // disk → ms it was working
}

var boostVM = map[string]string{"dirty_background_bytes": "33554432", "dirty_bytes": "536870912"}

func (s *speed) gov() string {
	return filepath.Join(s.sys, "devices/system/cpu/cpu0/cpufreq/scaling_governor")
}

func read1(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

func readN(p string) uint64 { n, _ := strconv.ParseUint(read1(p), 10, 64); return n }

// Set is called every second with "files are moving". It must run before the box may go to sleep.
func (s *speed) Set(on bool, now time.Time) {
	if on == s.on {
		return
	}
	s.on = on
	vm := filepath.Join(s.proc, "sys/vm")
	if on {
		s.start, s.began = s.count(), now
		if s.governor = read1(s.gov()); s.governor != "" {
			_ = os.WriteFile(s.gov(), []byte("performance"), 0o644)
		}
		s.dirty = map[string]string{}
		for k, v := range boostVM {
			if old := read1(filepath.Join(vm, k)); old != "" {
				s.dirty[k] = old
				_ = os.WriteFile(filepath.Join(vm, k), []byte(v), 0o644)
			}
		}
		return
	}
	if s.governor != "" {
		if s.governor == "performance" { // left over from a daemon that ended during a copy
			s.governor = "ondemand"
		}
		_ = os.WriteFile(s.gov(), []byte(s.governor), 0o644)
	}
	for k, v := range s.dirty {
		_ = os.WriteFile(filepath.Join(vm, k), []byte(v), 0o644)
	}
}

func (s *speed) count() counters {
	c := counters{busy: map[string]uint64{}}
	// two lines "Tcp:": names, then values
	var names []string
	b, _ := os.ReadFile(filepath.Join(s.proc, "net/snmp"))
	for _, l := range bytes.Split(b, []byte("\n")) {
		f := strings.Fields(string(l))
		if len(f) == 0 || f[0] != "Tcp:" {
			continue
		}
		if names == nil {
			names = f
			continue
		}
		for i, n := range names {
			if n == "RetransSegs" && i < len(f) {
				c.resent, _ = strconv.ParseUint(f[i], 10, 64)
			}
		}
	}
	for _, n := range []string{"rx_errors", "tx_errors", "rx_dropped", "tx_dropped"} {
		c.errors += readN(filepath.Join(s.sys, "class/net", s.iface, "statistics", n))
	}
	ds, _ := filepath.Glob(filepath.Join(s.sys, "block/*/stat"))
	for _, d := range ds {
		name := filepath.Base(filepath.Dir(d))
		if f := strings.Fields(read1(d)); len(f) > 9 && (strings.HasPrefix(name, "sd") || strings.HasPrefix(name, "nvme")) {
			c.busy[name], _ = strconv.ParseUint(f[9], 10, 64)
		}
	}
	return c
}

// Report says in one line how a copy went and what it was waiting for: a drive that is busy all the time is the
// limit; a drive that is idle while nothing is resent means that the computer did not ask for more.
func (s *speed) Report(r transfer.Result, end time.Time) string {
	c, dir := s.count(), "to the computer"
	if r.Direction == "to" {
		dir = "from the computer"
	}
	disk, most := "", uint64(0)
	for n, v := range c.busy {
		if d := v - s.start.busy[n]; v >= s.start.busy[n] && d > most {
			disk, most = n, d
		}
	}
	l := fmt.Sprintf("network transfer finished: %.1f GB %s in %.0f s, average %.0f MB/s, fastest %.0f, slowest %.0f; packets sent again %d, network errors %d",
		r.Bytes/1e9, dir, r.Seconds, r.Average/1e6, r.Fastest/1e6, r.Slowest/1e6, c.resent-min(c.resent, s.start.resent), c.errors-min(c.errors, s.start.errors))
	if disk != "" && r.Seconds > 0 {
		l += fmt.Sprintf(", drive %s busy %.0f %%", disk, min(100, float64(most)/10/r.Seconds))
	}
	if f := readN(filepath.Join(s.sys, "devices/system/cpu/cpu0/cpufreq/scaling_cur_freq")); f > 0 {
		l += fmt.Sprintf(", processor %d MHz", f/1000)
	}
	return l
}

// spreadNetwork lets all cores work on what comes in over the cable; by itself one core does everything.
func (s *speed) spreadNetwork() {
	qs, _ := filepath.Glob(filepath.Join(s.sys, "class/net", s.iface, "queues/rx-*"))
	for _, q := range qs {
		_ = os.WriteFile(filepath.Join(q, "rps_cpus"), []byte("e"), 0o644) // cores 1 to 3; the interrupts are on 0
		_ = os.WriteFile(filepath.Join(q, "rps_flow_cnt"), []byte("4096"), 0o644)
	}
	_ = os.WriteFile(filepath.Join(s.proc, "sys/net/core/rps_sock_flow_entries"), []byte("4096"), 0o644)
	if read1(s.gov()) == "performance" {
		_ = os.WriteFile(s.gov(), []byte("ondemand"), 0o644)
	}
}

// readAhead makes the kernel fetch the next 4 MB of a file before they are asked for (normal: 128 kB).
func (s *speed) readAhead(dev string) {
	link, err := filepath.EvalSymlinks(filepath.Join(s.sys, "class/block", filepath.Base(dev)))
	if err != nil {
		return
	}
	for _, d := range []string{link, filepath.Dir(link)} { // a whole disk, or the disk of a partition
		p := filepath.Join(d, "queue/read_ahead_kb")
		if _, err := os.Stat(p); err == nil {
			_ = os.WriteFile(p, []byte("4096"), 0o644)
			return
		}
	}
}
