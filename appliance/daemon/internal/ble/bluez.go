package ble

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

// BlueZ D-Bus names.
const (
	bluez      = "org.bluez"
	ifGatt     = "org.bluez.GattManager1"
	ifAdv      = "org.bluez.LEAdvertisingManager1"
	ifAgentMgr = "org.bluez.AgentManager1"
	ifAdapter  = "org.bluez.Adapter1"
	ifService  = "org.bluez.GattService1"
	ifChrc     = "org.bluez.GattCharacteristic1"
	ifAdvt     = "org.bluez.LEAdvertisement1"
	ifAgent    = "org.bluez.Agent1"
	ifProps    = "org.freedesktop.DBus.Properties"
	ifObjMgr   = "org.freedesktop.DBus.ObjectManager"

	appPath   = dbus.ObjectPath("/org/backupbox")
	svcPath   = dbus.ObjectPath("/org/backupbox/service0")
	advPath   = dbus.ObjectPath("/org/backupbox/advertisement0")
	agentPath = dbus.ObjectPath("/org/backupbox/agent")
)

// Server is the Bluetooth LE side of the box: a GATT server (status, command, wifi) that BlueZ makes
// visible to phones, an advertisement, and a pairing agent that shows the 6-digit code on the box's
// own screen. All three characteristics need an encrypted, authenticated (passkey-paired) link: that is
// enforced by BlueZ through the characteristic flags, the same flags the old box used.
type Server struct {
	Conn        *dbus.Conn
	Src         Source
	Act         Actions
	ShowPasskey func(code string)
	Log         interface{ Printf(string, ...any) }
	Name        string // advertised name, default "BackupBox"
	Alias       string // adapter name, default "Backup Box"

	mu      sync.Mutex
	chrcs   []*chrc
	status  *chrc
	last    []byte
	adapter dbus.ObjectPath
	running bool
	phones  int
}

type chrc struct {
	s         *Server
	path      dbus.ObjectPath
	uuid      string
	flags     []string
	read      func() []byte
	write     func([]byte) error
	notifying bool
	props     *prop.Properties
}

func (s *Server) logf(f string, a ...any) {
	if s.Log != nil {
		s.Log.Printf("ble: "+f, a...)
	}
}

func btErr(name string) *dbus.Error { return dbus.NewError("org.bluez.Error."+name, nil) }

// ReadValue answers a read (offset is honoured for long values).
func (c *chrc) ReadValue(opts map[string]dbus.Variant) ([]byte, *dbus.Error) {
	if c.read == nil {
		return nil, btErr("NotSupported")
	}
	b := c.read()
	if v, ok := opts["offset"]; ok {
		if off, ok := v.Value().(uint16); ok {
			if int(off) > len(b) {
				return nil, btErr("InvalidOffset")
			}
			b = b[off:]
		}
	}
	return b, nil
}

// WriteValue handles a write (the command characteristic).
func (c *chrc) WriteValue(v []byte, opts map[string]dbus.Variant) *dbus.Error {
	if c.write == nil {
		return btErr("NotSupported")
	}
	if len(v) > 256 {
		return btErr("InvalidValueLength")
	}
	if err := c.write(v); err != nil {
		return btErr("Failed")
	}
	return nil
}

// StartNotify / StopNotify switch status notifications for the connected phone.
func (c *chrc) StartNotify() *dbus.Error {
	c.s.mu.Lock()
	c.notifying = true
	c.s.last = nil
	c.s.mu.Unlock()
	return nil
}

func (c *chrc) StopNotify() *dbus.Error {
	c.s.mu.Lock()
	c.notifying = false
	c.s.mu.Unlock()
	return nil
}

func (c *chrc) properties() map[string]map[string]dbus.Variant {
	return map[string]map[string]dbus.Variant{ifChrc: {
		"UUID":    dbus.MakeVariant(c.uuid),
		"Service": dbus.MakeVariant(svcPath),
		"Flags":   dbus.MakeVariant(c.flags),
	}}
}

// objectManager is exported at appPath: BlueZ calls GetManagedObjects when the application registers.
type objectManager struct{ s *Server }

func (o objectManager) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	chars := make([]dbus.ObjectPath, 0, len(o.s.chrcs))
	out := map[dbus.ObjectPath]map[string]map[string]dbus.Variant{}
	for _, c := range o.s.chrcs {
		chars = append(chars, c.path)
		out[c.path] = c.properties()
	}
	out[svcPath] = map[string]map[string]dbus.Variant{ifService: {
		"UUID":            dbus.MakeVariant(ServiceUUID),
		"Primary":         dbus.MakeVariant(true),
		"Characteristics": dbus.MakeVariant(chars),
	}}
	return out, nil
}

// advertisement is the object BlueZ reads to build the advertising data.
type advertisement struct{}

func (advertisement) Release() *dbus.Error { return nil }

// agent shows the passkey BlueZ generated (the box has a screen, no keyboard: "DisplayOnly").
type agent struct{ s *Server }

