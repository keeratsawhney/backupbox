// Package api is the HTTP + WebSocket interface used by the touch UI (on
// localhost, no login) and by phones/laptops on the LAN (TLS, login).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"backupbox.local/appliance/daemon/internal/devices"
	"backupbox.local/appliance/daemon/internal/files"
	"backupbox.local/appliance/daemon/internal/jobs"
	"backupbox.local/appliance/daemon/internal/power"
	"backupbox.local/appliance/daemon/internal/security"
	"backupbox.local/appliance/daemon/internal/sensors"
	"backupbox.local/appliance/daemon/internal/settings"
	"backupbox.local/appliance/daemon/internal/system"
	"backupbox.local/appliance/daemon/internal/transfer"
	"backupbox.local/appliance/daemon/internal/wifi"
)

// Server holds everything the handlers need.
type Server struct {
	Version  string
	Identity security.Identity
	Auth     *security.Auth
	Devices  *devices.Manager
	Jobs     *jobs.Manager
	Settings *settings.Store
	Sensors  sensors.Provider
	Screen   *power.Screen
	Power    power.Actions
	Wifi     wifi.Manager
	Transfer *transfer.Transfer
	SSH      system.SSH
	Static   fs.FS
	// Hotspot reports whether the setup hotspot is up (for the status).
	Hotspot func() bool
	// EthIface is the wired interface to report (default eth0).
	EthIface string

	hub hub

	autoMu  sync.Mutex
	autoOff *autoOff
}

type autoOff struct {
	Reason string
	At     time.Time
	timer  *time.Timer
}

// ScheduleAutoOff powers the device off after d unless cancelled from the
// screen (the UI shows a countdown with a Cancel button).
func (s *Server) ScheduleAutoOff(reason string, d time.Duration) {
	s.autoMu.Lock()
	if s.autoOff != nil {
		s.autoMu.Unlock()
		return
	}
	a := &autoOff{Reason: reason, At: time.Now().Add(d)}
	a.timer = time.AfterFunc(d, func() {
		if s.Jobs.Running() {
			s.CancelAutoOff()
			return
		}
		log.Printf("auto power off (%s)", reason)
		s.Power.PowerOff()
	})
	s.autoOff = a
	s.autoMu.Unlock()
	s.Notify()
}

func (s *Server) CancelAutoOff() {
	s.autoMu.Lock()
	if s.autoOff != nil {
		s.autoOff.timer.Stop()
		s.autoOff = nil
	}
	s.autoMu.Unlock()
	s.Notify()
}

// AutoOffPending reports a scheduled power-off.
func (s *Server) AutoOffPending() bool {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	return s.autoOff != nil
}

type autoOffView struct {
	Reason  string `json:"reason"`
	Seconds int    `json:"seconds"`
}

// ---- status snapshot ----

type targetView struct {
	Present bool   `json:"present"`
	Label   string `json:"label,omitempty"`
	FS      string `json:"fs,omitempty"`
	Total   uint64 `json:"total"`
	Free    uint64 `json:"free"`
	Error   string `json:"error,omitempty"`
}

type netView struct {
	IPs        []string `json:"ips"`
	EthernetUp bool     `json:"ethernet_up"`
}

// Status is pushed over the WebSocket and returned by GET /api/status.
type Status struct {
	Type      string            `json:"type"`
	Version   string            `json:"version"`
	Hostname  string            `json:"hostname"`
	NowMS     int64             `json:"now_ms"`
	TZOffset  int               `json:"tz_offset_min"`
	TimeOK    bool              `json:"time_ok"`
	Local     bool              `json:"local"`
	Battery   sensors.Battery   `json:"battery"`
	TempC     *float64          `json:"temp_c"`
	Target    targetView        `json:"target"`
	Sources   []devices.Mounted `json:"sources"`
	Job       jobs.State        `json:"job"`
	Screen    power.ScreenState `json:"screen"`
	Transfer  transfer.Status   `json:"transfer"`
	Wifi      wifi.Status       `json:"wifi"`
	Net       netView           `json:"net"`
	SSH       bool              `json:"ssh"`
	AutoOff   *autoOffView      `json:"auto_off,omitempty"`
	PwPending bool              `json:"password_pending"` // first-boot password not yet acknowledged
}

