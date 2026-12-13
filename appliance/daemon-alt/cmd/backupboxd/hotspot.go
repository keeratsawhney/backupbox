package main

import (
	"context"
	"log"
	"net"
	"sync"
	"time"

	"backupbox.local/appliance/daemon/internal/api"
	"backupbox.local/appliance/daemon/internal/security"
	"backupbox.local/appliance/daemon/internal/settings"
	"backupbox.local/appliance/daemon/internal/wifi"
)

// hotspot drives the setup hotspot from wifi.Decide: iwd AP mode + captive DNS
// + HTTP on port 80 (redirecting everything to the setup UI).
type hotspot struct {
	srv  *api.Server
	wm   wifi.Manager
	id   security.Identity
	st   *settings.Store
	wlan string
	eth  string
	dev  bool

	serveHTTP func(ip string) (stop func(), err error)

	mu       sync.Mutex
	on       bool
	dns      *wifi.CaptiveDNS
	stopHTTP func()
}

func newHotspot(srv *api.Server, wm wifi.Manager, id security.Identity, st *settings.Store, wlan, eth string, dev bool) *hotspot {
	return &hotspot{srv: srv, wm: wm, id: id, st: st, wlan: wlan, eth: eth, dev: dev}
}

func (h *hotspot) active() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.on }

func (h *hotspot) run(ctx context.Context) {
	var lastKey string
	changed := time.Now()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		ws := h.wm.Status()
		in := wifi.HotspotInput{
			Mode: h.st.Get().Wifi.Hotspot, WifiConnected: ws.SSID != "" && !ws.Hotspot,
			EthernetUp: wifi.EthernetUp(h.eth), HotspotActive: h.active(),
		}
		key := in.Mode + boolKey(in.WifiConnected) + boolKey(in.EthernetUp) + boolKey(in.HotspotActive)
		if key != lastKey {
			lastKey, changed = key, time.Now()
		}
		in.SinceChange = time.Since(changed)
		switch wifi.Decide(in) {
		case wifi.Start:
			h.start()
			lastKey = ""
		case wifi.Stop:
			h.stop()
			lastKey = ""
		}
		select {
		case <-ctx.Done():
			h.stop()
			return
		case <-t.C:
		}
	}
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (h *hotspot) start() {
	if !h.wm.Status().Available {
		return
	}
	log.Printf("starting setup hotspot %s", h.id.HotspotSSID) // passphrase is never logged
	if err := h.wm.StartHotspot(h.id.HotspotSSID, h.id.HotspotPass); err != nil {
		log.Printf("hotspot: %v", err)
		return
	}
	h.mu.Lock()
	h.on = true
	h.mu.Unlock()
	h.srv.Notify()
	if h.dev {
		return
	}
	// iwd assigns the AP address; wait for it, then serve DNS + HTTP there.
	go func() {
		var ip string
		for i := 0; i < 20 && ip == ""; i++ {
			time.Sleep(time.Second)
			ip = ifaceIPv4(h.wlan)
		}
		if ip == "" {
			log.Printf("hotspot: no address on %s; captive portal not started", h.wlan)
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if !h.on {
			return
		}
		if d, err := wifi.ListenCaptiveDNS(net.JoinHostPort(ip, "53"), net.ParseIP(ip)); err != nil {
			log.Printf("hotspot dns: %v", err)
		} else {
			h.dns = d
		}
		if h.serveHTTP != nil {
			if stop, err := h.serveHTTP(ip); err != nil {
				log.Printf("hotspot http: %v", err)
			} else {
				h.stopHTTP = stop
			}
		}
	}()
}

func (h *hotspot) stop() {
	h.mu.Lock()
	was := h.on
	h.on = false
	if h.dns != nil {
		h.dns.Close()
		h.dns = nil
	}
	if h.stopHTTP != nil {
		h.stopHTTP()
		h.stopHTTP = nil
	}
	h.mu.Unlock()
	if was {
		log.Printf("stopping setup hotspot")
		h.wm.StopHotspot()
		h.srv.Notify()
	}
}

func ifaceIPv4(name string) string {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return ""
	}
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}