func (a agent) Release() *dbus.Error                                     { return nil }
func (a agent) Cancel() *dbus.Error                                      { return nil }
func (a agent) AuthorizeService(dbus.ObjectPath, string) *dbus.Error     { return nil }
func (a agent) RequestPinCode(dbus.ObjectPath) (string, *dbus.Error)     { return "", btErr("Rejected") }
func (a agent) RequestPasskey(dbus.ObjectPath) (uint32, *dbus.Error)     { return 0, btErr("Rejected") }
func (a agent) RequestAuthorization(dbus.ObjectPath) *dbus.Error         { return btErr("Rejected") } // "just works" is not accepted
func (a agent) DisplayPinCode(_ dbus.ObjectPath, pin string) *dbus.Error { a.show(pin); return nil }
func (a agent) DisplayPasskey(_ dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	if entered == 0 {
		a.show(fmt.Sprintf("%06d", passkey))
	}
	return nil
}

// RequestConfirmation is numeric comparison: the phone shows the same code, so show it here as well.
func (a agent) RequestConfirmation(_ dbus.ObjectPath, passkey uint32) *dbus.Error {
	a.show(fmt.Sprintf("%06d", passkey))
	return nil
}

func (a agent) show(code string) {
	a.s.logf("pairing code shown on the screen")
	if a.s.ShowPasskey != nil {
		a.s.ShowPasskey(code)
	}
}

func (s *Server) buildChrcs() {
	s.status = &chrc{s: s, path: svcPath + "/char0", uuid: StatusUUID, flags: []string{"encrypt-authenticated-read", "notify"},
		read: func() []byte { return BuildStatus(s.Src) }}
	cmd := &chrc{s: s, path: svcPath + "/char1", uuid: CommandUUID, flags: []string{"encrypt-authenticated-write"},
		write: func(b []byte) error {
			res, err := Handle(s.Act, b)
			s.logf("command: %s %v", res, err)
			s.mu.Lock()
			s.last = nil // the next poll sends the new state
			s.mu.Unlock()
			time.AfterFunc(500*time.Millisecond, s.Poll)
			return err
		}}
	wifi := &chrc{s: s, path: svcPath + "/char2", uuid: WifiUUID, flags: []string{"encrypt-authenticated-read"},
		read: func() []byte { return WifiPayload(s.Src) }}
	s.chrcs = []*chrc{s.status, cmd, wifi}
}

