package app

import (
	"errors"
	"path/filepath"

	"bbxd/internal/identity"
)

// Logins returns the box's names and passwords as they are now.
func (a *App) Logins() identity.Identity {
	a.identMu.RLock()
	defer a.identMu.RUnlock()
	return *a.Identity
}

// SetLogins changes them. The file transfer and the box's own Wi-Fi restart with the new ones if they are on.
func (a *App) SetLogins(l identity.Logins) error {
	a.identMu.Lock()
	old := *a.Identity
	id, err := old.With(l)
	if _, cam := cameraName(id.SMBUser); err == nil && cam {
		err = errors.New("this name is reserved for cameras")
	}
	if err == nil && id != old {
		if err = id.Save(filepath.Join(a.Cfg.DataDir, "identity")); err == nil {
			*a.Identity = id
		}
	}
	a.identMu.Unlock()
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.xferRedo = a.xferRedo || id.SMBUser != old.SMBUser || id.SMBPassword != old.SMBPassword
	a.hotspotRedo = a.hotspotRedo || id.HotspotSSID != old.HotspotSSID || id.HotspotPSK != old.HotspotPSK
	a.mu.Unlock()
	if id != old {
		a.Log.Printf("logins changed on the box")
	}
	return nil
}

// Device returns the record of this box: its ID, serial number, warranty and subscription.
func (a *App) Device() identity.Device {
	a.identMu.RLock()
	defer a.identMu.RUnlock()
	return a.device
}

// SetDevice saves what the seller fills in.
func (a *App) SetDevice(serial, warranty, subscription string) error {
	a.identMu.Lock()
	defer a.identMu.Unlock()
	d, err := a.device.With(serial, warranty, subscription)
	if err == nil {
		err = d.Save(filepath.Join(a.Cfg.DataDir, "identity"))
	}
	if err == nil {
		a.device = d
	}
	return err
}
