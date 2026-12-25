// Package ftpd is a small FTP server for the Backup Box, written with the standard library only.
//
// What it shows: one virtual root whose folders are the connected drives and cards (by name). Every
// path is resolved with files.Jail, so nothing outside a drive is reachable, not even through links.
// Cards are read-only. The login is the box's own file-transfer user and password. A camera has a login of its own: it
// sees one folder (an inbox), where nothing can be deleted or replaced. In active mode (PORT, EPRT) the box connects only
// to the address the client itself comes from: no bounce attacks. FTP is not encrypted: it is off by default
// and meant for a cable or a trusted network.
package ftpd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bbxd/internal/files"
)

// Mount is one drive in the virtual root.
type Mount struct {
	Name string // folder name seen by the client
	Path string // where it is mounted
	RO   bool   // cards: nothing may be changed
}

// Inbox is what a camera sees instead of the drives: one folder to put photos into.
type Inbox struct {
	Dir  func() (string, error) // the folder, made if needed; an error is told to the camera
	Took func(path string)      // a file is there completely
}

// Config wires the server to the box.
type Config struct {
	Mounts   func() []Mount
	Inbox    func(user string) *Inbox // nil for users that see the drives
	Auth     func(user, pass string) bool
	Log      *log.Logger
	MaxConns int           // default 4
	Idle     time.Duration // control connection idle timeout, default 5 minutes
}

// Server serves FTP on a listener.
type Server struct {
	cfg  Config
	mu   sync.Mutex
	ln   net.Listener
	conn map[net.Conn]struct{}
	sem  chan struct{}
	wg   sync.WaitGroup
}

// New creates a server.
func New(cfg Config) *Server {
	if cfg.MaxConns <= 0 {
		cfg.MaxConns = 4
	}
	if cfg.Idle <= 0 {
		cfg.Idle = 5 * time.Minute
	}
	if cfg.Log == nil {
		cfg.Log = log.New(io.Discard, "", 0)
	}
	return &Server{cfg: cfg, conn: map[net.Conn]struct{}{}, sem: make(chan struct{}, cfg.MaxConns)}
}

// Serve accepts clients until the listener is closed.
func (s *Server) Serve(ln net.Listener) error {
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	for {
		c, err := ln.Accept()
		if err != nil {
			s.wg.Wait()
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		select {
		case s.sem <- struct{}{}:
		default:
			c.Write([]byte("421 Too many connections\r\n"))
			c.Close()
			continue
		}
		s.mu.Lock()
		s.conn[c] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer func() {
				<-s.sem
				s.mu.Lock()
				delete(s.conn, c)
				s.mu.Unlock()
			}()
			(&session{s: s, c: c}).run()
		}()
	}
}

// Close stops listening and drops every client.
func (s *Server) Close() {
	s.mu.Lock()
	if s.ln != nil {
		s.ln.Close()
	}
	for c := range s.conn {
		c.Close()
	}
	s.mu.Unlock()
}

type session struct {
	s      *Server
	c      net.Conn
	r      *bufio.Reader
	user   string
	authed bool
	cwd    string
	rnfr   string
	rest   int64
	pasv   net.Listener
	active string // where an active client waits
	inbox  *Inbox
	fails  int
}

func (x *session) reply(format string, a ...any) {
	fmt.Fprintf(x.c, format+"\r\n", a...)
}

func (x *session) run() {
	defer x.c.Close()
	defer x.closePasv()
	x.r = bufio.NewReaderSize(x.c, 4096)
	x.cwd = "/"
	x.reply("220 Backup Box FTP ready")
	for {
		x.c.SetReadDeadline(time.Now().Add(x.s.cfg.Idle))
		line, isPrefix, err := x.r.ReadLine()
		if err != nil {
			return
		}
		if isPrefix {
			x.reply("500 Line too long")
			return
		}
		cmd, arg, _ := strings.Cut(strings.TrimSpace(string(line)), " ")
		cmd = strings.ToUpper(cmd)
		if !x.dispatch(cmd, arg) {
			return
		}
	}
}

