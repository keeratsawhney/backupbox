package wifi

import (
	"fmt"
	"path/filepath"
	"strconv"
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

// fakeWPA behaves like wpa_supplicant as far as joining needs it: the right password for each network is known.
type fakeWPA struct {
	nets  map[int]map[string]string // id → ssid, psk, key_mgmt, flags
	air   map[string]string         // ssid → password
	next  int
	cur   int
	saves int
}

func (f *fakeWPA) run(a ...string) (string, error) {
	id := 0
	if len(a) > 1 {
		id, _ = strconv.Atoi(a[1])
	}
	switch a[0] {
	case "list_networks":
		out := "network id / ssid / bssid / flags\n"
		for i := 0; i < f.next; i++ {
			if n := f.nets[i]; n != nil {
				out += fmt.Sprintf("%d\t%s\tany\t%s\n", i, strings.Trim(n["ssid"], `"`), n["flags"])
			}
		}
		return out, nil
	case "add_network":
		f.nets[f.next] = map[string]string{"key_mgmt": "WPA-PSK"}
		f.next++
		return fmt.Sprintln(f.next - 1), nil
	case "set_network":
		f.nets[id][a[2]] = a[3]
	case "get_network":
		return f.nets[id][a[2]], nil
	case "remove_network":
		delete(f.nets, id)
	case "enable_network":
		for _, n := range f.nets {
			n["flags"] = ""
		}
	case "select_network":
		for _, n := range f.nets {
			n["flags"] = "[DISABLED]"
		}
		n := f.nets[id]
		n["flags"], f.cur = "", -1
		want, there := f.air[strings.Trim(n["ssid"], `"`)]
		switch {
		case !there:
		case want == "" && n["key_mgmt"] == "NONE", want != "" && n["key_mgmt"] != "NONE" && n["psk"] == `"`+want+`"`:
			f.cur = id
		case n["key_mgmt"] != "NONE":
			n["flags"] = "[TEMP-DISABLED]"
		}
	case "save_config":
		f.saves++
	case "status":
		if n := f.nets[f.cur]; n != nil {
			return fmt.Sprintf("id=%d\nssid=%s\nwpa_state=COMPLETED\n", f.cur, strings.Trim(n["ssid"], `"`)), nil
		}
		return "wpa_state=SCANNING\n", nil
	}
	return "OK\n", nil
}

func TestJoinTellsTheTruth(t *testing.T) {
	f := &fakeWPA{nets: map[int]map[string]string{0: {"ssid": `"Home"`, "psk": `"homepass1"`, "key_mgmt": "NONE"}, 1: {"ssid": `"Studio"`, "psk": `"studio123"`, "key_mgmt": "WPA-PSK"}},
		air: map[string]string{"Home": "homepass1", "Studio": "studio123", "Cafe": "", "Phone": "phonepass"}, next: 2, cur: 1}
	w := &WPA{Run: f.run, Cache: filepath.Join(t.TempDir(), "seen"), Pause: time.Millisecond}
	w.remember([]Network{{SSID: "Home", Secure: true}, {SSID: "Studio", Secure: true}, {SSID: "Cafe"}, {SSID: "Phone", Secure: true}, {SSID: "New", Secure: true, WPA3: true}})
	join := func(ssid, psk string) error { return w.Join(ssid, psk, 30*time.Millisecond) }
	on := func() string { s, _ := w.Status(); return s }

	// a saved network that an older version had marked as open works again without typing the password
	if err := join("Home", ""); err != nil || on() != "Home" {
		t.Fatal(err, on())
	}
	// a wrong password is said, is not kept, and the other networks stay usable
	if err := join("Phone", "wrongpass"); err != ErrPassword {
		t.Fatal(err)
	}
	l, _ := w.Saved()
	if len(l) != 2 || f.nets[0]["flags"] != "" || f.nets[1]["flags"] != "" {
		t.Fatalf("%+v %v", l, f.nets)
	}
	if err := join("Phone", "phonepass"); err != nil || on() != "Phone" {
		t.Fatal(err)
	}
	// a wrong new password for a saved network does not destroy the good one; a good one replaces it
	if join("Studio", "studio999") != ErrPassword || join("Studio", "") != nil {
		t.Fatal("the old password is gone")
	}
	f.air["Studio"] = "changed12"
	if join("Studio", "changed12") != nil {
		t.Fatal("the new password")
	}
	n := 0
	l, _ = w.Saved()
	for _, s := range l {
		if s.SSID == "Studio" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("Studio is saved %d times", n)
	}
	if join("Cafe", "") != nil || join("Gone", "whatever1") != ErrNoAnswer || join("New", "whatever1") != ErrWPA3 || join("Bad\"name", "") == nil {
		t.Fatal("open, away, WPA3 or injection")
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
	cable = PolicyInput{Now: boot, Boot: boot, RadioIsOff: true}
	if Decide(cable) != RadioOn {
		t.Fatal("cable pulled out: Wi-Fi comes back")
	}
	cable.UserOff = true
	if Decide(cable) != Nothing {
		t.Fatal("switched off by hand: stays off")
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

func TestScanWhileWpaSupplicantSearchesByItself(t *testing.T) {
	n := 0
	w := &WPA{Pause: time.Millisecond, Run: func(a ...string) (string, error) {
		if a[0] == "scan" {
			return "FAIL-BUSY\n", fmt.Errorf("exit status 255")
		}
		if n++; n < 3 {
			return "bssid / frequency / signal level / flags / ssid\n", nil
		}
		return scanOut, nil
	}}
	if ns, err := w.Scan(); err != nil || len(ns) == 0 {
		t.Fatal(ns, err)
	}
}
