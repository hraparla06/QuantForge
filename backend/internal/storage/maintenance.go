package storage

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// LockRuntime excludes offline maintenance while API or worker processes can
// still publish files. LockWorker bounds local CPU use to one worker per root.
func (a *Artifacts) LockRuntime(maintenance bool) (*os.File, error) {
	mode := syscall.LOCK_SH
	if maintenance {
		mode = syscall.LOCK_EX
	}
	return a.lock(".runtime.lock", mode)
}

func (a *Artifacts) LockWorker() (*os.File, error) {
	return a.lock(".worker.lock", syscall.LOCK_EX)
}

func (a *Artifacts) lock(name string, mode int) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(a.root, name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(file.Fd()), mode|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// Prune removes old unpublished files. Call only while holding the exclusive
// runtime lock, with references read from the database after taking that lock.
func (a *Artifacts) Prune(referenced map[string]bool, before time.Time, apply bool) ([]string, error) {
	entries, err := os.ReadDir(a.root)
	if err != nil {
		return nil, err
	}
	var orphaned []string
	for _, entry := range entries {
		name := entry.Name()
		raw, decodeErr := hex.DecodeString(name)
		work := strings.HasPrefix(name, ".work-") && entry.IsDir()
		if !work && ((!strings.HasPrefix(name, ".staging-") && (len(raw) != 32 || decodeErr != nil)) ||
			referenced[name] || !entry.Type().IsRegular()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return orphaned, err
		}
		if !info.ModTime().Before(before) {
			continue
		}
		if apply {
			path := filepath.Join(a.root, name)
			var err error
			if work {
				err = os.RemoveAll(path)
			} else {
				err = os.Remove(path)
			}
			if err != nil {
				return orphaned, err
			}
		}
		orphaned = append(orphaned, name)
	}
	return orphaned, nil
}
