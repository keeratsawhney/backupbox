package app

import (
	"bbxd/internal/sysinfo"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"bbxd/internal/backup"
	"bbxd/internal/battery"
	"bbxd/internal/clock"
	"bbxd/internal/files"
	"bbxd/internal/media"
	"bbxd/internal/power"
	"bbxd/internal/settings"
	"bbxd/internal/transfer"
)

// Storage describes a drive for the strip on the home screen.
type Storage struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Kind      string               `json:"kind"`
	FSType    string               `json:"fstype"`
	Total     int64                `json:"total"`
	Free      int64                `json:"free"`
	Used      int64                `json:"used"`
	Mounted   bool                 `json:"mounted"`
	ReadOnly  bool                 `json:"read_only"`
	CardsLeft *int                 `json:"cards_left,omitempty"`
	Health    *sysinfo.DriveHealth `json:"health,omitempty"`

	Known   *KnownCard `json:"known,omitempty"`
	Preview *Preview   `json:"preview,omitempty"`
}

// StatusDoc is everything the home screen and the top bar need.
type StatusDoc struct {
	Running    bool            `json:"running"`
	Job        *JobView        `json:"job"`
	Backup     *Storage        `json:"backup_drive"`
	Mirror     *Storage        `json:"mirror_drive"`
	Cards      []Storage       `json:"cards"`
	Drives     []Storage       `json:"drives"`
	LastBackup *LastBackup     `json:"last_backup"`
	LastProj   any             `json:"last_project"`
	Transfer   *transfer.Info  `json:"transfer"`
	Wifi       WifiNote        `json:"wifi"`
	Bluetooth  *BTNote         `json:"bluetooth,omitempty"`
	FTP        FTPStatus       `json:"ftp"`
	Cloud      *CloudBrief     `json:"cloud,omitempty"`
	Camera     CameraNote      `json:"camera"`
	Update     UpdateNote      `json:"update"`
	Battery    *battery.Status `json:"battery"`
	Temp       *float64        `json:"temp"`
	Fan        sysinfo.Fan     `json:"fan"`
	UnderVolt  bool            `json:"under_voltage"`
	Power      power.State     `json:"power"`
	Clock      clock.Status    `json:"clock"`
	Tasks      []Task          `json:"tasks"`
	Version    string          `json:"version"`
	Hostname   string          `json:"hostname"`
	IPs        []string        `json:"ips"`
	Uptime     int             `json:"uptime"`
	Pairing    string          `json:"pairing,omitempty"`
	Mirrorable bool            `json:"mirror_ready"`
	Brightness *int            `json:"brightness"`
	Time       int64           `json:"time"`
}

func (a *App) storage(d media.Device) Storage {
	s := Storage{ID: d.ID, Name: d.Label, Kind: string(d.Kind), FSType: d.FSType, Mounted: d.Mount != "", ReadOnly: d.ReadOnly, Total: d.Size}
	if s.Name == "" {
		s.Name = d.Model
	}
	if s.Name == "" {
		s.Name = d.Dev
	}
	a.mu.Lock()
	if h, ok := a.health[d.ID]; ok {
		s.Health = &h
	}
	a.mu.Unlock()
	if d.Mount != "" {
		if tot, free, err := backup.DiskUsage(d.Mount); err == nil {
			s.Total, s.Free, s.Used = tot, free, tot-free
		}
	}
	return s
}

