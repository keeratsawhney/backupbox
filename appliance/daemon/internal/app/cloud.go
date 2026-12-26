package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbxd/internal/cloud"
	"bbxd/internal/files"
	"bbxd/internal/media"
)

// Cloud copies finished backups and the photos of cameras to OneDrive, Google Drive and Dropbox. It is a further copy:
// nothing on the box is changed or deleted because of it and nothing in the cloud is ever deleted. One file at a time, and
// only while nothing more important runs. What waits is kept on the box, so switching it off or losing the network only
// means going on later. The names of the files that arrived are kept too, so nothing is sent twice.
type Cloud struct {
	a      *App
	mu     sync.Mutex
	st     cloudState
	svc    map[string]cloud.Service
	in     map[string]*cloud.SignIn
	fail   map[string]string // why the last sign-in did not work
	now    CloudNow
	stop   context.CancelFunc // ends the file that is being sent
	hold   time.Time          // nothing starts before
	wake   chan struct{}
	online func() bool
	began  time.Time
	moved  int64
}

type cloudState struct {
	What     string                 `json:"what"` // jpg, all
	Accounts map[string]*cloudLogin `json:"accounts"`
	Queue    []*CloudJob            `json:"queue"`
	NextID   int                    `json:"next_id"`
}

type cloudLogin struct {
	App   cloud.App    `json:"app"`
	Token *cloud.Token `json:"token,omitempty"`
	On    bool         `json:"on"` // new backups go there by themselves
	Space cloud.Space  `json:"space"`
	Error string       `json:"error,omitempty"`
}

// CloudJob is one folder on its way to one service.
type CloudJob struct {
	ID      int    `json:"id"`
	Service string `json:"service"`
	Medium  string `json:"medium"`
	Folder  string `json:"folder"` // or a single file
	Files   int    `json:"files"`
	Done    int    `json:"done"`
	Bytes   int64  `json:"bytes"`
	Sent    int64  `json:"sent"`
	State   string `json:"state"` // waiting, sending, done, failed
	Error   string `json:"error,omitempty"`
	Time    int64  `json:"time"`
	What    string `json:"what"`
	again   bool   // more photos came in while it was being sent
}

// CloudNow is what the uploads do at the moment.
type CloudNow struct {
	State string  `json:"state"` // idle, sending, waiting
	Why   string  `json:"why,omitempty"`
	File  string  `json:"file,omitempty"`
	MBps  float64 `json:"mbps,omitempty"`
}

// CloudService is one line of the page.
type CloudService struct {
	Name   string        `json:"name"`
	App    bool          `json:"app"` // registered, so a sign-in is possible
	In     bool          `json:"in"`
	On     bool          `json:"on"`
	Space  cloud.Space   `json:"space"`
	Error  string        `json:"error,omitempty"`
	SignIn *cloud.SignIn `json:"sign_in,omitempty"`
}

// CloudDoc is the page. It holds no keys.
type CloudDoc struct {
	What     string         `json:"what"`
	Services []CloudService `json:"services"`
	Queue    []CloudJob     `json:"queue"`
	Now      CloudNow       `json:"now"`
}

func newCloud(a *App) *Cloud {
	c := &Cloud{a: a, svc: map[string]cloud.Service{}, in: map[string]*cloud.SignIn{}, fail: map[string]string{}, wake: make(chan struct{}, 1), online: isOnline, now: CloudNow{State: "idle"}}
	if b, err := os.ReadFile(c.file()); err == nil {
		if json.Unmarshal(b, &c.st) != nil {
			a.Log.Printf("cloud: the settings cannot be read, sign in again")
			c.st = cloudState{}
		}
	}
	if c.st.What != "all" {
		c.st.What = "jpg"
	}
	if c.st.Accounts == nil {
		c.st.Accounts = map[string]*cloudLogin{}
	}
	for _, n := range cloud.Names {
		if c.st.Accounts[n] == nil {
			c.st.Accounts[n] = &cloudLogin{}
		}
	}
	for _, j := range c.st.Queue {
		if j.State == "sending" {
			j.State = "waiting"
		}
	}
	return c
}

func (c *Cloud) file() string { return filepath.Join(c.a.Cfg.DataDir, "cloud", "state.json") }
func (c *Cloud) doneFile(id int) string {
	return filepath.Join(c.a.Cfg.DataDir, "cloud", fmt.Sprintf("sent-%d", id))
}

