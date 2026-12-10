package wifi

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const scanOut = "bssid / frequency / signal level / flags / ssid\n" +
	"aa:bb:cc:00:00:01\t2437\t-48\t[WPA2-PSK-CCMP][ESS]\tYour Wedding Saga\n" +
	"aa:bb:cc:00:00:02\t5180\t-60\t[WPA2-PSK-CCMP][ESS]\tYour Wedding Saga\n" +
	"aa:bb:cc:00:00:03\t2412\t-80\t[ESS]\tCafe Open\n" +
	"aa:bb:cc:00:00:04\t2412\t-70\t[WPA2-PSK-CCMP][ESS]\t\n" +
	"aa:bb:cc:00:00:05\t2412\t-71\t[WPA3-SAE][ESS]\tM\\xc3\\xbcller\n"

func TestParseScan(t *testing.T) {
	ns := ParseScan(scanOut)
	if len(ns) != 3 {
		t.Fatalf("hidden network must be skipped and duplicates merged: %+v", ns)
	}
	if ns[0].SSID != "Your Wedding Saga" || ns[0].Signal != -48 || !ns[0].Secure {
		t.Fatalf("%+v", ns[0])
	}
	if ns[1].SSID != "Müller" || !ns[1].Secure {
		t.Fatalf("utf-8 escape: %+v", ns[1])
	}
	if ns[2].SSID != "Cafe Open" || ns[2].Secure {
		t.Fatalf("%+v", ns[2])
	}
}

func TestParseListStatusMerge(t *testing.T) {
	saved := ParseList("network id / ssid / bssid / flags\n0\tYour Wedding Saga\tany\t[CURRENT]\n1\tHome\tany\t\n")
	if len(saved) != 2 || !saved[0].Current || saved[1].SSID != "Home" {
		t.Fatalf("%+v", saved)
	}
	st := ParseStatus("wpa_state=COMPLETED\nssid=Your Wedding Saga\nip_address=192.168.1.5\n")
	if st["ssid"] != "Your Wedding Saga" || st["ip_address"] != "192.168.1.5" {
		t.Fatal(st)
	}
	m := Merge(ParseScan(scanOut), saved, "Your Wedding Saga")
	var wed, home *Network
	for i := range m {
		switch m[i].SSID {
		case "Your Wedding Saga":
			wed = &m[i]
		case "Home":
			home = &m[i]
		}
	}
	if !wed.Connected || !wed.Saved || home == nil || !home.Saved || home.Signal != -100 {
		t.Fatalf("%+v", m)
	}
}

func TestValidation(t *testing.T) {
	for _, bad := range []string{"", strings.Repeat("a", 33), "a\"b", "a\nb", "a\\b"} {
		if ValidSSID(bad) == nil {
			t.Errorf("ssid %q accepted", bad)
		}
	}
	if ValidPSK("short") == nil || ValidPSK("pass\"word123") == nil || ValidPSK("good password 123") != nil || ValidPSK("") != nil {
		t.Error("psk rules")
	}
}

type script struct {
	calls [][]string
	out   map[string]string
}

func (s *script) run(args ...string) (string, error) {
	s.calls = append(s.calls, args)
	if o, ok := s.out[args[0]]; ok {
		return o, nil
	}
	return "OK\n", nil
}

func TestConnectNewAndExistingNetwork(t *testing.T) {
	s := &script{out: map[string]string{"list_networks": "network id / ssid / bssid / flags\n3\tHome\tany\t\n", "add_network": "7\n"}}
	w := &WPA{Run: s.run}
	if err := w.Connect("Cafe", "secretpass1"); err != nil {
		t.Fatal(err)
	}
	var cmds []string
	for _, c := range s.calls {
		cmds = append(cmds, strings.Join(c, " "))
	}
	got := strings.Join(cmds, "|")
	for _, want := range []string{"add_network", `set_network 7 ssid "Cafe"`, `set_network 7 psk "secretpass1"`, "select_network 7", "save_config"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	s.calls = nil
	if err := w.Connect("Home", "newpassword"); err != nil {
		t.Fatal(err)
	}
	for _, c := range s.calls {
		if c[0] == "add_network" {
			t.Fatal("must update the saved network, not add a second one")
		}
	}
	if w.Connect("Bad\"name", "") == nil {
		t.Fatal("injection")
	}
}

func TestSeenListSurvivesForHotspotMode(t *testing.T) {
	w := &WPA{Cache: filepath.Join(t.TempDir(), "seen.json")}
	w.remember(ParseScan(scanOut))
	if got := w.Seen(); len(got) != 3 || got[0].SeenAt == 0 {
		t.Fatalf("%+v", got)
	}
}

func TestConfigs(t *testing.T) {
	h := HostapdConf("wlan0", "BackupBox-ab12", "pskpskpsk1")
	if !strings.Contains(h, "ssid=BackupBox-ab12") || !strings.Contains(h, "wpa_passphrase=pskpskpsk1") || !strings.Contains(h, "wpa=2") {
		t.Fatal(h)
	}
	d := DnsmasqConf("wlan0", HotspotAddr)
	if !strings.Contains(d, "dhcp-range=10.41.0.10,10.41.0.100") {
		t.Fatal(d)
	}
}

func TestPolicy(t *testing.T) {
	boot := time.Unix(1000, 0)
	base := PolicyInput{Boot: boot, Now: boot.Add(10 * time.Second), HotspotEnabled: true}
	if Decide(base) != Nothing {
		t.Fatal("too early for a hotspot")
	}
	base.Now = boot.Add(60 * time.Second)
	if Decide(base) != StartHotspot {
		t.Fatal("no network after 45 s: hotspot")
	}
	base.HotspotEnabled = false
	if Decide(base) != Nothing {
		t.Fatal("hotspot switched off: never start it")
	}
	// cable: radio off, unless forced
	cable := PolicyInput{CableUp: true, Now: boot, Boot: boot}
	if Decide(cable) != RadioOff {
		t.Fatal("cable -> Wi-Fi off")
	}
	cable.WifiForced = true
	if Decide(cable) == RadioOff {
		t.Fatal("forced on")
	}
	// joined while hotspot is up: leave the hotspot
	if Decide(PolicyInput{Connected: true, InHotspot: true}) != StopHotspot {
		t.Fatal("leave hotspot")
	}
	// hotspot with a phone connected never goes looking
	in := PolicyInput{InHotspot: true, HotspotEnabled: true, HotspotClients: 1, SavedInRange: true, Now: boot.Add(time.Hour), LastStationTry: boot}
	if Decide(in) != Nothing {
		t.Fatal("a phone is using the hotspot")
	}
	in.HotspotClients = 0
	if Decide(in) != TryStation {
		t.Fatal("idle hotspot should retry a saved network")
	}
	// the user switches the hotspot off while it runs
	in = PolicyInput{InHotspot: true, HotspotEnabled: false}
	if Decide(in) != StopHotspot {
		t.Fatal("stop when disabled")
	}
}