func (s *Server) status(local bool) Status {
	now := time.Now()
	_, off := now.Zone()
	st := Status{Type: "status", Version: s.Version, Hostname: s.Identity.Hostname, NowMS: now.UnixMilli(),
		TZOffset: off / 60, TimeOK: now.Year() >= 2025, Local: local, Battery: s.Sensors.Battery(),
		Job: s.Jobs.State(), Screen: s.Screen.State(), Transfer: s.Transfer.Status(), Wifi: s.Wifi.Status(), SSH: s.SSH.Enabled()}
	if c, ok := s.Sensors.TempC(); ok {
		st.TempC = &c
	}
	src, tgt := s.Devices.Snapshot()
	st.Sources = src
	if st.Sources == nil {
		st.Sources = []devices.Mounted{}
	}
	if tgt != nil {
		st.Target = targetView{Present: true, Label: tgt.Label, FS: tgt.FSType}
		var sf syscall.Statfs_t
		if err := syscall.Statfs(tgt.Mount, &sf); err == nil {
			st.Target.Total, st.Target.Free = sf.Blocks*uint64(sf.Bsize), sf.Bavail*uint64(sf.Bsize)
		} else {
			st.Target.Error = err.Error()
		}
	}
	st.Net = s.netInfo()
	s.autoMu.Lock()
	if s.autoOff != nil {
		st.AutoOff = &autoOffView{Reason: s.autoOff.Reason, Seconds: int(time.Until(s.autoOff.At).Seconds()) + 1}
	}
	s.autoMu.Unlock()
	if local && s.Auth != nil {
		_, st.PwPending = s.Auth.FirstPassword()
	}
	return st
}

func (s *Server) netInfo() netView {
	n := netView{IPs: []string{}}
	eth := s.EthIface
	if eth == "" {
		eth = "eth0"
	}
	n.EthernetUp = wifi.EthernetUp(eth)
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				n.IPs = append(n.IPs, ipn.IP.String())
			}
		}
	}
	return n
}

// Notify asks all WebSocket clients to refresh (coalesced).
func (s *Server) Notify() { s.hub.poke() }

// RunPush drives periodic pushes and the idle screen timer until ctx ends.
func (s *Server) RunPush(ctx context.Context) {
	fast := time.NewTicker(500 * time.Millisecond)
	slow := time.NewTicker(3 * time.Second)
	defer fast.Stop()
	defer slow.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-fast.C:
			s.Transfer.Sample()
			s.Screen.Tick()
			if s.Jobs.Running() || s.Transfer.Status().Active > 0 || s.Transfer.Enabled() {
				s.Notify()
			}
		case <-slow.C:
			s.Notify()
		}
	}
}

// ---- routing ----

