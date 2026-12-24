package identity

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestLoginsCanBeChanged(t *testing.T) {
	d := t.TempDir()
	id, err := Load(d)
	if err != nil {
		t.Fatal(err)
	}
	n, err := id.With(Logins{Password: "studio pass 1", SMBUser: "studio", HotspotSSID: "YWS Box"})
	if err != nil || n.Password != "studio pass 1" || n.SMBUser != "studio" || n.SMBPassword != id.SMBPassword || n.HotspotPSK != id.HotspotPSK {
		t.Fatalf("%+v %v", n, err)
	}
	if err := n.Save(d); err != nil {
		t.Fatal(err)
	}
	if again, _ := Load(d); again.Password != "studio pass 1" || again.HotspotSSID != "YWS Box" || again.Hostname != id.Hostname {
		t.Fatal("not kept")
	}
	for _, bad := range []Logins{{Password: "short"}, {Password: "line\nbreak12"}, {Password: " space-around "}, {SMBUser: "root"}, {SMBUser: "a b"}, {SMBUser: "x = y"}, {HotspotSSID: "näme"}, {HotspotPSK: "1234567"}} {
		if _, err := id.With(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestDeviceIDStaysTheSame(t *testing.T) {
	dt, d := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(dt, "serial-number"), []byte("1234abcd5678ef90\x00"), 0o644)
	a, err := OpenDevice(d, dt, "bbx-aaaa")
	if err != nil || !regexp.MustCompile(`^BBX(-[A-HJ-NP-Z2-9]{4}){3}$`).MatchString(a.ID) {
		t.Fatalf("%+v %v", a, err)
	}
	a, err = a.With("YWS-0001", "2028-12-24", "")
	if err != nil || a.Save(d) != nil {
		t.Fatal(err)
	}
	if b, _ := OpenDevice(d, dt, "x"); b != a {
		t.Fatalf("%+v", b)
	}
	if c, _ := OpenDevice(t.TempDir(), dt, "bbx-bbbb"); c.ID != a.ID {
		t.Fatal("a new installation changed the ID")
	}
	_ = os.WriteFile(filepath.Join(dt, "serial-number"), []byte("ffff"), 0o644)
	if c, _ := OpenDevice(d, dt, "x"); c.ID == a.ID || c.Serial != "" {
		t.Fatal("another Pi must be another device")
	}
	if _, err := a.With("", "24.12.2028", ""); err == nil {
		t.Fatal("bad date accepted")
	}
}