// Status builds the document.
func (a *App) Status() StatusDoc {
	now := a.Now()
	doc := StatusDoc{Running: a.BackupRunning(), Job: a.Job(), LastBackup: a.recentBackup(now), Power: a.Power.State(now), Version: a.Cfg.Version, Hostname: a.Identity.Hostname, Time: now.Unix(), Cards: []Storage{}, Drives: []Storage{}}
	doc.Clock = a.ClockStatus()
	doc.IPs = Addresses()
	doc.Uptime = int(a.Sys.Uptime().Seconds())
	if doc.Uptime == 0 {
		doc.Uptime = int(now.Sub(a.Cfg.BootTime).Seconds())
	}
	set := a.Settings.Get()
	doc.LastProj = set.LastProject
	for _, d := range a.Media.Devices() {
		s := a.storage(d)
		switch d.Kind {
		case media.KindBackup:
			if doc.Backup == nil && (a.Settings.Get().BackupDrive == "" || a.Settings.Get().BackupDrive == d.ID) {
				if n := a.History.CardsLeft(s.Free); n >= 0 {
					s.CardsLeft = &n
				}
				doc.Backup = &s
				continue
			}
			doc.Drives = append(doc.Drives, s)
		case media.KindCard:
			if d.Mount != "" {
				kc, _, _ := a.Known(d)
				kc.Unfinished = a.unfinished(kc.ID)
				s.Known = &kc
				s.Preview = a.Preview(d.ID)
			}
			doc.Cards = append(doc.Cards, s)
		default:
			if set.MirrorDrive == d.ID {
				doc.Mirror = &s
			}
			doc.Drives = append(doc.Drives, s)
		}
	}
	_, doc.Mirrorable = a.MirrorDevice()
	a.mu.Lock()
	ti := a.transferNow
	b := a.batStatus
	a.mu.Unlock()
	ti.SetShare(a.Identity.Hostname+".local", a.cableAddr(), a.Logins().SMBUser)
	if ti.Link {
		doc.Transfer = &ti
	}
	doc.Battery = b
	if t, ok := a.Sys.CPUTemp(); ok {
		doc.Temp = &t
	}
	doc.Fan = a.Sys.Fan()
	doc.UnderVolt, _ = a.Sys.UnderVoltage()
	doc.Wifi = a.WifiNow()
	if a.Bluetooth != nil {
		on, n := a.Bluetooth()
		doc.Bluetooth = &BTNote{On: on, Phones: n}
	}
	doc.Tasks = a.Tasks.Running()
	doc.FTP = a.FTP.status()
	doc.Cloud = a.Cloud.brief()
	c := a.Camera()
	doc.Camera = CameraNote{On: c.On, Received: c.Today, Cloud: a.Cloud.active()}
	doc.Update = a.updateNote()
	if a.PowerSys.BrightnessAvailable() {
		p := a.PowerSys.Brightness()
		doc.Brightness = &p
	}
	if code, end := a.pairingCode(); code != "" && now.Before(end) {
		doc.Pairing = code
	}
	return doc
}

// recentBackup returns the last backup for a day (the home screen row).
func (a *App) recentBackup(now time.Time) *LastBackup {
	lb := a.LastBackup()
	if lb == nil || now.Sub(time.Unix(lb.Time, 0)) > 24*time.Hour {
		return nil
	}
	return lb
}

func (a *App) pairingCode() (string, time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pairing, a.pairingEnd
}

// CameraNote is the camera method on the Backup page.
type CameraNote struct {
	On       bool `json:"on"`
	Received int  `json:"received"`
	Cloud    bool `json:"cloud"` // a cloud is signed in and gets the backups
}

// BTNote is the Bluetooth in the top bar.
type BTNote struct {
	On     bool `json:"on"`
	Phones int  `json:"phones"`
}

// ShowPairing shows the Bluetooth pairing code in the top bar for one minute.
func (a *App) ShowPairing(code string) {
	a.mu.Lock()
	a.pairing, a.pairingEnd = code, a.Now().Add(time.Minute)
	a.mu.Unlock()
	a.Hub.Publish("status", nil)
}

// ---------- files ----------

// Root returns the mount point of a medium (a drive's ID).
func (a *App) Root(medium string) (string, error) {
	d, ok := a.Media.Get(medium)
	if !ok || d.Mount == "" {
		return "", errors.New("this drive is not connected")
	}
	return d.Mount, nil
}

// NewPaths is what the last backup or the last copy made, whichever is newer, if it is on this medium.
func (a *App) NewPaths(medium string) []string {
	lb := a.LastBackup()
	if c := a.Settings.Get().LastCopy; len(c.Paths) > 0 && (lb == nil || c.Time >= lb.Time) {
		if c.Medium == medium {
			return c.Paths
		}
		return nil
	}
	if d, ok := a.Media.BackupDrive(); ok && d.ID == medium && lb != nil {
		return []string{lb.Folder}
	}
	return nil
}

// rememberCopy keeps what a finished copy made. Hundreds of single files count as their folder.
func (a *App) rememberCopy(op FileOp) {
	var made []string
	for _, p := range op.Paths {
		made = append(made, strings.Trim(path.Join(op.DestP, path.Base(p)), "/"))
	}
	if len(made) > 50 && strings.Trim(op.DestP, "/") != "" {
		made = []string{strings.Trim(op.DestP, "/")}
	}
	_ = a.Settings.Update(func(s *settings.Settings) {
		s.LastCopy.Medium, s.LastCopy.Paths, s.LastCopy.Time = op.Dest, made, a.Now().Unix()
	})
}

