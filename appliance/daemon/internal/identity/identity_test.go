package identity

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstBootGeneratesUniqueSecretsAndKeepsThem(t *testing.T) {
	d1, d2 := t.TempDir(), t.TempDir()
	a, err := Load(d1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Load(d2)
	if a.Hostname == b.Hostname || a.Password == b.Password || a.SMBPassword == b.SMBPassword || a.APIToken == b.APIToken {
		t.Fatal("two boxes must not share anything")
	}
	if !strings.HasPrefix(a.Hostname, "bbx-") || len(a.Password) < 14 || a.Password == "" {
		t.Fatalf("%+v", a)
	}
	again, _ := Load(d1)
	if again.Password != a.Password || again.Hostname != a.Hostname {
		t.Fatal("identity changed on second boot")
	}
	fa, _ := Fingerprint(d1)
	fb, _ := Fingerprint(d2)
	if fa == fb || strings.Count(fa, ":") != 31 {
		t.Fatalf("fingerprints %s %s", fa, fb)
	}
	again2, _ := Load(d1)
	f2, _ := Fingerprint(d1)
	_ = again2
	if f2 != fa {
		t.Fatal("certificate must stay stable across boots (the app pins it)")
	}
}

func TestPrivateKeyIsOwnerOnlyAndNotInPublicData(t *testing.T) {
	d := t.TempDir()
	id, _ := Load(d)
	st, err := os.Stat(filepath.Join(d, "tls.key"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v %v", st, err)
	}
	st, _ = os.Stat(filepath.Join(d, "identity.json"))
	if st.Mode().Perm() != 0o600 {
		t.Fatal("identity file must be 0600")
	}
	pub, _ := json.Marshal(id.Public())
	for _, secret := range []string{id.Password, id.SMBPassword, id.APIToken, id.HotspotPSK} {
		if bytes.Contains(pub, []byte(secret)) {
			t.Fatal("secret in public data")
		}
	}
	key, _ := os.ReadFile(filepath.Join(d, "tls.key"))
	keyBody := strings.TrimSpace(string(key))
	filepath.WalkDir(d, func(p string, e fs.DirEntry, _ error) error {
		if e.IsDir() || strings.HasSuffix(p, "tls.key") {
			return nil
		}
		b, _ := os.ReadFile(p)
		if bytes.Contains(b, []byte(keyBody)) {
			t.Fatalf("private key found in %s", p)
		}
		return nil
	})
	if _, err := TLSConfig(d); err != nil {
		t.Fatal(err)
	}
}
