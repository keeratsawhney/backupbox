// Package battery reads an INA231 (or INA226 / INA230 / INA219) current monitor on I2C that sits
// between a power-bank module and its battery, and turns voltage and current into charge percent,
// charging state and minutes left.
package battery

import (
	"errors"
	"math"
	"sort"
)

// Bus reads 16-bit registers (big endian on the wire, as the INA chips send them).
type Bus interface {
	ReadReg(addr uint8, reg uint8) (uint16, error)
}

// Family of the chip.
type Family string

const (
	INA219 Family = "ina219"
	INA226 Family = "ina226" // INA226, INA230, INA231 (same register layout and LSBs)
)

// Chip is a detected sensor.
type Chip struct {
	Bus    Bus
	Addr   uint8
	Family Family
	Shunt  float64 // ohm
}

const (
	regShunt = 0x01
	regBus   = 0x02
	regID    = 0xFE
	idTI     = 0x5449 // "TI"
)

// Detect looks at addresses 0x40..0x4F. The 226/230/231 family has an ID register (0xFE = 0x5449).
func Detect(b Bus, shunt float64, wantAddr uint8) (*Chip, error) {
	addrs := []uint8{}
	if wantAddr != 0 {
		addrs = append(addrs, wantAddr)
	} else {
		for a := uint8(0x40); a <= 0x4F; a++ {
			addrs = append(addrs, a)
		}
	}
	for _, a := range addrs {
		if id, err := b.ReadReg(a, regID); err == nil && id == idTI {
			if shunt <= 0 {
				shunt = 0.01 // the INA231 modules carry 10 mOhm
			}
			return &Chip{Bus: b, Addr: a, Family: INA226, Shunt: shunt}, nil
		}
	}
	for _, a := range addrs {
		if _, err := b.ReadReg(a, regBus); err == nil {
			if shunt <= 0 {
				shunt = 0.1 // INA219 breakout boards: 100 mOhm
			}
			return &Chip{Bus: b, Addr: a, Family: INA219, Shunt: shunt}, nil
		}
	}
	return nil, errors.New("no INA current monitor found")
}

// Reading is one measurement. Amps is positive while charging (after the invert option).
type Reading struct {
	Volts float64
	Amps  float64
	Watts float64
}

// Read measures once.
func (c *Chip) Read(invert bool) (Reading, error) {
	bus, err := c.Bus.ReadReg(c.Addr, regBus)
	if err != nil {
		return Reading{}, err
	}
	sh, err := c.Bus.ReadReg(c.Addr, regShunt)
	if err != nil {
		return Reading{}, err
	}
	var volts, shuntV float64
	switch c.Family {
	case INA226:
		volts = float64(bus) * 1.25e-3       // 1.25 mV per bit
		shuntV = float64(int16(sh)) * 2.5e-6 // 2.5 uV per bit, range +-81.92 mV
	default:
		volts = float64(bus>>3) * 4e-3      // 4 mV per bit, 3 bits status
		shuntV = float64(int16(sh)) * 10e-6 // 10 uV per bit, range +-320 mV
	}
	amps := shuntV / c.Shunt
	if invert {
		amps = -amps
	}
	return Reading{Volts: volts, Amps: amps, Watts: volts * math.Abs(amps)}, nil
}

// curve: voltage of a Li-ion cell (resting) to percent.
var curve = [][2]float64{
	{3.27, 0}, {3.61, 5}, {3.69, 10}, {3.71, 15}, {3.73, 20}, {3.75, 25}, {3.77, 30}, {3.79, 35}, {3.80, 40},
	{3.82, 45}, {3.84, 50}, {3.85, 55}, {3.87, 60}, {3.91, 65}, {3.95, 70}, {3.98, 75}, {4.02, 80}, {4.08, 85},
	{4.11, 90}, {4.15, 95}, {4.20, 100},
}

