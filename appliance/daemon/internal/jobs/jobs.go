// Package jobs runs backups: prepare (scan + plan), explicit confirmation,
// run, finish. Only one job at a time. A backup never starts without a
// prepared plan AND an explicit confirm.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"backupbox.local/appliance/daemon/internal/copyengine"
	"backupbox.local/appliance/daemon/internal/devices"
	"backupbox.local/appliance/daemon/internal/registry"
	"backupbox.local/appliance/daemon/internal/settings"
)

var (
	ErrBusy      = errors.New("a backup is already running")
	ErrNoTarget  = errors.New("no backup drive")
	ErrNoSource  = errors.New("card not found (removed?)")
	ErrNoConfirm = errors.New("explicit confirmation required")
	ErrStale     = errors.New("plan expired or unknown: prepare again")
)

// Phases.
const (
	PhaseIdle      = "idle"
	PhaseScanning  = "scanning"
	PhaseReady     = "ready" // plan shown, waiting for the person to confirm
	PhaseRunning   = "running"
	PhaseDone      = "done"
	PhaseError     = "error"
	PhaseCancelled = "cancelled"
)

// PrepareRequest is what the person chose on the Backup screen.
type PrepareRequest struct {
	Source   string `json:"source"`
	Client   string `json:"client"`
	Event    string `json:"event"`
	Crew     string `json:"crew"`
	CardName string `json:"card_name"` // ignored for a returning card
}

// Prepared is a scanned plan waiting for confirmation.
type Prepared struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	CardID    string    `json:"card_id"`
	CardName  string    `json:"card_name"`
	Label     string    `json:"label"`
	Returning bool      `json:"returning"`
	Client    string    `json:"client"`
	Event     string    `json:"event"`
	Crew      string    `json:"crew"`
	DestRel   string    `json:"dest"`
	NewFiles  int       `json:"new_files"`
	NewBytes  int64     `json:"new_bytes"`
	Known     int       `json:"known_files"`
	KnownB    int64     `json:"known_bytes"`
	Expires   time.Time `json:"expires"`

	plan      *copyengine.Plan
	fsUUID    string
	hadIDFile bool
}

// Summary is a finished job (kept in jobs.jsonl on the target).
type Summary struct {
	ID       string            `json:"id"`
	Started  time.Time         `json:"started"`
	Finished time.Time         `json:"finished"`
	CardName string            `json:"card_name"`
	Dest     string            `json:"dest"`
	Result   copyengine.Result `json:"result"`
	Phase    string            `json:"phase"`
	Error    string            `json:"error,omitempty"`
}

// State is the public snapshot.
type State struct {
	Phase    string               `json:"phase"`
	Prepared *Prepared            `json:"prepared,omitempty"`
	Progress *copyengine.Progress `json:"progress,omitempty"`
	Result   *copyengine.Result   `json:"result,omitempty"`
	Error    string               `json:"error,omitempty"`
	Last     *Summary             `json:"last,omitempty"`
}

// Deps wires the manager to the rest of the daemon.
type Deps struct {
	Devices  *devices.Manager
	Settings *settings.Store
	Notify   func()
	OnFinish func(Summary)
	Now      func() time.Time
	// ReportEvery overrides the engine's progress interval (tests).
	ReportEvery time.Duration
	// MaxBps throttles copying (development only).
	MaxBps int64
}

type Manager struct {
	d       Deps
	mu      sync.Mutex
	st      State
	cancel  context.CancelFunc
	seq     int
	reg     *registry.Registry
	hist    *copyengine.FileHistory
	boundTo string
	started time.Time
	done    chan struct{}
}

func New(d Deps) *Manager {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Notify == nil {
		d.Notify = func() {}
	}
	return &Manager{d: d, st: State{Phase: PhaseIdle}}
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.st
	if s.Progress != nil {
		p := *s.Progress
		s.Progress = &p
	}
	return s
}

