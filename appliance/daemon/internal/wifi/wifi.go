// Package wifi manages Wi-Fi through wpa_supplicant's control tool (wpa_cli): scan, saved networks,
// connect, forget, and the box's own hotspot with the policy that decides when to open it.
//
// The radio cannot scan while it runs the hotspot, so the list of networks is kept from the last
// scan and shown (with the saved ones) while in hotspot mode; a tap on one connects and leaves the hotspot.
package wifi

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Network is a Wi-Fi network in range (or seen before).
type Network struct {
	SSID      string `json:"ssid"`
	Signal    int    `json:"signal"` // dBm
	Secure    bool   `json:"secure"`
	Connected bool   `json:"connected"`
	Saved     bool   `json:"saved"`
	WPA3      bool   `json:"wpa3,omitempty"` // only WPA3, which this box cannot join
	SeenAt    int64  `json:"seen_at,omitempty"`
}

// Saved network as in wpa_supplicant's configuration.
type Saved struct {
	ID      int    `json:"id"`
	SSID    string `json:"ssid"`
	Current bool   `json:"current"`
}

// ParseScan reads `wpa_cli scan_results`:
//
//	bssid / frequency / signal level / flags / ssid
func ParseScan(out string) []Network {
	best := map[string]Network{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 5 || strings.HasPrefix(f[0], "bssid") {
			continue
		}
		ssid := unescape(f[4])
		if ssid == "" || strings.ContainsRune(ssid, 0) {
			continue // hidden network
		}
		sig, _ := strconv.Atoi(f[2])
		n := Network{SSID: ssid, Signal: sig, Secure: strings.Contains(f[3], "WPA") || strings.Contains(f[3], "WEP") || strings.Contains(f[3], "SAE"), WPA3: strings.Contains(f[3], "SAE") && !strings.Contains(f[3], "PSK")}
		if old, ok := best[ssid]; !ok || sig > old.Signal {
			best[ssid] = n
		}
	}
	out2 := make([]Network, 0, len(best))
	for _, n := range best {
		out2 = append(out2, n)
	}
	sort.Slice(out2, func(i, j int) bool {
		if out2[i].Signal != out2[j].Signal {
			return out2[i].Signal > out2[j].Signal
		}
		return out2[i].SSID < out2[j].SSID
	})
	return out2
}

// unescape reverses wpa_cli's \xNN escapes (UTF-8 names come out escaped).
func unescape(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b = append(b, byte(v))
				i += 3
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}

// ParseList reads `wpa_cli list_networks`: network id / ssid / bssid / flags.
func ParseList(out string) []Saved {
	var res []Saved
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 2 {
			continue
		}
		id, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		res = append(res, Saved{ID: id, SSID: unescape(f[1]), Current: len(f) >= 4 && strings.Contains(f[3], "CURRENT")})
	}
	return res
}