// PercentOfCell maps a cell voltage to percent by linear interpolation of the curve.
func PercentOfCell(v float64) float64 {
	if v <= curve[0][0] {
		return 0
	}
	if v >= curve[len(curve)-1][0] {
		return 100
	}
	for i := 1; i < len(curve); i++ {
		a, b := curve[i-1], curve[i]
		if v >= a[0] && v <= b[0] {
			return a[1] + (b[1]-a[1])*(v-a[0])/(b[0]-a[0])
		}
	}
	return 0
}

// GuessCells picks the cell count (1-4) from the pack voltage.
func GuessCells(v float64) int {
	for c := 1; c <= 4; c++ {
		if 3.0*float64(c) <= v && v <= 4.25*float64(c) {
			return c
		}
	}
	if v > 17 {
		return 4
	}
	return 1
}

// Settings of the pack.
type Settings struct {
	Cells        int
	CapacityMAh  int
	InternalMOhm float64 // correction of the voltage under load
}

// Status is what the UI shows.
type Status struct {
	Present bool    `json:"present"`
	Percent int     `json:"percent"`
	State   string  `json:"state"`   // charging, discharging, idle
	Minutes *int    `json:"minutes"` // minutes left (or until full), nil when unknown
	Volts   float64 `json:"volts"`
	Amps    float64 `json:"amps"`
	Watts   float64 `json:"watts"`
	Cells   int     `json:"cells"`
	Level   string  `json:"level"` // ok, low (20 %), critical (10 %)
}

// Estimate turns a reading into a Status.
func Estimate(r Reading, s Settings) Status {
	cells := s.Cells
	if cells <= 0 {
		cells = GuessCells(r.Volts)
	}
	if cells > 4 {
		cells = 4
	}
	charging, discharging := r.Amps > 0.05, r.Amps < -0.05
	corrected := r.Volts + (-r.Amps)*s.InternalMOhm/1000
	pct := PercentOfCell(corrected / float64(cells))
	st := Status{Present: true, Percent: int(math.Round(pct)), Volts: round2(r.Volts), Amps: round2(r.Amps), Watts: round2(r.Watts), Cells: cells, State: "idle", Level: "ok"}
	if charging {
		st.State = "charging"
	} else if discharging {
		st.State = "discharging"
	}
	if s.CapacityMAh > 0 && math.Abs(r.Amps) > 0.05 {
		var min float64
		if discharging {
			min = float64(s.CapacityMAh) * pct / 100 / (math.Abs(r.Amps) * 1000) * 60
		} else {
			min = float64(s.CapacityMAh) * (100 - pct) / 100 / (r.Amps * 1000) * 60
		}
		m := int(math.Min(min, 99*60))
		st.Minutes = &m
	}
	switch {
	case st.Percent <= 10:
		st.Level = "critical"
	case st.Percent <= 20:
		st.Level = "low"
	}
	return st
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// Smoother keeps the median of the last N readings: a power bank's current is noisy.
type Smoother struct {
	N          int
	volts, amp []float64
}

// Add a reading and return the smoothed one.
func (s *Smoother) Add(r Reading) Reading {
	if s.N == 0 {
		s.N = 5
	}
	s.volts = push(s.volts, r.Volts, s.N)
	s.amp = push(s.amp, r.Amps, s.N)
	v, a := median(s.volts), median(s.amp)
	return Reading{Volts: v, Amps: a, Watts: v * math.Abs(a)}
}

func push(l []float64, v float64, n int) []float64 {
	l = append(l, v)
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return l
}

func median(l []float64) float64 {
	c := append([]float64(nil), l...)
	sort.Float64s(c)
	return c[len(c)/2]
}

// ShouldShutdown reports whether the pack is so empty that the box has to power off now
// (only while discharging, and only for a configured threshold).
func ShouldShutdown(st Status, thresholdPercent int) bool {
	return st.Present && st.State == "discharging" && thresholdPercent > 0 && st.Percent <= thresholdPercent
}
