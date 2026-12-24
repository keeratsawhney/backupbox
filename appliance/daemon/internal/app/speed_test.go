package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bbxd/internal/transfer"
)

func TestFullSpeedOnlyWhileFilesMove(t *testing.T) {
	d := t.TempDir()
	put := func(p, v string) {
		p = filepath.Join(d, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(v), 0o644)
	}
	get := func(p string) string { return read1(filepath.Join(d, p)) }
	gov := "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"
	put(gov, "ondemand\n")
	put("proc/sys/vm/dirty_bytes", "268435456")
	put("proc/sys/vm/dirty_background_bytes", "67108864")
	put("proc/net/snmp", "Tcp: InSegs RetransSegs\nTcp: 5 10\n")
	put("sys/class/net/eth0/statistics/rx_errors", "1")
	put("sys/class/net/eth0/queues/rx-0/rps_cpus", "0")
	put("sys/devices/usb/block/sda/queue/read_ahead_kb", "128")
	put("sys/devices/usb/block/sda/sda1/partition", "1")
	put("sys/block/sda/stat", "1 0 0 0 0 0 0 0 0 1000 0")
	_ = os.MkdirAll(filepath.Join(d, "sys/class/block"), 0o755)
	_ = os.Symlink(filepath.Join(d, "sys/devices/usb/block/sda/sda1"), filepath.Join(d, "sys/class/block/sda1"))
	s := &speed{sys: d + "/sys", proc: d + "/proc", iface: "eth0"}
	s.spreadNetwork()
	s.readAhead("/dev/sda1")
	if get("sys/class/net/eth0/queues/rx-0/rps_cpus") != "e" || get("sys/devices/usb/block/sda/queue/read_ahead_kb") != "4096" {
		t.Fatal("network or read-ahead not set")
	}
	t0 := time.Unix(1000, 0)
	s.Set(true, t0)
	if get(gov) != "performance" || get("proc/sys/vm/dirty_bytes") != "536870912" {
		t.Fatal("not at full speed")
	}
	put("proc/net/snmp", "Tcp: InSegs RetransSegs\nTcp: 5 17\n")
	put("sys/block/sda/stat", "1 0 0 0 0 0 0 0 0 6000 0")
	l := s.Report(transfer.Result{Bytes: 1e9, Seconds: 10, Average: 1e8, Fastest: 1.16e8, Slowest: 6e7, Direction: "from"}, t0)
	for _, w := range []string{"1.0 GB to the computer in 10 s", "average 100 MB/s", "slowest 60", "sent again 7", "errors 0", "sda busy 50 %"} {
		if !strings.Contains(l, w) {
			t.Errorf("%q not in %q", w, l)
		}
	}
	s.Set(false, t0)
	if get(gov) != "ondemand" || get("proc/sys/vm/dirty_bytes") != "268435456" || get("proc/sys/vm/dirty_background_bytes") != "67108864" {
		t.Fatal("not put back")
	}
}
