package server

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bbxd/internal/app"
)

type fixture struct {
	a    *app.App
	s    *Server
	root string
}

func newFixture(t *testing.T) *fixture {
	root, _ := os.MkdirTemp("", "bbxsrv")
	t.Cleanup(func() { time.Sleep(30 * time.Millisecond); os.RemoveAll(root) })
	for _, d := range []string{"backup", "cards/CARD_A"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "backup/.bbx-uuid"), []byte("BK-1"), 0o644)
	os.WriteFile(filepath.Join(root, "cards/CARD_A/.bbx-uuid"), []byte("CA-1"), 0o644)
	a, err := app.New(app.Config{DataDir: filepath.Join(root, "data"), MediaBase: filepath.Join(root, "m"), DevRoot: root, Version: "2026.12.1", I2CBus: -1, SysRoot: filepath.Join(root, "sys"), ProcRoot: filepath.Join(root, "proc")})
	if err != nil {
		t.Fatal(err)
	}
	a.Media.Poll()
	return &fixture{a, New(a), root}
}

func (f *fixture) req(method, url, remote, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.s.Handler().ServeHTTP(w, r)
	return w
}

const lan = "192.168.1.50:5555"
const local = "127.0.0.1:4000"

func TestPingIsOpenAndMatchesWhatTheAppExpects(t *testing.T) {
	f := newFixture(t)
	// BoxFinder.probe: GET /touch-api.php?action=ping on port 8080, 200 with "ok" in the body
	for _, u := range []string{"/touch-api.php?action=ping", "/api/v1/ping"} {
		w := f.req("GET", u, lan, "", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) || !strings.Contains(w.Body.String(), `"box":"backupbox"`) {
			t.Fatalf("%s: %d %s", u, w.Code, w.Body)
		}
	}
	// unknown actions answer 400 with "ok" in the body (the app counts that as a box too)
	if w := f.req("GET", "/touch-api.php?action=nope", lan, "", map[string]string{"Authorization": basic(f.a.Identity.Password)}); w.Code != 400 || !strings.Contains(w.Body.String(), `"ok"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func basic(pw string) string {
	return "Basic " + b64("bbx:"+pw)
}

func b64(s string) string {
	const t = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var out []byte
	b := []byte(s)
	for i := 0; i < len(b); i += 3 {
		var n uint32
		l := 0
		for j := 0; j < 3; j++ {
			n <<= 8
			if i+j < len(b) {
				n |= uint32(b[i+j])
				l++
			}
		}
		for j := 0; j < 4; j++ {
			if j <= l {
				out = append(out, t[(n>>(18-6*uint(j)))&63])
			} else {
				out = append(out, '=')
			}
		}
	}
	return string(out)
}

func TestRemoteNeedsPasswordLocalDoesNot(t *testing.T) {
	f := newFixture(t)
	if w := f.req("GET", "/api/v1/status", lan, "", nil); w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("remote without password: %d", w.Code)
	}
	if w := f.req("GET", "/api/v1/status", lan, "", map[string]string{"Authorization": basic("wrong")}); w.Code != 401 {
		t.Fatalf("wrong password accepted: %d", w.Code)
	}
	if w := f.req("GET", "/api/v1/status", lan, "", map[string]string{"Authorization": basic(f.a.Identity.Password)}); w.Code != 200 {
		t.Fatalf("right password refused: %d", w.Code)
	}
	if w := f.req("GET", "/api/v1/status", local, "", nil); w.Code != 200 {
		t.Fatalf("the box's own screen needs no password: %d", w.Code)
	}
	// a proxy in front must not turn a remote client into "local"
	if w := f.req("GET", "/api/v1/status", local, "", map[string]string{"X-Forwarded-For": "8.8.8.8"}); w.Code != 401 {
		t.Fatalf("forwarded request treated as local: %d", w.Code)
	}
	// the page itself needs the password too (the app's WebView shows the dialog and remembers it)
	if w := f.req("GET", "/touch.php", lan, "", nil); w.Code != 401 {
		t.Fatalf("/touch.php open: %d", w.Code)
	}
	if w := f.req("GET", "/touch.php", lan, "", map[string]string{"Authorization": basic(f.a.Identity.Password)}); w.Code != 200 || !strings.Contains(w.Body.String(), "<") {
		t.Fatalf("/touch.php: %d", w.Code)
	}
}

func TestSecretsOnlyOnTheBoxScreen(t *testing.T) {
	f := newFixture(t)
	auth := map[string]string{"Authorization": basic(f.a.Identity.Password)}
	if w := f.req("GET", "/api/v1/credentials", lan, "", auth); w.Code != 403 {
		t.Fatalf("credentials went to a remote client: %d", w.Code)
	}
	w := f.req("GET", "/api/v1/credentials", local, "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), f.a.Identity.SMBPassword) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, u := range []string{"/api/v1/status", "/api/v1/settings", "/api/v1/system", "/api/v1/log"} {
		body := f.req("GET", u, lan, "", auth).Body.String()
		for _, secret := range []string{f.a.Identity.Password, f.a.Identity.SMBPassword, f.a.Identity.APIToken, f.a.Identity.HotspotPSK} {
			if strings.Contains(body, secret) {
				t.Fatalf("%s leaks a secret", u)
			}
		}
	}
}

func TestCrossSiteWritesRefused(t *testing.T) {
	f := newFixture(t)
	w := f.req("POST", "/api/v1/backup/stop", local, "{}", map[string]string{"Origin": "http://evil.example"})
	if w.Code != 403 {
		t.Fatalf("%d", w.Code)
	}
	if w := f.req("GET", "/api/v1/backup/stop", local, "", nil); w.Code != 405 {
		t.Fatalf("GET must not write: %d", w.Code)
	}
}

func TestFilesAPIJailAndServing(t *testing.T) {
	f := newFixture(t)
	bk, _ := f.a.Media.BackupDrive()
	os.MkdirAll(filepath.Join(f.root, "backup/Acme"), 0o755)
	os.WriteFile(filepath.Join(f.root, "backup/Acme/a.txt"), []byte("hello world"), 0o644)
	secret := filepath.Join(f.root, "secret.txt")
	os.WriteFile(secret, []byte("nope"), 0o644)
	os.Symlink(f.root, filepath.Join(f.root, "backup/escape"))

	w := f.req("GET", "/api/v1/files?medium="+bk.ID+"&path=Acme", local, "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "a.txt") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.req("GET", "/api/v1/files?medium="+bk.ID+"&path=escape", local, "", nil); w.Code != 403 {
		t.Fatalf("symlink out of the drive listed: %d", w.Code)
	}
	if w := f.req("GET", "/api/v1/file?medium="+bk.ID+"&path=escape/secret.txt", local, "", nil); w.Code == 200 {
		t.Fatal("file outside the drive served")
	}
	if w := f.req("GET", "/api/v1/file?medium="+bk.ID+"&path=../../secret.txt", local, "", nil); w.Code == 200 && strings.Contains(w.Body.String(), "nope") {
		t.Fatal("dot-dot escape")
	}
	// download header and Range (videos seek)
	w = f.req("GET", "/api/v1/file?medium="+bk.ID+"&path=Acme/a.txt&dl=1", local, "", map[string]string{"Range": "bytes=6-10"})
	if w.Code != 206 || w.Body.String() != "world" || !strings.Contains(w.Header().Get("Content-Disposition"), `attachment; filename="a.txt"`) {
		t.Fatalf("%d %q %v", w.Code, w.Body, w.Header())
	}
	// unknown medium
	if w := f.req("GET", "/api/v1/files?medium=nope&path=", local, "", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestStartBackupViaAPIAndStatus(t *testing.T) {
	f := newFixture(t)
	os.MkdirAll(filepath.Join(f.root, "cards/CARD_A/DCIM"), 0o755)
	os.WriteFile(filepath.Join(f.root, "cards/CARD_A/DCIM/A.JPG"), []byte("jpegdata"), 0o644)
	card := f.a.Media.Cards()[0]
	w := f.req("POST", "/api/v1/backup/start", local, `{"card_id":"`+card.ID+`","client":"Acme","event":"E1","crew":"C","card":"Card 1"}`, nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for i := 0; i < 200 && f.a.BackupRunning(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	var st struct {
		Data struct {
			Running    bool
			LastBackup struct {
				Folder string `json:"folder"`
			} `json:"last_backup"`
		}
	}
	json.Unmarshal(f.req("GET", "/api/v1/status", local, "", nil).Body.Bytes(), &st)
	if st.Data.Running || st.Data.LastBackup.Folder != "Acme/E1/C/Card 1" {
		t.Fatalf("%+v", st)
	}
	if w := f.req("POST", "/api/v1/backup/start", local, `{"card_id":"x"}`, nil); w.Code != 400 {
		t.Fatalf("%d", w.Code)
	}
}

func TestSettingsPatchValidatesAndPersists(t *testing.T) {
	f := newFixture(t)
	w := f.req("POST", "/api/v1/settings", local, `{"language":"de","screen_off_min":10,"after_backup":"sleep"}`, nil)
	if w.Code != 200 || f.a.Settings.Get().Language != "de" || f.a.Settings.Get().AfterBackup != "sleep" || f.a.Settings.Get().BrightnessPct != 100 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.req("POST", "/api/v1/settings", local, `{"idle_off_min":7}`, nil); w.Code != 400 {
		t.Fatalf("invalid value accepted: %d", w.Code)
	}
	if f.a.Settings.Get().IdleOffMin != 0 {
		t.Fatal("a rejected patch changed the settings")
	}
}

func TestWebSocketHandshakeAndEvents(t *testing.T) {
	f := newFixture(t)
	srv := httptest.NewServer(f.s.Handler())
	defer srv.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("GET /api/v1/ws HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"))
	r := bufio.NewReader(conn)
	line, _ := r.ReadString('\n')
	if !strings.Contains(line, "101") {
		t.Fatal(line)
	}
	var acc string
	for {
		l, _ := r.ReadString('\n')
		if strings.HasPrefix(strings.ToLower(l), "sec-websocket-accept:") {
			acc = strings.TrimSpace(l[len("sec-websocket-accept:"):])
		}
		if l == "\r\n" {
			break
		}
	}
	if acc != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" { // the example of RFC 6455
		t.Fatalf("accept %q", acc)
	}
	time.Sleep(50 * time.Millisecond)
	f.a.Hub.Publish("progress", map[string]any{"x": 1})
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for { // other events (a media preview) may come first
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(r, hdr); err != nil || hdr[0] != 0x81 {
			t.Fatalf("frame header %v %v", hdr, err)
		}
		payload := make([]byte, hdr[1])
		if _, err := io.ReadFull(r, payload); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(payload), `"type":"progress"`) {
			return
		}
	}
}

func TestUIServesAndHasNoQRCodes(t *testing.T) {
	f := newFixture(t)
	w := f.req("GET", "/", local, "", nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d", w.Code)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), "qrcode") {
		t.Fatal("no QR codes on the UI")
	}
	_ = http.StatusOK
}

func TestLoginsAndDeviceChangeOnlyOnTheBox(t *testing.T) {
	f := newFixture(t)
	old := map[string]string{"Authorization": basic(f.a.Identity.Password)}
	for _, p := range []string{"/api/v1/credentials", "/api/v1/device"} {
		if w := f.req("POST", p, lan, `{"password":"hacked 1234","serial":"x"}`, old); w.Code != 403 {
			t.Fatalf("%s from the network: %d", p, w.Code)
		}
	}
	if w := f.req("POST", "/api/v1/credentials", local, `{"password":"studio 12345"}`, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := f.req("GET", "/api/v1/status", lan, "", old); w.Code != 401 {
		t.Fatal("the old password still works")
	}
	if w := f.req("GET", "/api/v1/status", lan, "", map[string]string{"Authorization": basic("studio 12345")}); w.Code != 200 {
		t.Fatal("the new password does not work")
	}
	if w := f.req("POST", "/api/v1/device", local, `{"serial":"YWS-1","warranty_until":"2028-12-24"}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "YWS-1") {
		t.Fatal(w.Code, w.Body.String())
	}
}
