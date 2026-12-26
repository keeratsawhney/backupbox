package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bbxd/internal/backup"
	"bbxd/internal/media"
	"bbxd/internal/projects"
)

// The backup method "Any USB": everything on a stick, drive or card goes to USB/<day>/<its name> on the backup drive or on
// another drive. Nothing is asked and nothing is written to the source. The same source again copies only what is new; a
// copy that was cut short goes on in its folder.

// USBCopy is one folder that was made from a source.
type USBCopy struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Folder string `json:"folder"`
	Done   bool   `json:"done"`
}

func (a *App) usbFile() string { return filepath.Join(a.Cfg.DataDir, "usb-copies.json") }

func (a *App) usbCopies() (l []USBCopy) {
	if b, err := os.ReadFile(a.usbFile()); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	return l
}

// noteUSB puts the copy at the end of the list, the newest last.
func (a *App) noteUSB(c USBCopy) {
	a.usbMu.Lock()
	defer a.usbMu.Unlock()
	var l []USBCopy
	for _, x := range a.usbCopies() {
		if x.Source != c.Source || x.Target != c.Target || x.Folder != c.Folder {
			l = append(l, x)
		}
	}
	if l = append(l, c); len(l) > 500 {
		l = l[len(l)-500:]
	}
	b, _ := json.Marshal(l)
	tmp := a.usbFile() + ".new"
	err := os.WriteFile(tmp, b, 0o600)
	if err == nil {
		err = os.Rename(tmp, a.usbFile())
	}
	if err != nil {
		a.Log.Printf("could not remember the USB copy: %v", err)
	}
}

func usbKey(d media.Device) string {
	if d.UUID != "" {
		return fmt.Sprintf("%s-%d", d.UUID, d.Size) // the number of a FAT stick is short: its size makes it safer
	}
	return fmt.Sprintf("%s-%s-%d", d.Label, d.Model, d.Size)
}

func driveName(d media.Device) string {
	if n := strings.TrimSpace(d.Label); n != "" {
		return n
	}
	return strings.TrimSpace(d.Model)
}

// USBRequest says what is copied where. Without a target it is the backup drive.
type USBRequest struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type usbPlan struct {
	src, dst media.Device
	folder   string
	earlier  []string
	own      bool // the target is the backup drive
}

func (a *App) planUSB(req USBRequest) (p usbPlan, err error) {
	bd, ok := a.Media.BackupDrive()
	if req.Target == "" {
		if !ok {
			return p, errors.New("the backup drive is not connected")
		}
		req.Target = bd.ID
	}
	src, ok1 := a.Media.Get(req.Source)
	if !ok1 || src.Mount == "" || src.Kind == media.KindBackup {
		return p, errors.New("this USB drive is not connected")
	}
	dst, ok2 := a.Media.Get(req.Target)
	switch {
	case !ok2 || dst.Mount == "":
		return p, errors.New("the target drive is not connected")
	case dst.ID == src.ID:
		return p, errors.New("source and target are the same drive")
	case dst.Kind == media.KindCard || dst.ReadOnly:
		return p, errors.New("nothing can be written to this target")
	}
	p = usbPlan{src: src, dst: dst, own: ok && dst.ID == bd.ID}
	name := projects.Clean(driveName(src))
	if name == "" || name == ".." {
		name = "USB drive"
	}
	day := a.localNow().Format("2006-01-02")
	if a.Cfg.RealPower && a.ClockStatus().Suspect {
		day = "No date" // better than a wrong one
	}
	base := "USB/" + day + "/" + name
	taken := map[string]bool{} // folders on this target that belong to another stick
	last := USBCopy{Done: true}
	for _, c := range a.usbCopies() {
		if c.Target != dst.ID {
			continue
		}
		if c.Source != usbKey(src) {
			taken[strings.ToLower(c.Folder)] = true
			continue
		}
		if st, err := os.Stat(filepath.Join(dst.Mount, filepath.FromSlash(c.Folder))); err == nil && st.IsDir() {
			last = c
			p.earlier = append(p.earlier, c.Folder)
		}
	}
	ours := func(f string) bool {
		for _, x := range p.earlier {
			if x == f {
				return true
			}
		}
		return false
	}
	if p.folder = last.Folder; last.Done {
		p.folder = base
		for i := 2; !ours(p.folder); i++ {
			if _, err := os.Lstat(filepath.Join(dst.Mount, filepath.FromSlash(p.folder))); err != nil && !taken[strings.ToLower(p.folder)] {
				break
			}
			p.folder = fmt.Sprintf("%s %d", base, i)
		}
	}
	var e []string
	for _, x := range p.earlier {
		if x != p.folder {
			e = append(e, filepath.Join(dst.Mount, filepath.FromSlash(x)))
		}
	}
	p.earlier = e
	return p, nil
}

// USBPreview counts what would be copied, without copying anything.
type USBPreview struct {
	Folder   string `json:"folder"`
	Files    int    `json:"files"`
	New      int    `json:"new"`
	NewBytes int64  `json:"new_bytes"`
	Already  int    `json:"already"`
	Fits     bool   `json:"fits"`
}