func (x *session) dispatch(cmd, arg string) bool {
	switch cmd {
	case "USER":
		x.user, x.authed = arg, false
		x.reply("331 Password required")
		return true
	case "PASS":
		if x.user == "" {
			x.reply("503 Send USER first")
			return true
		}
		if x.s.cfg.Auth != nil && x.s.cfg.Auth(x.user, arg) {
			x.authed, x.cwd, x.inbox = true, "/", nil
			if x.s.cfg.Inbox != nil {
				x.inbox = x.s.cfg.Inbox(x.user)
			}
			x.reply("230 Logged in")
			return true
		}
		x.fails++
		time.Sleep(time.Second) // slows guessing down
		x.reply("530 Login incorrect")
		return x.fails < 3
	case "QUIT":
		x.reply("221 Goodbye")
		return false
	case "NOOP":
		x.reply("200 OK")
		return true
	case "SYST":
		x.reply("215 UNIX Type: L8")
		return true
	case "FEAT":
		x.reply("211-Features:\r\n UTF8\r\n SIZE\r\n MDTM\r\n REST STREAM\r\n MLST type*;size*;modify*;\r\n EPSV\r\n211 End")
		return true
	case "OPTS":
		x.reply("200 OK")
		return true
	}
	if !x.authed {
		x.reply("530 Please log in")
		return true
	}
	switch cmd {
	case "PWD", "XPWD":
		x.reply(`257 "%s" is the current directory`, strings.ReplaceAll(x.cwd, `"`, `""`))
	case "CWD", "XCWD":
		p, m, err := x.resolve(arg)
		if err != nil || !x.isDir(p, m) {
			x.reply("550 No such directory")
			break
		}
		x.cwd = x.virt(arg)
		x.reply("250 Directory changed")
	case "CDUP", "XCUP":
		x.cwd = path.Dir(x.cwd)
		x.reply("250 Directory changed")
	case "TYPE":
		x.reply("200 Type set")
	case "MODE", "STRU":
		x.reply("200 OK")
	case "PORT", "EPRT":
		x.port(cmd == "EPRT", arg)
	case "PASV":
		x.passive(false)
	case "EPSV":
		x.passive(true)
	case "REST":
		n, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || n < 0 {
			x.reply("501 Bad offset")
			break
		}
		if x.inbox != nil && n > 0 { // a photo is taken whole or not at all
			x.reply("502 Send the whole file")
			break
		}
		x.rest = n
		x.reply("350 Restarting at %d", n)
	case "LIST", "NLST", "MLSD":
		x.list(cmd, arg)
	case "RETR":
		x.retr(arg)
	case "STOR", "APPE":
		x.stor(arg, cmd == "APPE")
	case "DELE":
		x.remove(arg, false)
	case "RMD", "XRMD":
		x.remove(arg, true)
	case "MKD", "XMKD":
		x.mkd(arg)
	case "RNFR":
		p, m, err := x.resolve(arg)
		if err != nil || m == nil || m.RO || p == m.Path {
			x.reply("550 Cannot rename this")
			break
		}
		if _, err := os.Lstat(p); err != nil {
			x.reply("550 No such file")
			break
		}
		x.rnfr = p
		x.reply("350 Ready for the new name")
	case "RNTO":
		from := x.rnfr
		x.rnfr = ""
		p, m, err := x.resolve(arg)
		if from == "" || err != nil || m == nil || m.RO || p == m.Path {
			x.reply("550 Cannot rename to this")
			break
		}
		if _, err := os.Lstat(p); err == nil {
			x.reply("550 A file with that name exists")
			break
		}
		if err := os.Rename(from, p); err != nil {
			x.reply("550 %s", errText(err))
			break
		}
		x.reply("250 Renamed")
	case "SIZE":
		p, _, err := x.resolve(arg)
		st, e2 := os.Stat(p)
		if err != nil || e2 != nil || st.IsDir() {
			x.reply("550 No such file")
			break
		}
		x.reply("213 %d", st.Size())
	case "MDTM":
		p, _, err := x.resolve(arg)
		st, e2 := os.Stat(p)
		if err != nil || e2 != nil {
			x.reply("550 No such file")
			break
		}
		x.reply("213 %s", st.ModTime().UTC().Format("20060102150405"))
	default:
		x.reply("502 Command not implemented")
	}
	return true
}

func errText(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return err.Error()
}

