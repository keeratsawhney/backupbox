// Package identity creates what makes a box unique on its first boot: hostname, passwords and
// the TLS certificate. Nothing of it exists in the image; secrets are only ever shown on the
// box's own screen, and the private key is written with mode 0600 and never printed or logged.
package identity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// Identity is the per-box data. Password and SMBPassword are secrets.
type Identity struct {
	Hostname    string `json:"hostname"`
	Password    string `json:"password"`     // web UI (phone, app, LAN)
	SMBUser     string `json:"smb_user"`     // login of the file transfer share
	SMBPassword string `json:"smb_password"` // password of the share
	APIToken    string `json:"api_token"`    // for the kiosk browser on localhost
	CreatedAt   int64  `json:"created_at"`
	HotspotSSID string `json:"hotspot_ssid"`
	HotspotPSK  string `json:"hotspot_psk"`
}

// Paths of the files below the identity directory.
const (
	idFile   = "identity.json"
	certFile = "tls.crt"
	keyFile  = "tls.key"
)

const alphabet = "abcdefghjkmnpqrstuvwxyz23456789" // no look-alikes (0/o, 1/l/i)

func randString(n int) string {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err)
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

// Load returns the identity in dir, creating hostname, passwords and certificate on the first call.
func Load(dir string) (*Identity, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, idFile)
	var id Identity
	if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &id) == nil && id.Hostname != "" && id.Password != "" {
		if err := ensureCert(dir, &id); err != nil {
			return nil, err
		}
		return &id, nil
	}
	suffix := randString(4)
	id = Identity{
		Hostname:    "bbx-" + suffix,
		Password:    randString(4) + "-" + randString(4) + "-" + randString(4),
		SMBUser:     "bbx",
		SMBPassword: randString(4) + "-" + randString(4) + "-" + randString(4),
		APIToken:    randString(32),
		CreatedAt:   time.Now().Unix(),
		HotspotSSID: "BackupBox-" + suffix,
		HotspotPSK:  randString(10),
	}
	b, _ := json.MarshalIndent(id, "", " ")
	if err := writeSynced(p, b, 0o600); err != nil {
		return nil, err
	}
	if err := ensureCert(dir, &id); err != nil {
		return nil, err
	}
	return &id, nil
}

// writeSynced makes sure the file is complete on the disk before it gets its name: a power cut right after
// the first start must not leave the box with a new name and password at every boot.
func writeSynced(p string, b []byte, mode os.FileMode) error {
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func ensureCert(dir string, id *Identity) error {
	c, k := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	if _, err := tls.LoadX509KeyPair(c, k); err == nil {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 100))
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: id.Hostname},
		DNSNames:     []string{id.Hostname, id.Hostname + ".local", "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := writeSynced(k, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	return writeSynced(c, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// TLSConfig loads the box's certificate.
func TLSConfig(dir string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, certFile), filepath.Join(dir, keyFile))
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}

// Fingerprint is the SHA-256 of the certificate as the Android app pins it (AA:BB:...).
func Fingerprint(dir string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, certFile))
	if err != nil {
		return "", err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return "", fmt.Errorf("no certificate")
	}
	sum := sha256.Sum256(blk.Bytes)
	h := hex.EncodeToString(sum[:])
	out := ""
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			out += ":"
		}
		out += h[i : i+2]
	}
	return out, nil
}

// Public is what may be sent to a browser that is not the box's own screen: no secrets.
type Public struct {
	Hostname string `json:"hostname"`
}

// Public returns the non-secret part.
func (i *Identity) Public() Public { return Public{Hostname: i.Hostname} }
