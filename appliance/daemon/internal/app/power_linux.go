//go:build linux

package app

import (
	"syscall"
	"unsafe"
)

func doPowerOff() {
	syscall.Sync()
	_ = syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
}

// doReboot restarts. With tryboot the Raspberry Pi bootloader starts the slot named in the
// [tryboot] section of autoboot.txt once (the freshly updated one); if that slot never marks
// itself good, the next normal restart falls back to the old slot.
func doReboot(tryboot bool) {
	syscall.Sync()
	if tryboot {
		arg := []byte("0 tryboot\x00")
		_, _, _ = syscall.Syscall6(syscall.SYS_REBOOT, syscall.LINUX_REBOOT_MAGIC1, syscall.LINUX_REBOOT_MAGIC2,
			syscall.LINUX_REBOOT_CMD_RESTART2, uintptr(unsafe.Pointer(&arg[0])), 0, 0)
	}
	_ = syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)
}
