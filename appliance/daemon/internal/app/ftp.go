package app

import (
	"crypto/subtle"
	"fmt"
	"net"
	"strings"
	"sync"

	"bbxd/internal/ftpd"
	"bbxd/internal/media"
	"bbxd/internal/settings"
)

// ftpState starts and stops the FTP server when the setting changes. It is off by default.
type ftpState struct {
	a    *App
	mu   sync.Mutex
	srv  *ftpd.Server
	port int
	err  string
}

func newFTPState(a *App) *ftpState { return &ftpState{a: a} }

// FTPStatus tells the UI whether the server runs and where.
type FTPStatus struct {
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	Error   string `json:"error,omitempty"`
}

func (f *ftpState) status() FTPStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return FTPStatus{Running: f.srv != nil, Port: f.port, Error: f.err}
}

func (f *ftpState) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopLocked()
}

func (f *ftpState) stopLocked() {
	if f.srv != nil {
		f.srv.Close()
		f.srv, f.port = nil, 0
		f.a.Log.Printf("FTP server stopped")
	}
}

func (f *ftpState) apply(s settings.Settings) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = ""
	if f.srv != nil && (!s.FTPEnabled && !s.CameraFTP || f.port != s.FTPPort) {
		f.stopLocked()
	}
	if !s.FTPEnabled && !s.CameraFTP || f.srv != nil {
		return
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", s.FTPPort))
	if err != nil {
		f.err = err.Error()
		f.a.Log.Printf("FTP server could not start: %v", err)
		return
	}
	srv := ftpd.New(ftpd.Config{Mounts: f.a.ftpMounts, Inbox: f.a.cameraInbox, Auth: f.a.ftpAuth, MaxConns: 24})
	f.srv, f.port = srv, s.FTPPort
	go srv.Serve(ln)
	f.a.Log.Printf("FTP server listening on port %d", s.FTPPort)
}

// ftpAuth: the same user and password as the file transfer share (shown on the box's own screen).
func (a *App) ftpAuth(user, pass string) bool {
	set := a.Settings.Get()
	if _, ok := cameraName(user); ok {
		p := a.cameraPass()
		return set.CameraFTP && p != "" && subtle.ConstantTimeCompare([]byte(pass), []byte(p)) == 1
	}
	if !set.FTPEnabled {
		return false
	}
	id := a.Logins()
	u := subtle.ConstantTimeCompare([]byte(user), []byte(id.SMBUser))
	p := subtle.ConstantTimeCompare([]byte(pass), []byte(id.SMBPassword))
	return u&p == 1
}

// ftpMounts lists the connected drives by name. Cards (and anything mounted read-only) cannot be changed.
func (a *App) ftpMounts() []ftpd.Mount {
	var out []ftpd.Mount
	seen := map[string]bool{}
	for _, d := range a.Media.Devices() {
		if d.Mount == "" {
			continue
		}
		name := strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r < 32 {
				return '_'
			}
			return r
		}, strings.TrimSpace(d.Label))
		if name == "" || name == "." || name == ".." {
			name = d.ID
		}
		for base, n := name, 2; seen[name]; n++ {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		seen[name] = true
		out = append(out, ftpd.Mount{Name: name, Path: d.Mount, RO: d.Kind == media.KindCard || d.ReadOnly})
	}
	return out
}
