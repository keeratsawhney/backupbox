package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFirstBootGeneratesUniqueIdentityAndNoDefaultPassword(t *testing.T) {
	d1, d2 := t.TempDir(), t.TempDir()
	a1, id1, created, err := Ensure(d1)
	if err != nil || !created {
		t.Fatalf("first boot: %v created=%v", err, created)
	}
	_, id2, _, _ := Ensure(d2)
	if id1.Hostname == id2.Hostname && id1.HotspotPass == id2.HotspotPass {
		t.Fatal("two devices must not share identity")
	}
	if !strings.HasPrefix(id1.Hostname, "backupbox-") || len(id1.HotspotPass) < 10 {
		t.Fatalf("identity %+v", id1)
	}
	pw, ok := a1.FirstPassword()
	if !ok || len(pw) != 14 {
		t.Fatalf("password %q", pw)
	}
	for _, bad := range []string{"", "admin", "password", "backupbox", "raspberry"} {
		if _, err := a1.Login("c", bad); err == nil {
			t.Fatalf("default password %q accepted", bad)
		}
	}
	// second start: same identity, not "created"
	_, id1b, created2, _ := Ensure(d1)
	if created2 || id1b != id1 {
		t.Fatal("identity must persist across boots")
	}
}

func TestSecretsAreOwnerOnlyAndPasswordHashedAtRest(t *testing.T) {
	d := t.TempDir()
	a, _, _, _ := Ensure(d)
	pw, _ := a.FirstPassword()
	if _, err := TLSConfig(d, "backupbox-test"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"identity.json", "admin.json", "session.key", "first-password", "tls.key"} {
		st, err := os.Stat(filepath.Join(d, "secure", f))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v", f, st.Mode().Perm())
		}
	}
	b, _ := os.ReadFile(filepath.Join(d, "secure", "admin.json"))
	if strings.Contains(string(b), pw) {
		t.Fatal("password stored in clear in admin.json")
	}
	if err := a.AckPassword(); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.FirstPassword(); ok {
		t.Fatal("clear-text password must be gone after ack")
	}
	if _, err := a.Login("x", pw); err != nil {
		t.Fatalf("login must still work from the hash: %v", err)
	}
}

func TestLoginTokensAndRateLimit(t *testing.T) {
	a, _, _, _ := Ensure(t.TempDir())
	pw, _ := a.FirstPassword()
	now := time.Now()
	a.now = func() time.Time { return now }
	tok, err := a.Login("1.2.3.4", pw)
	if err != nil || !a.Valid(tok) {
		t.Fatalf("login: %v", err)
	}
	if a.Valid(tok+"x") || a.Valid("1.x") || a.Valid("") {
		t.Fatal("forged token accepted")
	}
	for i := 0; i < 3; i++ {
		a.Login("evil", "nope")
	}
	if _, err := a.Login("evil", pw); err != ErrLocked {
		t.Fatalf("expected lockout even with right password, got %v", err)
	}
	if _, err := a.Login("other-client", pw); err != nil {
		t.Fatal("lockout must be per client")
	}
	now = now.Add(2 * time.Second)
	if _, err := a.Login("evil", pw); err != nil {
		t.Fatalf("lockout should expire: %v", err)
	}
	now = now.Add(31 * 24 * time.Hour)
	if a.Valid(tok) {
		t.Fatal("expired token accepted")
	}
}

func TestResetPasswordInvalidatesSessions(t *testing.T) {
	a, _, _, _ := Ensure(t.TempDir())
	pw, _ := a.FirstPassword()
	tok, _ := a.Login("c", pw)
	if err := a.ResetPassword(); err != nil {
		t.Fatal(err)
	}
	if a.Valid(tok) {
		t.Fatal("old session survived reset")
	}
	if _, err := a.Login("c", pw); err == nil {
		t.Fatal("old password survived reset")
	}
	pw2, _ := a.FirstPassword()
	if pw2 == pw {
		t.Fatal("password not changed")
	}
}

func TestTLSKeyNotLeakedAndStable(t *testing.T) {
	d := t.TempDir()
	c1, err := TLSConfig(d, "backupbox-aa")
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := TLSConfig(d, "backupbox-aa")
	if string(c1.Certificates[0].Certificate[0]) != string(c2.Certificates[0].Certificate[0]) {
		t.Fatal("cert regenerated on every start")
	}
	crt, _ := os.ReadFile(filepath.Join(d, "secure", "tls.crt"))
	if strings.Contains(string(crt), "PRIVATE KEY") {
		t.Fatal("private key in cert file")
	}
	c3, _ := TLSConfig(d, "backupbox-bb") // hostname changed
	if string(c3.Certificates[0].Certificate[0]) == string(c1.Certificates[0].Certificate[0]) {
		t.Fatal("cert must be reissued when hostname changes")
	}
}
