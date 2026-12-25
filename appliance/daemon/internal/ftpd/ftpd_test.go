package ftpd

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type client struct {
	t *testing.T
	c net.Conn
	r *bufio.Reader
}

func (c *client) read() string {
	c.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := c.r.ReadString('\n')
	if err != nil {
		c.t.Fatal("read:", err)
	}
	return strings.TrimRight(line, "\r\n")
}

// cmd sends a command and returns the final reply line (multi-line replies are read to their end).
func (c *client) cmd(format string, a ...any) string {
	fmt.Fprintf(c.c, format+"\r\n", a...)
	l := c.read()
	if len(l) > 3 && l[3] == '-' {
		for {
			n := c.read()
			if strings.HasPrefix(n, l[:3]+" ") {
				return n
			}
		}
	}
	return l
}

func (c *client) expect(prefix, format string, a ...any) string {
	c.t.Helper()
	l := c.cmd(format, a...)
	if !strings.HasPrefix(l, prefix) {
		c.t.Fatalf("%s -> %q, want %s…", fmt.Sprintf(format, a...), l, prefix)
	}
	return l
}

func (c *client) final(prefix string) {
	c.t.Helper()
	if l := c.read(); !strings.HasPrefix(l, prefix) {
		c.t.Fatalf("got %q, want %s…", l, prefix)
	}
}

var pasvRe = regexp.MustCompile(`\|\|\|(\d+)\|`)

func (c *client) dataConn() net.Conn {
	l := c.expect("229", "EPSV")
	port, _ := strconv.Atoi(pasvRe.FindStringSubmatch(l)[1])
	dc, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		c.t.Fatal(err)
	}
	return dc
}

func (c *client) get(cmd string) string {
	dc := c.dataConn()
	c.expect("150", "%s", cmd)
	b, _ := io.ReadAll(dc)
	dc.Close()
	c.final("226")
	return string(b)
}

func start(t *testing.T) (*client, string, string, func()) {
	d := t.TempDir()
	drive, card := filepath.Join(d, "drive"), filepath.Join(d, "card")
	os.MkdirAll(filepath.Join(drive, "Wedding"), 0o755)
	os.MkdirAll(card, 0o755)
	os.WriteFile(filepath.Join(drive, "Wedding", "a.jpg"), []byte("0123456789"), 0o644)
	os.WriteFile(filepath.Join(card, "IMG_1.JPG"), []byte("raw"), 0o644)
	os.WriteFile(filepath.Join(d, "secret.txt"), []byte("no"), 0o644)
	os.Symlink(filepath.Join(d, "secret.txt"), filepath.Join(drive, "link"))
	s := New(Config{
		Mounts: func() []Mount { return []Mount{{"Backup", drive, false}, {"EOS_DIGITAL", card, true}} },
		Auth:   func(u, p string) bool { return u == "bbx" && p == "pw" },
		Idle:   30 * time.Second,
	})
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go s.Serve(ln)
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, c: conn, r: bufio.NewReader(conn)}
	if l := c.read(); !strings.HasPrefix(l, "220") {
		t.Fatal(l)
	}
	return c, drive, card, func() { conn.Close(); s.Close() }
}

func login(c *client) {
	c.expect("331", "USER bbx")
	c.expect("230", "PASS pw")
}

func TestLoginIsRequiredAndWrongPasswordFails(t *testing.T) {
	c, _, _, done := start(t)
	defer done()
	c.expect("530", "LIST")
	c.expect("331", "USER bbx")
	c.expect("530", "PASS nope")
	c.expect("530", "PWD")
	c.expect("331", "USER bbx")
	c.expect("230", "PASS pw")
	c.expect("257", "PWD")
}

func TestListingBrowseDownloadAndResume(t *testing.T) {
	c, _, _, done := start(t)
	defer done()
	login(c)
	root := c.get("LIST")
	if !strings.Contains(root, "Backup") || !strings.Contains(root, "EOS_DIGITAL") || !strings.Contains(root, "drwx") {
		t.Fatalf("root listing: %q", root)
	}
	c.expect("250", "CWD Backup/Wedding")
	if l := c.expect("257", "PWD"); !strings.Contains(l, `"/Backup/Wedding"`) {
		t.Fatal(l)
	}
	if got := c.get("NLST"); strings.TrimSpace(got) != "a.jpg" {
		t.Fatalf("%q", got)
	}
	if got := c.get("MLSD"); !strings.Contains(got, "type=file;size=10;") {
		t.Fatalf("%q", got)
	}
	c.expect("213 10", "SIZE a.jpg")
	c.expect("213 20", "MDTM a.jpg")
	if got := c.get("RETR a.jpg"); got != "0123456789" {
		t.Fatalf("%q", got)
	}
	c.expect("350", "REST 4")
	if got := c.get("RETR a.jpg"); got != "456789" {
		t.Fatalf("resume: %q", got)
	}
	c.expect("250", "CDUP")
	if l := c.expect("257", "PWD"); !strings.Contains(l, `"/Backup"`) {
		t.Fatal(l)
	}
}

