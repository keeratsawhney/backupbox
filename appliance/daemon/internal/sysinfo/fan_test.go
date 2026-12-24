package sysinfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFanGuard(t *testing.T) {
	d := t.TempDir()
	r := &Reader{Sys: d}
	g := &FanGuard{}
	if r.Fan().Present || g.Check(r, 70) != -1 {
		t.Fatal("there is no fan yet")
	}
	h := filepath.Join(d, "class/hwmon/hwmon3")
	_ = os.MkdirAll(h, 0o755)
	put := func(f, v string) { _ = os.WriteFile(filepath.Join(h, f), []byte(v+"\n"), 0o644) }
	pwm := func() string { b, _ := os.ReadFile(filepath.Join(h, "pwm1")); return strings.TrimSpace(string(b)) }
	put("name", "pwmfan")
	put("pwm1", "0")
	put("fan1_input", "0")
	for _, c := range []struct {
		temp float64
		want string
		why  string
	}{
		{44, "0", "below 45 the fan is off"},
		{51, "0", "one reading is not enough"},
		{51, "125", "standing still at 51"},
		{49, "125", "not slower before it is clearly cooler"},
		{44.5, "0", "cool again"},
		{46, "0", "first reading"}, {46, "75", "low speed from 45"},
		{43, "75", "not off yet"}, {42.4, "0", "off at 42"}, {46, "0", "first reading"}, {46, "75", "low speed again"},
		{61, "75", "first reading"}, {61, "255", "full speed from 60"},
		{56, "255", "hysteresis"}, {54.9, "125", "steps down"}, {45.1, "125", "hysteresis"}, {44, "0", "off"},
	} {
		g.Check(r, c.temp)
		if pwm() != c.want {
			t.Fatalf("%s: at %.1f the fan is at %s, not %s", c.why, c.temp, pwm(), c.want)
		}
	}
	put("pwm1", "200") // the kernel runs it faster: leave it
	if g.Check(r, 51) != -1 || g.Check(r, 51) != -1 || pwm() != "200" {
		t.Fatal("the guard must not slow the kernel down")
	}
	put("fan1_input", "4200")
	if f := r.Fan(); !f.Present || f.RPM != 4200 || f.Percent != 78 {
		t.Fatal(f)
	}
}
