// Package security generates the per-device identity on first boot and
// authenticates LAN clients. Nothing here is baked into the image: hostname,
// admin password, hotspot passphrase, session secret and TLS key are random
// per device and stored under <data>/secure with mode 0600.
//
// Secrets are never logged. The admin password exists in clear only in
// <data>/secure/first-password until the person at the device acknowledges it
// on the local screen; afterwards only its PBKDF2 hash remains.
package security

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pbkdf2Iter = 210_000

// alphabet avoids look-alike characters (no 0/O, 1/l/I).
const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func randString(n int) string {
	b := make([]byte, n)
	for i := range b {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		b[i] = alphabet[v.Int64()]
	}
	return string(b)
}

// NewPassword returns a password like "k7m2-xq9d-hp4w" (about 59 bits).
func NewPassword() string {
	s := randString(12)
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12]
}

type passRecord struct {
	Salt string `json:"salt"`
	Hash string `json:"hash"`
	Iter int    `json:"iter"`
}

// Identity is the per-device state.
type Identity struct {
	Hostname    string
	HotspotSSID string
	HotspotPass string // WPA2 passphrase (device-local secret, shown on the screen)
}

// Auth guards the LAN API.
type Auth struct {
	dir string

	mu     sync.Mutex
	pass   passRecord
	secret []byte
	fails  map[string]*failState
	now    func() time.Time
}

type failState struct {
	n     int
	until time.Time
}

func (a *Auth) secureDir() string { return a.dir }

// Ensure creates or loads the identity and credentials under dataDir/secure.
// created reports a first boot (identity was generated now).
func Ensure(dataDir string) (a *Auth, id Identity, created bool, err error) {
	dir := filepath.Join(dataDir, "secure")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	if err = os.Chmod(dir, 0o700); err != nil {
		return
	}
	a = &Auth{dir: dir, fails: map[string]*failState{}, now: time.Now}

	// hostname + hotspot identity
	idPath := filepath.Join(dir, "identity.json")
	if b, rerr := os.ReadFile(idPath); rerr == nil {
		if json.Unmarshal(b, &id) != nil || id.Hostname == "" {
			err = errors.New("identity.json is corrupt")
			return
		}
	} else if errors.Is(rerr, os.ErrNotExist) {
		var r [2]byte
		rand.Read(r[:])
		suffix := hex.EncodeToString(r[:])
		id = Identity{Hostname: "backupbox-" + suffix, HotspotSSID: "BackupBox-" + strings.ToUpper(suffix), HotspotPass: randString(10)}
		b, _ := json.Marshal(id)
		if err = writeSecret(idPath, b); err != nil {
			return
		}
		created = true
	} else {
		err = rerr
		return
	}

	// session secret
	secPath := filepath.Join(dir, "session.key")
	if b, rerr := os.ReadFile(secPath); rerr == nil && len(b) == 32 {
		a.secret = b
	} else {
		a.secret = make([]byte, 32)
		rand.Read(a.secret)
		if err = writeSecret(secPath, a.secret); err != nil {
			return
		}
	}

	// admin password
	passPath := filepath.Join(dir, "admin.json")
	if b, rerr := os.ReadFile(passPath); rerr == nil && json.Unmarshal(b, &a.pass) == nil && a.pass.Hash != "" {
		return
	}
	err = a.setNewPasswordLocked()
	if err == nil {
		created = true
	}
	return
}

func writeSecret(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func hashPass(pw string, salt []byte, iter int) string {
	k, err := pbkdf2.Key(sha256.New, pw, salt, iter, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(k)
}

func (a *Auth) setNewPasswordLocked() error {
	pw := NewPassword()
	salt := make([]byte, 16)
	rand.Read(salt)
	a.pass = passRecord{Salt: hex.EncodeToString(salt), Hash: hashPass(pw, salt, pbkdf2Iter), Iter: pbkdf2Iter}
	b, _ := json.Marshal(a.pass)
	if err := writeSecret(filepath.Join(a.dir, "admin.json"), b); err != nil {
		return err
	}
	return writeSecret(filepath.Join(a.dir, "first-password"), []byte(pw))
}

// ResetPassword replaces the admin password and invalidates all sessions.
// The new password is available once through FirstPassword.
func (a *Auth) ResetPassword() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.setNewPasswordLocked(); err != nil {
		return err
	}
	a.secret = make([]byte, 32)
	rand.Read(a.secret)
	return writeSecret(filepath.Join(a.dir, "session.key"), a.secret)
}

// FirstPassword returns the not-yet-acknowledged password, if any. Only call
// this for the local (on-device) UI.
func (a *Auth) FirstPassword() (string, bool) {
	b, err := os.ReadFile(filepath.Join(a.dir, "first-password"))
	if err != nil {
		return "", false
	}
	return string(b), true
}

// AckPassword deletes the clear-text password.
func (a *Auth) AckPassword() error {
	err := os.Remove(filepath.Join(a.dir, "first-password"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ErrLocked is returned while a client is rate limited.
var ErrLocked = errors.New("too many attempts, wait")

// Login checks the password for the given client key (e.g. its IP) and
// returns a signed session token.
func (a *Auth) Login(client, password string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	fs := a.fails[client]
	if fs != nil && now.Before(fs.until) {
		return "", ErrLocked
	}
	salt, _ := hex.DecodeString(a.pass.Salt)
	got := hashPass(password, salt, a.pass.Iter)
	if subtle.ConstantTimeCompare([]byte(got), []byte(a.pass.Hash)) != 1 {
		if fs == nil {
			fs = &failState{}
			a.fails[client] = fs
		}
		fs.n++
		if fs.n >= 3 {
			d := time.Duration(1<<min(fs.n-3, 6)) * time.Second // 1s,2s,4s .. 64s
			fs.until = now.Add(d)
		}
		return "", errors.New("wrong password")
	}
	delete(a.fails, client)
	return a.signLocked(now.Add(30 * 24 * time.Hour)), nil
}

func (a *Auth) signLocked(exp time.Time) string {
	payload := strconv.FormatInt(exp.Unix(), 10)
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// Valid verifies a session token.
func (a *Auth) Valid(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := strings.IndexByte(token, '.')
	if i < 0 {
		return false
	}
	exp, err := strconv.ParseInt(token[:i], 10, 64)
	if err != nil || a.now().Unix() > exp {
		return false
	}
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(token[:i]))
	want := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(want), []byte(token[i+1:])) == 1
}

// TLSConfig loads (or creates) the device's self-signed certificate. The
// private key is written 0600 and is never returned or logged.
func TLSConfig(dataDir, hostname string) (*tls.Config, error) {
	dir := filepath.Join(dataDir, "secure")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	keyPath, certPath := filepath.Join(dir, "tls.key"), filepath.Join(dir, "tls.crt")
	if c, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		if leaf, e := x509.ParseCertificate(c.Certificate[0]); e == nil && leaf.Subject.CommonName == hostname && time.Now().Before(leaf.NotAfter.Add(-24*time.Hour)) {
			return &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}, nil
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 100))
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: hostname, Organization: []string{"BackupBox"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{hostname, hostname + ".local", "localhost", "backupbox.local"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("192.168.50.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := writeSecret(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})); err != nil {
		return nil, err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, err
	}
	c, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load generated cert: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}, nil
}
