package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPace(t *testing.T) {
	d := t.TempDir()
	p := &pace{sys: d}
	os.MkdirAll(filepath.Dir(p.file("x")), 0o755)
	os.WriteFile(p.file("cpuinfo_max_freq"), []byte("2400000\n"), 0o644)
	os.WriteFile(p.file("scaling_max_freq"), []byte("2400000\n"), 0o644)
	for i, x := range []struct {
		work, bat bool
		temp      float64
		want      string
		line      bool
	}{
		{false, false, 45, "2400000", false}, // on the charger
		{false, true, 45, "1800000", false},
		{true, true, 45, "2400000", false}, // a copy starts
		{true, true, 72, "2400000", true},  // hot, but it works
		{false, true, 66, "1500000", false},
		{false, false, 61, "1500000", false},
		{false, false, 59, "2400000", true},
	} {
		line := p.Set(x.work, x.bat, x.temp)
		if got := read1(p.file("scaling_max_freq")); got != x.want || (line != "") != x.line {
			t.Fatal(i, got, line)
		}
	}
	if (&pace{sys: t.TempDir()}).Set(false, true, 90) != "" {
		t.Fatal("a computer without this control")
	}
}

func TestAnUncleanEndIsNoted(t *testing.T) {
	a := newEnv(t).a
	time.Sleep(200 * time.Millisecond) // the environment is still looking at its card
	log := func() string { b, _ := os.ReadFile(filepath.Join(a.Cfg.DataDir, "log/bbx.log")); return string(b) }
	a.noteStart()
	if strings.Contains(log(), "without switching off") {
		t.Fatal("the first start")
	}
	a.noteStart()
	if !strings.Contains(log(), "without switching off") {
		t.Fatal(log())
	}
}
