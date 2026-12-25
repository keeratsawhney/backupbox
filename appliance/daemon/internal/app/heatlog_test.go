package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHeatLine(t *testing.T) {
	a := newEnv(t).a
	time.Sleep(200 * time.Millisecond)
	put := func(root, p, v string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(v), 0o644)
	}
	put(a.Cfg.SysRoot, "class/thermal/thermal_zone0/temp", "52100")
	put(a.Cfg.SysRoot, "class/nvme/nvme0/hwmon2/temp1_input", "48850")
	put(a.Cfg.ProcRoot, "stat", "cpu  100 0 100 800 0 0 0 0 0 0\ncpu0 1\n")
	put(a.Cfg.ProcRoot, "12/stat", "12 (WPE Web (x) S) S 1 1 1 0 -1 0 0 0 0 0 50 10 0 0 20 0")
	put(a.Cfg.ProcRoot, "13/stat", "13 (bbxd) S 1 1 1 0 -1 0 0 0 0 0 5 5 0 0 20 0")
	now := time.Now()
	a.heatTick(now)
	put(a.Cfg.ProcRoot, "stat", "cpu  130 0 120 1750 0 0 0 0 0 0\ncpu0 1\n")
	put(a.Cfg.ProcRoot, "12/stat", "12 (WPE Web (x) S) S 1 1 1 0 -1 0 0 0 0 0 80 10 0 0 20 0")
	a.heatTick(now.Add(time.Minute))
	a.heatTick(now.Add(11 * time.Minute))
	b, _ := os.ReadFile(filepath.Join(a.Cfg.DataDir, "log/bbx.log"))
	if want := "heat: processor 52 C, SSD 49 C, fan not found, processor busy 5.0 %, most of it WPE Web (x) S 3.0 %"; strings.Count(string(b), "heat:") != 1 || !strings.Contains(string(b), want) {
		t.Fatal(string(b))
	}
}
