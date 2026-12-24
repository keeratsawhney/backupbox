// Package transfer is the Ethernet file transfer mode: a Samba share of the drives so a computer
// copies files directly, a live speed meter (MB/s) read from the network counters, and the rule
// that a network copy counts as use of the box.
package transfer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Counters returns received and transmitted bytes of an interface.
type Counters func(iface string) (rx, tx uint64, err error)

// ProcNetDev reads /proc/net/dev (path movable for tests).
func ProcNetDev(path string) Counters {
	return func(iface string) (uint64, uint64, error) {
		f, err := os.Open(path)
		if err != nil {
			return 0, 0, err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			name, rest, ok := strings.Cut(sc.Text(), ":")
			if !ok || strings.TrimSpace(name) != iface {
				continue
			}
			fl := strings.Fields(rest)
			if len(fl) < 9 {
				break
			}
			rx, _ := strconv.ParseUint(fl[0], 10, 64)
			tx, _ := strconv.ParseUint(fl[8], 10, 64)
			return rx, tx, nil
		}
		return 0, 0, fmt.Errorf("interface %s not found", iface)
	}
}

// Info is what the UI shows in the File transfer mode card.
type Info struct {
	Link      bool    `json:"link"`      // cable connected
	LinkMbps  int     `json:"link_mbps"` // speed of the cable (Mb/s)
	Addr      string  `json:"addr"`      // address of the box on the cable
	Active    bool    `json:"active"`    // files move right now
	RxMBps    float64 `json:"rx_mbps"`   // to the box (MB/s)
	TxMBps    float64 `json:"tx_mbps"`   // from the box (MB/s)
	MBps      float64 `json:"mbps"`
	Direction string  `json:"direction"` // "to" (computer copies to the box), "from", ""
	Share     string  `json:"share"`     // \\host\media
	SMBURL    string  `json:"smb_url"`
	User      string  `json:"user"`
}

// Meter samples the counters. Call Sample about once a second.
type Meter struct {
	mu        sync.Mutex
	iface     string
	read      Counters
	lastRx    uint64
	lastTx    uint64
	lastT     time.Time
	have      bool
	rx, tx    float64 // smoothed bytes/s
	ThreshMBs float64 // below this it is not a transfer (ARP, SMB keep-alive, mDNS)
	activeFor int
	finished  bool
	moved     float64 // bytes since the transfer became active
	Alpha     float64
	cur       Result
	done      Result
	low       float64 // slowest second since the last busy one: counts only when the copy goes on
}

// Result is how a transfer went. Speeds are bytes per second, measured each second, not smoothed.
type Result struct {
	Bytes, Seconds, Average, Fastest, Slowest float64
	Direction                                 string // as in Info
	in, out                                   float64
}

// Last is the transfer that TakeFinished told about.
func (m *Meter) Last() Result { m.mu.Lock(); defer m.mu.Unlock(); return m.done }

func (m *Meter) note(in, out, dt float64) {
	v := in + out
	if v/1e6 < m.ThreshMBs {
		if m.cur.Seconds > 0 {
			m.low += dt // a pause: part of the time only if files move again
		}
		return
	}
	c := &m.cur
	if m.low > 0 {
		c.Seconds, c.Slowest, m.low = c.Seconds+m.low, 0, 0
	} else if c.Slowest < 0 {
		c.Slowest = v
	} else if c.Seconds == 0 {
		c.Slowest = -1 // the first second is never a whole one
	} else {
		c.Slowest = min(c.Slowest, v)
	}
	c.in, c.out, c.Bytes, c.Seconds, c.Fastest = c.in+in*dt, c.out+out*dt, c.Bytes+v*dt, c.Seconds+dt, max(c.Fastest, v)
}

func (m *Meter) close() {
	c := m.cur
	if m.cur, m.low = (Result{}), 0; c.Seconds > 0 {
		c.Average, c.Slowest, c.Direction = c.Bytes/c.Seconds, max(c.Slowest, 0), "from"
		if c.in > c.out {
			c.Direction = "to"
		}
	}
	m.done = c
}

// NewMeter creates a meter for iface.
func NewMeter(iface string, c Counters) *Meter {
	return &Meter{iface: iface, read: c, ThreshMBs: 0.2, Alpha: 0.5}
}

// Sample takes one reading and returns the smoothed speeds in bytes per second.
func (m *Meter) Sample(now time.Time) (rx, tx float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, t, err := m.read(m.iface)
	if err != nil {
		m.have = false
		m.rx, m.tx = 0, 0
		m.update(0)
		return 0, 0
	}
	if m.have && now.After(m.lastT) && r >= m.lastRx && t >= m.lastTx {
		dt := now.Sub(m.lastT).Seconds()
		irx, itx := float64(r-m.lastRx)/dt, float64(t-m.lastTx)/dt
		m.rx = m.Alpha*irx + (1-m.Alpha)*m.rx
		m.tx = m.Alpha*itx + (1-m.Alpha)*m.tx
		m.note(irx, itx, dt)
		m.moved += float64(r-m.lastRx) + float64(t-m.lastTx)
	}
	m.lastRx, m.lastTx, m.lastT, m.have = r, t, now, true
	m.update(1)
	return m.rx, m.tx
}

