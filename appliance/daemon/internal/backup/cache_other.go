//go:build !linux

package backup

import "os"

func dropCache(f *os.File) { _ = f.Sync() }

// FreeBytes is not available on this platform.
func FreeBytes(path string) (int64, error) { return 1 << 62, nil }

// DiskUsage is not available on this platform.
func DiskUsage(path string) (total, free int64, err error) { return 1 << 40, 1 << 40, nil }