// ParseStatus reads `wpa_cli status` into key/value pairs.
func ParseStatus(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

// ValidSSID and ValidPSK keep control characters and quotes out of wpa_cli commands.
func ValidSSID(s string) error {
	if s == "" || len(s) > 32 {
		return errors.New("a network name is 1-32 characters")
	}
	return noControl(s)
}

// ValidPSK checks a WPA passphrase (8-63 characters); an empty one means an open network.
func ValidPSK(s string) error {
	if s != "" && (len(s) < 8 || len(s) > 63) {
		return errors.New("a Wi-Fi password is 8-63 characters")
	}
	return noControl(s)
}

func noControl(s string) error {
	for _, r := range s {
		if r < 32 || r == 127 || r == '"' || r == '\\' {
			return errors.New("this character is not allowed")
		}
	}
	return nil
}

// Runner runs wpa_cli with arguments and returns its output.
type Runner func(args ...string) (string, error)

// WPA is the wpa_supplicant backend.
type WPA struct {
	Run   Runner
	Pause time.Duration // between two looks while joining
	Cache string        // file where the last scan is kept
}

func (w *WPA) cli(args ...string) (string, error) {
	out, err := w.Run(args...)
	if err != nil {
		return out, err
	}
	if strings.HasPrefix(strings.TrimSpace(out), "FAIL") {
		return out, fmt.Errorf("wpa_cli %s failed", args[0])
	}
	return out, nil
}

// Saved lists the saved networks.
func (w *WPA) Saved() ([]Saved, error) {
	out, err := w.cli("list_networks")
	if err != nil {
		return nil, err
	}
	return ParseList(out), nil
}

// Scan asks for a fresh scan, waits for it and returns the networks; the result is kept for hotspot mode.
func (w *WPA) Scan() (ns []Network, err error) {
	// right after the radio came on the first search can find nothing, and "scan" is refused while wpa_supplicant
	// searches by itself: its results are as good
	for try := 0; try < 4 && len(ns) == 0; try++ {
		_, _ = w.cli("scan")
		time.Sleep(12 * w.pause())
		out, err := w.cli("scan_results")
		if err != nil {
			return nil, err
		}
		ns = ParseScan(out)
	}
	w.remember(ns)
	return ns, nil
}

func (w *WPA) remember(ns []Network) {
	if w.Cache == "" {
		return
	}
	now := time.Now().Unix()
	for i := range ns {
		ns[i].SeenAt = now
	}
	if b, err := json.Marshal(ns); err == nil {
		_ = os.WriteFile(w.Cache, b, 0o600)
	}
}

// Seen returns the networks of the last scan (used while the radio is the hotspot).
func (w *WPA) Seen() []Network {
	b, err := os.ReadFile(w.Cache)
	if err != nil {
		return nil
	}
	var ns []Network
	_ = json.Unmarshal(b, &ns)
	return ns
}

// Merge marks saved and connected networks and adds saved ones that were not seen.
func Merge(seen []Network, saved []Saved, connected string) (res []Network) {
	// the connected one first, then the saved ones, then by signal
	defer func() {
		rank := func(n Network) int {
			switch {
			case n.Connected:
				return 0
			case n.Saved && n.Signal > -100:
				return 1
			}
			return 2
		}
		sort.SliceStable(res, func(i, j int) bool { return rank(res[i]) < rank(res[j]) })
	}()
	byName := map[string]*Network{}
	out := make([]Network, 0, len(seen)+len(saved))
	for _, n := range seen {
		n.Connected = n.SSID == connected
		out = append(out, n)
	}
	for i := range out {
		byName[out[i].SSID] = &out[i]
	}
	for _, s := range saved {
		if n, ok := byName[s.SSID]; ok {
			n.Saved = true
			continue
		}
		out = append(out, Network{SSID: s.SSID, Saved: true, Secure: true, Connected: s.SSID == connected, Signal: -100})
	}
	return out
}

// What can go wrong when joining; the screen has its own words for them.
var (
	ErrPassword = errors.New("wrong wifi password")
	ErrNoAnswer = errors.New("wifi does not answer")
	ErrWPA3     = errors.New("wifi needs wpa3")
)

// Join switches to a network and returns once the box is connected or it is clear that it does not work. A password
// makes a new entry, so that a wrong one never replaces one that worked; afterwards every saved network may be used
// again, also the one from before.
func (w *WPA) Join(ssid, psk string, wait time.Duration) error {
	if err := ValidSSID(ssid); err != nil {
		return err
	}
	if err := ValidPSK(psk); err != nil {
		return err
	}
	secure := psk != ""
	for _, n := range w.Seen() {
		if n.SSID == ssid {
			if n.WPA3 {
				return ErrWPA3
			}
			secure = n.Secure
		}
	}
	saved, err := w.Saved()
	if err != nil {
		return err
	}
	var old []string
	for _, s := range saved {
		if s.SSID == ssid {
			old = append(old, strconv.Itoa(s.ID))
		}
	}
	id, fresh := "", psk != "" || len(old) == 0
	if fresh {
		if psk == "" && secure {
			return ErrPassword // the screen asks for it
		}
		out, err := w.cli("add_network")
		if err != nil {
			return err
		}
		id = strings.TrimSpace(out)
		if _, err := strconv.Atoi(id); err != nil {
			return fmt.Errorf("unexpected answer %q", out)
		}
		set := [][]string{{"set_network", id, "ssid", `"` + ssid + `"`}, {"set_network", id, "key_mgmt", "NONE"}}
		if psk != "" {
			set[1] = []string{"set_network", id, "psk", `"` + psk + `"`}
		}
		for _, c := range set {
			if _, err := w.cli(c...); err != nil {
				_, _ = w.cli("remove_network", id)
				return err
			}
		}
	} else {
		id, old = old[0], nil
		if secure {
			w.repairKey(id)
		}
	}
	done := func() {
		_, _ = w.cli("enable_network", "all")
		_, _ = w.cli("save_config")
	}
	// drops the network of now and looks for this one only
	if _, err := w.cli("select_network", id); err != nil {
		if fresh {
			_, _ = w.cli("remove_network", id)
		}
		done()
		return err
	}
	err = ErrNoAnswer
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(w.pause()) {
		out, _ := w.cli("status")
		if m := ParseStatus(out); m["wpa_state"] == "COMPLETED" && m["id"] == id {
			err = nil
			break
		}
		if out, _ = w.cli("list_networks"); secure && tempDisabled(out, id) {
			err = ErrPassword
			break
		}
	}
	if err == nil {
		for _, o := range old {
			_, _ = w.cli("remove_network", o)
		}
	} else if fresh {
		_, _ = w.cli("remove_network", id)
	}
	done()
	return err
}

func (w *WPA) pause() time.Duration {
	if w.Pause > 0 {
		return w.Pause
	}
	return 250 * time.Millisecond
}

// tempDisabled: wpa_supplicant puts a network aside for a while when its password was refused.
func tempDisabled(list, id string) bool {
	for _, l := range strings.Split(list, "\n") {
		if f := strings.Split(l, "\t"); len(f) >= 4 && f[0] == id {
			return strings.Contains(f[3], "TEMP-DISABLED")
		}
	}
	return false
}

// repairKey: up to 2026.12.7 a tap on "Connect" marked a saved network as one without a password. The password is
// still there.
func (w *WPA) repairKey(id string) {
	if out, _ := w.cli("get_network", id, "key_mgmt"); strings.TrimSpace(out) == "NONE" {
		_, _ = w.cli("set_network", id, "key_mgmt", "WPA-PSK")
	}
}

// Signal is the strength of the connection in dBm, 0 when it is not known.
func (w *WPA) Signal() int {
	out, _ := w.cli("signal_poll")
	n, _ := strconv.Atoi(ParseStatus(out)["RSSI"])
	if n >= 0 || n < -120 {
		return 0
	}
	return n
}

// Repair makes networks usable again that older versions switched off or marked as open.
func (w *WPA) Repair() {
	saved, err := w.Saved()
	if err != nil || len(saved) == 0 {
		return
	}
	secure := map[string]bool{}
	for _, n := range w.Seen() {
		secure[n.SSID] = n.Secure
	}
	for _, s := range saved {
		if secure[s.SSID] {
			w.repairKey(strconv.Itoa(s.ID))
		}
	}
	_, _ = w.cli("enable_network", "all")
	_, _ = w.cli("save_config")
}

// Forget removes a saved network.
func (w *WPA) Forget(id int) error {
	if _, err := w.cli("remove_network", strconv.Itoa(id)); err != nil {
		return err
	}
	_, err := w.cli("save_config")
	return err
}

// Status returns the SSID the radio is connected to ("" if none) and its address.
func (w *WPA) Status() (ssid, ip string) {
	out, err := w.cli("status")
	if err != nil {
		return "", ""
	}
	m := ParseStatus(out)
	if m["wpa_state"] == "COMPLETED" {
		return unescape(m["ssid"]), m["ip_address"]
	}
	return "", ""
}

// ---------- hotspot ----------

// HotspotAddr is the address of the box on its own network (the same as the old box, so the
// Android app finds it).
const HotspotAddr = "10.41.0.1"

// HostapdConf is the configuration of the hotspot. The passphrase is the one generated on the first boot.
func HostapdConf(iface, ssid, psk string) string {
	return fmt.Sprintf(`interface=%s
driver=nl80211
ssid=%s
hw_mode=g
channel=6
country_code=00
ieee80211n=1
wmm_enabled=1
auth_algs=1
wpa=2
wpa_key_mgmt=WPA-PSK
rsn_pairwise=CCMP
wpa_passphrase=%s
`, iface, ssid, psk)
}

// DnsmasqConf hands out addresses on the hotspot (and on a cable straight into a computer).
func DnsmasqConf(iface, addr string) string {
	base := addr[:strings.LastIndex(addr, ".")]
	return fmt.Sprintf(`interface=%s
bind-interfaces
dhcp-range=%s.10,%s.100,255.255.255.0,12h
no-resolv
address=/#/%s
`, iface, base, base, addr)
}

// ---------- policy ----------

// PolicyInput is what the policy looks at.
type PolicyInput struct {
	Now              time.Time
	Boot             time.Time
	Connected        bool // joined to a network
	InHotspot        bool
	SavedInRange     bool // a saved network was seen in the last scan
	UserOff          bool // switched off by hand
	RadioIsOff       bool // the box switched the radio off
	CableUp          bool // Ethernet connected: Wi-Fi is off (file transfer mode)
	WifiForced       bool // "Turn on Wi-Fi" for 30 minutes while a cable is connected
	HotspotEnabled   bool // setting: hotspot fallback allowed
	HotspotClients   int
	LastStationTry   time.Time
	ConnectedSince   time.Time
	HotspotSince     time.Time
	UserWantsHotspot bool
}

// Action is what the policy decides.
type Action string

const (
	Nothing      Action = ""
	RadioOff     Action = "radio_off"
	RadioOn      Action = "radio_on"
	StartHotspot Action = "start_hotspot"
	StopHotspot  Action = "stop_hotspot"
	TryStation   Action = "try_station"
)

// Decide returns the next action. Rules:
//   - with a cable connected the Wi-Fi radio is off (unless forced on, for 30 minutes);
//   - when the cable is pulled out the radio comes back and joins a saved network;
//   - without a connection 45 s after boot (or after the radio came back) the hotspot opens (if the setting allows it);
//   - the hotspot never closes while a phone is connected to it;
//   - an idle hotspot looks for a saved network again every 5 minutes.
func Decide(in PolicyInput) Action {
	if in.UserOff || in.CableUp && !in.WifiForced {
		if in.RadioIsOff {
			return Nothing
		}
		return RadioOff
	}
	if in.RadioIsOff {
		return RadioOn // the cable is gone, or Wi-Fi is wanted beside it
	}
	if in.Connected && in.InHotspot {
		return StopHotspot
	}
	if in.Connected {
		return Nothing
	}
	if in.InHotspot {
		if in.HotspotClients == 0 && in.Now.Sub(in.LastStationTry) >= 5*time.Minute && in.SavedInRange {
			return TryStation
		}
		if !in.HotspotEnabled && !in.UserWantsHotspot {
			return StopHotspot
		}
		return Nothing
	}
	if in.HotspotEnabled && in.Now.Sub(in.Boot) >= 45*time.Second && !in.SavedInRange {
		return StartHotspot
	}
	if in.HotspotEnabled && in.Now.Sub(in.Boot) >= 90*time.Second {
		return StartHotspot // a saved network is in range but joining failed
	}
	return Nothing
}