// save is called with c.mu held.
func (c *Cloud) save() {
	b, _ := json.Marshal(c.st)
	p := c.file()
	err := os.MkdirAll(filepath.Dir(p), 0o700)
	if err == nil {
		var f *os.File
		if f, err = os.OpenFile(p+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
			if _, err = f.Write(b); err == nil {
				err = f.Sync()
			}
			f.Close()
			if err == nil {
				err = os.Rename(p+".new", p)
			}
		}
	}
	if err != nil {
		c.a.Log.Printf("cloud: could not save: %v", err)
	}
}

func (c *Cloud) kick() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
	c.a.Hub.Publish("cloud", nil)
}

// makers holds the registrations that come with the image; the box's own page can replace them.
const makers = "/usr/share/bbx/cloud-apps.json"

func (c *Cloud) app(n string) cloud.App {
	if a := c.st.Accounts[n].App; a.ID != "" {
		return a
	}
	if cloud.TestURL != "" {
		return cloud.App{ID: "app", Secret: map[string]string{"gdrive": "s"}[n]}
	}
	var m map[string]cloud.App
	if b, err := os.ReadFile(makers); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m[n]
}

func (c *Cloud) service(n string) (cloud.Service, error) {
	if s := c.svc[n]; s != nil {
		return s, nil
	}
	if c.st.Accounts[n] == nil {
		return nil, errors.New("unknown cloud service")
	}
	s, err := cloud.New(n, c.app(n), nil)
	if err == nil {
		c.svc[n] = s
	}
	return s, err
}

// Doc is for the page.
func (c *Cloud) Doc() CloudDoc {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := CloudDoc{What: c.st.What, Now: c.now, Queue: []CloudJob{}}
	for _, n := range cloud.Names {
		l := c.st.Accounts[n]
		e := l.Error
		if e == "" {
			e = c.fail[n]
		}
		d.Services = append(d.Services, CloudService{Name: n, App: c.app(n).ID != "", In: l.Token != nil, On: l.On, Space: l.Space, Error: e, SignIn: c.in[n]})
	}
	for i := len(c.st.Queue) - 1; i >= 0; i-- {
		d.Queue = append(d.Queue, *c.st.Queue[i])
	}
	return d
}

// CloudBrief is for the top bar and the pill.
type CloudBrief struct {
	State string  `json:"state"`
	Why   string  `json:"why,omitempty"`
	Files int     `json:"files"`
	Done  int     `json:"done"`
	MBps  float64 `json:"mbps,omitempty"`
}

func (c *Cloud) brief() *CloudBrief {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := CloudBrief{State: c.now.State, Why: c.now.Why, MBps: c.now.MBps}
	for _, j := range c.st.Queue {
		if j.State == "waiting" || j.State == "sending" {
			b.Files += j.Files
			b.Done += j.Done
		}
	}
	if b.State == "idle" {
		return nil
	}
	return &b
}

// active tells whether a signed in service gets the finished backups.
func (c *Cloud) active() bool {
	for _, s := range c.Doc().Services {
		if s.In && s.On {
			return true
		}
	}
	return false
}

// Sending tells whether a file is on its way.
func (c *Cloud) Sending() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.stop != nil }

