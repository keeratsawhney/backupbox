package sensors

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPercentCurve(t *testing.T) {
	cases := map[float64][2]int{2.5: {0, 0}, 3.5: {15, 15}, 4.2: {100, 100}, 4.5: {100, 100}}
	for v, want := range cases {
		if got := PercentFromCellVolts(v); got != want[0] {
			t.Errorf("%.2fV: %d want %d", v, got, want[0])
		}
	}
	prev := -1
	for v := 3.0; v <= 4.2; v += 0.05 {
		p := PercentFromCellVolts(v)
		if p < prev {
			t.Fatalf("curve not monotonic at %.2f", v)
		}
		prev = p
	}
}

func fakeSysfs(t *testing.T, name, mv, ma string) *Hwmon {
	root := t.TempDir()
	d := filepath.Join(root, "hwmon", "hwmon3")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "name"), []byte(name+"\n"), 0o644)
	os.WriteFile(filepath.Join(d, "in1_input"), []byte(mv+"\n"), 0o644)
	os.WriteFile(filepath.Join(d, "curr1_input"), []byte(ma+"\n"), 0o644)
	os.WriteFile(filepath.Join(root, "temp"), []byte("51234\n"), 0o644)
	h := NewHwmon()
	h.HwmonRoot = filepath.Join(root, "hwmon")
	h.ThermalPath = filepath.Join(root, "temp")
	return h
}

func TestHwmonINA231(t *testing.T) {
	h := fakeSysfs(t, "ina231", "7800", "-650")
	b := h.Battery()
	if !b.Present || b.Volts != 7.8 || b.Charging || b.Percent < 65 || b.Percent > 80 {
		t.Fatalf("%+v", b)
	}
	h2 := fakeSysfs(t, "ina231", "8200", "900")
	if !h2.Battery().Charging {
		t.Fatal("positive current should be charging")
	}
	if c, ok := h.TempC(); !ok || c != 51.234 {
		t.Fatalf("temp %v %v", c, ok)
	}
}

func TestMissingModuleIsNotPresentNotAnError(t *testing.T) {
	h := fakeSysfs(t, "some_other_chip", "1", "1")
	if b := h.Battery(); b.Present || b.Percent != -1 {
		t.Fatalf("%+v", b)
	}
	h.ThermalPath = "/nonexistent"
	if _, ok := h.TempC(); ok {
		t.Fatal("temp should be unavailable")
	}
}
