package app

import (
	"errors"
	"fmt"

	"bbxd/internal/ble"
	"bbxd/internal/media"
)

// BLE returns the adapters the Bluetooth service reads from and acts through. A phone on Bluetooth
// can read the state, start the default backup (copy only: the engine has no delete path), stop it,
// restart and power off. Every characteristic needs a passkey-paired link (see internal/ble).
func (a *App) BLE() (ble.Source, ble.Actions) { return bleSource{a}, bleActions{a} }

type bleSource struct{ a *App }

func (s bleSource) Running() bool { return s.a.BackupRunning() }

func (s bleSource) Lines() []string {
	a := s.a
	if j := a.Job(); j != nil && (j.State == "copying" || j.State == "verifying" || j.State == "planning" || j.State == "mirror") {
		return []string{
			fmt.Sprintf("%s %.0f%%", j.State, j.Progress.Percent),
			j.CardName,
		}
	}
	var cards []string
	for _, d := range a.Media.Devices() {
		if d.Kind == media.KindCard && d.Mount != "" {
			cards = append(cards, d.Label)
		}
	}
	if len(cards) == 0 {
		return []string{"No card"}
	}
	return append([]string{"Card ready"}, cards...)
}

func (s bleSource) Drive() string {
	if d, ok := s.a.Media.BackupDrive(); ok {
		if d.Label != "" {
			return d.Label
		}
		return d.Model
	}
	return ""
}

func (s bleSource) Addresses() []string { return Addresses() }

func (s bleSource) Hotspot() (string, string, bool) {
	id := s.a.Logins()
	return id.HotspotSSID, id.HotspotPSK, id.HotspotSSID != ""
}

func (s bleSource) TempC() float64 { t, _ := s.a.Sys.CPUTemp(); return t }

func (s bleSource) UnderVoltage() bool { v, _ := s.a.Sys.UnderVoltage(); return v }

func (s bleSource) LastMessage() string {
	if j := s.a.Job(); j != nil {
		return j.Error
	}
	return ""
}

type bleActions struct{ a *App }

// StartDefaultBackup backs up the one inserted card that the box already knows, into the event of
// the last backup. Anything less clear answers "no_default": the phone never guesses.
func (b bleActions) StartDefaultBackup() (string, error) {
	a := b.a
	if a.BackupRunning() {
		return "running", nil
	}
	var card media.Device
	n := 0
	for _, d := range a.Media.Devices() {
		if d.Kind == media.KindCard && d.Mount != "" {
			card = d
			n++
		}
	}
	if n != 1 {
		return "no_default", nil
	}
	kc, _, _ := a.Known(card)
	ev := a.Settings.Get().LastProject.Event
	if !kc.Known || ev == "" {
		return "no_default", nil
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Event: ev}); err != nil {
		if errors.Is(err, ErrBusy) {
			return "running", nil
		}
		return "no_default", nil
	}
	return "started", nil
}

func (b bleActions) StopBackup() error {
	if err := b.a.StopBackup(); err != nil && b.a.BackupRunning() {
		return err
	}
	return nil
}

func (b bleActions) Reboot() error   { return b.a.PowerAction("reboot") }
func (b bleActions) PowerOff() error { return b.a.PowerAction("off") }
