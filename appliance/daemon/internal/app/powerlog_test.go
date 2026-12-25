package app

import (
	"testing"
	"time"

	"bbxd/internal/battery"
)

func TestPowerLogKeepsWhatTheBoxDoesApart(t *testing.T) {
	var p powerLog
	now := time.Now()
	run := func(min int, watts float64, state, kind string) (line string) {
		for i := 0; i < min*30; i++ {
			now = now.Add(2 * time.Second)
			if l := p.add(now, battery.Status{Watts: watts, State: state}, kind); l != "" {
				line = l
			}
		}
		return
	}
	if l := run(10, -6, "discharging", "screen on"); l != "" {
		t.Fatal(l)
	}
	if l := run(21, -3, "discharging", "asleep"); l != "power used on battery: screen on 6.0 W (10 min), asleep 3.0 W (20 min)" {
		t.Fatal(l)
	}
	run(5, -9, "discharging", "copying")
	if l := run(1, 20, "charging", "screen on"); l != "power used on battery: copying 9.0 W (5 min)" {
		t.Fatal(l)
	}
	if l := run(60, 20, "charging", "asleep"); l != "" {
		t.Fatal(l)
	}
}
