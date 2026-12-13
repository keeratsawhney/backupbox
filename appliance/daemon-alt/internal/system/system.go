// Package system wraps host operations with a fake for development: the SSH
// toggle (SSH is OFF by default and never has a default password) and the
// hostname.
package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
)

// SSH controls the optional SSH server.
type SSH interface {
	Enabled() bool
	Set(on bool) error
	AddKey(pubkey string) error
}

var keyRe = regexp.MustCompile(`^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)|sk-ssh-ed25519@openssh\.com) [A-Za-z0-9+/=]+( [^\r\n]{0,100})?$`)

// SystemdSSH starts/stops bbx-ssh.service (dropbear, key-only). Authorised
// keys live in <data>/ssh/authorized_keys.
type SystemdSSH struct{ DataDir string }

func (s SystemdSSH) Enabled() bool {
	return exec.Command("systemctl", "is-active", "--quiet", "bbx-ssh.service").Run() == nil
}

func (s SystemdSSH) Set(on bool) error {
	verb := "stop"
	if on {
		keys, _ := os.ReadFile(filepath.Join(s.DataDir, "ssh", "authorized_keys"))
		if strings.TrimSpace(string(keys)) == "" {
			return errors.New("add a public key first (SSH has no password login)")
		}
		verb = "start"
	}
	return exec.Command("systemctl", verb, "bbx-ssh.service").Run()
}

func (s SystemdSSH) AddKey(k string) error {
	k = strings.TrimSpace(k)
	if !keyRe.MatchString(k) {
		return errors.New("not a valid SSH public key")
	}
	dir := filepath.Join(s.DataDir, "ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "authorized_keys"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(k + "\n")
	return err
}

// FakeSSH keeps state in memory.
type FakeSSH struct {
	mu   sync.Mutex
	On   bool
	Keys []string
}

func (f *FakeSSH) Enabled() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.On }
func (f *FakeSSH) Set(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if on && len(f.Keys) == 0 {
		return errors.New("add a public key first (SSH has no password login)")
	}
	f.On = on
	return nil
}
func (f *FakeSSH) AddKey(k string) error {
	k = strings.TrimSpace(k)
	if !keyRe.MatchString(k) {
		return errors.New("not a valid SSH public key")
	}
	f.mu.Lock()
	f.Keys = append(f.Keys, k)
	f.mu.Unlock()
	return nil
}

// ApplyHostname sets the kernel hostname (the persistent name is applied at
// boot from <data>/secure/identity.json by `backupboxd firstboot`).
func ApplyHostname(name string) error { return syscall.Sethostname([]byte(name)) }