// Handler returns the mux for one listener. local=true is the kiosk
// listener (127.0.0.1): no login. Otherwise login is required.
func (s *Server) Handler(local bool) http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.guard(local, h)) }

	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]any{"ok": true}) })
	mux.HandleFunc("GET /api/auth", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"required": !local, "authed": local || s.authed(r), "hostname": s.Identity.Hostname})
	})
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) { s.login(w, r, local) })
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "bbx_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		writeJSON(w, 200, map[string]any{"ok": true})
	})

	api("GET /api/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.status(local)) })
	api("GET /api/ws", func(w http.ResponseWriter, r *http.Request) { s.serveWS(w, r, local) })
	api("POST /api/activity", func(w http.ResponseWriter, r *http.Request) {
		prev := s.Screen.Activity()
		if prev != power.ScreenOn {
			s.Notify()
		}
		writeJSON(w, 200, map[string]any{"was": prev})
	})

	api("POST /api/backup/prepare", s.prepare)
	api("POST /api/backup/start", s.start)
	api("POST /api/backup/cancel", func(w http.ResponseWriter, r *http.Request) { s.Jobs.Cancel(); writeJSON(w, 200, ok) })
	api("POST /api/backup/discard", func(w http.ResponseWriter, r *http.Request) { s.Jobs.Discard(); writeJSON(w, 200, ok) })
	api("POST /api/backup/reset", func(w http.ResponseWriter, r *http.Request) { s.Jobs.Reset(); writeJSON(w, 200, ok) })
	api("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		h := s.Jobs.Recent(20)
		if h == nil {
			h = []jobs.Summary{}
		}
		writeJSON(w, 200, h)
	})
	api("POST /api/source/eject", s.eject)

	api("GET /api/files", s.listFiles)
	api("GET /api/files/raw", func(w http.ResponseWriter, r *http.Request) { s.rawFile(w, r, local) })
	api("GET /api/transfer", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Transfer.Status()) })
	api("POST /api/transfer/enable", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			On bool `json:"on"`
		}
		if !readJSON(w, r, &b) {
			return
		}
		s.Transfer.Enable(b.On)
		s.Notify()
		writeJSON(w, 200, s.Transfer.Status())
	})
	api("PUT /api/transfer/upload", s.upload)

	api("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Settings.Get()) })
	api("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		cur := s.Settings.Get()
		if !readJSON(w, r, &cur) {
			return
		}
		n, err := s.Settings.Set(cur)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		s.Screen.Refresh()
		s.Notify()
		writeJSON(w, 200, n)
	})

	api("POST /api/wifi/scan", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		n, err := s.Wifi.Scan(ctx)
		if err != nil {
			writeErr(w, 502, err)
			return
		}
		if n == nil {
			n = []wifi.Network{}
		}
		writeJSON(w, 200, n)
	})
	api("POST /api/wifi/connect", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ SSID, Passphrase string }
		if !readJSON(w, r, &b) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		if err := s.Wifi.Connect(ctx, b.SSID, b.Passphrase); err != nil {
			writeErr(w, 502, err)
			return
		}
		s.Notify()
		writeJSON(w, 200, s.Wifi.Status())
	})
	api("POST /api/wifi/forget", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ SSID string }
		if !readJSON(w, r, &b) {
			return
		}
		if err := s.Wifi.Forget(b.SSID); err != nil {
			writeErr(w, 502, err)
			return
		}
		s.Notify()
		writeJSON(w, 200, ok)
	})
	// Local-only: reveals the hotspot passphrase on the device screen.
	api("GET /api/wifi/hotspot", s.localOnly(local, func(w http.ResponseWriter, r *http.Request) {
		active := s.Hotspot != nil && s.Hotspot()
		writeJSON(w, 200, map[string]any{"ssid": s.Identity.HotspotSSID, "passphrase": s.Identity.HotspotPass, "active": active})
	}))

	api("POST /api/power/cancel", func(w http.ResponseWriter, r *http.Request) { s.CancelAutoOff(); writeJSON(w, 200, ok) })
	api("POST /api/power/off", s.powerAction(func() error { return s.Power.PowerOff() }))
	api("POST /api/power/reboot", s.powerAction(func() error { return s.Power.Reboot() }))

	// Credentials: only the on-device UI can see or reset them.
	api("GET /api/auth/first-password", s.localOnly(local, func(w http.ResponseWriter, r *http.Request) {
		pw, has := s.Auth.FirstPassword()
		writeJSON(w, 200, map[string]any{"pending": has, "password": pw, "hostname": s.Identity.Hostname})
	}))
	api("POST /api/auth/ack", s.localOnly(local, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Auth.AckPassword(); err != nil {
			writeErr(w, 500, err)
			return
		}
		s.Notify()
		writeJSON(w, 200, ok)
	}))
	api("POST /api/auth/reset", s.localOnly(local, s.powerConfirm(func(w http.ResponseWriter, r *http.Request) {
		if err := s.Auth.ResetPassword(); err != nil {
			writeErr(w, 500, err)
			return
		}
		s.Notify()
		writeJSON(w, 200, ok)
	})))
	api("GET /api/ssh", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"enabled": s.SSH.Enabled()})
	})
	api("POST /api/ssh", s.localOnly(local, func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Enabled bool `json:"enabled"`
		}
		if !readJSON(w, r, &b) {
			return
		}
		if err := s.SSH.Set(b.Enabled); err != nil {
			writeErr(w, 400, err)
			return
		}
		s.Notify()
		writeJSON(w, 200, map[string]any{"enabled": s.SSH.Enabled()})
	}))
	api("POST /api/ssh/key", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Key string `json:"key"`
		}
		if !readJSON(w, r, &b) {
			return
		}
		if err := s.SSH.AddKey(b.Key); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, ok)
	})

	if s.Static != nil {
		mux.Handle("/", s.static())
	}
	return secureHeaders(mux)
}

