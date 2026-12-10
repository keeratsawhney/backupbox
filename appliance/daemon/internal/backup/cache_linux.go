//go:build linux

package backup

import (
	"os"
	"syscall"
)

// dropCache asks the kernel to forget cached pages of f so that a read-back comes from the disk.
func dropCache(f *os.File) {
	_ = f.Sync()
	// POSIX_FADV_DONTNEED = 4
	syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 4, 0, 0)
}

// FreeBytes is the space available to unprivileged writers below path.
func FreeBytes(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// DiskUsage returns total and available bytes of the file system below path.
func DiskUsage(path string) (total, free int64, err error) {
	var st syscall.Statfs_t
	if err = syscall.Statfs(path, &st); err != nil {
		return
	}
	return int64(st.Blocks) * int64(st.Bsize), int64(st.Bavail) * int64(st.Bsize), nil
}
