package ble

import (
	"bufio"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// The tests run the real Server against a fake BlueZ on a private D-Bus (a real dbus-daemon): the
// registration calls, the object tree, reads, writes, notifications and the pairing agent are all
// real D-Bus traffic. What is not covered is the Bluetooth radio and BlueZ itself.

type fakeBlueZ struct {
	mu        sync.Mutex
	registers []string
	failAdv   int // refuse this many RegisterAdvertisement calls
	powered   any
	agentCap  string
	props     *prop.Properties
}

type fakeAdapterMgr struct{ f *fakeBlueZ }

func (m fakeAdapterMgr) RegisterApplication(app dbus.ObjectPath, o map[string]dbus.Variant) *dbus.Error {
	m.f.mu.Lock()
	m.f.registers = append(m.f.registers, "app:"+string(app))
	m.f.mu.Unlock()
	return nil
}
func (m fakeAdapterMgr) UnregisterApplication(app dbus.ObjectPath) *dbus.Error {
	m.f.mu.Lock()
	m.f.registers = append(m.f.registers, "unapp")
	m.f.mu.Unlock()
	return nil
}
func (m fakeAdapterMgr) RegisterAdvertisement(p dbus.ObjectPath, o map[string]dbus.Variant) *dbus.Error {
	m.f.mu.Lock()
	defer m.f.mu.Unlock()
	if m.f.failAdv > 0 {
		m.f.failAdv--
		m.f.registers = append(m.f.registers, "adv-refused")
		return dbus.NewError("org.bluez.Error.Failed", nil)
	}
	m.f.registers = append(m.f.registers, "adv:"+string(p))
	return nil
}
func (m fakeAdapterMgr) UnregisterAdvertisement(p dbus.ObjectPath) *dbus.Error { return nil }
func (m fakeAdapterMgr) RegisterAgent(p dbus.ObjectPath, c string) *dbus.Error {
	m.f.mu.Lock()
	m.f.registers = append(m.f.registers, "agent:"+c)
	m.f.agentCap = c
	m.f.mu.Unlock()
	return nil
}
func (m fakeAdapterMgr) RequestDefaultAgent(p dbus.ObjectPath) *dbus.Error { return nil }
func (m fakeAdapterMgr) UnregisterAgent(p dbus.ObjectPath) *dbus.Error     { return nil }

type fakeRoot struct{}

func (fakeRoot) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		"/org/bluez/hci0": {ifGatt: {}, ifAdv: {}, ifAdapter: {}},
	}, nil
}

func privateBus(t *testing.T) (string, func()) {
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address=1")
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	addr, _ := bufio.NewReader(out).ReadString('\n')
	return strings.TrimSpace(addr), func() { cmd.Process.Kill(); cmd.Wait() }
}