func (a *App) PreviewUSB(ctx context.Context, req USBRequest) (*USBPreview, error) {
	p, err := a.planUSB(req)
	if err != nil {
		return nil, err
	}
	plan, err := backup.MakePlan(ctx, backup.Options{Src: p.src.Mount, DstRoot: filepath.Join(p.dst.Mount, filepath.FromSlash(p.folder)), Earlier: p.earlier})
	if err != nil {
		return nil, err
	}
	free, err := backup.FreeBytes(p.dst.Mount)
	return &USBPreview{Folder: p.folder, Files: len(plan.Files), New: plan.NewFiles(), NewBytes: plan.TotalBytes, Already: len(plan.Already), Fits: err != nil || free > plan.TotalBytes}, nil
}

// StartUSB copies a whole stick or drive. Like every backup it only starts when somebody asks for it.
func (a *App) StartUSB(req USBRequest) (*Job, error) {
	p, err := a.planUSB(req)
	if err != nil {
		return nil, err
	}
	name := driveName(p.src)
	if name == "" {
		name = "USB"
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{JobView: JobView{ID: fmt.Sprintf("u%d", a.Now().Unix()), Method: "usb", Target: p.dst.ID, TargetName: driveName(p.dst), State: "planning", Card: p.src.ID, CardName: name,
		Folder: p.folder, Started: a.Now().Unix()}, cancel: cancel}
	a.mu.Lock()
	if a.job != nil && a.job.running() || a.Tasks.Busy() {
		a.mu.Unlock()
		cancel()
		return nil, ErrBusy
	}
	a.job = job
	a.mu.Unlock()
	a.Power.Wake(a.Now())
	a.Log.Printf("USB copy of %q to %s on %q started", name, p.folder, driveName(p.dst))
	a.Hub.Publish("job", job.Snapshot())
	go a.runUSB(ctx, job, p, name)
	return job, nil
}

func (a *App) runUSB(ctx context.Context, job *Job, p usbPlan, name string) {
	defer job.cancel()
	set := a.Settings.Get()
	note := USBCopy{Source: usbKey(p.src), Target: p.dst.ID, Folder: p.folder}
	plan, err := backup.MakePlan(ctx, backup.Options{Src: p.src.Mount, DstRoot: filepath.Join(p.dst.Mount, filepath.FromSlash(p.folder)), Earlier: p.earlier, Deep: set.DeepVerify})
	if err != nil {
		a.endJob(job, nil, err)
		return
	}
	job.mu.Lock()
	job.Plan = &PlanInfo{Files: len(plan.Files), New: plan.NewFiles(), NewBytes: plan.TotalBytes, Already: len(plan.Already), Replaces: plan.Replaces}
	for _, f := range plan.Files {
		job.Plan.Bytes += f.Size
	}
	job.State = "copying"
	job.mu.Unlock()
	if plan.NewFiles() > 0 {
		a.noteUSB(note) // from now on a copy that is cut short goes on in this folder
	}
	rep, err := backup.Run(ctx, plan, func(q backup.Progress) { a.setProgress(job, q.Phase, q) })
	if err != nil {
		a.endJob(job, rep, err)
		return
	}
	if note.Done = rep.Complete; plan.NewFiles() > 0 {
		a.noteUSB(note)
	}
	now := a.Now().Unix()
	_ = a.History.Append(backup.Record{Time: now, Card: name, Folder: p.folder, Medium: p.dst.ID, Files: rep.SourceFiles, Bytes: rep.SourceBytes, New: rep.Copied, Already: rep.Already,
		Missing: len(rep.Missing), Complete: rep.Complete, Seconds: int(rep.Finished.Sub(rep.Started).Seconds())}) // not Full: a drive says nothing about how big a card is
	a.Log.Printf("USB copy finished: %d copied, %d already there, %d missing", rep.Copied, rep.Already, len(rep.Missing))
	m, second := a.MirrorDevice()
	second = second && p.own && set.MirrorAuto && rep.Complete && m.ID != p.src.ID
	job.mu.Lock()
	job.Report = rep
	if job.State = "done"; second {
		job.State = "mirror"
	}
	job.mu.Unlock()
	mirrorOK := true
	if p.own {
		lb := &LastBackup{Folder: p.folder, Time: now, Complete: rep.Complete, Files: rep.SourceFiles, Bytes: rep.SourceBytes, New: rep.Copied, Already: rep.Already, Missing: len(rep.Missing), Card: name, Report: rep.ReportFile}
		a.setLastBackup(lb)
		if rep.Complete {
			a.cloudBackup(p.dst, p.folder)
		}
		if second {
			mirrorOK = a.runMirror(ctx, job, p.dst, p.folder, lb)
		}
	} else if rep.Copied > 0 {
		a.rememberCopy(FileOp{Dest: p.dst.ID, DestP: filepath.ToSlash(filepath.Dir(p.folder)), Paths: []string{filepath.Base(p.folder)}})
	}
	a.Hub.Publish("job", job.Snapshot())
	a.Power.BackupFinished(a.Now(), rep.Complete && mirrorOK)
}

// endJob ends a job that did not get to its end: stopped by somebody, or failed. What is copied stays.
func (a *App) endJob(job *Job, rep *backup.Report, err error) {
	job.mu.Lock()
	job.Report = rep
	if errors.Is(err, context.Canceled) {
		job.State = "stopped"
	}
	stopped := job.State == "stopped"
	job.mu.Unlock()
	if !stopped {
		a.failJob(job, err)
		return
	}
	a.Log.Printf("backup stopped; copied files stay, the next run continues")
	a.Hub.Publish("job", job.Snapshot())
	a.Power.BackupFinished(a.Now(), false)
}