// StartSize counts a folder in the background; the UI polls the task.
func (a *App) StartSize(medium, rel string, refresh bool) (*Task, error) {
	root, err := a.Root(medium)
	if err != nil {
		return nil, err
	}
	abs, err := files.Jail(root, rel)
	if err != nil {
		return nil, err
	}
	return a.Tasks.Start("size", "Folder size", false, func(t *Task, upd func(int64, int64)) (any, error) {
		return a.Sizer.Size(context.Background(), abs, refresh), nil
	}), nil
}

// FileOp is a request of the selection menu.
type FileOp struct {
	Op     string   `json:"op"` // mkdir, rename, delete, copy
	Medium string   `json:"medium"`
	Path   string   `json:"path"` // folder (mkdir) or item (rename)
	Paths  []string `json:"paths"`
	Name   string   `json:"name"`
	Dest   string   `json:"dest_medium"`
	DestP  string   `json:"dest_path"`
}

// DoFileOp runs a file operation. mkdir and rename are immediate; delete and copy are tasks.
func (a *App) DoFileOp(op FileOp) (*Task, error) {
	root, err := a.Root(op.Medium)
	if err != nil {
		return nil, err
	}
	if a.BackupRunning() {
		return nil, ErrBusy
	}
	switch op.Op {
	case "mkdir":
		return nil, files.Mkdir(root, op.Path, op.Name)
	case "rename":
		return nil, files.Rename(root, op.Path, op.Name)
	case "delete":
		if len(op.Paths) == 0 {
			return nil, errors.New("nothing selected")
		}
		return a.Tasks.Start("delete", fmt.Sprintf("Deleting %d item(s)", len(op.Paths)), true, func(t *Task, upd func(int64, int64)) (any, error) {
			res, err := files.Delete(context.Background(), root, op.Paths, func(d, tot int) { upd(int64(d), int64(tot)) })
			a.Log.Printf("deleted %d files (%d MB)", res.Deleted, res.Bytes>>20)
			return res, err
		}), nil
	case "copy":
		dest, err := a.Root(op.Dest)
		if err != nil {
			return nil, err
		}
		if len(op.Paths) == 0 {
			return nil, errors.New("nothing selected")
		}
		return a.Tasks.StartCopy("copy", fmt.Sprintf("Copying %d item(s)", len(op.Paths)), func(ctx context.Context, progress func(backup.Progress)) (any, error) {
			a.Log.Printf("copying %d item(s) to %s", len(op.Paths), filepath.Join(op.Dest, op.DestP))
			res, err := files.Copy(ctx, root, op.Paths, dest, op.DestP, progress)
			if err == nil && !res.Complete {
				err = errors.New("not every file could be verified on the destination")
			}
			if res != nil {
				// the free space of the destination is part of the answer
				for _, r := range res.Reports {
					r.Missing = append([]string{}, r.Missing...)
				}
			}
			if err != nil {
				a.Log.Printf("copy: %v", err)
			} else {
				a.Log.Printf("copy finished, every file checked")
				a.rememberCopy(op)
			}
			return res, err
		}), nil
	}
	return nil, errors.New("unknown operation")
}

// FilePath resolves a file below a medium for serving.
func (a *App) FilePath(medium, rel string) (string, error) {
	root, err := a.Root(medium)
	if err != nil {
		return "", err
	}
	return files.Jail(root, rel)
}

// Eject unmounts a drive so it can be unplugged.
func (a *App) Eject(id string) error {
	if a.BackupRunning() || a.Tasks.Busy() {
		return ErrBusy
	}
	a.Cloud.Hold(5 * time.Second)
	return a.Media.Eject(id)
}

// RelPath is for display: path relative to a medium.
func RelPath(root, abs string) string {
	r, err := filepath.Rel(root, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(r)
}

func firstAddr() string { return localAddr() }

// cableAddr is the address on the Ethernet cable once transfer mode is up, else any address of the box.
func (a *App) cableAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.xferAddr != "" {
		return a.xferAddr
	}
	return firstAddr()
}
