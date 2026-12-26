// Package server is the HTTP + WebSocket API and the embedded UI.
//
// Access: the box's own screen (the kiosk browser on localhost) needs no login. Everything else
// (phone, app, computer) needs the box's password, sent as HTTP Basic auth: that is what the Android
// app already remembers. "ping" is open so the app can find the box.
package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"bbxd/changelog"
	"bbxd/internal/app"
	"bbxd/internal/files"
	"bbxd/internal/identity"
	"bbxd/internal/settings"
	"bbxd/internal/thumbs"
	"bbxd/internal/update"
	"bbxd/internal/wifi"
)

//go:embed ui
var uiFS embed.FS

// Server wraps the app.
type Server struct {
	A   *app.App
	mux *http.ServeMux
}

// New builds the routes.
func New(a *app.App) *Server {
	s := &Server{A: a, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler is the whole site with authentication.
func (s *Server) Handler() http.Handler { return s.auth(s.mux) }

func isLocal(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	// a request that came through a proxy header is never "local"
	return ip != nil && ip.IsLoopback() && r.Header.Get("X-Forwarded-For") == ""
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if isLocal(r) || r.URL.Path == "/api/v1/ping" || (r.URL.Path == "/touch-api.php" && r.URL.Query().Get("action") == "ping") {
			next.ServeHTTP(w, r)
			return
		}
		_, pw, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(pw), []byte(s.A.Logins().Password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Backup Box"`)
			http.Error(w, "password needed", http.StatusUnauthorized)
			return
		}
		// use by a phone or computer counts against "power off when left alone"
		if r.URL.Path != "/api/v1/ws" {
			s.A.Power.Activity(s.A.Now())
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func ok(w http.ResponseWriter, v any) {
	if v == nil {
		v = map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "data": v})
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func (s *Server) post(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fail(w, 405, "POST required")
			return
		}
		// no cross-site writes: the page and the API are on the same origin
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := parseHost(o); err != nil || u != r.Host {
				fail(w, 403, "cross-site request refused")
				return
			}
		}
		h(w, r)
	}
}

func parseHost(origin string) (string, error) {
	i := strings.Index(origin, "://")
	if i < 0 {
		return "", errors.New("bad origin")
	}
	return origin[i+3:], nil
}

func (s *Server) routes() {
	m, a := s.mux, s.A
	m.HandleFunc("/api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "box": "backupbox", "hostname": a.Identity.Hostname})
	})
	m.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) { ok(w, a.Status()) })
	m.HandleFunc("/api/v1/ws", func(w http.ResponseWriter, r *http.Request) {
		if isLocal(r) {
			a.ScreenOpened()
		}
		ch, cancel := a.Hub.Subscribe()
		defer cancel()
		serveWS(w, r, ch)
	})

	// ----- backup -----
	m.HandleFunc("/api/v1/backup/start", s.post(func(w http.ResponseWriter, r *http.Request) {
		var req app.StartRequest
		if decode(r, &req) != nil {
			fail(w, 400, "bad request")
			return
		}
		j, err := a.StartBackup(req)
		if err != nil {
			code := 400
			if errors.Is(err, app.ErrBusy) {
				code = 409
			}
			fail(w, code, err.Error())
			return
		}
		ok(w, j.Snapshot())
	}))
	// a whole USB stick or drive to the backup drive or another drive
	m.HandleFunc("/api/v1/backup/usb/preview", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p, err := a.PreviewUSB(r.Context(), app.USBRequest{Source: q.Get("source"), Target: q.Get("target")})
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, p)
	})
	m.HandleFunc("/api/v1/backup/usb", s.post(func(w http.ResponseWriter, r *http.Request) {
		var req app.USBRequest
		if decode(r, &req) != nil {
			fail(w, 400, "bad request")
			return
		}
		j, err := a.StartUSB(req)
		if err != nil {
			code := 400
			if errors.Is(err, app.ErrBusy) {
				code = 409
			}
			fail(w, code, err.Error())
			return
		}
		ok(w, j.Snapshot())
	}))
	m.HandleFunc("/api/v1/backup/stop", s.post(func(w http.ResponseWriter, r *http.Request) {
		if err := a.StopBackup(); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, nil)
	}))
	m.HandleFunc("/api/v1/backup/mirror", s.post(func(w http.ResponseWriter, r *http.Request) {
		if err := a.StartMirror(); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, nil)
	}))
	m.HandleFunc("/api/v1/backup/preview", func(w http.ResponseWriter, r *http.Request) {
		ok(w, a.Preview(r.URL.Query().Get("card")))
	})
	m.HandleFunc("/api/v1/history", func(w http.ResponseWriter, r *http.Request) {
		h := a.History.All()
		if len(h) > 200 {
			h = h[len(h)-200:]
		}
		ok(w, h)
	})
	m.HandleFunc("/api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		root := ""
		if d, found := a.Media.BackupDrive(); found {
			root = d.Mount
		}
		if r.Method == http.MethodPost {
			var b struct{ Kind, Client, Name string }
			if decode(r, &b) != nil || a.Projects.Add(b.Kind, b.Client, b.Name) != nil {
				fail(w, 400, "could not save the name")
				return
			}
		}
		lists := a.Projects.Lists(q.Get("client"), root)
		lists.Count(root, q.Get("client"), q.Get("event"), q.Get("crew"))
		out := map[string]any{"lists": lists}
		if c, e, cr := q.Get("client"), q.Get("event"), q.Get("crew"); c != "" && e != "" && cr != "" {
			out["next_card"] = nextCard(root, c, e, cr)
		}
		ok(w, out)
	})

	// ----- media and drives -----
	m.HandleFunc("/api/v1/drives/eject", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID string }
		if decode(r, &b) != nil {
			fail(w, 400, "bad request")
			return
		}
		if err := a.Eject(b.ID); err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, nil)
	}))

	m.HandleFunc("/api/v1/drives/action", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b app.DriveAction
		if decode(r, &b) != nil {
			fail(w, 400, "bad request")
			return
		}
		t, err := a.DriveAction(b)
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, map[string]any{"task": t.ID})
	}))

	// ----- files -----
	m.HandleFunc("/api/v1/files", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		root, err := a.Root(q.Get("medium"))
		if err != nil {
			fail(w, 404, err.Error())
			return
		}
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		l, err := files.List(root, q.Get("path"), files.ListOpts{Sort: q.Get("sort"), Desc: q.Get("desc") == "1", Offset: off, Limit: lim, Find: q.Get("find"), NewPaths: a.NewPaths(q.Get("medium"))})
		if err != nil {
			if errors.Is(err, files.ErrOutside) {
				fail(w, 403, err.Error())
			} else if errors.Is(err, os.ErrNotExist) {
				fail(w, 404, "This folder is no longer there")
			} else {
				fail(w, 404, err.Error())
			}
			return
		}
		if q.Get("opened") == "1" { // the page Files shows it, not a choice of where to copy to
			a.OpenedFolder(q.Get("medium"), q.Get("path"))
		}
		ok(w, l)
	})
	m.HandleFunc("/api/v1/files/size", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if id := q.Get("task"); id != "" {
			t, found := a.Tasks.Get(id)
			if !found {
				fail(w, 404, "unknown task")
				return
			}
			ok(w, t)
			return
		}
		t, err := a.StartSize(q.Get("medium"), q.Get("path"), q.Get("refresh") == "1")
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, t)
	})
	m.HandleFunc("/api/v1/files/op", s.post(func(w http.ResponseWriter, r *http.Request) {
		var op app.FileOp
		if decode(r, &op) != nil {
			fail(w, 400, "bad request")
			return
		}
		t, err := a.DoFileOp(op)
		if err != nil {
			code := 400
			if errors.Is(err, app.ErrBusy) {
				code = 409
			} else if errors.Is(err, files.ErrOutside) {
				code = 403
			}
			fail(w, code, err.Error())
			return
		}
		ok(w, t)
	}))
	m.HandleFunc("/api/v1/thumb", s.thumb)
	m.HandleFunc("/api/v1/play", s.play)
	m.HandleFunc("/api/v1/file", s.file)
	m.HandleFunc("/api/v1/tasks/stop", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID string }
		if decode(r, &b) != nil || !a.Tasks.Stop(b.ID) {
			fail(w, 409, "this cannot be stopped")
			return
		}
		ok(w, nil)
	}))
	m.HandleFunc("/api/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("id"); id != "" {
			t, found := a.Tasks.Get(id)
			if !found {
				fail(w, 404, "unknown task")
				return
			}
			ok(w, t)
			return
		}
		ok(w, a.Tasks.Running())
	})

	// ----- settings and system -----
	m.HandleFunc("/api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var patch map[string]json.RawMessage
			if decode(r, &patch) != nil {
				fail(w, 400, "bad request")
				return
			}
			err := a.Settings.Update(func(cur *settings.Settings) {
				b, _ := json.Marshal(cur)
				merged := map[string]json.RawMessage{}
				json.Unmarshal(b, &merged)
				for k, v := range patch {
					merged[k] = v
				}
				b, _ = json.Marshal(merged)
				json.Unmarshal(b, cur)
			})
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			if v, has := patch["brightness"]; has {
				var p int
				if json.Unmarshal(v, &p) == nil {
					a.PowerSys.SetBrightness(p)
				}
			}
		}
		ok(w, a.Settings.Get())
	})
	m.HandleFunc("/api/v1/credentials", s.credentials)
	// the record of this box: ID, serial number, warranty; changed on its own screen only
	m.HandleFunc("/api/v1/device", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b struct {
				Serial       string `json:"serial"`
				Warranty     string `json:"warranty_until"`
				Subscription string `json:"subscription"`
			}
			if !isLocal(r) {
				fail(w, 403, "only on the box's own screen")
				return
			}
			if decode(r, &b) != nil {
				fail(w, 400, "bad request")
				return
			}
			if err := a.SetDevice(b.Serial, b.Warranty, b.Subscription); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		ok(w, map[string]any{"device": a.Device(), "version": a.Cfg.Version})
	})
	// cameras that send photos over Wi-Fi
	m.HandleFunc("/api/v1/camera", func(w http.ResponseWriter, r *http.Request) { ok(w, a.Camera()) })
	// OneDrive, Google Drive, Dropbox: GET the page, POST {do: ...}
	m.HandleFunc("/api/v1/cloud", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b struct {
				Do, Service, ID, Secret, Code, What, Medium, Path string
				On                                                *bool
				Job                                               int
			}
			if decode(r, &b) != nil {
				fail(w, 400, "bad request")
				return
			}
			var err error
			switch b.Do {
			case "app":
				err = a.Cloud.SetApp(b.Service, b.ID, b.Secret)
			case "begin":
				err = a.Cloud.Begin(r.Context(), b.Service)
			case "code":
				err = a.Cloud.Finish(r.Context(), b.Service, b.Code)
			case "out":
				err = a.Cloud.SignOut(b.Service)
			case "set":
				err = a.Cloud.Set(b.Service, b.On, b.What)
			case "send":
				if _, err = a.FilePath(b.Medium, b.Path); err == nil {
					err = a.Cloud.Add(b.Service, b.Medium, b.Path)
				}
			case "retry":
				a.Cloud.Retry(b.Job)
			case "remove":
				a.Cloud.Remove(b.Job)
			default:
				err = errors.New("unknown")
			}
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		ok(w, a.Cloud.Doc())
	})
	m.HandleFunc("/api/v1/system", func(w http.ResponseWriter, r *http.Request) { ok(w, s.system()) })
	m.HandleFunc("/api/v1/log", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.Log.Clear()
		}
		ok(w, a.Log.Lines(300))
	})
	m.HandleFunc("/api/v1/power", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Action string }
		if decode(r, &b) != nil {
			fail(w, 400, "bad request")
			return
		}
		if err := a.PowerAction(b.Action); err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, nil)
	}))
	// the kiosk reports touches: the first one only wakes a sleeping screen
	m.HandleFunc("/api/v1/screen/touch", s.post(func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			fail(w, 403, "only the box's own screen")
			return
		}
		ok(w, map[string]any{"swallow": a.Touched()})
	}))
	m.HandleFunc("/api/v1/clock", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Unix     int64
			Timezone string
		}
		if decode(r, &b) != nil {
			fail(w, 400, "bad request")
			return
		}
		var t time.Time
		if b.Unix > 0 {
			t = time.Unix(b.Unix, 0)
		}
		if err := a.SetClock(t, b.Timezone); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, a.ClockStatus())
	}))

	// ----- wifi -----
	m.HandleFunc("/api/v1/wifi", s.wifiList)
	m.HandleFunc("/api/v1/wifi/connect", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ SSID, PSK string }
		if decode(r, &b) != nil || a.Wifi == nil {
			fail(w, 400, "Wi-Fi is not available")
			return
		}
		if err := a.JoinWifi(b.SSID, b.PSK); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, nil)
	}))
	m.HandleFunc("/api/v1/wifi/on", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ On bool }
		if decode(r, &b) != nil || a.Wifi == nil {
			fail(w, 400, "Wi-Fi is not available")
			return
		}
		a.SetWifi(b.On)
		ok(w, a.WifiNow())
	}))
	m.HandleFunc("/api/v1/wifi/forget", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID int }
		if decode(r, &b) != nil || a.Wifi == nil {
			fail(w, 400, "Wi-Fi is not available")
			return
		}
		if err := a.Wifi.Forget(b.ID); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, nil)
	}))

	// ----- update -----
	m.HandleFunc("/api/v1/update", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		if a.Cfg.ManifestURL == "" {
			ok(w, update.Status{Installed: a.Cfg.Version, Error: "no update server configured", WhatsNew: update.WhatsNew(update.ParseChangelog(strings.NewReader(changelog.Text)), "", 6)})
			return
		}
		ok(w, a.Updater.Check(ctx))
	})
	// the message after the restart: what is new since the version before
	m.HandleFunc("/api/v1/update/news", func(w http.ResponseWriter, r *http.Request) {
		ok(w, update.WhatsNew(update.ParseChangelog(strings.NewReader(changelog.Text)), a.Status().Update.Other, 8))
	})
	m.HandleFunc("/api/v1/update/seen", s.post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ OK bool }
		_ = decode(r, &b)
		a.UpdateSeen(b.OK && isLocal(r))
		ok(w, nil)
	}))
	m.HandleFunc("/api/v1/update/install", s.post(func(w http.ResponseWriter, r *http.Request) {
		if a.BackupRunning() {
			fail(w, 409, "a backup is running")
			return
		}
		if a.UpdatePending() {
			fail(w, 409, "the update is installed already, restart the box to use it")
			return
		}
		t, _ := a.Tasks.Get(a.StartUpdate(context.Background()).ID)
		ok(w, t)
	}))

	// ----- app compatibility -----
	m.HandleFunc("/touch-api.php", s.compat)
	m.HandleFunc("/touch.php", func(w http.ResponseWriter, r *http.Request) { serveIndex(w, false, false) })

	// ----- UI -----
	ui, _ := fs.Sub(uiFS, "ui")
	fsrv := http.FileServer(http.FS(ui))
	var firstPage sync.Once
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			// boot time measurement: seconds from kernel start to the first page request of the screen
			firstPage.Do(func() {
				a.Log.Printf("boot: first page requested %.1f s after the kernel started", a.Sys.Uptime().Seconds())
			})
			q := r.URL.Query()
			serveIndex(w, isLocal(r) && (a.Cfg.RealPower && !a.ScreenIsUp() || q.Get("intro") == "1"), a.Settings.Get().Logo == "yws")
			return
		}
		fsrv.ServeHTTP(w, r)
	})
}

