package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"bbxd/internal/backup"
)

// ---------- event hub (WebSocket fan-out) ----------

// Event goes to every connected UI.
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Hub is a small publish/subscribe fan-out. Slow subscribers lose events (they poll the status too);
// a slow phone never blocks a backup.
type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

// NewHub creates a hub.
func NewHub() *Hub { return &Hub{subs: map[chan []byte]struct{}{}} }

// Subscribe returns a channel of JSON events and a cancel function.
func (h *Hub) Subscribe() (<-chan []byte, func()) {
	c := make(chan []byte, 32)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		if _, ok := h.subs[c]; ok {
			delete(h.subs, c)
			close(c)
		}
		h.mu.Unlock()
	}
}

// Publish sends an event to everyone.
func (h *Hub) Publish(typ string, data any) {
	b, err := json.Marshal(Event{typ, data})
	if err != nil {
		return
	}
	h.mu.Lock()
	for c := range h.subs {
		select {
		case c <- b:
		default:
		}
	}
	h.mu.Unlock()
}

// Clients is the number of connected UIs.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// ---------- log ----------

// Logger keeps the last lines in memory (for the Log tab) and appends to a file.
type Logger struct {
	mu    sync.Mutex
	lines []string
	f     *os.File
	max   int
}

// NewLogger opens the log file (created when possible).
func NewLogger(path string) *Logger {
	l := &Logger{max: 500}
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		if st, err := os.Stat(path); err == nil && st.Size() > 2<<20 {
			os.Rename(path, path+".1")
		}
		l.f, _ = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	}
	return l
}

// Printf adds a line with a time stamp.
func (l *Logger) Printf(format string, a ...any) {
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, a...)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
	if len(l.lines) > l.max {
		l.lines = l.lines[len(l.lines)-l.max:]
	}
	if l.f != nil {
		w := bufio.NewWriter(l.f)
		w.WriteString(line + "\n")
		w.Flush()
	}
}

// Lines returns the last n lines (all when n <= 0).
func (l *Logger) Lines(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.lines) {
		n = len(l.lines)
	}
	return append([]string(nil), l.lines[len(l.lines)-n:]...)
}

// Clear empties the log shown in the UI.
func (l *Logger) Clear() {
	l.mu.Lock()
	l.lines = nil
	l.mu.Unlock()
}

// ---------- tasks (copy, delete, drive work, update) ----------

// TaskState of a task.
type TaskState string

// States.
const (
	TaskRunning TaskState = "running"
	TaskDone    TaskState = "done"
	TaskFailed  TaskState = "failed"
)

// Task is a long job that runs in the background; the UI polls or listens.
type Task struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Title   string    `json:"title"`
	State   TaskState `json:"state"`
	Done    int64     `json:"done"`
	Total   int64     `json:"total"`
	Percent float64   `json:"percent"`
	// speed, files and time left of a copy
	Progress *backup.Progress `json:"progress,omitempty"`
	CanStop  bool             `json:"can_stop,omitempty"`
	told     time.Time
	Stage    string   `json:"stage,omitempty"` // update: download, check, install
	Version  string   `json:"version,omitempty"`
	Result   any      `json:"result,omitempty"`
	Error    string   `json:"error,omitempty"`
	Log      []string `json:"log,omitempty"`
	Started  int64    `json:"started"`
	Ended    int64    `json:"ended,omitempty"`
	Heavy    bool     `json:"-"` // keeps the box awake
	cancel   func()
}

// Tasks runs and remembers tasks.
type Tasks struct {
	mu   sync.Mutex
	list []*Task
	seq  int
	hub  *Hub
}

// NewTasks creates the task list.
func NewTasks(h *Hub) *Tasks { return &Tasks{hub: h} }

// Start runs fn in the background. update reports progress.
func (t *Tasks) Start(kind, title string, heavy bool, fn func(task *Task, update func(done, total int64)) (any, error)) *Task {
	return t.start(kind, title, heavy, nil, fn)
}

func (t *Tasks) start(kind, title string, heavy bool, cancel func(), fn func(task *Task, update func(done, total int64)) (any, error)) *Task {
	t.mu.Lock()
	t.seq++
	task := &Task{ID: fmt.Sprintf("t%d", t.seq), Kind: kind, Title: title, State: TaskRunning, Started: time.Now().Unix(), Heavy: heavy, cancel: cancel, CanStop: cancel != nil}
	t.list = append(t.list, task)
	if len(t.list) > 50 {
		t.list = t.list[len(t.list)-50:]
	}
	t.mu.Unlock()
	go func() {
		upd := func(done, total int64) {
			t.mu.Lock()
			task.Done, task.Total = done, total
			if total > 0 {
				task.Percent = float64(done) / float64(total) * 100
			}
			t.mu.Unlock()
		}
		res, err := fn(task, upd)
		t.mu.Lock()
		task.Ended = time.Now().Unix()
		if err != nil {
			task.State, task.Error = TaskFailed, err.Error()
		} else {
			task.State, task.Result, task.Percent = TaskDone, res, 100
		}
		t.mu.Unlock()
		t.hub.Publish("task", map[string]any{"id": task.ID, "state": task.State})
	}()
	return task
}

// Stage reports a named step of a task and its progress.
func (t *Tasks) Stage(task *Task, stage string, done, total int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	task.Stage, task.Done, task.Total, task.Percent = stage, done, total, 0
	if total > 0 {
		task.Percent = float64(done) / float64(total) * 100
	}
}

// Find returns the running task of a kind.
func (t *Tasks) Find(kind string) *Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.list {
		if x.Kind == kind && x.State == TaskRunning {
			return x
		}
	}
	return nil
}

// Get returns a copy of a task.
func (t *Tasks) Get(id string) (Task, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.list {
		if x.ID == id {
			return *x, true
		}
	}
	return Task{}, false
}

// Running returns copies of the running tasks.
func (t *Tasks) Running() []Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Task
	for _, x := range t.list {
		if x.State == TaskRunning {
			out = append(out, *x)
		}
	}
	return out
}

// Busy reports whether a heavy task runs (copy, delete, update): the box stays awake.
func (t *Tasks) Busy() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.list {
		if x.State == TaskRunning && x.Heavy {
			return true
		}
	}
	return false
}

// StartCopy is Start for work that reports like a backup and can be stopped.
func (t *Tasks) StartCopy(kind, title string, fn func(ctx context.Context, progress func(backup.Progress)) (any, error)) *Task {
	ctx, cancel := context.WithCancel(context.Background())
	return t.start(kind, title, true, cancel, func(task *Task, _ func(int64, int64)) (any, error) {
		defer cancel()
		res, err := fn(ctx, func(p backup.Progress) {
			t.mu.Lock()
			task.Done, task.Total, task.Percent, task.Progress = p.DoneBytes, p.TotalBytes, p.Percent, &p
			tell := time.Since(task.told) > 400*time.Millisecond
			if tell {
				task.told = time.Now()
			}
			c := *task
			t.mu.Unlock()
			if tell {
				t.hub.Publish("taskprogress", c)
			}
		})
		if ctx.Err() != nil {
			err = errors.New("stopped")
		}
		return res, err
	})
}

// Stop ends a task that can be stopped.
func (t *Tasks) Stop(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.list {
		if x.ID == id && x.State == TaskRunning && x.cancel != nil {
			x.cancel()
			return true
		}
	}
	return false
}