// virt makes an absolute, cleaned virtual path from what the client sent.
func (x *session) virt(arg string) string {
	if !strings.HasPrefix(arg, "/") {
		arg = x.cwd + "/" + arg
	}
	return path.Clean(arg)
}

// resolve maps a virtual path to a real path inside a drive. The virtual root gives ("", nil, nil).
func (x *session) resolve(arg string) (string, *Mount, error) {
	v := x.virt(arg)
	if x.inbox != nil {
		d, err := x.inbox.Dir()
		if err != nil {
			return "", nil, err
		}
		p, err := files.Jail(d, strings.TrimPrefix(v, "/"))
		return p, &Mount{Path: d}, err
	}
	if v == "/" {
		return "", nil, nil
	}
	parts := strings.SplitN(strings.TrimPrefix(v, "/"), "/", 2)
	for _, m := range x.s.cfg.Mounts() {
		if m.Name == parts[0] {
			mm := m
			rel := ""
			if len(parts) > 1 {
				rel = parts[1]
			}
			p, err := files.Jail(mm.Path, rel)
			if err != nil {
				return "", nil, err
			}
			return p, &mm, nil
		}
	}
	return "", nil, os.ErrNotExist
}

func (x *session) isDir(p string, m *Mount) bool {
	if m == nil {
		return true
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ---- data connection (passive only) ----

func (x *session) closePasv() {
	if x.pasv != nil {
		x.pasv.Close()
		x.pasv = nil
	}
}

// port notes where an active client waits. Only its own address counts, whatever it writes.
func (x *session) port(ext bool, arg string) {
	n, ok := 0, false
	if ext { // |1|132.235.1.2|6275|
		if l := strings.Split(arg, "|"); len(l) == 5 {
			v, err := strconv.Atoi(l[3])
			n, ok = v, err == nil
		}
	} else if l := strings.Split(arg, ","); len(l) == 6 {
		a, e1 := strconv.Atoi(strings.TrimSpace(l[4]))
		b, e2 := strconv.Atoi(strings.TrimSpace(l[5]))
		n, ok = a<<8+b, e1 == nil && e2 == nil && a >= 0 && a < 256 && b >= 0 && b < 256
	}
	if !ok || n < 1024 || n > 65535 { // no camera waits on a port of a service
		x.reply("501 Bad address")
		return
	}
	x.closePasv()
	host, _, _ := net.SplitHostPort(x.c.RemoteAddr().String())
	x.active = net.JoinHostPort(host, strconv.Itoa(n))
	x.reply("200 OK")
}

func (x *session) passive(ext bool) {
	x.closePasv()
	x.active = ""
	host, _, _ := net.SplitHostPort(x.c.LocalAddr().String())
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		x.reply("425 Cannot open a data port")
		return
	}
	x.pasv = ln
	port := ln.Addr().(*net.TCPAddr).Port
	if ext {
		x.reply("229 Entering Extended Passive Mode (|||%d|)", port)
		return
	}
	ip := net.ParseIP(host).To4()
	if ip == nil {
		x.closePasv()
		x.reply("522 Use EPSV")
		return
	}
	x.reply("227 Entering Passive Mode (%d,%d,%d,%d,%d,%d)", ip[0], ip[1], ip[2], ip[3], port>>8, port&255)
}

// data waits for the client to connect to the passive port; only the control client's address is accepted.
func (x *session) data() (net.Conn, error) {
	if to := x.active; to != "" {
		x.active = ""
		c, err := net.DialTimeout("tcp", to, 15*time.Second)
		if err != nil {
			x.reply("425 No data connection")
		}
		return c, err
	}
	ln := x.pasv
	if ln == nil {
		x.reply("425 Use PASV or EPSV first")
		return nil, errors.New("no passive port")
	}
	x.pasv = nil
	defer ln.Close()
	want, _, _ := net.SplitHostPort(x.c.RemoteAddr().String())
	ln.(*net.TCPListener).SetDeadline(time.Now().Add(30 * time.Second))
	for {
		c, err := ln.Accept()
		if err != nil {
			x.reply("425 No data connection")
			return nil, err
		}
		if got, _, _ := net.SplitHostPort(c.RemoteAddr().String()); got != want {
			c.Close()
			continue
		}
		return c, nil
	}
}

// ---- commands ----

func (x *session) list(cmd, arg string) {
	if strings.HasPrefix(arg, "-") { // clients send "LIST -a"
		_, arg, _ = strings.Cut(arg, " ")
	}
	p, m, err := x.resolve(arg)
	if err != nil {
		x.reply("550 No such directory")
		return
	}
	var ents []entry
	if m == nil {
		for _, mt := range x.s.cfg.Mounts() {
			ents = append(ents, entry{name: mt.Name, dir: true, mod: time.Now()})
		}
	} else {
		des, err := os.ReadDir(p)
		if err != nil {
			x.reply("550 %s", errText(err))
			return
		}
		for _, de := range des {
			if x.inbox != nil && strings.HasPrefix(de.Name(), ".incoming-") {
				continue
			}
			if info, err := de.Info(); err == nil {
				ents = append(ents, entry{name: de.Name(), dir: info.IsDir(), size: info.Size(), mod: info.ModTime()})
			}
		}
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].name < ents[j].name })
	dc, err := x.data()
	if err != nil {
		return
	}
	x.reply("150 Here comes the listing")
	w := bufio.NewWriter(dc)
	for _, e := range ents {
		switch cmd {
		case "NLST":
			fmt.Fprintf(w, "%s\r\n", e.name)
		case "MLSD":
			typ := "file"
			if e.dir {
				typ = "dir"
			}
			fmt.Fprintf(w, "type=%s;size=%d;modify=%s; %s\r\n", typ, e.size, e.mod.UTC().Format("20060102150405"), e.name)
		default:
			fmt.Fprintf(w, "%s\r\n", e.unix())
		}
	}
	err = w.Flush()
	dc.Close()
	if err != nil {
		x.reply("426 Transfer aborted")
		return
	}
	x.reply("226 Done")
}