// serveIndex sends the page. The first time after the start, on the box's own screen, it begins with the start picture that is
// on the screen already, which then opens into Home.
func serveIndex(w http.ResponseWriter, intro, logo bool) {
	b, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		http.Error(w, "no ui", 500)
		return
	}
	if intro {
		mark := "" // the picture is part of the page: with a second request there would be a dark moment before the logo
		if png, err := uiFS.ReadFile("ui/yws-sage.png"); logo && err == nil {
			mark = `<i class="ilogo"><img alt="" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(png) + `"></i>`
		}
		in := `<div id="intro"><i class="ibg"></i>` + mark + `<i class="ibar"><i></i></i></div>`
		b = bytes.Replace(b, []byte(`<div id="layer">`), []byte(in+"\n"+`<div id="layer">`), 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}

func (s *Server) thumb(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := s.A.FilePath(q.Get("medium"), q.Get("path"))
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	edge, _ := strconv.Atoi(q.Get("edge"))
	if edge < 64 || edge > 2000 {
		edge = 480
	}
	b, err := s.A.Thumbs.Thumb(r.Context(), p, edge)
	switch {
	case err == nil:
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(b)
	case errors.Is(err, thumbs.ErrBusy):
		// not a failure: the viewer asks again a moment later
		w.Header().Set("Retry-After", "2")
		fail(w, 503, "busy")
	case errors.Is(err, thumbs.ErrNoPreview), errors.Is(err, thumbs.ErrUnsupported):
		fail(w, 404, "no preview")
	case errors.Is(err, thumbs.ErrTimeout):
		fail(w, 504, "the preview took too long")
	default:
		fail(w, 500, err.Error())
	}
}

// play sends a video as single pictures (see thumbs.Play); with info=1 only its length and format.
func (s *Server) play(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := s.A.FilePath(q.Get("medium"), q.Get("path"))
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	if q.Get("info") == "1" {
		v, err := s.A.Thumbs.Info(r.Context(), p)
		if err != nil {
			fail(w, 415, "this video cannot be played")
			return
		}
		ok(w, v)
		return
	}
	from, _ := strconv.ParseFloat(q.Get("from"), 64)
	if !(from >= 0 && from < 1e6) {
		from = 0
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	fw := &flushWriter{w: w}
	if err := s.A.Thumbs.Play(r.Context(), p, from, 800, fw); err != nil && r.Context().Err() == nil && !errors.Is(err, context.Canceled) {
		s.A.Log.Printf("video: %v", err)
		if !fw.wrote {
			fail(w, 415, "this video cannot be played")
		}
	}
}

type flushWriter struct {
	w     http.ResponseWriter
	wrote bool
}

func (f *flushWriter) Write(b []byte) (int, error) {
	f.wrote = true
	n, err := f.w.Write(b)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := s.A.FilePath(q.Get("medium"), q.Get("path"))
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	f, err := os.Open(p)
	if err != nil {
		fail(w, 404, "no such file")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		fail(w, 404, "no such file")
		return
	}
	if q.Get("dl") == "1" {
		name := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(st.Name())
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f) // handles Range: videos seek
}

func (s *Server) wifiList(w http.ResponseWriter, r *http.Request) {
	a := s.A
	if a.Wifi == nil {
		ok(w, map[string]any{"available": false})
		return
	}
	saved, _ := a.Wifi.Saved()
	cur, ip := a.Wifi.Status()
	seen := a.Wifi.Seen()
	if r.URL.Query().Get("scan") == "1" && !s.inHotspot() && !a.WifiNow().Off && a.WifiNow().Joining == "" {
		if ns, err := a.Wifi.Scan(); err == nil {
			seen = ns
		}
	}
	ok(w, map[string]any{"available": true, "connected": cur, "ip": ip, "off": a.WifiNow().Off, "cable": a.WifiNow().Cable, "hotspot": s.inHotspot(), "hotspot_enabled": a.Settings.Get().HotspotFallback,
		"networks": wifi.Merge(seen, saved, cur), "saved": saved})
}

func (s *Server) inHotspot() bool { return s.A.Hotspot() }

func (s *Server) system() map[string]any {
	a := s.A
	tot, avail := a.Sys.Memory()
	un, since := a.Sys.UnderVoltage()
	return map[string]any{"version": a.Cfg.Version, "hostname": a.Identity.Hostname, "uptime": int(a.Sys.Uptime().Seconds()), "mem_total": tot, "mem_avail": avail,
		"under_voltage_now": un, "under_voltage_since_boot": since, "addresses": app.Addresses(), "clock": a.ClockStatus(), "login_hint": "The password is shown on the box's own screen."}
}

// Credentials is only served to the box's own screen: the transfer login and the phone password.
func (s *Server) credentials(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		fail(w, 403, "only on the box's own screen")
		return
	}
	if r.Method == http.MethodPost {
		var l identity.Logins
		if decode(r, &l) != nil {
			fail(w, 400, "bad request")
			return
		}
		if err := s.A.SetLogins(l); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	id := s.A.Logins()
	ok(w, map[string]any{"password": id.Password, "smb_user": id.SMBUser, "smb_password": id.SMBPassword, "hotspot_ssid": id.HotspotSSID, "hotspot_psk": id.HotspotPSK})
}
