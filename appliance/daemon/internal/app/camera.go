package app

import (
	"crypto/rand"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"bbxd/internal/ftpd"
	"bbxd/internal/media"
)

// Cameras send their photos over Wi-Fi with FTP. They have a login of their own that opens one folder on the backup
// drive, Camera/<day>, where they can only add.

const cameraUser = "camera"

var cameraRe = regexp.MustCompile(`^camera(?:([0-9]{1,3})|[-_ ]([a-z0-9][a-z0-9-]{0,19}))?$`)

// cameraName: every camera can have a folder of its own. It logs in as "camera2" or "camera-a7m4" with the same password
// and its photos go to Camera/<day>/camera2 or Camera/<day>/a7m4; plain "camera" goes to Camera/<day>.
func cameraName(user string) (folder string, ok bool) {
	m := cameraRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(user)))
	if m == nil {
		return "", false
	}
	if m[1] != "" {
		return "camera" + m[1], true
	}
	return m[2], true
}

type cameraState struct {
	mu   sync.Mutex
	pass string
	last time.Time
	n    int
	file string
}

// CameraDoc is what has to be typed into the camera, and what came in.
type CameraDoc struct {
	On    bool   `json:"on"`
	User  string `json:"user"`
	Pass  string `json:"password"`
	Port  int    `json:"port"`
	Drive bool   `json:"drive"`
	Today int    `json:"received"` // since the box was switched on
	Last  int64  `json:"last,omitempty"`
	File  string `json:"file,omitempty"`
}

// cameraPass is made once. Digits only: a camera's keyboard is no fun.
func (a *App) cameraPass() string {
	a.camera.mu.Lock()
	defer a.camera.mu.Unlock()
	if a.camera.pass != "" {
		return a.camera.pass
	}
	p := filepath.Join(a.Cfg.DataDir, "identity", "camera-password")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 8 {
		a.camera.pass = strings.TrimSpace(string(b))
		return a.camera.pass
	}
	s := ""
	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return ""
		}
		s += n.String()
	}
	if err := os.WriteFile(p, []byte(s+"\n"), 0o600); err != nil {
		a.Log.Printf("camera password: %v", err)
	}
	a.camera.pass = s
	return s
}

// Camera is for the page.
func (a *App) Camera() CameraDoc {
	set := a.Settings.Get()
	d := CameraDoc{On: set.CameraFTP, User: cameraUser, Pass: a.cameraPass(), Port: set.FTPPort}
	_, d.Drive = a.backupDevice()
	a.camera.mu.Lock()
	defer a.camera.mu.Unlock()
	d.Today, d.File = a.camera.n, a.camera.file
	if !a.camera.last.IsZero() {
		d.Last = a.camera.last.Unix()
	}
	return d
}

func (a *App) backupDevice() (media.Device, bool) {
	want := a.Settings.Get().BackupDrive
	for _, d := range a.Media.Devices() {
		if d.Kind == media.KindBackup && d.Mount != "" && !d.ReadOnly && (want == "" || want == d.ID) {
			return d, true
		}
	}
	return media.Device{}, false
}

func (a *App) cameraInbox(user string) *ftpd.Inbox {
	name, ok := cameraName(user)
	if !ok {
		return nil
	}
	folder := func() string { return filepath.Join("Camera", a.localNow().Format("2006-01-02"), name) }
	return &ftpd.Inbox{Dir: func() (string, error) {
		d, ok := a.backupDevice()
		if !ok || a.leaving.Load() {
			return "", errors.New("no backup drive is connected")
		}
		p := filepath.Join(d.Mount, folder())
		return p, os.MkdirAll(p, 0o755)
	}, Took: func(p string) {
		a.camera.mu.Lock()
		a.camera.last, a.camera.file = a.Now(), filepath.Base(p)
		a.camera.n++
		first := a.camera.n == 1
		a.camera.mu.Unlock()
		if first {
			a.Log.Printf("a camera sends photos: %s", filepath.Base(p))
		}
		a.Hub.Publish("camera", nil)
		if d, ok := a.backupDevice(); ok {
			if r, err := filepath.Rel(d.Mount, p); err == nil { // Camera/<day>
				a.markNew(d.ID, filepath.Dir(r))
				if l := strings.Split(filepath.ToSlash(r), "/"); len(l) > 2 {
					a.cloudBackup(d, l[0]+"/"+l[1])
				}
			}
		}
	}}
}

// cameraActive: photos came in during the last ten minutes, so the box must not switch itself off.
func (a *App) cameraActive(now time.Time) bool {
	a.camera.mu.Lock()
	defer a.camera.mu.Unlock()
	return !a.camera.last.IsZero() && now.Sub(a.camera.last) < 10*time.Minute
}

// localNow is the time on the clock of the box.
func (a *App) localNow() time.Time {
	if l, err := time.LoadLocation(a.Settings.Get().Timezone); err == nil {
		return a.Now().In(l)
	}
	return a.Now()
}
