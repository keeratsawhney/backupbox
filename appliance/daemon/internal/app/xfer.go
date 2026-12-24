package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbxd/internal/transfer"
)

// XferHelper brings the file transfer mode up and down when the Ethernet cable comes and goes:
// an address on the cable, a tiny DHCP server when the computer is connected directly, and Samba.
type XferHelper interface {
	Up(user, password, host string) (addr string, err error)
	Down()
}

// xferTick is called every second with the cable state; it starts and stops the helper on changes.
func (a *App) xferTick(link bool) {
	if a.Xfer == nil || a.leaving.Load() {
		return
	}
	a.mu.Lock()
	was := a.xferUp
	if mac := a.Settings.Get().MacMode; mac != a.xferMac {
		a.xferMac, a.xferRedo = mac, true
	}
	// new logins and settings wait for the end of a copy that is running
	if a.xferRedo && was && link && a.Meter.Active() {
		a.mu.Unlock()
		return
	}
	redo := a.xferRedo && was && link
	a.xferRedo = false
	if redo {
		a.xferUp, was = false, false
	}
	a.mu.Unlock()
	if redo {
		a.Xfer.Down()
	}
	switch {
	case link && !was:
		id := a.Logins()
		addr, err := a.Xfer.Up(id.SMBUser, id.SMBPassword, id.Hostname)
		if err != nil {
			a.Log.Printf("file transfer mode could not start: %v", err)
			return
		}
		a.mu.Lock()
		a.xferUp, a.xferAddr = true, addr
		a.mu.Unlock()
		a.Log.Printf("file transfer mode is on (%s)", addr)
	case !link && was:
		a.Xfer.Down()
		a.mu.Lock()
		a.xferUp, a.xferAddr = false, ""
		a.mu.Unlock()
		a.Log.Printf("file transfer mode is off")
	}
}

// ExecXfer drives udhcpc / ip / dnsmasq / smbpasswd / smbd. Needs the real box: untested here (the
// Samba configuration text and the speed meter are tested).
type ExecXfer struct {
	Iface, MediaBase, DataDir, Dir string
	Mac                            func() bool // Mac mode is switched on
	mu                             sync.Mutex
	procs                          []*exec.Cmd
}

// SystemUser is the user of the system that Samba logs in as (board/bbx/users.table).
const SystemUser = "bbx"

// DirectAddr is the box's address when the computer is plugged straight in and nothing hands out addresses.
const DirectAddr = "192.168.7.1"

func (e *ExecXfer) run(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

// Up configures the cable and starts Samba.
func (e *ExecXfer) Up(user, password, host string) (string, error) {
	if err := os.MkdirAll(e.Dir, 0o700); err != nil {
		return "", err
	}
	for _, d := range []string{"/run/samba", filepath.Join(e.DataDir, "samba")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return "", err
		}
	}
	_ = e.run("ip", "link", "set", e.Iface, "up")
	addr := ""
	// a router or a computer that shares its connection hands out an address: use it
	if e.run("udhcpc", "-i", e.Iface, "-n", "-q", "-t", "3", "-T", "1") == nil {
		addr = ifaceAddr(e.Iface)
	}
	if addr == "" { // direct cable: the box hands out addresses itself
		_ = e.run("ip", "addr", "flush", "dev", e.Iface)
		if err := e.run("ip", "addr", "add", DirectAddr+"/24", "dev", e.Iface); err != nil {
			return "", err
		}
		addr = DirectAddr
		dm := exec.Command("dnsmasq", "-k", "--port=0", "--conf-file=/dev/null", "--interface="+e.Iface, "--bind-interfaces",
			"--dhcp-range=192.168.7.10,192.168.7.50,255.255.255.0,12h",
			"--dhcp-option=3", "--dhcp-option=6") // no router, no DNS: the computer keeps its internet over Wi-Fi
		if err := dm.Start(); err != nil {
			return "", fmt.Errorf("dhcp: %w", err)
		}
		e.add(dm)
	}
	// the owner's user name stands for the one system user (made in the image, /etc is read-only)
	if err := os.WriteFile(transfer.UserMap, []byte("!"+SystemUser+" = "+user+"\n"), 0o600); err != nil {
		return "", err
	}
	conf := filepath.Join(e.Dir, "smb.conf")
	if err := os.WriteFile(conf, []byte(transfer.SambaConf(SystemUser, e.MediaBase, host, e.Iface, e.Mac != nil && e.Mac())), 0o600); err != nil {
		return "", err
	}
	// the password goes in over stdin, never on a command line
	pw := exec.Command("smbpasswd", "-c", conf, "-a", "-s", SystemUser)
	pw.Stdin = strings.NewReader(password + "\n" + password + "\n")
	if err := pw.Run(); err != nil {
		e.Down()
		return "", fmt.Errorf("smbpasswd: %w", err)
	}
	sm := exec.Command("smbd", "--foreground", "--no-process-group", "-s", conf)
	if err := sm.Start(); err != nil {
		e.Down()
		return "", fmt.Errorf("smbd: %w", err)
	}
	e.add(sm)
	e.announce(true)
	return addr, nil
}

// smbService is what avahi reads through the link /etc/avahi/services/smb.service.
const smbService = "/run/smb.service"

// announce shows the box under Network in the Finder while the share is there.
func (e *ExecXfer) announce(on bool) {
	if on {
		_ = os.WriteFile(smbService, []byte(transfer.SmbService), 0o644)
	} else if os.Remove(smbService) != nil {
		return
	}
	_ = e.run("avahi-daemon", "-r")
}

func (e *ExecXfer) add(c *exec.Cmd) { e.mu.Lock(); e.procs = append(e.procs, c); e.mu.Unlock() }

// Down stops what Up started and takes the address off the cable.
func (e *ExecXfer) Down() {
	e.announce(false)
	e.mu.Lock()
	ps := e.procs
	e.procs = nil
	e.mu.Unlock()
	for _, c := range ps {
		if c.Process != nil {
			_ = c.Process.Kill()
			_, _ = c.Process.Wait()
		}
	}
	_ = e.run("ip", "addr", "flush", "dev", e.Iface)
}

func ifaceAddr(iface string) string {
	out, err := exec.Command("ip", "-4", "-o", "addr", "show", "dev", iface).Output()
	if err != nil {
		return ""
	}
	for _, f := range strings.Fields(string(out)) {
		if strings.Contains(f, ".") && strings.Contains(f, "/") {
			return strings.SplitN(f, "/", 2)[0]
		}
	}
	return ""
}