// Running reports whether a copy is in progress.
func (m *Manager) Running() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.st.Phase == PhaseRunning }

// Wait blocks until the current run (if any) has finished (tests).
func (m *Manager) Wait() {
	m.mu.Lock()
	ch := m.done
	m.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

// bind opens registry + history on the current target.
func (m *Manager) bind(t *devices.Mounted) error {
	if t == nil {
		return ErrNoTarget
	}
	if m.boundTo == t.Mount && m.reg != nil {
		return nil
	}
	dir := filepath.Join(t.Mount, ".backupbox")
	r, err := registry.Open(filepath.Join(dir, "registry.json"))
	if err != nil {
		return err
	}
	h, err := copyengine.OpenHistory(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		return err
	}
	if m.hist != nil {
		m.hist.Close()
	}
	m.reg, m.hist, m.boundTo = r, h, t.Mount
	return nil
}

// CleanName makes a safe single path component: no separators, no control
// characters, no leading dots, at most 64 runes.
func CleanName(s, fallback string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case unicode.IsControl(r), strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".")
	if r := []rune(out); len(r) > 64 {
		out = string(r[:64])
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return fallback
	}
	return out
}

// Prepare scans the card and builds the plan. It copies nothing.
func (m *Manager) Prepare(ctx context.Context, req PrepareRequest) (*Prepared, error) {
	m.mu.Lock()
	if m.st.Phase == PhaseRunning || m.st.Phase == PhaseScanning {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	m.st.Phase, m.st.Error, m.st.Result, m.st.Progress, m.st.Prepared = PhaseScanning, "", nil, nil, nil
	m.mu.Unlock()
	m.d.Notify()

	fail := func(err error) (*Prepared, error) {
		m.mu.Lock()
		m.st.Phase = PhaseIdle
		m.st.Error = err.Error()
		m.mu.Unlock()
		m.d.Notify()
		return nil, err
	}

	_, target := m.d.Devices.Snapshot()
	m.mu.Lock()
	err := m.bind(target)
	reg := m.reg
	m.mu.Unlock()
	if err != nil {
		return fail(err)
	}
	src, ok := m.d.Devices.Source(req.Source)
	if !ok {
		return fail(ErrNoSource)
	}

	idFile := registry.ReadCardID(src.Mount)
	card, found := reg.Lookup(registry.Identity{IDFileID: idFile, FSUUID: src.FSUUID, Label: src.Label})
	cfg := m.d.Settings.Get().Backup
	today := m.d.Now().Format("2006-01-02")

	p := &Prepared{Source: src.Name, Label: src.Label, fsUUID: src.FSUUID, hadIDFile: idFile != "", Returning: found}
	var cardID string
	if found {
		cardID, p.CardName = card.ID, card.Name // a known card keeps its folder
		cc, ce, cr := splitProject(card.Project)
		p.Client = pick(req.Client, cc, cfg.LastClient, "Unsorted")
		p.Event = pick(req.Event, ce, cfg.LastEvent, today)
		p.Crew = pick(req.Crew, cr, cfg.LastCrew, "Main")
	} else {
		cardID = "new:" + src.FSUUID // matches nothing in the registry: every file is new
		p.CardName = CleanName(req.CardName, reg.PeekName())
		p.Client = pick(req.Client, "", cfg.LastClient, "Unsorted")
		p.Event = pick(req.Event, "", cfg.LastEvent, today)
		p.Crew = pick(req.Crew, "", cfg.LastCrew, "Main")
	}
	p.Client, p.Event, p.Crew = CleanName(p.Client, "Unsorted"), CleanName(p.Event, today), CleanName(p.Crew, "Main")
	p.CardID = cardID
	p.DestRel = strings.Join([]string{p.Client, p.Event, p.Crew, p.CardName}, "/")

	job := &copyengine.Job{CardID: cardID, SourceRoot: src.Mount, TargetRoot: target.Mount, Registry: reg}
	sctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	plan, err := copyengine.BuildPlan(sctx, job)
	if err != nil {
		return fail(fmt.Errorf("scan failed: %w", err))
	}
	p.plan = plan
	p.NewFiles, p.NewBytes, p.Known, p.KnownB = plan.NewFiles, plan.NewBytes, plan.KnownFiles, plan.KnownBytes
	m.mu.Lock()
	m.seq++
	p.ID = fmt.Sprintf("p%d-%d", m.d.Now().Unix(), m.seq)
	p.Expires = m.d.Now().Add(10 * time.Minute)
	m.st.Phase, m.st.Prepared = PhaseReady, p
	m.mu.Unlock()
	m.d.Notify()
	return p, nil
}

// Discard drops a prepared plan (the person pressed Cancel on the confirm).
func (m *Manager) Discard() {
	m.mu.Lock()
	if m.st.Phase == PhaseReady {
		m.st.Phase, m.st.Prepared = PhaseIdle, nil
	}
	m.mu.Unlock()
	m.d.Notify()
}

// Reset clears a finished job from the screen.
func (m *Manager) Reset() {
	m.mu.Lock()
	if p := m.st.Phase; p == PhaseDone || p == PhaseError || p == PhaseCancelled {
		m.st.Phase, m.st.Prepared, m.st.Progress, m.st.Result, m.st.Error = PhaseIdle, nil, nil, nil, ""
	}
	m.mu.Unlock()
	m.d.Notify()
}

// Start begins copying. confirm must be true and planID must match the plan
// the person was shown.
func (m *Manager) Start(planID string, confirm bool) error {
	if !confirm {
		return ErrNoConfirm
	}
	m.mu.Lock()
	p := m.st.Prepared
	if m.st.Phase == PhaseRunning {
		m.mu.Unlock()
		return ErrBusy
	}
	if m.st.Phase != PhaseReady || p == nil || p.ID != planID || m.d.Now().After(p.Expires) {
		m.mu.Unlock()
		return ErrStale
	}
	src, ok := m.d.Devices.Source(p.Source)
	_, target := m.d.Devices.Snapshot()
	if !ok || src.FSUUID != p.fsUUID {
		m.mu.Unlock()
		return ErrNoSource
	}
	if target == nil || m.bind(target) != nil {
		m.mu.Unlock()
		return ErrNoTarget
	}
	reg, hist := m.reg, m.hist

	// Register the card now (creates the entry for a new card).
	card, _, err := reg.Resolve(registry.Identity{IDFileID: registry.ReadCardID(src.Mount), FSUUID: src.FSUUID, Label: src.Label}, m.d.Now())
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if !p.Returning {
		_ = reg.SetNaming(card.ID, p.CardName, "")
	}
	_ = reg.SetNaming(card.ID, "", strings.Join([]string{p.Client, p.Event, p.Crew}, "/"))
	if card.ID != p.CardID {
		// The plan was built against "new:uuid"; every file was new, which is
		// exactly right for a card that did not exist.
		p.CardID = card.ID
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.st.Phase = PhaseRunning
	m.st.Progress = &copyengine.Progress{FilesTotal: p.plan.NewFiles, BytesTotal: p.NewBytes, Phase: "copying"}
	m.started = m.d.Now()
	m.done = make(chan struct{})
	done := m.done
	job := &copyengine.Job{ID: p.ID, CardID: card.ID, CardName: p.CardName, SourceRoot: src.Mount,
		TargetRoot: target.Mount, DestRel: p.DestRel, Registry: reg, History: hist, ReportEvery: m.d.ReportEvery, MaxBps: m.d.MaxBps}
	m.mu.Unlock()
	m.d.Notify()

	go m.run(ctx, cancel, job, p, src, card.ID, done)
	return nil
}

func (m *Manager) run(ctx context.Context, cancel context.CancelFunc, job *copyengine.Job, p *Prepared, src devices.Mounted, cardID string, done chan struct{}) {
	defer close(done)
	defer cancel()
	lastNotify := time.Time{}
	res, err := copyengine.Run(ctx, job, p.plan, func(pr copyengine.Progress) {
		m.mu.Lock()
		m.st.Progress = &pr
		m.mu.Unlock()
		if now := time.Now(); now.Sub(lastNotify) > 150*time.Millisecond {
			lastNotify = now
			m.d.Notify()
		}
	})

	phase := PhaseDone
	errMsg := ""
	switch {
	case err != nil:
		phase, errMsg = PhaseError, err.Error()
	case res.Cancelled && ctx.Err() != nil:
		phase = PhaseCancelled
	case res.Cancelled || res.Failed > 0:
		phase = PhaseError
		errMsg = fmt.Sprintf("%d file(s) failed", res.Failed)
		if res.Cancelled {
			errMsg = "backup drive is full"
		}
	}
	if phase == PhaseDone || (phase == PhaseError && res.Copied > 0) {
		_ = m.reg.FinishBackup(cardID, m.d.Now())
		m.writeCardID(src, cardID)
		_ = m.d.Settings.Update2(func(s *settings.Settings) {
			s.Backup.LastClient, s.Backup.LastEvent, s.Backup.LastCrew = p.Client, p.Event, p.Crew
		})
	}
	sum := Summary{ID: p.ID, Started: m.started, Finished: m.d.Now(), CardName: p.CardName, Dest: p.DestRel, Result: res, Phase: phase, Error: errMsg}
	m.appendSummary(job.TargetRoot, sum)

	m.mu.Lock()
	m.st.Phase, m.st.Result, m.st.Error, m.st.Last = phase, &res, errMsg, &sum
	if m.st.Progress != nil && phase == PhaseDone {
		m.st.Progress.BytesDone, m.st.Progress.FilesDone = m.st.Progress.BytesTotal, m.st.Progress.FilesTotal
		m.st.Progress.Rate, m.st.Progress.ETA = 0, 0
	}
	m.mu.Unlock()
	m.d.Notify()
	if m.d.OnFinish != nil {
		m.d.OnFinish(sum)
	}
}

// writeCardID puts the identity file on the card (needs a writable card).
// A write-protected card simply keeps being recognised by filesystem UUID.
func (m *Manager) writeCardID(src devices.Mounted, cardID string) {
	if !m.d.Settings.Get().Backup.WriteCardID || registry.ReadCardID(src.Mount) != "" {
		return
	}
	if err := m.d.Devices.Remount(src.Name, false); err != nil {
		log.Printf("jobs: card %s not writable, using filesystem UUID only: %v", src.Name, err)
		return
	}
	defer m.d.Devices.Remount(src.Name, true)
	if err := registry.WriteCardID(src.Mount, cardID, m.d.Now()); err != nil {
		log.Printf("jobs: could not write ID file: %v", err)
	}
}

func (m *Manager) appendSummary(targetRoot string, s Summary) {
	p := filepath.Join(targetRoot, ".backupbox", "jobs.jsonl")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(s)
	f.Write(append(b, '\n'))
	f.Sync()
}

// Cancel stops the running copy; partial files stay resumable.
func (m *Manager) Cancel() {
	m.mu.Lock()
	c := m.cancel
	m.mu.Unlock()
	if c != nil {
		c()
	}
}

// Recent returns up to n most recent finished jobs (newest first).
func (m *Manager) Recent(n int) []Summary {
	_, target := m.d.Devices.Snapshot()
	if target == nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(target.Mount, ".backupbox", "jobs.jsonl"))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var out []Summary
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		var s Summary
		if json.Unmarshal([]byte(lines[i]), &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func pick(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func splitProject(p string) (c, e, r string) {
	parts := strings.Split(p, "/")
	if len(parts) == 3 {
		return parts[0], parts[1], parts[2]
	}
	return
}
