// Package sysinfo reads CPU temperature, under-voltage flags, uptime and memory from /sys and /proc,
// drive health from smartctl's JSON, and the clock state.
package sysinfo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Reader reads from movable roots (tests use temp dirs).
type Reader struct {
	Sys, Proc string
}

// New uses /sys and /proc.
func New() *Reader { return &Reader{Sys: "/sys", Proc: "/proc"} }

func read(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

// CPUTemp in degrees Celsius, ok=false when unknown.
func (r *Reader) CPUTemp() (float64, bool) {
	v, err := strconv.Atoi(read(filepath.Join(r.Sys, "class/thermal/thermal_zone0/temp")))
	if err != nil {
		return 0, false
	}
	return float64(v) / 1000, true
}

// UnderVoltage reports whether the supply is below 4.63 V now, and whether it was since boot.
// The Raspberry Pi 5 exposes the flag through the rpi-volt hwmon device; older firmware has
// get_throttled bit 0 (now) and bit 16 (since boot).
func (r *Reader) UnderVoltage() (now, since bool) {
	hw, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, h := range hw {
		if read(filepath.Join(h, "name")) == "rpi_volt" {
			if read(filepath.Join(h, "in0_lcrit_alarm")) == "1" {
				now, since = true, true
			}
		}
	}
	if v, err := strconv.ParseInt(strings.TrimPrefix(read(filepath.Join(r.Sys, "devices/platform/soc/soc:firmware/get_throttled")), "0x"), 16, 64); err == nil {
		now = now || v&1 != 0
		since = since || v&(1<<16) != 0
	}
	return
}

// Uptime of the box.
func (r *Reader) Uptime() time.Duration {
	f := strings.Fields(read(filepath.Join(r.Proc, "uptime")))
	if len(f) == 0 {
		return 0
	}
	s, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(s * float64(time.Second))
}

// Memory in bytes: total and available.
func (r *Reader) Memory() (total, avail uint64) {
	for _, l := range strings.Split(read(filepath.Join(r.Proc, "meminfo")), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = v * 1024
		case "MemAvailable:":
			avail = v * 1024
		}
	}
	return
}

// DriveHealth is the summary shown under a drive.
type DriveHealth struct {
	Status      string `json:"status"` // ok, check, unknown
	WearPercent int    `json:"wear_percent"`
	TempC       int    `json:"temp_c"`
	Reason      string `json:"reason,omitempty"`
}

// ParseSmart reads `smartctl -j -a` output: "Check the drive" shows at 80 % wear, a spare below
// 10 %, a SMART warning or 70 C.
func ParseSmart(b []byte) (DriveHealth, error) {
	var s struct {
		SmartStatus struct {
			Passed *bool `json:"passed"`
		} `json:"smart_status"`
		Temperature struct {
			Current int `json:"current"`
		} `json:"temperature"`
		NVMe struct {
			PercentageUsed int `json:"percentage_used"`
			AvailableSpare int `json:"available_spare"`
			SpareThreshold int `json:"available_spare_threshold"`
			CriticalWarn   int `json:"critical_warning"`
		} `json:"nvme_smart_health_information_log"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return DriveHealth{Status: "unknown"}, err
	}
	if s.SmartStatus.Passed == nil && s.Temperature.Current == 0 {
		return DriveHealth{Status: "unknown"}, nil // no answer from the drive
	}
	h := DriveHealth{Status: "ok", WearPercent: s.NVMe.PercentageUsed, TempC: s.Temperature.Current}
	var why []string
	if s.NVMe.PercentageUsed >= 80 {
		why = append(why, fmt.Sprintf("%d%% of the lifetime used", s.NVMe.PercentageUsed))
	}
	if s.NVMe.AvailableSpare > 0 && s.NVMe.AvailableSpare < 10 {
		why = append(why, "spare area almost used")
	}
	if s.NVMe.CriticalWarn != 0 || (s.SmartStatus.Passed != nil && !*s.SmartStatus.Passed) {
		why = append(why, "SMART reports a problem")
	}
	if s.Temperature.Current >= 70 {
		why = append(why, fmt.Sprintf("%d C is hot", s.Temperature.Current))
	}
	if len(why) > 0 {
		h.Status, h.Reason = "check", strings.Join(why, ", ")
	}
	return h, nil
}