type entry struct {
	name string
	dir  bool
	size int64
	mod  time.Time
}

func (e entry) unix() string {
	mode := "-rw-r--r--"
	if e.dir {
		mode = "drwxr-xr-x"
	}
	ts := e.mod.Format("Jan _2 15:04")
	if time.Since(e.mod) > 180*24*time.Hour {
		ts = e.mod.Format("Jan _2  2006")
	}
	return fmt.Sprintf("%s 1 ftp ftp %d %s %s", mode, e.size, ts, e.name)
}

func (x *session) retr(arg string) {
	p, m, err := x.resolve(arg)
	if err != nil || m == nil {
		x.reply("550 No such file")
		return
	}
	f, err := os.Open(p)
	if err != nil {
		x.reply("550 %s", errText(err))
		return
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.IsDir() {
		x.reply("550 Not a file")
		return
	}
	off := x.rest
	x.rest = 0
	if off > 0 {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			x.reply("554 Bad restart offset")
			return
		}
	}
	dc, err := x.data()
	if err != nil {
		return
	}
	x.reply("150 Sending the file")
	_, err = copyIdle(dc, f, dc)
	dc.Close()
	if err != nil {
		x.reply("426 Transfer aborted")
		return
	}
	x.reply("226 Done")
}

// take receives a photo from a camera. It gets its name only when it is complete, and never the name of another photo:
// cameras start again at 0001 one day.
func (x *session) take(arg string) {
	x.rest = 0
	p, m, err := x.resolve(arg)
	if err != nil || p == m.Path {
		x.reply("550 Cannot write there")
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".incoming-*")
	if err != nil {
		x.reply("550 %s", errText(err))
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp) // gone already when all went well
	defer f.Close()
	dc, err := x.data()
	if err != nil {
		return
	}
	x.reply("150 Ready to receive")
	_, err = copyIdle(f, dc, dc)
	dc.Close()
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		p, err = place(tmp, p)
	}
	if err != nil {
		x.reply("451 %s", errText(err))
		return
	}
	x.reply("226 Done")
	if x.inbox.Took != nil {
		x.inbox.Took(p)
	}
}