// SetApp stores the maker's registration with a service.
func (c *Cloud) SetApp(n, id, secret string) error {
	id, secret = strings.TrimSpace(id), strings.TrimSpace(secret)
	if len(id) > 200 || len(secret) > 200 || strings.ContainsAny(id+secret, " \t\r\n") {
		return errors.New("this does not look like a key")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.st.Accounts[n]
	if l == nil {
		return errors.New("unknown cloud service")
	}
	*l = cloudLogin{App: cloud.App{ID: id, Secret: secret}} // another app: the old sign-in is not valid for it
	delete(c.svc, n)
	delete(c.in, n)
	delete(c.fail, n)
	c.save()
	return nil
}

// Begin starts a sign-in. For OneDrive and Google Drive the box then asks by itself until the person is done.
func (c *Cloud) Begin(ctx context.Context, n string) error {
	c.mu.Lock()
	s, err := c.service(n)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	in, err := s.Begin(ctx)
	if err != nil {
		return fmt.Errorf("no answer from the service: %w", err)
	}
	c.mu.Lock()
	c.in[n] = in
	delete(c.fail, n)
	c.mu.Unlock()
	c.a.Hub.Publish("cloud", nil)
	if in.Code != "" {
		go c.poll(n, s, in)
	}
	return nil
}

func (c *Cloud) poll(n string, s cloud.Service, in *cloud.SignIn) {
	for time.Now().Before(in.Until) {
		time.Sleep(in.Interval)
		c.mu.Lock()
		mine := c.in[n] == in
		c.mu.Unlock()
		if !mine {
			return // cancelled, or started again
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		t, err := s.Poll(ctx, in)
		cancel()
		if err == nil {
			c.signedIn(n, in, t)
			return
		}
		if errors.Is(err, cloud.ErrDenied) {
			break
		}
	}
	c.mu.Lock()
	if c.in[n] == in {
		delete(c.in, n)
		c.fail[n] = cloud.ErrDenied.Error()
	}
	c.mu.Unlock()
	c.a.Hub.Publish("cloud", nil)
}

// Finish takes the code Dropbox shows.
func (c *Cloud) Finish(ctx context.Context, n, code string) error {
	c.mu.Lock()
	in := c.in[n]
	s, err := c.service(n)
	c.mu.Unlock()
	if err != nil || in == nil {
		return errors.New("start the sign-in again")
	}
	t, err := s.Finish(ctx, in, code)
	if errors.Is(err, cloud.ErrDenied) {
		return errors.New("this code is not valid")
	}
	if err != nil {
		return err
	}
	c.signedIn(n, in, t)
	return nil
}

func (c *Cloud) signedIn(n string, in *cloud.SignIn, t *cloud.Token) {
	c.mu.Lock()
	if c.in[n] != in {
		c.mu.Unlock()
		return
	}
	l := c.st.Accounts[n]
	l.Token, l.On, l.Error = t, true, ""
	delete(c.in, n)
	delete(c.fail, n)
	for _, j := range c.st.Queue {
		if j.Service == n && j.State == "failed" {
			j.State, j.Error = "waiting", ""
		}
	}
	c.save()
	c.mu.Unlock()
	c.a.Log.Printf("cloud: signed in to %s", n)
	c.look(n)
	c.kick()
}

// SignOut forgets the account on the box, and what still waits for it.
func (c *Cloud) SignOut(n string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.st.Accounts[n]
	if l == nil {
		return errors.New("unknown cloud service")
	}
	l.Token, l.On, l.Error, l.Space = nil, false, "", cloud.Space{}
	delete(c.in, n)
	delete(c.fail, n)
	delete(c.svc, n) // Google: the known folders belong to the account
	keep := c.st.Queue[:0]
	for _, j := range c.st.Queue {
		if j.Service == n {
			_ = os.Remove(c.doneFile(j.ID))
			if j.State == "sending" && c.stop != nil {
				c.stop()
			}
			continue
		}
		keep = append(keep, j)
	}
	c.st.Queue = keep
	c.save()
	c.a.Log.Printf("cloud: signed out of %s", n)
	c.a.Hub.Publish("cloud", nil)
	return nil
}

// Set changes whether new backups go to a service by themselves, and what goes there.
func (c *Cloud) Set(n string, on *bool, what string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if what != "" {
		if what != "jpg" && what != "all" {
			return errors.New("jpg or all")
		}
		c.st.What = what
	}
	if on != nil {
		l := c.st.Accounts[n]
		if l == nil || *on && l.Token == nil {
			return errors.New("sign in first")
		}
		l.On = *on
	}
	c.save()
	c.a.Hub.Publish("cloud", nil)
	return nil
}

// Add puts a folder of a drive in the queue: for one service, or with "" for all that are switched on.
func (c *Cloud) Add(n, medium, folder string) error {
	folder = strings.Trim(path.Clean("/"+folder), "/")
	if folder == "" {
		return errors.New("choose a folder")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	found := false
	for _, s := range cloud.Names {
		l := c.st.Accounts[s]
		if l.Token == nil || n != s && (n != "" || !l.On) {
			continue
		}
		found = true
		var old *CloudJob
		for _, j := range c.st.Queue {
			if j.Service == s && j.Medium == medium && j.Folder == folder && j.What == c.st.What {
				old = j
			}
		}
		if old != nil { // the same one again: only what is new gets sent
			if old.State == "sending" {
				old.again = true
			} else {
				old.State, old.Error, old.Time = "waiting", "", c.a.Now().Unix()
			}
			continue
		}
		c.st.NextID++
		c.st.Queue = append(c.st.Queue, &CloudJob{ID: c.st.NextID, Service: s, Medium: medium, Folder: folder, State: "waiting", Time: c.a.Now().Unix(), What: c.st.What})
	}
	if !found {
		if n == "" {
			return nil
		}
		return errors.New("sign in first")
	}
	// finished ones stay in the list for a while
	for i := 0; len(c.st.Queue) > 40 && i < len(c.st.Queue); {
		if j := c.st.Queue[i]; j.State == "done" {
			_ = os.Remove(c.doneFile(j.ID))
			c.st.Queue = append(c.st.Queue[:i], c.st.Queue[i+1:]...)
		} else {
			i++
		}
	}
	c.save()
	c.kick()
	return nil
}

// Remove takes a folder out of the list. What is in the cloud already stays there.
func (c *Cloud) Remove(id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, j := range c.st.Queue {
		if j.ID == id {
			if j.State == "sending" && c.stop != nil {
				c.stop()
			}
			_ = os.Remove(c.doneFile(id))
			c.st.Queue = append(c.st.Queue[:i], c.st.Queue[i+1:]...)
			c.save()
			break
		}
	}
	c.a.Hub.Publish("cloud", nil)
}

// Retry tries a failed folder again.
func (c *Cloud) Retry(id int) {
	c.mu.Lock()
	for _, j := range c.st.Queue {
		if j.ID == id && j.State == "failed" {
			j.State, j.Error = "waiting", ""
			c.save()
		}
	}
	c.mu.Unlock()
	c.kick()
}

// Hold lets go of the drives for a while: somebody ejects one, or the box switches off.
func (c *Cloud) Hold(d time.Duration) {
	c.mu.Lock()
	c.hold = time.Now().Add(d)
	stop := c.stop
	c.mu.Unlock()
	if stop != nil {
		stop()
		for i := 0; i < 100 && c.Sending(); i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// isOnline: there is a way out of the house. Whether the service answers shows itself.
func isOnline() bool {
	c, err := net.Dial("udp", "1.1.1.1:443") // sends nothing, only asks the routes
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// why tells what the uploads wait for, "" = nothing.
func (c *Cloud) why() string {
	a := c.a
	switch {
	case a.leaving.Load() || time.Now().Before(c.holdUntil()):
		return "pause"
	case a.BackupRunning():
		return "backup"
	case a.Tasks.Busy():
		return "task"
	case a.Meter.Active():
		return "transfer"
	}
	if b := a.batteryStatus(); b != nil && b.State == "discharging" && b.Percent <= 20 {
		return "battery"
	}
	if !c.online() {
		return "offline"
	}
	return ""
}

func (c *Cloud) holdUntil() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.hold }

func (c *Cloud) next() (*CloudJob, string) {
	why := ""
	for _, j := range c.st.Queue {
		if j.State != "waiting" {
			continue
		}
		if c.st.Accounts[j.Service].Token == nil {
			continue
		}
		if d, ok := c.a.Media.Get(j.Medium); !ok || d.Mount == "" {
			why = "drive"
			continue
		}
		return j, ""
	}
	return nil, why
}

func (c *Cloud) set(n CloudNow) {
	c.mu.Lock()
	was := c.now
	c.now = n
	c.mu.Unlock()
	if was.State != n.State || was.Why != n.Why {
		if n.State != "sending" || was.State == "idle" {
			c.a.Log.Printf("cloud: %s", strings.TrimSpace(n.State+" "+n.Why))
		}
	}
	if was != n {
		c.a.Hub.Publish("cloud", nil)
	}
}

// Run works on the queue until ctx ends.
func (c *Cloud) Run(ctx context.Context) {
	pause := time.Duration(0)
	for {
		c.mu.Lock()
		j, missing := c.next()
		c.mu.Unlock()
		wait := 20 * time.Second
		switch why := ""; {
		case j == nil && missing != "":
			c.set(CloudNow{State: "waiting", Why: missing})
		case j == nil:
			c.set(CloudNow{State: "idle"})
			wait = 10 * time.Minute // Add wakes it
		default:
			if why = c.why(); why != "" {
				c.set(CloudNow{State: "waiting", Why: why})
				wait = 3 * time.Second
				break
			}
			wait = 0
			if err := c.send(ctx, j); err != nil {
				var b cloud.Busy
				switch {
				case errors.Is(err, context.Canceled):
					wait = time.Second
				case errors.As(err, &b):
					c.set(CloudNow{State: "waiting", Why: "busy"})
					wait = b.Wait
				default: // the network came and went: longer and longer pauses, up to five minutes
					pause = min(max(2*pause, 5*time.Second), 5*time.Minute)
					c.a.Log.Printf("cloud: %v, again in %s", err, pause)
					c.set(CloudNow{State: "waiting", Why: "network"})
					wait = pause
				}
			} else {
				pause = 0
			}
		}
		if wait == 0 {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		case <-c.wake:
			t.Stop()
		}
	}
}

func (c *Cloud) token(ctx context.Context, n string) (cloud.Service, string, error) {
	c.mu.Lock()
	s, err := c.service(n)
	t := c.st.Accounts[n].Token
	c.mu.Unlock()
	if err != nil {
		return nil, "", err
	}
	if t == nil {
		return nil, "", cloud.ErrSignedIn
	}
	if time.Until(t.Expires) > 2*time.Minute && time.Until(t.Expires) < 24*time.Hour { // a clock that was set back must not keep an old one
		return s, t.Access, nil
	}
	nt, err := s.Renew(ctx, t.Refresh)
	if err != nil {
		return nil, "", err
	}
	if nt.Refresh == "" {
		nt.Refresh = t.Refresh // not every service gives a new one
	}
	c.mu.Lock()
	if l := c.st.Accounts[n]; l.Token == t { // still the same account
		l.Token = nt
		c.save()
	}
	c.mu.Unlock()
	return s, nt.Access, nil
}

// look reads the room in the account.
func (c *Cloud) look(n string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, access, err := c.token(ctx, n)
	if err != nil {
		return
	}
	if sp, err := s.Space(ctx, access); err == nil {
		c.mu.Lock()
		c.st.Accounts[n].Space = sp
		c.mu.Unlock()
	}
}

var cloudJPG = map[string]bool{".jpg": true, ".jpeg": true, ".heic": true, ".heif": true, ".hif": true, ".png": true}

// list finds what has to go. A folder that is gone gives nothing.
func (c *Cloud) list(ctx context.Context, root string, j *CloudJob) ([]string, []cloud.Local, error) {
	top, err := files.Jail(root, j.Folder)
	if err != nil {
		return nil, nil, err
	}
	var rel []string
	var fs_ []cloud.Local
	err = filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == top && os.IsNotExist(err) {
				return errors.New("this folder is no longer on the drive")
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n := d.Name()
		if strings.HasPrefix(n, ".") || strings.HasSuffix(n, ".bbx-part") {
			if d.IsDir() && p != top {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || j.What == "jpg" && !cloudJPG[strings.ToLower(filepath.Ext(n))] {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		r, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = append(rel, filepath.ToSlash(r))
		fs_ = append(fs_, cloud.Local{Path: p, Size: st.Size(), MTime: st.ModTime()})
		return nil
	})
	return rel, fs_, err
}

// send works through one folder. An error means: try again later. What cannot work ends the folder as failed.
func (c *Cloud) send(ctx context.Context, j *CloudJob) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	d, ok := c.a.Media.Get(j.Medium)
	if !ok || d.Mount == "" {
		return errors.New("the drive is gone")
	}
	c.mu.Lock()
	j.State, j.again, c.stop = "sending", false, cancel
	c.began, c.moved = time.Now(), 0
	c.mu.Unlock()
	end := func(state, msg string) {
		c.mu.Lock()
		here := false
		for _, x := range c.st.Queue {
			here = here || x == j
		}
		if !here { // taken out of the list meanwhile
			_ = os.Remove(c.doneFile(j.ID))
		}
		if j.again && state == "done" {
			state = "waiting"
		}
		j.State, j.Error, c.stop = state, msg, nil
		c.save()
		c.mu.Unlock()
		c.a.Hub.Publish("cloud", nil)
	}
	// something more important starts: stop at once, go on later
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if c.why() != "" {
					cancel()
					return
				}
			}
		}
	}()
	rel, list, err := c.list(ctx, d.Mount, j)
	if err != nil {
		if ctx.Err() != nil {
			end("waiting", "")
			return context.Canceled
		}
		if dd, ok := c.a.Media.Get(j.Medium); !ok || dd.Mount == "" {
			end("waiting", "")
			return err
		}
		end("failed", err.Error())
		return nil
	}
	sent := map[string]bool{}
	if b, err := os.ReadFile(c.doneFile(j.ID)); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			sent[l] = true
		}
	}
	key := func(i int) string {
		return fmt.Sprintf("%d %d %q", list[i].Size, list[i].MTime.UnixNano(), rel[i])
	}
	var todo []int
	c.mu.Lock()
	j.Files, j.Bytes, j.Done, j.Sent = len(list), 0, 0, 0
	for i, f := range list {
		j.Bytes += f.Size
		if sent[key(i)] {
			j.Done++
			j.Sent += f.Size
		} else {
			todo = append(todo, i)
		}
	}
	base := j.Sent
	c.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(c.doneFile(j.ID)), 0o700); err != nil {
		end("failed", err.Error())
		return nil
	}
	note, err := os.OpenFile(c.doneFile(j.ID), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		end("failed", err.Error())
		return nil
	}
	defer note.Close()
	bad, badWhy := 0, ""
	for _, i := range todo {
		f := list[i]
		c.set(CloudNow{State: "sending", File: rel[i], MBps: c.speed()})
		var last int64
		progress := func(v int64) {
			c.mu.Lock()
			j.Sent = base + v
			c.moved += v - last
			last = v
			c.mu.Unlock()
			c.set(CloudNow{State: "sending", File: rel[i], MBps: c.speed()})
		}
		err := c.one(ctx, j.Service, rel[i], f, progress)
		if ctx.Err() != nil {
			end("waiting", "")
			return context.Canceled
		}
		var pe *fs.PathError
		switch {
		case err == nil:
			fmt.Fprintln(note, key(i))
			base += f.Size
			c.mu.Lock()
			j.Done++
			j.Sent = base
			c.mu.Unlock()
		case errors.Is(err, cloud.ErrSignedIn):
			c.mu.Lock()
			l := c.st.Accounts[j.Service]
			l.Token, l.Error = nil, err.Error()
			c.mu.Unlock()
			c.a.Log.Printf("cloud: %s: %v", j.Service, err)
			end("waiting", "")
			return nil
		case errors.Is(err, cloud.ErrFull):
			c.a.Log.Printf("cloud: %s is full", j.Service)
			end("failed", err.Error())
			return nil
		case errors.Is(err, cloud.ErrChanged) || errors.Is(err, cloud.ErrDamaged) || errors.As(err, &pe) && !isNet(err):
			bad++ // this file only; the others go on
			badWhy = err.Error()
			c.a.Log.Printf("cloud: %s: %v", rel[i], err)
		default:
			end("waiting", "")
			return err
		}
	}
	if bad > 0 {
		time.Sleep(1500 * time.Millisecond) // a drive that was pulled out is noticed within a second
		if dd, ok := c.a.Media.Get(j.Medium); !ok || dd.Mount == "" {
			end("waiting", "") // pulled out: goes on when it is back
			return errors.New("the drive is gone")
		}
		end("failed", fmt.Sprintf("%d files were not sent: %s", bad, badWhy))
		return nil
	}
	c.a.Log.Printf("cloud: %s is in %s (%d files)", j.Folder, j.Service, len(list))
	end("done", "")
	go c.look(j.Service)
	return nil
}