func connect(t *testing.T, addr string) *dbus.Conn {
	c, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func startFake(t *testing.T, addr string) *fakeBlueZ {
	f := &fakeBlueZ{}
	c := connect(t, addr)
	m := fakeAdapterMgr{f}
	c.Export(fakeRoot{}, "/", ifObjMgr)
	c.Export(m, "/org/bluez", ifAgentMgr)
	c.Export(m, "/org/bluez/hci0", ifGatt)
	c.Export(m, "/org/bluez/hci0", ifAdv)
	props := prop.New(c, "/org/bluez/hci0", map[string]map[string]*prop.Prop{ifAdapter: {
		"Powered":         {Value: false, Writable: true, Emit: prop.EmitFalse, Callback: func(ch *prop.Change) *dbus.Error { f.mu.Lock(); f.powered = ch.Value; f.mu.Unlock(); return nil }},
		"Alias":           {Value: "", Writable: true, Emit: prop.EmitFalse},
		"Pairable":        {Value: false, Writable: true, Emit: prop.EmitFalse},
		"PairableTimeout": {Value: uint32(30), Writable: true, Emit: prop.EmitFalse},
	}})
	f.props = props
	if r, err := c.RequestName("org.bluez", dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("name", r, err)
	}
	return f
}

type fsrc struct {
	mu      sync.Mutex
	running bool
}

func (s *fsrc) Running() bool                   { s.mu.Lock(); defer s.mu.Unlock(); return s.running }
func (s *fsrc) Lines() []string                 { return []string{"Card ready"} }
func (s *fsrc) Drive() string                   { return "NVMe" }
func (s *fsrc) Addresses() []string             { return []string{"192.168.1.5"} }
func (s *fsrc) Hotspot() (string, string, bool) { return "BackupBox-1234", "secret-pass", true }
func (s *fsrc) TempC() float64                  { return 41.26 }
func (s *fsrc) UnderVoltage() bool              { return false }
func (s *fsrc) LastMessage() string             { return "" }

type fact struct {
	mu   sync.Mutex
	cmds []string
}

func (a *fact) rec(c string) error {
	a.mu.Lock()
	a.cmds = append(a.cmds, c)
	a.mu.Unlock()
	return nil
}
func (a *fact) StartDefaultBackup() (string, error) { return "started", a.rec("start") }
func (a *fact) StopBackup() error                   { return a.rec("stop") }
func (a *fact) Reboot() error                       { return a.rec("reboot") }
func (a *fact) PowerOff() error                     { return a.rec("poweroff") }

func TestGATTServerAgainstFakeBlueZ(t *testing.T) {
	addr, stop := privateBus(t)
	defer stop()
	fake := startFake(t, addr)
	fake.mu.Lock()
	fake.failAdv = 1 // the first advertisement (with the name) is refused: the fallback must register
	fake.mu.Unlock()

	var mu sync.Mutex
	var codes []string
	s := &Server{Conn: connect(t, addr), Src: &fsrc{}, Act: &fact{}, ShowPasskey: func(c string) { mu.Lock(); codes = append(codes, c); mu.Unlock() }}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	fake.mu.Lock()
	reg := strings.Join(fake.registers, ",")
	powered, cap := fake.powered, fake.agentCap
	fake.mu.Unlock()
	for _, w := range []string{"agent:DisplayOnly", "app:/org/backupbox", "adv-refused", "adv:/org/backupbox/advertisement0"} {
		if !strings.Contains(reg, w) {
			t.Fatalf("missing %q in %s", w, reg)
		}
	}
	if powered != true || cap != "DisplayOnly" {
		t.Fatalf("adapter not switched on / agent capability: %v %v", powered, cap)
	}

	// BlueZ's view: the object tree
	client := connect(t, addr)
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	me := s.Conn.Names()[0]
	if err := client.Object(me, appPath).Call(ifObjMgr+".GetManagedObjects", 0).Store(&objs); err != nil {
		t.Fatal(err)
	}
	if len(objs) != 4 {
		t.Fatalf("1 service + 3 characteristics, got %d", len(objs))
	}
	if objs[svcPath][ifService]["UUID"].Value() != ServiceUUID {
		t.Fatal("service UUID")
	}
	flags := map[string][]string{}
	for p, ifs := range objs {
		if c, ok := ifs[ifChrc]; ok {
			flags[c["UUID"].Value().(string)] = c["Flags"].Value().([]string)
			_ = p
		}
	}
	want := map[string]string{StatusUUID: "encrypt-authenticated-read,notify", CommandUUID: "encrypt-authenticated-write", WifiUUID: "encrypt-authenticated-read"}
	for u, f := range want {
		if strings.Join(flags[u], ",") != f {
			t.Fatalf("%s flags %v: every characteristic needs the paired, authenticated link", u, flags[u])
		}
	}

	// reads
	var b []byte
	if err := client.Object(me, svcPath+"/char0").Call(ifChrc+".ReadValue", 0, map[string]dbus.Variant{}).Store(&b); err != nil {
		t.Fatal(err)
	}
	var st Status
	if err := json.Unmarshal(b, &st); err != nil || st.S != "ready" || st.D != "NVMe" || st.T != 41.3 {
		t.Fatalf("%s %v", b, err)
	}
	if err := client.Object(me, svcPath+"/char2").Call(ifChrc+".ReadValue", 0, map[string]dbus.Variant{"offset": dbus.MakeVariant(uint16(0))}).Store(&b); err != nil || !strings.Contains(string(b), "secret-pass") {
		t.Fatalf("%s %v", b, err)
	}
	if err := client.Object(me, svcPath+"/char2").Call(ifChrc+".ReadValue", 0, map[string]dbus.Variant{"offset": dbus.MakeVariant(uint16(9999))}).Err; err == nil {
		t.Fatal("offset beyond the value accepted")
	}
	// the command characteristic cannot be read, the others cannot be written
	if err := client.Object(me, svcPath+"/char1").Call(ifChrc+".ReadValue", 0, map[string]dbus.Variant{}).Err; err == nil {
		t.Fatal("command read")
	}
	if err := client.Object(me, svcPath+"/char0").Call(ifChrc+".WriteValue", 0, []byte(`{"c":"reboot"}`), map[string]dbus.Variant{}).Err; err == nil {
		t.Fatal("status written")
	}

	// commands
	a := s.Act.(*fact)
	for _, c := range []string{`{"c":"start"}`, `{"c":"stop"}`} {
		if err := client.Object(me, svcPath+"/char1").Call(ifChrc+".WriteValue", 0, []byte(c), map[string]dbus.Variant{}).Err; err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Object(me, svcPath+"/char1").Call(ifChrc+".WriteValue", 0, []byte(`{"c":"format"}`), map[string]dbus.Variant{}).Err; err == nil {
		t.Fatal("unknown command accepted")
	}
	if err := client.Object(me, svcPath+"/char1").Call(ifChrc+".WriteValue", 0, make([]byte, 300), map[string]dbus.Variant{}).Err; err == nil {
		t.Fatal("oversized write accepted")
	}
	a.mu.Lock()
	got := strings.Join(a.cmds, ",")
	a.mu.Unlock()
	if got != "start,stop" {
		t.Fatalf("commands run: %q", got)
	}

	// notifications: a change is sent only to a phone that subscribed
	sig := make(chan *dbus.Signal, 8)
	client.Signal(sig)
	client.AddMatchSignal(dbus.WithMatchObjectPath(svcPath+"/char0"), dbus.WithMatchInterface(ifProps))
	s.Poll()
	select {
	case <-sig:
		t.Fatal("notified without StartNotify")
	case <-time.After(300 * time.Millisecond):
	}
	if err := client.Object(me, svcPath+"/char0").Call(ifChrc+".StartNotify", 0).Err; err != nil {
		t.Fatal(err)
	}
	s.Poll()
	select {
	case v := <-sig:
		ch := v.Body[1].(map[string]dbus.Variant)
		if !strings.Contains(string(ch["Value"].Value().([]byte)), `"s":"ready"`) {
			t.Fatalf("%v", ch)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no notification")
	}
	s.Poll() // unchanged: nothing more
	select {
	case <-sig:
		t.Fatal("repeated an unchanged status")
	case <-time.After(300 * time.Millisecond):
	}
	s.Src.(*fsrc).mu.Lock()
	s.Src.(*fsrc).running = true
	s.Src.(*fsrc).mu.Unlock()
	s.Poll()
	select {
	case v := <-sig:
		if !strings.Contains(string(v.Body[1].(map[string]dbus.Variant)["Value"].Value().([]byte)), `"s":"running"`) {
			t.Fatal("state change not sent")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no notification for the change")
	}

	// pairing agent
	ag := client.Object(me, agentPath)
	if err := ag.Call(ifAgent+".DisplayPasskey", 0, dbus.ObjectPath("/org/bluez/hci0/dev_X"), uint32(4217), uint16(0)).Err; err != nil {
		t.Fatal(err)
	}
	ag.Call(ifAgent+".DisplayPasskey", 0, dbus.ObjectPath("/org/bluez/hci0/dev_X"), uint32(4217), uint16(3)) // digits typed: not shown again
	ag.Call(ifAgent+".RequestConfirmation", 0, dbus.ObjectPath("/org/bluez/hci0/dev_X"), uint32(123456))
	if err := ag.Call(ifAgent+".RequestAuthorization", 0, dbus.ObjectPath("/org/bluez/hci0/dev_X")).Err; err == nil {
		t.Fatal("pairing without a code (just works) must be rejected")
	}
	if err := ag.Call(ifAgent+".RequestPasskey", 0, dbus.ObjectPath("/org/bluez/hci0/dev_X")).Err; err == nil {
		t.Fatal("passkey input rejected expected")
	}
	mu.Lock()
	if strings.Join(codes, ",") != "004217,123456" {
		t.Fatalf("codes shown: %v", codes)
	}
	mu.Unlock()
}

func TestRunWaitsForBlueZAndStartsWhenItAppears(t *testing.T) {
	addr, stop := privateBus(t)
	defer stop()
	s := &Server{Conn: connect(t, addr), Src: &fsrc{}, Act: &fact{}}
	if err := s.Start(); err == nil {
		t.Fatal("Start must fail while BlueZ is missing")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	fake := startFake(t, addr)
	deadline := time.Now().Add(15 * time.Second)
	for {
		fake.mu.Lock()
		n := len(fake.registers)
		fake.mu.Unlock()
		if n >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never registered after BlueZ appeared")
		}
		time.Sleep(200 * time.Millisecond)
	}
	cancel()
	<-done
}