var ok = map[string]any{"ok": true}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; connect-src 'self' ws: wss:; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	fsrv := http.FileServer(http.FS(s.Static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store") // the UI is part of the appliance image: always current
		fsrv.ServeHTTP(w, r)
	})
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie("bbx_session")
	return err == nil && s.Auth.Valid(c.Value)
}

// guard enforces login on LAN listeners and the anti-CSRF header on writes.
func (s *Server) guard(local bool, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !local && !s.authed(r) {
			writeJSON(w, 401, map[string]any{"error": "login required"})
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("X-BBX") != "1" {
			writeJSON(w, 403, map[string]any{"error": "missing X-BBX header"})
			return
		}
		h(w, r)
	})
}

func (s *Server) localOnly(local bool, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !local {
			writeJSON(w, 403, map[string]any{"error": "only on the device screen"})
			return
		}
		h(w, r)
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, local bool) {
	if r.Header.Get("X-BBX") != "1" {
		writeJSON(w, 403, map[string]any{"error": "missing X-BBX header"})
		return
	}
	var b struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	tok, err := s.Auth.Login(host, b.Password)
	if err != nil {
		code := 401
		if errors.Is(err, security.ErrLocked) {
			code = 429
		}
		writeErr(w, code, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "bbx_session", Value: tok, Path: "/", HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteStrictMode, MaxAge: 30 * 24 * 3600})
	writeJSON(w, 200, ok)
}

// ---- handlers ----

func (s *Server) prepare(w http.ResponseWriter, r *http.Request) {
	var req jobs.PrepareRequest
	if !readJSON(w, r, &req) {
		return
	}
	p, err := s.Jobs.Prepare(r.Context(), req)
	if err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if err := s.Jobs.Start(b.ID, b.Confirm); err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, 200, ok)
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, jobs.ErrBusy):
		return 409
	case errors.Is(err, jobs.ErrNoConfirm), errors.Is(err, jobs.ErrStale):
		return 400
	case errors.Is(err, jobs.ErrNoTarget), errors.Is(err, jobs.ErrNoSource):
		return 404
	}
	return 500
}

func (s *Server) eject(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if s.Jobs.Running() {
		writeErr(w, 409, errors.New("backup is running"))
		return
	}
	if err := s.Devices.Eject(b.Name); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, ok)
}

func (s *Server) targetRoot() (string, bool) {
	_, t := s.Devices.Snapshot()
	if t == nil {
		return "", false
	}
	return t.Mount, true
}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	root, okk := s.targetRoot()
	if !okk {
		writeErr(w, 404, jobs.ErrNoTarget)
		return
	}
	rel := r.URL.Query().Get("path")
	es, err := files.List(root, rel)
	if err != nil {
		code := 500
		if errors.Is(err, files.ErrOutside) {
			code = 403
		} else if errors.Is(err, fs.ErrNotExist) {
			code = 404
		}
		writeErr(w, code, err)
		return
	}
	if es == nil {
		es = []files.Entry{}
	}
	writeJSON(w, 200, map[string]any{"path": "/" + strings.Trim(filepath.ToSlash(filepath.Clean("/"+rel)), "/"), "entries": es})
}

var inlineOK = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true}

