//go:build !linux

package app

// Away from the box nothing really powers off or restarts.
func doPowerOff()           {}
func doReboot(tryboot bool) {}
