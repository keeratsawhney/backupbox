// Package sensors reads battery (INA231), temperature and throttling.
// Everything is behind the Provider interface so the daemon runs unchanged on
// a development machine (Stub) and on the Pi (Hwmon).
package sensors

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Battery is one reading of the power-bank / battery monitor.
type Battery struct {
	Present  bool    `json:"present"`
	Percent  int     `json:"percent"` // estimate from voltage; -1 unknown
	Volts    float64 `json:"volts"`
	Amps     float64 `json:"amps"` // positive = charging
	Watts    float64 `json:"watts"`
	Charging bool    `json:"charging"`
}

// Provider is implemented by real and fake sensors.
type Provider interface {
	Battery() Battery
	// TempC returns the SoC temperature; ok is false when unavailable.
	TempC() (c float64, ok bool)
}

// Stub returns fixed, plausible values (development / unit tests).
type Stub struct {
	B    Battery
	Temp float64
}

func NewStub() *Stub {
	return &Stub{B: Battery{Present: true, Percent: 76, Volts: 7.9, Amps: -0.62, Watts: 4.9}, Temp: 47.5}
}
func (s *Stub) Battery() Battery       { return s.B }
func (s *Stub) TempC() (float64, bool) { return s.Temp, true }

// Hwmon reads the INA231 through the kernel ina2xx hwmon driver and the SoC
// temperature through the thermal zone. Paths are fields so tests can point
// them at a fake sysfs tree.
type Hwmon struct {
	HwmonRoot   string  // default /sys/class/hwmon
	ThermalPath string  // default /sys/class/thermal/thermal_zone0/temp
	Cells       int     // series cells in the pack, default 2
	ShuntSign   float64 // +1 if positive current means charging, -1 otherwise
}

func NewHwmon() *Hwmon {
	return &Hwmon{HwmonRoot: "/sys/class/hwmon", ThermalPath: "/sys/class/thermal/thermal_zone0/temp", Cells: 2, ShuntSign: 1}
}

func (h *Hwmon) TempC() (float64, bool) {
	v, ok := readInt(h.ThermalPath)
	if !ok {
		return 0, false
	}
	return float64(v) / 1000, true
}

func (h *Hwmon) Battery() Battery {
	dir := h.findINA()
	if dir == "" {
		return Battery{Percent: -1}
	}
	mv, ok1 := readInt(filepath.Join(dir, "in1_input"))
	ma, ok2 := readInt(filepath.Join(dir, "curr1_input"))
	if !ok1 {
		return Battery{Percent: -1}
	}
	cells := h.Cells
	if cells < 1 {
		cells = 1
	}
	b := Battery{Present: true, Volts: float64(mv) / 1000}
	if ok2 {
		b.Amps = h.ShuntSign * float64(ma) / 1000
	}
	b.Watts = math.Abs(b.Volts * b.Amps)
	b.Charging = b.Amps > 0.05
	b.Percent = PercentFromCellVolts(b.Volts / float64(cells))
	return b
}

func (h *Hwmon) findINA() string {
	ents, _ := filepath.Glob(filepath.Join(h.HwmonRoot, "hwmon*"))
	for _, d := range ents {
		n, err := os.ReadFile(filepath.Join(d, "name"))
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(n)), "ina2") {
			return d
		}
	}
	return ""
}

func readInt(p string) (int, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, false
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return v, err == nil
}

// Rough Li-ion open-circuit curve (volts per cell -> percent). Under load the
// voltage sags, so this is an estimate and is shown as such in the UI.
var curve = [][2]float64{
	{3.00, 0}, {3.30, 5}, {3.50, 15}, {3.65, 30}, {3.73, 45},
	{3.80, 58}, {3.90, 72}, {4.00, 84}, {4.10, 94}, {4.20, 100},
}

func PercentFromCellVolts(v float64) int {
	if v <= curve[0][0] {
		return 0
	}
	if v >= curve[len(curve)-1][0] {
		return 100
	}
	for i := 1; i < len(curve); i++ {
		if v <= curve[i][0] {
			a, b := curve[i-1], curve[i]
			f := (v - a[0]) / (b[0] - a[0])
			return int(math.Round(a[1] + f*(b[1]-a[1])))
		}
	}
	return 100
}
