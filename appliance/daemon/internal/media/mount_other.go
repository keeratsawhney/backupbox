//go:build !linux

package media

import "errors"

// SysMounter does not exist away from the box; only the demo (folders as drives) runs there.
type SysMounter struct{}

func (SysMounter) Mount(dev, fstype, target string, ro bool) error {
	return errors.New("mounting is only possible on the box")
}
func (SysMounter) Remount(target string, ro bool) error { return errors.New("not on the box") }
func (SysMounter) Detach(target string) error           { return nil }
func (SysMounter) Unmount(target string) error          { return errors.New("not on the box") }