// place gives the file its name, or name_2, name_3 if another photo has it. The same photo sent twice is kept once.
func place(tmp, p string) (string, error) {
	ext := filepath.Ext(p)
	base, to := strings.TrimSuffix(p, ext), p
	for n := 2; n < 10000; n++ {
		st, err := os.Lstat(to)
		if os.IsNotExist(err) {
			return to, os.Rename(tmp, to)
		}
		if err == nil && st.Mode().IsRegular() && alike(tmp, to) {
			return to, nil
		}
		to = fmt.Sprintf("%s_%d%s", base, n, ext)
	}
	return "", errors.New("too many files with this name")
}

func alike(a, b string) bool {
	x, e1 := os.Stat(a)
	y, e2 := os.Stat(b)
	if e1 != nil || e2 != nil || x.Size() != y.Size() {
		return false
	}
	f, e1 := os.Open(a)
	g, e2 := os.Open(b)
	if e1 == nil {
		defer f.Close()
	}
	if e2 == nil {
		defer g.Close()
	}
	if e1 != nil || e2 != nil {
		return false
	}
	p, q := make([]byte, 256<<10), make([]byte, 256<<10)
	for {
		n, e1 := io.ReadFull(f, p)
		m, e2 := io.ReadFull(g, q)
		if n != m || !bytes.Equal(p[:n], q[:m]) {
			return false
		}
		if e1 != nil || e2 != nil {
			return (e1 == io.EOF || e1 == io.ErrUnexpectedEOF) && e1 == e2
		}
	}
}

func (x *session) stor(arg string, appendMode bool) {
	if x.inbox != nil {
		if appendMode {
			x.reply("502 Send the whole file")
			return
		}
		x.take(arg)
		return
	}
	p, m, err := x.resolve(arg)
	if err != nil || m == nil || p == m.Path {
		x.reply("550 Cannot write there")
		return
	}
	if m.RO {
		x.reply("550 This drive is read-only")
		return
	}
	flags := os.O_WRONLY | os.O_CREATE
	off := x.rest
	x.rest = 0
	switch {
	case appendMode:
		flags |= os.O_APPEND
	case off == 0:
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(p, flags, 0o644)
	if err != nil {
		x.reply("550 %s", errText(err))
		return
	}
	defer f.Close()
	if off > 0 && !appendMode {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			x.reply("554 Bad restart offset")
			return
		}
	}
	dc, err := x.data()
	if err != nil {
		return
	}
	x.reply("150 Ready to receive")
	_, err = copyIdle(f, dc, dc)
	dc.Close()
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		x.reply("451 %s", errText(err))
		return
	}
	x.reply("226 Done")
}

func (x *session) remove(arg string, dir bool) {
	if x.inbox != nil {
		x.reply("550 Photos on the box cannot be deleted from here")
		return
	}
	p, m, err := x.resolve(arg)
	if err != nil || m == nil || p == m.Path {
		x.reply("550 Cannot remove this")
		return
	}
	if m.RO {
		x.reply("550 This drive is read-only")
		return
	}
	st, err := os.Lstat(p)
	if err != nil {
		x.reply("550 No such file")
		return
	}
	if st.IsDir() != dir {
		x.reply("550 Wrong kind of item")
		return
	}
	if err = os.Remove(p); err != nil { // a folder must be empty: the client deletes its contents first
		x.reply("550 %s", errText(err))
		return
	}
	x.reply("250 Removed")
}

func (x *session) mkd(arg string) {
	p, m, err := x.resolve(arg)
	if err != nil || m == nil || p == m.Path {
		x.reply("550 Cannot create a folder there")
		return
	}
	if m.RO {
		x.reply("550 This drive is read-only")
		return
	}
	if err := os.Mkdir(p, 0o755); err != nil && !(x.inbox != nil && os.IsExist(err)) {
		x.reply("550 %s", errText(err))
		return
	}
	x.reply(`257 "%s" created`, strings.ReplaceAll(x.virt(arg), `"`, `""`))
}

// copyIdle copies and pushes the deadline of c forward after every chunk, so a stalled client is
// dropped after a minute but a long transfer is not.
func copyIdle(dst io.Writer, src io.Reader, c net.Conn) (int64, error) {
	buf := make([]byte, 128<<10)
	var n int64
	for {
		c.SetDeadline(time.Now().Add(time.Minute))
		r, err := src.Read(buf)
		if r > 0 {
			w, werr := dst.Write(buf[:r])
			n += int64(w)
			if werr != nil {
				return n, werr
			}
		}
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}
