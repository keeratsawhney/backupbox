package battery

import (
	"errors"
	"testing"
)

type fakeBus map[[2]uint8]uint16

func (f fakeBus) ReadReg(a, r uint8) (uint16, error) {
	if v, ok := f[[2]uint8{a, r}]; ok {
		return v, nil
	}
	return 0, errors.New("nack")
}

func TestDetectINA231ByIDRegisterAndRead(t *testing.T) {
	b := fakeBus{
		{0x44, 0xFE}: 0x5449,
		{0x44, 0x02}: 6400,                  // 6400 * 1.25 mV = 8.0 V (2S pack)
		{0x44, 0x01}: uint16(0xFFFF - 1999), // -2000 * 2.5 uV = -5 mV across 10 mOhm = -0.5 A
	}
	c, err := Detect(b, 0, 0)
	if err != nil || c.Family != INA226 || c.Addr != 0x44 || c.Shunt != 0.01 {
		t.Fatalf("%+v %v", c, err)
	}
	r, err := c.Read(false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Volts != 8.0 || r.Amps > -0.499 || r.Amps < -0.501 {
		t.Fatalf("%+v", r)
	}
	r, _ = c.Read(true) // the module's wiring is the other way round
	if r.Amps < 0.499 {
		t.Fatalf("invert: %+v", r)
	}
}

func TestDetectINA219(t *testing.T) {
	b := fakeBus{
		{0x40, 0x02}: (4200 / 4) << 3, // 4.2 V
		{0x40, 0x01}: 1000,            // 1000 * 10 uV = 10 mV across 0.1 ohm = 0.1 A
	}
	c, err := Detect(b, 0, 0)
	if err != nil || c.Family != INA219 {
		t.Fatalf("%+v %v", c, err)
	}
	r, _ := c.Read(false)
	if r.Volts < 4.19 || r.Volts > 4.21 || r.Amps < 0.099 || r.Amps > 0.101 {
		t.Fatalf("%+v", r)
	}
}

func TestDetectNothing(t *testing.T) {
	if _, err := Detect(fakeBus{}, 0, 0); err == nil {
		t.Fatal("no chip must be an error (and the UI shows nothing)")
	}
}

func TestPercentCurveAndCellGuess(t *testing.T) {
	cases := map[float64]float64{3.0: 0, 4.3: 100, 3.80: 40, 3.84: 50}
	for v, want := range cases {
		if got := PercentOfCell(v); got < want-0.01 || got > want+0.01 {
			t.Errorf("%v V: %v want %v", v, got, want)
		}
	}
	for v, want := range map[float64]int{3.7: 1, 7.4: 2, 11.1: 3, 14.8: 4} {
		if GuessCells(v) != want {
			t.Errorf("%v V -> %d cells", v, GuessCells(v))
		}
	}
}

func TestEstimateChargingDischargingAndMinutes(t *testing.T) {
	// 2S pack, 7.7 V -> 3.85 V per cell = 55 %, 2 A out of a 10000 mAh pack: 10000*0.55/2000 h = 2.75 h
	st := Estimate(Reading{Volts: 7.7, Amps: -2.0, Watts: 15.4}, Settings{Cells: 2, CapacityMAh: 10000})
	if st.Percent != 55 || st.State != "discharging" || st.Minutes == nil || *st.Minutes != 165 || st.Level != "ok" {
		t.Fatalf("%+v %v", st, st.Minutes)
	}
	// charging at 1 A from 55 %: 4500 mAh to go = 4.5 h
	st = Estimate(Reading{Volts: 7.7, Amps: 1.0}, Settings{Cells: 2, CapacityMAh: 10000})
	if st.State != "charging" || *st.Minutes != 270 {
		t.Fatalf("%+v %v", st, *st.Minutes)
	}
	// no capacity known: no minutes
	if st := Estimate(Reading{Volts: 7.7, Amps: -1}, Settings{}); st.Minutes != nil {
		t.Fatal("minutes need the capacity")
	}
	// idle current
	if st := Estimate(Reading{Volts: 8.0, Amps: 0.01}, Settings{}); st.State != "idle" {
		t.Fatal("idle")
	}
}

func TestLevelsAndShutdown(t *testing.T) {
	low := Estimate(Reading{Volts: 3.73, Amps: -1}, Settings{Cells: 1})
	if low.Level != "low" {
		t.Fatalf("%+v", low)
	}
	crit := Estimate(Reading{Volts: 3.65, Amps: -1}, Settings{Cells: 1})
	if crit.Level != "critical" {
		t.Fatalf("%+v", crit)
	}
	if !ShouldShutdown(crit, 8) && crit.Percent <= 8 {
		t.Fatal("shutdown expected")
	}
	if ShouldShutdown(crit, 0) {
		t.Fatal("no threshold configured: never")
	}
	chg := crit
	chg.State = "charging"
	if ShouldShutdown(chg, 50) {
		t.Fatal("never shut down while charging")
	}
}

func TestVoltageSagCorrection(t *testing.T) {
	// under 3 A load the voltage sags: with 50 mOhm the percentage is corrected upwards
	raw := Estimate(Reading{Volts: 3.70, Amps: -3}, Settings{Cells: 1})
	cor := Estimate(Reading{Volts: 3.70, Amps: -3}, Settings{Cells: 1, InternalMOhm: 50})
	if cor.Percent <= raw.Percent {
		t.Fatalf("%d vs %d", cor.Percent, raw.Percent)
	}
}

func TestSmootherUsesMedian(t *testing.T) {
	var s Smoother
	var last Reading
	for _, a := range []float64{-1.0, -1.0, -9.0 /* spike */, -1.0, -1.0} {
		last = s.Add(Reading{Volts: 8, Amps: a})
	}
	if last.Amps != -1.0 {
		t.Fatalf("%v", last.Amps)
	}
}
