package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbxd/internal/backup"
	"bbxd/internal/cards"
	"bbxd/internal/media"
	"bbxd/internal/projects"
	"bbxd/internal/settings"
)

// JobView is the part of a job that goes to the UI.
type JobView struct {
	ID         string          `json:"id"`
	State      string          `json:"state"` // planning, copying, verifying, mirror, done, failed, stopped
	Card       string          `json:"card"`
	CardName   string          `json:"card_name"`
	Method     string          `json:"method,omitempty"` // "usb": a whole stick or drive, see usb.go; empty: a memory card
	Target     string          `json:"target,omitempty"` // the drive it goes to, empty: the backup drive
	TargetName string          `json:"target_name,omitempty"`
	Folder     string          `json:"folder"`
	Progress   backup.Progress `json:"progress"`
	Plan       *PlanInfo       `json:"plan,omitempty"`
	Report     *backup.Report  `json:"report,omitempty"`
	Mirror     *MirrorState    `json:"mirror,omitempty"`
	Error      string          `json:"error,omitempty"`
	Started    int64           `json:"started"`
}

// Job is the running (or last finished) backup.
type Job struct {
	mu sync.Mutex
	JobView
	cancel context.CancelFunc
}

// PlanInfo is the result of the dry run, shown before and during the copy.
type PlanInfo struct {
	Files    int   `json:"files"`
	Bytes    int64 `json:"bytes"`
	New      int   `json:"new"`
	NewBytes int64 `json:"new_bytes"`
	Already  int   `json:"already"`
	Replaces int   `json:"replaces"`
	Known    bool  `json:"known"`
}

// MirrorState is the state of the second copy.
type MirrorState struct {
	State    string          `json:"state"` // running, ok, failed
	Progress backup.Progress `json:"progress"`
	Report   *backup.Report  `json:"report,omitempty"`
	Error    string          `json:"error,omitempty"`
	Name     string          `json:"name"`
}

func (j *Job) running() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	switch j.State {
	case "planning", "copying", "verifying", "mirror":
		return true
	}
	return false
}

// Snapshot returns a copy safe to marshal.
func (j *Job) Snapshot() JobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	v := j.JobView
	if j.Mirror != nil {
		m := *j.Mirror
		v.Mirror = &m
	}
	return v
}

// Preview says what a backup of a card would do: "N new, M already backed up".
type Preview struct {
	State    string `json:"state"` // computing, ready, error
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	New      int    `json:"new"`
	NewBytes int64  `json:"new_bytes"`
	Already  int    `json:"already"`
	Error    string `json:"error,omitempty"`
}

// KnownCard is what the registry remembers about the card in the reader.
type KnownCard struct {
	Known  bool   `json:"known"`
	Client string `json:"client,omitempty"`
	Event  string `json:"event,omitempty"`
	Crew   string `json:"crew,omitempty"`
	Card   string `json:"card,omitempty"`
	Last   int64  `json:"last,omitempty"`
	ID     string `json:"id,omitempty"`
	// the last backup of this card did not get to its end, and can go on
	Unfinished *Unfinished `json:"unfinished,omitempty"`
}

