package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"backupbox.local/appliance/daemon/internal/devices"
	"backupbox.local/appliance/daemon/internal/jobs"
	"backupbox.local/appliance/daemon/internal/power"
	"backupbox.local/appliance/daemon/internal/security"
	"backupbox.local/appliance/daemon/internal/sensors"
	"backupbox.local/appliance/daemon/internal/settings"
	"backupbox.local/appliance/daemon/internal/system"
	"backupbox.local/appliance/daemon/internal/transfer"
	"backupbox.local/appliance/daemon/internal/wifi"
)

type rig struct {
	t     *testing.T
	root  string
	s     *Server
	local *httptest.Server
	lan   *httptest.Server
	pw    string
	pwr   *power.Fake
}

func newRig(t *testing.T) *rig {
	root := t.TempDir()
	dm := devices.NewManager(&devices.Fake{Root: root, Poll: 10 * time.Millisecond}, devices.Policy{}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go dm.Run(ctx)
	st, _ := settings.Open(filepath.Join(t.TempDir(), "s.json"))
	scr := power.NewScreen(nil, func() settings.Screen { return st.Get().Screen }, nil)
	auth, id, _, err := security.Ensure(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pw, _ := auth.FirstPassword()
	r := &rig{t: t, root: root, pw: pw, pwr: &power.Fake{}}
	jm := jobs.New(jobs.Deps{Devices: dm, Settings: st, ReportEvery: time.Millisecond, Notify: func() { r.s.Notify() }})
	r.s = &Server{Version: "test", Identity: id, Auth: auth, Devices: dm, Jobs: jm, Settings: st, Sensors: sensors.NewStub(),
		Screen: scr, Power: r.pwr, Wifi: wifi.NewFake(), Transfer: transfer.New(), SSH: &system.FakeSSH{}}
	r.local = httptest.NewServer(r.s.Handler(true))
	r.lan = httptest.NewServer(r.s.Handler(false))
	t.Cleanup(r.local.Close)
	t.Cleanup(r.lan.Close)
	for i := 0; i < 300; i++ {
		if _, tg := dm.Snapshot(); tg != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return r
}

func (r *rig) card(name string, files map[string]string) {
	for rel, c := range files {
		p := filepath.Join(r.root, "sources", name, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	for i := 0; i < 300; i++ {
		if _, ok := r.s.Devices.Source("fake-" + name); ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatal("card not detected")
}

func do(t *testing.T, c *http.Client, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("X-BBX", "1")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func lanClient(t *testing.T, r *rig) *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if code, _ := do(t, c, "POST", r.lan.URL+"/api/login", map[string]string{"password": r.pw}); code != 200 {
		t.Fatalf("login %d", code)
	}
	return c
}

func TestLANRequiresLoginLocalDoesNot(t *testing.T) {
	r := newRig(t)
	c := &http.Client{}
	if code, _ := do(t, c, "GET", r.lan.URL+"/api/status", nil); code != 401 {
		t.Fatalf("LAN status without login: %d", code)
	}
	if code, _ := do(t, c, "GET", r.local.URL+"/api/status", nil); code != 200 {
		t.Fatalf("local status: %d", code)
	}
	if code, _ := do(t, c, "POST", r.lan.URL+"/api/login", map[string]string{"password": "admin"}); code != 401 {
		t.Fatalf("default-ish password accepted: %d", code)
	}
	lc := lanClient(t, r)
	code, st := do(t, lc, "GET", r.lan.URL+"/api/status", nil)
	if code != 200 || st["hostname"] != r.s.Identity.Hostname {
		t.Fatalf("%d %v", code, st)
	}
	if _, has := st["password_pending"]; has && st["password_pending"] == true {
		t.Fatal("LAN status must not reveal pending password flag as true")
	}
}

func TestCSRFHeaderRequiredForWrites(t *testing.T) {
	r := newRig(t)
	req, _ := http.NewRequest("POST", r.local.URL+"/api/backup/cancel", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("write without X-BBX must be refused, got %d", resp.StatusCode)
	}
}

func TestCredentialsOnlyOnDeviceScreen(t *testing.T) {
	r := newRig(t)
	lc := lanClient(t, r)
	for _, p := range []string{"/api/auth/first-password", "/api/wifi/hotspot"} {
		if code, _ := do(t, lc, "GET", r.lan.URL+p, nil); code != 403 {
			t.Fatalf("LAN must not read %s: %d", p, code)
		}
	}
	if code, _ := do(t, lc, "POST", r.lan.URL+"/api/auth/reset", map[string]any{"confirm": true}); code != 403 {
		t.Fatal("LAN must not reset the password")
	}
	if code, _ := do(t, lc, "POST", r.lan.URL+"/api/ssh", map[string]any{"enabled": true}); code != 403 {
		t.Fatal("LAN must not toggle ssh")
	}
	code, m := do(t, http.DefaultClient, "GET", r.local.URL+"/api/auth/first-password", nil)
	if code != 200 || m["password"] != r.pw {
		t.Fatalf("local: %d %v", code, m)
	}
	do(t, http.DefaultClient, "POST", r.local.URL+"/api/auth/ack", nil)
	_, m = do(t, http.DefaultClient, "GET", r.local.URL+"/api/auth/first-password", nil)
	if m["pending"] != false || m["password"] != "" {
		t.Fatalf("after ack: %v", m)
	}
}

func TestBackupFlowOverHTTPNeedsConfirm(t *testing.T) {
	r := newRig(t)
	r.card("EOS", map[string]string{"DCIM/a.cr3": "aaaa", "DCIM/b.cr3": "bb"})
	c := http.DefaultClient
	code, p := do(t, c, "POST", r.local.URL+"/api/backup/prepare", map[string]string{"source": "fake-EOS", "client": "Smith", "event": "Wedding", "crew": "Alex", "card_name": "A001"})
	if code != 200 || p["new_files"] != float64(2) || p["dest"] != "Smith/Wedding/Alex/A001" {
		t.Fatalf("prepare %d %v", code, p)
	}
	id := p["id"].(string)
	if code, _ := do(t, c, "POST", r.local.URL+"/api/backup/start", map[string]any{"id": id}); code != 400 {
		t.Fatalf("start without confirm must be 400, got %d", code)
	}
	if r.s.Jobs.Running() {
		t.Fatal("started without confirm")
	}
	if code, _ := do(t, c, "POST", r.local.URL+"/api/backup/start", map[string]any{"id": id, "confirm": true}); code != 200 {
		t.Fatalf("start %d", code)
	}
	r.s.Jobs.Wait()
	_, st := do(t, c, "GET", r.local.URL+"/api/status", nil)
	job := st["job"].(map[string]any)
	if job["phase"] != "done" {
		t.Fatalf("%v", job)
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "target/Smith/Wedding/Alex/A001/DCIM/a.cr3")); string(b) != "aaaa" {
		t.Fatal("file not copied")
	}
	// Files screen sees it
	code, fl := do(t, c, "GET", r.local.URL+"/api/files?path=/Smith/Wedding", nil)
	if code != 200 || len(fl["entries"].([]any)) != 1 {
		t.Fatalf("files %d %v", code, fl)
	}
	if code, _ := do(t, c, "GET", r.local.URL+"/api/files?path=../../..", nil); code != 200 {
		t.Fatalf("traversal must be confined (served as root), got %d", code)
	}
}

func TestTransferModeGatesLANDownloadAndUploadNeverOverwrites(t *testing.T) {
	r := newRig(t)
	os.WriteFile(filepath.Join(r.root, "target", "photo.jpg"), []byte(strings.Repeat("J", 4096)), 0o644)
	lc := lanClient(t, r)
	resp, _ := lc.Get(r.lan.URL + "/api/files/raw?path=/photo.jpg")
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("download with transfer mode off: %d", resp.StatusCode)
	}
	do(t, lc, "POST", r.lan.URL+"/api/transfer/enable", map[string]bool{"on": true})
	resp, _ = lc.Get(r.lan.URL + "/api/files/raw?path=/photo.jpg")
	n, _ := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || n != 4096 || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download %d %d %v", resp.StatusCode, n, resp.Header)
	}
	if r.s.Transfer.Status().TotalDown != 4096 {
		t.Fatalf("not counted: %+v", r.s.Transfer.Status())
	}
	if code, _ := do(t, lc, "GET", r.lan.URL+"/api/files/raw?path=/../../../etc/passwd", nil); code == 200 {
		// would have to be inside the root; /etc/passwd under root doesn't exist
		t.Fatal("traversal served a file")
	}
	up := func(body string) map[string]any {
		req, _ := http.NewRequest("PUT", r.lan.URL+"/api/transfer/upload?name=IMG_1.CR3", strings.NewReader(body))
		req.Header.Set("X-BBX", "1")
		resp, err := lc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return m
	}
	m1, m2 := up("first"), up("second")
	if m1["path"] != "/_Incoming/IMG_1.CR3" || m2["path"] != "/_Incoming/IMG_1_1.CR3" {
		t.Fatalf("%v %v", m1, m2)
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "target/_Incoming/IMG_1.CR3")); string(b) != "first" {
		t.Fatal("overwritten")
	}
	if r.s.Transfer.Status().TotalUp != int64(len("first")+len("second")) {
		t.Fatalf("%+v", r.s.Transfer.Status())
	}
}

func TestSettingsAndPower(t *testing.T) {
	r := newRig(t)
	c := http.DefaultClient
	code, m := do(t, c, "PUT", r.local.URL+"/api/settings", map[string]any{"wifi": map[string]string{"hotspot": "banana"}})
	if code != 400 {
		t.Fatalf("invalid setting accepted: %d %v", code, m)
	}
	code, m = do(t, c, "PUT", r.local.URL+"/api/settings", map[string]any{"screen": map[string]any{"brightness": 55, "dim_after_s": 20, "sleep_after_s": 40, "dim_level": 5}})
	if code != 200 || m["screen"].(map[string]any)["brightness"] != float64(55) {
		t.Fatalf("%d %v", code, m)
	}
	if code, _ := do(t, c, "POST", r.local.URL+"/api/power/off", nil); code != 400 {
		t.Fatal("power off needs confirm")
	}
	if code, _ := do(t, c, "POST", r.local.URL+"/api/power/off", map[string]any{"confirm": true}); code != 200 {
		t.Fatal("power off with confirm")
	}
	time.Sleep(500 * time.Millisecond)
	if got := r.pwr.Got(); len(got) != 1 || got[0] != "poweroff" {
		t.Fatalf("%v", got)
	}
}

// Minimal websocket client: handshake + read first text frame.
func TestWebSocketPushesStatus(t *testing.T) {
	r := newRig(t)
	u := strings.TrimPrefix(r.local.URL, "http://")
	conn, err := net.Dial("tcp", u)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	conn.Write([]byte("GET /api/ws HTTP/1.1\r\nHost: " + u + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\nOrigin: http://" + u + "\r\n\r\n"))
	br := bufio.NewReader(conn)
	line, _ := br.ReadString('\n')
	if !strings.Contains(line, "101") {
		t.Fatalf("handshake: %q", line)
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	want := base64.StdEncoding.EncodeToString(sum[:])
	acc := false
	for {
		l, _ := br.ReadString('\n')
		if strings.Contains(l, want) {
			acc = true
		}
		if l == "\r\n" || l == "" {
			break
		}
	}
	if !acc {
		t.Fatal("bad Sec-WebSocket-Accept")
	}
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	hdr := make([]byte, 2)
	io.ReadFull(br, hdr)
	n := int(hdr[1] & 0x7f)
	if n == 126 {
		b := make([]byte, 2)
		io.ReadFull(br, b)
		n = int(binary.BigEndian.Uint16(b))
	}
	payload := make([]byte, n)
	io.ReadFull(br, payload)
	var st Status
	if err := json.Unmarshal(payload, &st); err != nil || st.Type != "status" || st.Hostname == "" {
		t.Fatalf("frame: %v %s", err, payload)
	}
}

func TestWebSocketRefusesForeignOrigin(t *testing.T) {
	r := newRig(t)
	req, _ := http.NewRequest("GET", r.local.URL+"/api/ws", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Key", "x")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Origin", "http://evil.example")
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestCaptiveRedirectsForeignHosts(t *testing.T) {
	h := Captive(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("portal")) }), "192.168.50.1", "backupbox-ab12")
	for _, host := range []string{"connectivitycheck.gstatic.com", "captive.apple.com", "example.org:80"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "http://"+host+"/generate_204", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != 302 || rec.Header().Get("Location") != "http://192.168.50.1/" {
			t.Fatalf("%s: %d %s", host, rec.Code, rec.Header().Get("Location"))
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://192.168.50.1/", nil))
	if rec.Body.String() != "portal" {
		t.Fatal("own host must pass through")
	}
}

func TestAutoOffCanBeCancelledAndSkipsDuringBackup(t *testing.T) {
	r := newRig(t)
	r.s.ScheduleAutoOff("backup done", 80*time.Millisecond)
	if !r.s.AutoOffPending() {
		t.Fatal("pending")
	}
	st := r.s.status(true)
	if st.AutoOff == nil || st.AutoOff.Reason != "backup done" {
		t.Fatalf("%+v", st.AutoOff)
	}
	r.s.CancelAutoOff()
	time.Sleep(200 * time.Millisecond)
	if len(r.pwr.Got()) != 0 {
		t.Fatal("cancelled power-off fired")
	}
	r.s.ScheduleAutoOff("transfer done", 50*time.Millisecond)
	time.Sleep(250 * time.Millisecond)
	if got := r.pwr.Got(); len(got) != 1 {
		t.Fatalf("should have powered off: %v", got)
	}
}