// Start registers everything with BlueZ. It fails (and cleans up) when there is no usable adapter.
func (s *Server) Start() error {
	if s.Name == "" {
		s.Name = "BackupBox"
	}
	if s.Alias == "" {
		s.Alias = "Backup Box"
	}
	root := s.Conn.Object(bluez, "/")
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := root.Call(ifObjMgr+".GetManagedObjects", 0).Store(&objs); err != nil {
		return fmt.Errorf("BlueZ is not running: %w", err)
	}
	var adapter dbus.ObjectPath
	for p, ifs := range objs {
		_, g := ifs[ifGatt]
		_, a := ifs[ifAdv]
		if g && a && (adapter == "" || p < adapter) {
			adapter = p
		}
	}
	if adapter == "" {
		return errors.New("no Bluetooth LE adapter")
	}
	s.adapter = adapter
	ad := s.Conn.Object(bluez, adapter)
	for k, v := range map[string]any{"Powered": true, "Alias": s.Alias, "Pairable": true, "PairableTimeout": uint32(0)} {
		if err := ad.Call(ifProps+".Set", 0, ifAdapter, k, dbus.MakeVariant(v)).Err; err != nil {
			s.logf("adapter %s: %v", k, err)
		}
	}

	s.buildChrcs()
	if err := s.export(); err != nil {
		return err
	}
	am := s.Conn.Object(bluez, "/org/bluez")
	if err := am.Call(ifAgentMgr+".RegisterAgent", 0, agentPath, "DisplayOnly").Err; err != nil {
		s.unexport()
		return fmt.Errorf("pairing agent: %w", err)
	}
	am.Call(ifAgentMgr+".RequestDefaultAgent", 0, agentPath)
	if err := ad.Call(ifGatt+".RegisterApplication", 0, appPath, map[string]dbus.Variant{}).Err; err != nil {
		am.Call(ifAgentMgr+".UnregisterAgent", 0, agentPath)
		s.unexport()
		return fmt.Errorf("GATT application: %w", err)
	}
	// 128-bit UUID plus the name can exceed the 31 advertising bytes: then advertise without the name
	// (the phone finds the box by the service UUID).
	opts := map[string]dbus.Variant{}
	if err := ad.Call(ifAdv+".RegisterAdvertisement", 0, advPath, opts).Err; err != nil {
		s.logf("advertisement with the name refused (%v), trying without", err)
		s.exportAdv(false)
		if err := ad.Call(ifAdv+".RegisterAdvertisement", 0, advPath, opts).Err; err != nil {
			s.logf("advertisement: %v", err)
		}
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	s.logf("serving on %s", adapter)
	return nil
}

func (s *Server) exportAdv(withName bool) {
	s.Conn.Export(advertisement{}, advPath, ifAdvt)
	p := map[string]*prop.Prop{
		"Type":         {Value: "peripheral", Writable: false, Emit: prop.EmitFalse},
		"ServiceUUIDs": {Value: []string{ServiceUUID}, Writable: false, Emit: prop.EmitFalse},
	}
	if withName {
		p["LocalName"] = &prop.Prop{Value: s.Name, Writable: false, Emit: prop.EmitFalse}
	}
	prop.Export(s.Conn, advPath, map[string]map[string]*prop.Prop{ifAdvt: p})
}

func (s *Server) export() error {
	if err := s.Conn.Export(objectManager{s}, appPath, ifObjMgr); err != nil {
		return err
	}
	s.Conn.Export(introspect.NewIntrospectable(&introspect.Node{Interfaces: []introspect.Interface{introspect.IntrospectData}}), appPath, "org.freedesktop.DBus.Introspectable")
	s.Conn.Export(agent{s}, agentPath, ifAgent)
	s.exportAdv(true)
	s.Conn.Export(introspect.NewIntrospectable(&introspect.Node{}), svcPath, "org.freedesktop.DBus.Introspectable")
	for _, c := range s.chrcs {
		if err := s.Conn.Export(c, c.path, ifChrc); err != nil {
			return err
		}
		c.props = prop.New(s.Conn, c.path, map[string]map[string]*prop.Prop{ifChrc: {
			"UUID":      {Value: c.uuid, Emit: prop.EmitFalse},
			"Service":   {Value: svcPath, Emit: prop.EmitFalse},
			"Flags":     {Value: c.flags, Emit: prop.EmitFalse},
			"Value":     {Value: []byte{}, Emit: prop.EmitTrue},
			"Notifying": {Value: false, Emit: prop.EmitFalse},
		}})
	}
	return nil
}

func (s *Server) unexport() {
	for _, p := range []dbus.ObjectPath{appPath, agentPath, advPath, svcPath} {
		s.Conn.Export(nil, p, "")
	}
	for _, c := range s.chrcs {
		s.Conn.Export(nil, c.path, "")
	}
}

// Poll sends the status to the phone when it changed and a phone listens.
func (s *Server) Poll() {
	s.mu.Lock()
	if !s.running || s.status == nil || !s.status.notifying {
		s.mu.Unlock()
		return
	}
	cur := BuildStatus(s.Src)
	if bytes.Equal(cur, s.last) {
		s.mu.Unlock()
		return
	}
	s.last = cur
	c := s.status
	s.mu.Unlock()
	c.props.SetMust(ifChrc, "Value", cur) // emits PropertiesChanged, BlueZ forwards it as a notification
}

// look counts the phones that are connected now, for the icon in the top bar. Without an answer the radio or BlueZ is
// gone: the service then starts again as soon as they are back.
func (s *Server) look() {
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := s.Conn.Object(bluez, "/").Call(ifObjMgr+".GetManagedObjects", 0).Store(&objs); err != nil {
		s.logf("BlueZ is gone: %v", err)
		s.Close()
		return
	}
	if _, ok := objs[s.adapter]; !ok {
		s.logf("the adapter is gone")
		s.Close()
		return
	}
	n := 0
	for _, ifs := range objs {
		if on, _ := ifs["org.bluez.Device1"]["Connected"].Value().(bool); on {
			n++
		}
	}
	s.mu.Lock()
	s.phones = n
	s.mu.Unlock()
}

// State tells whether phones can find the box, and how many are connected.
func (s *Server) State() (on bool, phones int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return false, 0
	}
	return true, s.phones
}

// Run keeps the service up: starts it when BlueZ and an adapter are there (they can come late, or
// after Bluetooth is switched on), tries again every 10 s, and sends changes every 2 s.
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var retry time.Time
	for {
		select {
		case <-ctx.Done():
			s.Close()
			return
		case now := <-tick.C:
			s.mu.Lock()
			up := s.running
			s.mu.Unlock()
			if up {
				s.Poll()
				s.look()
			} else if now.After(retry) {
				if err := s.Start(); err != nil {
					s.logf("not started: %v", err)
					retry = now.Add(10 * time.Second)
				}
			}
		}
	}
}

// Close takes the service down.
func (s *Server) Close() {
	s.mu.Lock()
	was := s.running
	s.running = false
	s.mu.Unlock()
	if !was {
		return
	}
	ad := s.Conn.Object(bluez, s.adapter)
	ad.Call(ifAdv+".UnregisterAdvertisement", 0, advPath)
	ad.Call(ifGatt+".UnregisterApplication", 0, appPath)
	s.Conn.Object(bluez, "/org/bluez").Call(ifAgentMgr+".UnregisterAgent", 0, agentPath)
	s.unexport()
}