func TestUploadResumeMkdirRenameDelete(t *testing.T) {
	c, drive, _, done := start(t)
	defer done()
	login(c)
	c.expect("257", "MKD /Backup/New")
	dc := c.dataConn()
	c.expect("150", "STOR /Backup/New/b.bin")
	dc.Write([]byte("hello "))
	dc.Close()
	c.final("226")
	dc = c.dataConn()
	c.expect("350", "REST 6")
	c.expect("150", "STOR /Backup/New/b.bin")
	dc.Write([]byte("world"))
	dc.Close()
	c.final("226")
	if b, _ := os.ReadFile(filepath.Join(drive, "New", "b.bin")); string(b) != "hello world" {
		t.Fatalf("%q", b)
	}
	c.expect("350", "RNFR /Backup/New/b.bin")
	c.expect("250", "RNTO /Backup/New/c.bin")
	c.expect("550", "DELE /Backup/New/b.bin")
	c.expect("550", "RMD /Backup/New") // not empty
	c.expect("250", "DELE /Backup/New/c.bin")
	c.expect("250", "RMD /Backup/New")
	if _, err := os.Stat(filepath.Join(drive, "New")); err == nil {
		t.Fatal("folder not removed")
	}
}

func TestCardsAreReadOnlyAndTheRootCannotBeChanged(t *testing.T) {
	c, _, card, done := start(t)
	defer done()
	login(c)
	c.expect("550", "MKD /EOS_DIGITAL/x")
	c.expect("550", "DELE /EOS_DIGITAL/IMG_1.JPG")
	c.expect("550", "RNFR /EOS_DIGITAL/IMG_1.JPG")
	dc := c.dataConn()
	c.expect("550", "STOR /EOS_DIGITAL/new.jpg")
	dc.Close()
	if _, err := os.Stat(filepath.Join(card, "new.jpg")); err == nil {
		t.Fatal("wrote to a card")
	}
	if b, _ := os.ReadFile(filepath.Join(card, "IMG_1.JPG")); string(b) != "raw" {
		t.Fatal("card file changed")
	}
	c.expect("550", "MKD /Rogue")
	c.expect("550", "DELE /Backup") // a drive itself
	c.expect("550", "RMD /Backup")
}

func TestCannotLeaveTheDrives(t *testing.T) {
	c, _, _, done := start(t)
	defer done()
	login(c)
	c.expect("250", "CWD /Backup")
	c.expect("550", "SIZE /Backup/link")     // symlink to a file outside
	c.expect("550", "SIZE ../../secret.txt") // dot-dots stop at the virtual root
	c.expect("550", "SIZE /../secret.txt")
	dc := c.dataConn()
	c.expect("550", "RETR link")
	dc.Close()
	c.expect("550", "CWD /nonexistent")
}

func TestTooManyClients(t *testing.T) {
	c, _, _, done := start(t)
	defer done()
	login(c)
	c.expect("425", "LIST") // no PASV first
	c.expect("221", "QUIT")
}

func TestActiveModeOnlyToTheClientItself(t *testing.T) {
	c, _, _, stop := start(t)
	defer stop()
	login(c)
	c.expect("501", "PORT 127,0,0,1,0,22")
	c.expect("501", "PORT rubbish")
	for _, cmd := range []string{"PORT 8,8,8,8,%d,%d", "EPRT |1|8.8.8.8|%d|"} { // a foreign address: the box still comes to us
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		p := ln.Addr().(*net.TCPAddr).Port
		if strings.HasPrefix(cmd, "PORT") {
			c.expect("200", cmd, p>>8, p&255)
		} else {
			c.expect("200", cmd, p)
		}
		got := make(chan string)
		go func() { d, _ := ln.Accept(); b, _ := io.ReadAll(d); got <- string(b) }()
		c.expect("150", "NLST /")
		c.final("226")
		if len(<-got) == 0 {
			t.Fatal("no listing")
		}
		ln.Close()
	}
}

func TestCameraInbox(t *testing.T) {
	dir := t.TempDir()
	var took []string
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	s := New(Config{Mounts: func() []Mount { return []Mount{{Name: "SECRET", Path: t.TempDir()}} }, Auth: func(u, p string) bool { return p == "pw" },
		Inbox: func(u string) *Inbox {
			if u != "camera" {
				return nil
			}
			return &Inbox{Dir: func() (string, error) { return dir, nil }, Took: func(p string) { took = append(took, p) }}
		}})
	go s.Serve(ln)
	defer s.Close()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t, conn, bufio.NewReader(conn)}
	c.read()
	c.expect("331", "USER camera")
	c.expect("230", "PASS pw")
	put := func(name, data, want string) {
		t.Helper()
		d := c.dataConn()
		c.expect("150", "STOR %s", name)
		io.WriteString(d, data)
		if want == "" { // the camera is gone in the middle
			d.(*net.TCPConn).SetLinger(0)
			d.Close()
			c.final("451")
			return
		}
		d.Close()
		c.final("226")
		if b, _ := os.ReadFile(filepath.Join(dir, want)); string(b) != data {
			t.Fatalf("%s: %q", want, b)
		}
	}
	c.expect("257", "MKD /DCIM")
	c.expect("257", "MKD /DCIM") // the camera makes its folder every time
	c.expect("250", "CWD DCIM")
	put("DSC0001.ARW", "one", "DCIM/DSC0001.ARW")
	put("DSC0001.ARW", "one", "DCIM/DSC0001.ARW")
	put("DSC0001.ARW", "two", "DCIM/DSC0001_2.ARW")
	put("DSC0002.ARW", "half", "")
	c.expect("550", "DELE DSC0001.ARW")
	c.expect("502", "APPE DSC0001.ARW")
	c.expect("502", "REST 2")
	c.expect("550", "RNFR /")
	if c.cmd("CWD /../../SECRET")[0] != '5' {
		t.Fatal("a camera leaves its folder")
	}
	l, _ := os.ReadDir(filepath.Join(dir, "DCIM"))
	if len(l) != 2 || len(took) != 3 {
		t.Fatal(l, took)
	}
}