// LastBackup is shown on the home screen for a day.
type LastBackup struct {
	Folder   string `json:"folder"`
	Time     int64  `json:"time"`
	Complete bool   `json:"complete"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	New      int    `json:"new"`
	Already  int    `json:"already"`
	Missing  int    `json:"missing"`
	Client   string `json:"client"`
	Event    string `json:"event"`
	Crew     string `json:"crew"`
	Card     string `json:"card"`
	Mirror   string `json:"mirror"` // "", running, ok, failed
	Report   string `json:"report,omitempty"`
}

// StartRequest is what the UI sends to start a backup.
type StartRequest struct {
	CardID string `json:"card_id"`
	Client string `json:"client"`
	Event  string `json:"event"`
	Crew   string `json:"crew"`
	Card   string `json:"card"`
}

func (a *App) cardDevice(id string) (media.Device, error) {
	d, ok := a.Media.Get(id)
	if !ok || d.Kind != media.KindCard || d.Mount == "" {
		return d, errors.New("this card is not in the reader")
	}
	return d, nil
}

// identify finds or creates the ID of a card. A card is mounted read-only; only a card without any
// ID is briefly remounted writable to receive its ID file.
func (a *App) identify(d media.Device) cards.Identity {
	id := cards.Lookup(d.Mount, d.UUID)
	if id.Source != "" {
		return id
	}
	if mm, ok := a.mounter(); ok && d.ReadOnly {
		if mm.Remount(d.Mount, false) == nil {
			id = cards.Create(d.Mount, d.UUID)
			_ = mm.Remount(d.Mount, true)
			return id
		}
	}
	return cards.Create(d.Mount, d.UUID)
}

func (a *App) mounter() (media.Mounter, bool) {
	if a.Cfg.DevRoot != "" {
		return nil, false
	}
	return media.SysMounter{}, true
}

// Known looks the card up in the registry.
func (a *App) Known(d media.Device) (KnownCard, cards.Identity, *cards.Entry) {
	id := a.identify(d)
	key, e := a.Cards.Find(id)
	if e == nil {
		return KnownCard{}, id, nil
	}
	return KnownCard{Known: true, Client: e.Client, Event: e.Event, Crew: e.Crew, Card: e.Card, Last: e.Last, ID: key}, id, e
}

func (a *App) computePreview(cardID string) {
	d, err := a.cardDevice(cardID)
	if err != nil {
		return
	}
	a.mu.Lock()
	a.previews[cardID] = &Preview{State: "computing"}
	a.mu.Unlock()
	pv := &Preview{State: "ready"}
	_, _, entry := a.Known(d)
	var earlier []string
	if drv, ok := a.Media.BackupDrive(); ok {
		earlier = cards.EarlierFolders(entry, drv.ID, drv.Mount, "")
	}
	plan, err := backup.MakePlan(context.Background(), backup.Options{Src: d.Mount, DstRoot: filepath.Join(os.TempDir(), "bbx-none"), Earlier: earlier})
	if err != nil {
		pv = &Preview{State: "error", Error: err.Error()}
	} else {
		pv.Files, pv.New, pv.NewBytes, pv.Already = len(plan.Files), plan.NewFiles(), plan.TotalBytes, len(plan.Already)
		for _, f := range plan.Files {
			pv.Bytes += f.Size
		}
	}
	a.mu.Lock()
	if _, still := a.previews[cardID]; still {
		a.previews[cardID] = pv
	}
	a.mu.Unlock()
	a.Hub.Publish("media", map[string]any{"type": "preview", "id": cardID})
}

// Preview returns the cached preview of a card.
func (a *App) Preview(cardID string) *Preview {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.previews[cardID]
}

// StartBackup starts a backup of a card to the backup drive. It never starts by itself: only an
// explicit request does.
func (a *App) StartBackup(req StartRequest) (*Job, error) {
	a.mu.Lock()
	if a.job != nil && a.job.running() {
		a.mu.Unlock()
		return nil, ErrBusy
	}
	a.mu.Unlock()
	if a.Tasks.Busy() {
		return nil, ErrBusy
	}
	card, err := a.cardDevice(req.CardID)
	if err != nil {
		return nil, err
	}
	drv, ok := a.Media.BackupDrive()
	if !ok {
		return nil, errors.New("the backup drive is not connected")
	}
	kc, id, entry := a.Known(card)
	if kc.Known {
		// a known card asks only for the event: the rest comes from its history
		if req.Client == "" {
			req.Client = kc.Client
		}
		if req.Crew == "" {
			req.Crew = kc.Crew
		}
		if req.Card == "" {
			req.Card = kc.Card
		}
	}
	if strings.TrimSpace(req.Event) == "" {
		return nil, errors.New("which event is this card from?")
	}
	folder, err := projects.Folder(req.Client, req.Event, req.Crew, req.Card)
	if err != nil {
		return nil, err
	}
	dst := filepath.Join(drv.Mount, filepath.FromSlash(folder))
	earlier := cards.EarlierFolders(entry, drv.ID, drv.Mount, folder)
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{JobView: JobView{ID: fmt.Sprintf("b%d", a.Now().Unix()), State: "planning", Card: card.ID, CardName: card.Label, Folder: folder, Started: a.Now().Unix()}, cancel: cancel}
	a.mu.Lock()
	a.job = job
	a.mu.Unlock()
	a.Power.Wake(a.Now())
	a.Log.Printf("backup of %q to %s started", card.Label, folder)
	a.Hub.Publish("job", job.Snapshot())
	go a.runBackup(ctx, job, card, drv, id, dst, folder, earlier, kc.Known, req)
	return job, nil
}

func (a *App) setProgress(job *Job, state string, p backup.Progress) {
	if state == "done" {
		// the engine is done, the job is not: the card, history and last backup are written next, and
		// a second copy may follow. The job turns "done" only when all of that is finished.
		state = "verifying"
	}
	job.mu.Lock()
	job.State = state
	job.Progress = p
	job.mu.Unlock()
	a.Hub.Publish("progress", map[string]any{"state": state, "progress": p})
}

// rememberCard: the box knows the card and offers the names again.
func (a *App) rememberCard(id cards.Identity, card, drv media.Device, folder string, req StartRequest) {
	proj := cards.Project{Client: req.Client, Event: req.Event, Crew: req.Crew, Card: req.Card}
	if err := a.Cards.Record(id, card.Label, drv.ID, folder, proj); err != nil {
		a.Log.Printf("could not remember the card: %v", err)
	}
	_ = a.Projects.Remember(req.Client, req.Event, req.Crew)
	_ = a.Settings.Update(func(s *settings.Settings) {
		s.LastProject.Client, s.LastProject.Event, s.LastProject.Crew, s.LastProject.Card = req.Client, req.Event, req.Crew, req.Card
	})
}

func (a *App) runBackup(ctx context.Context, job *Job, card, drv media.Device, id cards.Identity, dst, folder string, earlier []string, known bool, req StartRequest) {
	defer job.cancel()
	set := a.Settings.Get()
	opt := backup.Options{Src: card.Mount, DstRoot: dst, Earlier: earlier, Deep: set.DeepVerify}
	plan, err := backup.MakePlan(ctx, opt)
	if err != nil {
		a.failJob(job, err)
		return
	}
	job.mu.Lock()
	job.Plan = &PlanInfo{Files: len(plan.Files), New: plan.NewFiles(), NewBytes: plan.TotalBytes, Already: len(plan.Already), Replaces: plan.Replaces, Known: known}
	for _, f := range plan.Files {
		job.Plan.Bytes += f.Size
	}
	job.State = "copying"
	job.mu.Unlock()
	a.Log.Printf("plan: %d new, %d already backed up, %d MB to copy", plan.NewFiles(), len(plan.Already), plan.TotalBytes>>20)
	// from now on: a card that is stopped or pulled out halfway goes on where it was when it comes back
	a.rememberCard(id, card, drv, folder, req)
	key, _ := a.Cards.Find(id)
	if plan.NewFiles() > 0 {
		a.markNew(drv.ID, folder) // also when it is stopped
		a.noteUnfinished(key, &Unfinished{Drive: drv.ID, Folder: folder, Client: req.Client, Event: req.Event, Crew: req.Crew, Card: req.Card})
	}
	rep, err := backup.Run(ctx, plan, func(p backup.Progress) { a.setProgress(job, p.Phase, p) })
	if err != nil {
		go a.computePreview(card.ID) // how much is left
		switch {
		case errors.Is(err, context.Canceled):
			job.mu.Lock()
			job.State, job.Report = "stopped", rep
			job.mu.Unlock()
			a.Log.Printf("backup stopped; copied files stay, the next run continues")
			a.Hub.Publish("job", job.Snapshot())
			a.Power.BackupFinished(a.Now(), false)
			return
		default:
			job.mu.Lock()
			job.Report = rep
			job.mu.Unlock()
			a.failJob(job, err)
			return
		}
	}
	a.rememberCard(id, card, drv, folder, req)
	if rep.Complete {
		a.noteUnfinished(key, nil)
	}
	_ = a.History.Append(backup.Record{Time: a.Now().Unix(), Client: req.Client, Event: req.Event, Crew: req.Crew, Card: req.Card, Folder: folder, Medium: drv.ID,
		Files: rep.SourceFiles, Bytes: rep.SourceBytes, New: rep.Copied, Already: rep.Already, Missing: len(rep.Missing), Complete: rep.Complete, Full: rep.Full, Seconds: int(rep.Finished.Sub(rep.Started).Seconds())})
	lb := &LastBackup{Folder: folder, Time: a.Now().Unix(), Complete: rep.Complete, Files: rep.SourceFiles, Bytes: rep.SourceBytes, New: rep.Copied, Already: rep.Already,
		Missing: len(rep.Missing), Client: req.Client, Event: req.Event, Crew: req.Crew, Card: req.Card, Report: rep.ReportFile}
	a.setLastBackup(lb)
	if rep.Copied > 0 {
		a.markNew(drv.ID, folder) // somebody may have looked at it while it was copied
	}
	mirrorNext := set.MirrorAuto && rep.Complete
	job.mu.Lock()
	job.Report = rep
	if mirrorNext {
		job.State = "mirror" // the box is still busy: it must not sleep or power off before the second copy is done
	} else {
		job.State = "done"
	}
	job.mu.Unlock()
	if rep.Complete {
		a.cloudBackup(drv, folder)
	}
	a.Log.Printf("backup finished: %d copied, %d already there, %d missing", rep.Copied, rep.Already, len(rep.Missing))

	mirrorOK := true
	if mirrorNext {
		mirrorOK = a.runMirror(ctx, job, drv, folder, lb)
		job.mu.Lock()
		job.State = "done"
		job.mu.Unlock()
	}
	a.Hub.Publish("job", job.Snapshot())
	// "after backup" waits for the second copy and acts only on a complete, verified result
	a.Power.BackupFinished(a.Now(), rep.Complete && mirrorOK)
	go a.computePreview(card.ID) // the card now shows "0 new, N already backed up"
}

func (a *App) failJob(job *Job, err error) {
	job.mu.Lock()
	job.State, job.Error = "failed", err.Error()
	job.mu.Unlock()
	a.Log.Printf("backup failed: %v", err)
	a.Hub.Publish("job", job.Snapshot())
	a.Power.BackupFinished(a.Now(), false)
}

// MirrorDevice returns the second-copy drive if it is connected.
func (a *App) MirrorDevice() (media.Device, bool) {
	id := a.Settings.Get().MirrorDrive
	if id == "" {
		return media.Device{}, false
	}
	d, ok := a.Media.Get(id)
	return d, ok && d.Mount != ""
}

// runMirror copies the folder of the backup to the second drive with the same engine (same checks).
func (a *App) runMirror(ctx context.Context, job *Job, drv media.Device, folder string, lb *LastBackup) bool {
	m, ok := a.MirrorDevice()
	if !ok {
		return true // no second drive connected: nothing to wait for
	}
	job.mu.Lock()
	job.State, job.Mirror = "mirror", &MirrorState{State: "running", Name: m.Label}
	job.mu.Unlock()
	lb.Mirror = "running"
	a.setLastBackup(lb)
	src := filepath.Join(drv.Mount, filepath.FromSlash(folder))
	plan, err := backup.MakePlan(ctx, backup.Options{Src: src, DstRoot: filepath.Join(m.Mount, filepath.FromSlash(folder)), Deep: false})
	var rep *backup.Report
	if err == nil {
		rep, err = backup.Run(ctx, plan, func(p backup.Progress) {
			job.mu.Lock()
			job.Mirror.Progress = p
			job.mu.Unlock()
			a.Hub.Publish("progress", map[string]any{"state": "mirror", "progress": p})
		})
	}
	ok = err == nil && rep != nil && rep.Complete
	if rep != nil && rep.Copied > 0 {
		a.markNew(m.ID, folder)
	}
	job.mu.Lock()
	job.Mirror.Report = rep
	if ok {
		job.Mirror.State = "ok"
	} else {
		job.Mirror.State = "failed"
		if err != nil {
			job.Mirror.Error = err.Error()
		} else {
			job.Mirror.Error = "not every file was verified on the second drive"
		}
	}
	job.State = "done"
	job.mu.Unlock()
	lb.Mirror = job.Mirror.State
	a.setLastBackup(lb)
	a.Log.Printf("second copy to %s: %s", m.Label, job.Mirror.State)
	return ok
}

// StartMirror runs the second copy of the last backup by hand.
func (a *App) StartMirror() error {
	lb := a.LastBackup()
	if lb == nil || lb.Folder == "" {
		return errors.New("there is no backup to copy yet")
	}
	a.mu.Lock()
	if a.job != nil && a.job.running() {
		a.mu.Unlock()
		return ErrBusy
	}
	a.mu.Unlock()
	if _, ok := a.MirrorDevice(); !ok {
		return errors.New("the second drive is not connected")
	}
	drv, ok := a.Media.BackupDrive()
	if !ok {
		return errors.New("the backup drive is not connected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{JobView: JobView{ID: fmt.Sprintf("m%d", a.Now().Unix()), State: "mirror", Folder: lb.Folder, Started: a.Now().Unix()}, cancel: cancel}
	a.mu.Lock()
	a.job = job
	a.mu.Unlock()
	go func() {
		defer cancel()
		ok := a.runMirror(ctx, job, drv, lb.Folder, lb)
		a.Hub.Publish("job", job.Snapshot())
		if ok {
			a.Power.BackupFinished(a.Now(), lb.Complete)
		}
	}()
	return nil
}

// StopBackup stops a running backup. Files already copied stay; the next run continues.
func (a *App) StopBackup() error {
	a.mu.Lock()
	j := a.job
	a.mu.Unlock()
	if j == nil || !j.running() {
		return errors.New("no backup is running")
	}
	j.cancel()
	return nil
}

// Job returns the current or last job.
func (a *App) Job() *JobView {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.job == nil {
		return nil
	}
	s := a.job.Snapshot()
	return &s
}

// BackupRunning is true while a backup or second copy runs.
func (a *App) BackupRunning() bool {
	a.mu.Lock()
	j := a.job
	a.mu.Unlock()
	return j != nil && j.running()
}

func (a *App) lastFile() string { return filepath.Join(a.Cfg.DataDir, "last-backup.json") }

func (a *App) setLastBackup(lb *LastBackup) {
	a.mu.Lock()
	a.lastBackup = lb
	a.mu.Unlock()
	if b, err := json.Marshal(lb); err == nil {
		tmp := a.lastFile() + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			os.Rename(tmp, a.lastFile())
		}
	}
}

// LastBackup returns the last backup (nil when there was none).
func (a *App) LastBackup() *LastBackup {
	a.mu.Lock()
	lb := a.lastBackup
	a.mu.Unlock()
	if lb != nil {
		c := *lb
		return &c
	}
	b, err := os.ReadFile(a.lastFile())
	if err != nil {
		return nil
	}
	var l LastBackup
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	a.mu.Lock()
	a.lastBackup = &l
	a.mu.Unlock()
	return &l
}

// ImportLegacy imports the cards.json of an old Backup Box.
func (a *App) ImportLegacy(path string) (int, error) { return a.Cards.ImportLegacy(path) }

var _ = time.Second