func (s *Server) rawFile(w http.ResponseWriter, r *http.Request, local bool) {
	root, okk := s.targetRoot()
	if !okk {
		writeErr(w, 404, jobs.ErrNoTarget)
		return
	}
	if !local && !s.Transfer.Enabled() {
		writeErr(w, 403, errors.New("file transfer mode is off"))
		return
	}
	full, err := files.SafeJoin(root, r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 403, err)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		writeErr(w, 404, errors.New("not a file"))
		return
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(full)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	if r.URL.Query().Get("inline") == "1" && inlineOK[ct] {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(full)))
	}
	if !local {
		done := s.Transfer.Begin()
		defer done()
		w = s.Transfer.CountingWriter(w)
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// upload stores a file under <target>/_Incoming without ever overwriting.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.Transfer.Enabled() {
		writeErr(w, 403, errors.New("file transfer mode is off"))
		return
	}
	root, okk := s.targetRoot()
	if !okk {
		writeErr(w, 404, jobs.ErrNoTarget)
		return
	}
	name := jobs.CleanName(r.URL.Query().Get("name"), "")
	if name == "" {
		writeErr(w, 400, errors.New("name required"))
		return
	}
	dir := filepath.Join(root, "_Incoming")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, 500, err)
		return
	}
	final := filepath.Join(dir, name)
	for n := 1; ; n++ {
		if _, err := os.Lstat(final); errors.Is(err, fs.ErrNotExist) {
			break
		}
		ext := filepath.Ext(name)
		final = filepath.Join(dir, fmt.Sprintf("%s_%d%s", strings.TrimSuffix(name, ext), n, ext))
		if n > 10000 {
			writeErr(w, 500, errors.New("too many name collisions"))
			return
		}
	}
	part := final + ".bbx-part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	done := s.Transfer.Begin()
	defer done()
	n, err := io.Copy(f, s.Transfer.CountingReader(r.Body))
	if err == nil {
		err = f.Sync()
	}
	f.Close()
	if err != nil {
		os.Remove(part)
		writeErr(w, 500, err)
		return
	}
	if err := os.Rename(part, final); err != nil {
		os.Remove(part)
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": "/_Incoming/" + filepath.Base(final), "bytes": n})
}

func (s *Server) powerConfirm(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Confirm bool `json:"confirm"`
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		json.Unmarshal(body, &b)
		if !b.Confirm {
			writeErr(w, 400, errors.New("confirmation required"))
			return
		}
		h(w, r)
	}
}

func (s *Server) powerAction(do func() error) http.HandlerFunc {
	return s.powerConfirm(func(w http.ResponseWriter, r *http.Request) {
		if s.Jobs.Running() {
			writeErr(w, 409, errors.New("backup is running"))
			return
		}
		writeJSON(w, 200, ok)
		go func() {
			time.Sleep(300 * time.Millisecond)
			if err := do(); err != nil {
				log.Printf("power action: %v", err)
			}
		}()
	})
}

// ---- websocket hub ----

type hub struct {
	mu    sync.Mutex
	conns map[*wsClient]struct{}
}

type wsClient struct {
	dirty chan struct{}
}

func (h *hub) add(c *wsClient) {
	h.mu.Lock()
	if h.conns == nil {
		h.conns = map[*wsClient]struct{}{}
	}
	h.conns[c] = struct{}{}
	h.mu.Unlock()
}
func (h *hub) del(c *wsClient) { h.mu.Lock(); delete(h.conns, c); h.mu.Unlock() }
func (h *hub) poke() {
	h.mu.Lock()
	for c := range h.conns {
		select {
		case c.dirty <- struct{}{}:
		default:
		}
	}
	h.mu.Unlock()
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request, local bool) {
	conn, err := upgrade(w, r)
	if err != nil {
		return
	}
	c := &wsClient{dirty: make(chan struct{}, 1)}
	s.hub.add(c)
	defer s.hub.del(c)
	defer conn.Close()

	readErr := make(chan error, 1)
	go func() {
		readErr <- conn.readLoop(func(msg string) {
			if msg == "wake" {
				s.Screen.Activity()
				s.Notify()
			}
		})
	}()
	send := func() error {
		b, _ := json.Marshal(s.status(local))
		return conn.WriteText(b)
	}
	if send() != nil {
		return
	}
	lastSent := time.Now()
	for {
		select {
		case <-c.dirty:
			// at most ~5 messages per second per client
			if d := time.Since(lastSent); d < 200*time.Millisecond {
				time.Sleep(200*time.Millisecond - d)
			}
			if send() != nil {
				return
			}
			lastSent = time.Now()
		case <-readErr:
			return
		case <-r.Context().Done():
			return
		}
	}
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]any{"error": err.Error()})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, 400, fmt.Errorf("bad request: %v", err))
		return false
	}
	return true
}