func (m *Meter) update(int) {
	was := m.activeFor > 0
	if (m.rx+m.tx)/1e6 >= m.ThreshMBs {
		m.activeFor = 5 // stays "active" for 5 samples after the last busy one: no flicker between bursts
	} else if m.activeFor > 0 {
		m.activeFor--
	}
	if was && m.activeFor == 0 {
		m.finished = m.moved > 5e6
		m.moved = 0
		m.close()
	}
}

// Active reports whether files are moving (rate above the threshold, with hold-over).
func (m *Meter) Active() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeFor > 0
}

// TakeFinished returns true once after a real transfer (more than 5 MB moved) has ended.
func (m *Meter) TakeFinished() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.finished
	m.finished = false
	return f
}

// Fill puts the speeds into info.
func (m *Meter) Fill(info *Info) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info.RxMBps, info.TxMBps, info.MBps, info.Direction = 0, 0, 0, ""
	info.Active = m.activeFor > 0
	if !info.Active {
		return
	}
	info.RxMBps, info.TxMBps = round1(m.rx/1e6), round1(m.tx/1e6)
	switch {
	case m.rx >= m.tx:
		info.Direction, info.MBps = "to", info.RxMBps
	default:
		info.Direction, info.MBps = "from", info.TxMBps
	}
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

// Link reads the state of the cable from sysfs.
func Link(sysNet, iface string) (up bool, mbps int) {
	d := filepath.Join(sysNet, iface)
	if b, err := os.ReadFile(filepath.Join(d, "carrier")); err != nil || strings.TrimSpace(string(b)) != "1" {
		return false, 0
	}
	if b, err := os.ReadFile(filepath.Join(d, "speed")); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v > 0 {
			mbps = v
		}
	}
	return true, mbps
}

// UserMap turns the user name the owner chose into the system user.
const UserMap = "/run/samba/users.map"

// SambaConf writes the configuration of the share. The password is NOT in this file: Samba keeps it
// in its own database (set with SetPasswordInput).
//
// Settings carried over from the old box: SMB2+ only, sendfile and async I/O for gigabit,
// no extended attributes and DOS attributes (exFAT drives have none: Finder copies failed with
// error 100060 otherwise), multichannel off, no guest access (Windows 10/11 refuse it anyway).
// mac switches on Samba's support for Apple's own additions: the Finder gets all it wants to know about a folder in
// one answer instead of asking again for every file.
func SambaConf(user, shareRoot, host, iface string, mac bool) string {
	var sb strings.Builder
	w := func(s string, a ...any) { fmt.Fprintf(&sb, s+"\n", a...) }
	w("[global]")
	w("   workgroup = WORKGROUP")
	if iface != "" { // the share is for the cable only: not on Wi-Fi, not on the box's own hotspot
		w("   interfaces = lo %s", iface)
		w("   bind interfaces only = yes")
	}
	w("   netbios name = %s", strings.ToUpper(strings.ReplaceAll(host, "-", "")))
	w("   server string = Backup Box")
	w("   server min protocol = SMB2_10")
	w("   server multi channel support = no")
	w("   security = user")
	w("   map to guest = Never")
	w("   username map = %s", UserMap)
	w("   passdb backend = tdbsam:/data/samba/passdb.tdb")
	w("   state directory = /data/samba")
	w("   cache directory = /run/samba")
	w("   lock directory = /run/samba")
	w("   pid directory = /run/samba")
	w("   private dir = /data/samba")
	w("   log file = /run/samba/log.%%m")
	w("   max log size = 500")
	w("   load printers = no")
	w("   printing = bsd")
	w("   printcap name = /dev/null")
	w("   disable spoolss = yes")
	w("   dns proxy = no")
	w("   disable netbios = yes")
	w("   smb ports = 445")
	w("   use sendfile = yes")
	w("   aio read size = 1")
	w("   aio write size = 1")
	w("   min receivefile size = 16384")
	w("   ea support = no")
	w("   store dos attributes = no")
	w("   map archive = no")
	w("   unix extensions = no")
	w("   wide links = no")
	if mac {
		w("   fruit:aapl = yes")
		w("   fruit:nfs_aces = no")
	}
	w("")
	w("[media]")
	w("   comment = Backup Box drives")
	w("   path = %s", shareRoot)
	w("   browseable = yes")
	w("   read only = no")
	if mac { // the drives are mostly exFAT, which has no place for a Mac's extra data: it stays in ._ files
		w("   vfs objects = fruit")
		w("   fruit:resource = file")
		w("   fruit:metadata = netatalk")
		w("   fruit:veto_appledouble = no")
	}
	w("   valid users = %s", user)
	w("   force user = root")
	w("   create mask = 0666")
	w("   directory mask = 0777")
	return sb.String()
}

// Addresses renders the connection details the UI shows (no QR codes).
func (i *Info) SetShare(host, addr, user string) {
	i.Addr, i.User = addr, user
	if addr == "" {
		addr = host
	}
	i.Share = `\\` + addr + `\media`
	i.SMBURL = "smb://" + addr + "/media"
}

// SmbService announces the share to computers on the cable (Bonjour): the Finder lists the box under Network.
const SmbService = `<?xml version="1.0" standalone='no'?>
<!DOCTYPE service-group SYSTEM "avahi-service.dtd">
<service-group>
  <name replace-wildcards="yes">Backup Box %h</name>
  <service><type>_smb._tcp</type><port>445</port></service>
  <service><type>_device-info._tcp</type><port>0</port><txt-record>model=MacSamba</txt-record></service>
</service-group>
`