func isNet(err error) bool { var ne net.Error; return errors.As(err, &ne) }

// one sends a file unless it is there. A damaged one is sent once more at once.
func (c *Cloud) one(ctx context.Context, n, remote string, f cloud.Local, sent func(int64)) error {
	for try := 0; ; try++ {
		s, access, err := c.token(ctx, n)
		if err != nil {
			return err
		}
		has, err := s.Has(ctx, access, remote, f)
		if err == nil && !has {
			err = s.Upload(ctx, access, remote, f, sent)
		}
		switch {
		case errors.Is(err, cloud.ErrSignedIn) && try == 0: // the token ran out early: a new one, once
			c.mu.Lock()
			if t := c.st.Accounts[n].Token; t != nil {
				u := *t
				u.Expires = time.Time{}
				c.st.Accounts[n].Token = &u
			}
			c.mu.Unlock()
		case errors.Is(err, cloud.ErrDamaged) && try < 2:
		default:
			return err
		}
	}
}

func (c *Cloud) speed() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := time.Since(c.began).Seconds()
	if s < 1 {
		return c.now.MBps
	}
	return float64(int(float64(c.moved)/1e5/s)) / 10
}

// cloudBackup is called after a complete backup and when a camera sent a photo.
func (a *App) cloudBackup(d media.Device, folder string) {
	if err := a.Cloud.Add("", d.ID, folder); err != nil {
		a.Log.Printf("cloud: %v", err)
	}
}
