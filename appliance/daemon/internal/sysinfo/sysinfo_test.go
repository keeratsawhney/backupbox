package sysinfo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(s), 0o644)
}

func TestReader(t *testing.T) {
	d := t.TempDir()
	r := &Reader{Sys: d + "/sys", Proc: d + "/proc"}
	if _, ok := r.CPUTemp(); ok {
		t.Fatal("unknown temperature must not be 0 degrees")
	}
	put(t, r.Sys+"/class/thermal/thermal_zone0/temp", "52300\n")
	if v, ok := r.CPUTemp(); !ok || v != 52.3 {
		t.Fatal(v)
	}
	put(t, r.Proc+"/uptime", "123.45 100.0\n")
	if r.Uptime() != 123450*time.Millisecond {
		t.Fatal(r.Uptime())
	}
	put(t, r.Proc+"/meminfo", "MemTotal:        8000000 kB\nMemAvailable:    6000000 kB\n")
	if tot, av := r.Memory(); tot != 8000000*1024 || av != 6000000*1024 {
		t.Fatal(tot, av)
	}
}

func TestUnderVoltage(t *testing.T) {
	d := t.TempDir()
	r := &Reader{Sys: d}
	if n, s := r.UnderVoltage(); n || s {
		t.Fatal("no flags")
	}
	put(t, d+"/devices/platform/soc/soc:firmware/get_throttled", "0x50005\n")
	if n, s := r.UnderVoltage(); !n || !s {
		t.Fatal("get_throttled bits")
	}
	d2 := t.TempDir()
	put(t, d2+"/class/hwmon/hwmon3/name", "rpi_volt\n")
	put(t, d2+"/class/hwmon/hwmon3/in0_lcrit_alarm", "1\n")
	if n, _ := (&Reader{Sys: d2}).UnderVoltage(); !n {
		t.Fatal("Pi 5 hwmon flag")
	}
}

func TestSmart(t *testing.T) {
	ok, _ := ParseSmart([]byte(`{"smart_status":{"passed":true},"temperature":{"current":41},"nvme_smart_health_information_log":{"percentage_used":3,"available_spare":100,"available_spare_threshold":10,"critical_warning":0}}`))
	if ok.Status != "ok" || ok.WearPercent != 3 || ok.TempC != 41 {
		t.Fatalf("%+v", ok)
	}
	for name, js := range map[string]string{
		"wear":  `{"temperature":{"current":40},"nvme_smart_health_information_log":{"percentage_used":86,"available_spare":100}}`,
		"spare": `{"temperature":{"current":40},"nvme_smart_health_information_log":{"percentage_used":2,"available_spare":5}}`,
		"smart": `{"smart_status":{"passed":false},"temperature":{"current":40},"nvme_smart_health_information_log":{}}`,
		"hot":   `{"temperature":{"current":71},"nvme_smart_health_information_log":{"available_spare":100}}`,
		"warn":  `{"temperature":{"current":40},"nvme_smart_health_information_log":{"critical_warning":4,"available_spare":100}}`,
	} {
		h, err := ParseSmart([]byte(js))
		if err != nil || h.Status != "check" || h.Reason == "" {
			t.Errorf("%s: %+v %v", name, h, err)
		}
	}
	if h, _ := ParseSmart([]byte(`{"smartctl":{"exit_status":2}}`)); h.Status != "unknown" {
		t.Fatal("a drive that says nothing is not healthy")
	}
	if _, err := ParseSmart([]byte("nope")); err == nil {
		t.Fatal("bad json")
	}
}
