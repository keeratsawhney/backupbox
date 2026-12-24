package sysinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Fan is the state of the cooling fan.
type Fan struct {
	Present bool `json:"present"`
	RPM     int  `json:"rpm"`
	Percent int  `json:"percent"`
}

func (r *Reader) fanDir() string {
	hw, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, h := range hw {
		if n := read(filepath.Join(h, "name")); n == "pwmfan" || n == "pwm_fan" {
			return h
		}
	}
	return ""
}

// Fan reads the fan; Present is false when its driver has not started.
func (r *Reader) Fan() Fan {
	d := r.fanDir()
	if d == "" {
		return Fan{}
	}
	pwm, _ := strconv.Atoi(strings.TrimSpace(read(filepath.Join(d, "pwm1"))))
	rpm, _ := strconv.Atoi(strings.TrimSpace(read(filepath.Join(d, "fan1_input"))))
	return Fan{Present: true, RPM: rpm, Percent: (pwm*100 + 127) / 255}
}

// The same steps as fan_temp0..3 in config.txt: slow from 45 C, faster only when it gets hotter, full from 60 C.
var fanSteps = []struct {
	temp float64
	pwm  int
	hyst float64 // slower again only when it is this much cooler
}{{60, 255, 5}, {55, 190, 5}, {50, 125, 5}, {45, 75, 2.5}}

// FanGuard makes sure that the fan runs when it has to. The kernel normally does it; the guard steps in when the fan
// stands still, or turns too slowly, twice in a row.
type FanGuard struct {
	low  int
	mine int // the speed set by the guard, 0 = the kernel is in charge
}

// Check is called every few seconds. It returns the speed (0-255) it had to set, or -1.
func (g *FanGuard) Check(r *Reader, temp float64) int {
	d := r.fanDir()
	if d == "" {
		return -1
	}
	want := 0
	for _, s := range fanSteps {
		if temp >= s.temp {
			want = s.pwm
			break
		}
	}
	file := filepath.Join(d, "pwm1")
	have, err := strconv.Atoi(strings.TrimSpace(read(file)))
	if err != nil {
		return -1
	}
	if g.mine > 0 && want < g.mine {
		// slower again only when it is clearly cooler than the step that started it
		for _, s := range fanSteps {
			if s.pwm == g.mine && temp > s.temp-s.hyst {
				return -1
			}
		}
		g.mine = want
		return g.set(file, want)
	}
	if have >= want-3 {
		g.low = 0
		return -1
	}
	if g.low++; g.low < 2 {
		return -1
	}
	g.low, g.mine = 0, want
	return g.set(file, want)
}

func (g *FanGuard) set(file string, v int) int {
	if os.WriteFile(file, []byte(strconv.Itoa(v)), 0o644) != nil {
		return -1
	}
	return v
}
