package media

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Runner runs an external tool and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner runs real programs.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Maintenance renames, checks, repairs and formats drives with the file system tools of the image.
// Every action unmounts the drive first and the manager mounts it again afterwards.
type Maintenance struct {
	M   *Manager
	Run Runner
}

// Formats a drive can be given, with the longest label each allows.
var formatLimits = map[string]int{"exfat": 15, "vfat": 11, "ext4": 16, "ntfs": 32}

// ErrProtected is returned for the disk the system runs from.
var ErrProtected = errors.New("this is the box's own system disk")

// CleanLabel makes a label the file system accepts: no control or forbidden characters, the length
// limit of the type, upper case for FAT.
func CleanLabel(fstype, label string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(label) {
		if r < 32 || r == 127 || strings.ContainsRune(`"*/:<>?\|[]=;,+.`, r) && fstype == "vfat" || strings.ContainsRune(`/\`, r) {
			continue
		}
		if r > 126 { // plain ASCII only: every tool accepts it
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	if fstype == "vfat" {
		s = strings.ToUpper(s)
	}
	if n, ok := formatLimits[fstype]; ok && len(s) > n {
		s = s[:n]
	}
	return s
}

func norm(fs string) string {
	switch fs {
	case "fat", "fat16", "fat32", "msdos", "vfat":
		return "vfat"
	case "folder": // development stand-in for a drive: behaves like exFAT
		return "exfat"
	case "ext2", "ext3", "ext4":
		return "ext4"
	case "ntfs", "ntfs3", "ntfs-3g":
		return "ntfs"
	}
	return fs
}

func (mt *Maintenance) prepare(id string) (Device, error) {
	d, ok := mt.M.Get(id)
	if !ok {
		return d, errors.New("no such drive")
	}
	if strings.HasPrefix(d.Dev, "/dev/mmcblk0") {
		return d, ErrProtected
	}
	if d.Mount != "" {
		if err := mt.M.Eject(id); err != nil {
			return d, fmt.Errorf("could not unmount: %w", err)
		}
	}
	return d, nil
}

func (mt *Maintenance) finish(id string) { mt.M.Release(id) }

func (mt *Maintenance) run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	out, err := mt.Run(ctx, name, args...)
	return strings.TrimSpace(string(out)), err
}

// Rename sets the label.
func (mt *Maintenance) Rename(ctx context.Context, id, label string) error {
	d, err := mt.prepare(id)
	if err != nil {
		return err
	}
	defer mt.finish(id)
	fs := norm(d.FSType)
	label = CleanLabel(fs, label)
	if label == "" {
		return errors.New("the name is empty or has no usable characters")
	}
	var cmd []string
	switch fs {
	case "exfat":
		cmd = []string{"exfatlabel", d.Dev, label}
	case "vfat":
		cmd = []string{"fatlabel", d.Dev, label}
	case "ext4":
		cmd = []string{"e2label", d.Dev, label}
	case "ntfs":
		cmd = []string{"ntfslabel", d.Dev, label}
	default:
		return fmt.Errorf("cannot rename a %s drive", d.FSType)
	}
	if out, err := mt.run(ctx, cmd[0], cmd[1:]...); err != nil {
		return fmt.Errorf("%s: %v %s", cmd[0], err, out)
	}
	return nil
}

// CheckResult is the outcome of a check.
type CheckResult struct {
	OK       bool   `json:"ok"`
	Repaired bool   `json:"repaired"`
	Output   string `json:"output"`
}

// Check looks for errors and, when repair is true, fixes them.
func (mt *Maintenance) Check(ctx context.Context, id string, repair bool) (CheckResult, error) {
	d, err := mt.prepare(id)
	if err != nil {
		return CheckResult{}, err
	}
	defer mt.finish(id)
	var cmd []string
	switch fs := norm(d.FSType); fs {
	case "exfat":
		cmd = []string{"fsck.exfat", "-n", d.Dev}
		if repair {
			cmd = []string{"fsck.exfat", "-p", d.Dev}
		}
	case "vfat":
		cmd = []string{"fsck.fat", "-n", d.Dev}
		if repair {
			cmd = []string{"fsck.fat", "-a", d.Dev}
		}
	case "ext4":
		cmd = []string{"e2fsck", "-f", "-n", d.Dev}
		if repair {
			cmd = []string{"e2fsck", "-f", "-p", d.Dev}
		}
	case "ntfs":
		cmd = []string{"ntfsfix", "-n", d.Dev}
		if repair {
			cmd = []string{"ntfsfix", "-d", d.Dev}
		}
	default:
		return CheckResult{}, fmt.Errorf("cannot check a %s drive", d.FSType)
	}
	out, err := mt.run(ctx, cmd[0], cmd[1:]...)
	res := CheckResult{OK: err == nil, Output: lastLines(out, 12)}
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) { // the tool could not run at all
			return res, fmt.Errorf("%s: %v", cmd[0], err)
		}
	}
	res.Repaired = repair && res.OK
	return res, nil
}

func lastLines(s string, n int) string {
	l := strings.Split(s, "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// Format erases the drive and makes a new file system. Everything on it is lost.
func (mt *Maintenance) Format(ctx context.Context, id, fstype, label string) error {
	d, err := mt.prepare(id)
	if err != nil {
		return err
	}
	defer mt.finish(id)
	fs := norm(fstype)
	label = CleanLabel(fs, label)
	if label == "" {
		label = "BACKUP"
	}
	var cmd []string
	switch fs {
	case "exfat":
		cmd = []string{"mkfs.exfat", "-L", label, d.Dev}
	case "vfat":
		cmd = []string{"mkfs.fat", "-F", "32", "-n", label, d.Dev}
	case "ext4":
		cmd = []string{"mkfs.ext4", "-F", "-q", "-L", label, d.Dev}
	case "ntfs":
		cmd = []string{"mkntfs", "-Q", "-q", "-L", label, d.Dev}
	default:
		return fmt.Errorf("cannot make a %q file system (exfat, vfat, ext4 or ntfs)", fstype)
	}
	if out, err := mt.run(ctx, cmd[0], cmd[1:]...); err != nil {
		return fmt.Errorf("%s: %v %s", cmd[0], err, lastLines(out, 4))
	}
	return nil
}
