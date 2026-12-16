package watch

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

var (
	errGuardHeld        = errors.New("lock guard is held by another process")
	errGuardUnsupported = errors.New("lock guard is not supported by the state directory's filesystem")
)

// lockFileExclusive is the platform lock call; tests replace it to simulate a
// filesystem without OS-level locks.
var lockFileExclusive = tryLockFile

// guardRecord names the owner a guard holder installed, and the host it ran on.
type guardRecord struct {
	Token string `json:"token"`
	Host  string `json:"host"`
}

// lockGuard is a non-blocking exclusive OS lock on a file beside a lock
// directory. The OS drops it when its holder dies, so a later holder that finds
// the holder's record knows that holder no longer runs. The file lives in the
// state directory rather than inside the lock directory, which gets renamed and
// removed. It is never replaced, because that would drop the lock; its record is
// rewritten in place and only read through the handle that holds the lock.
type lockGuard struct {
	once sync.Once
	file *os.File
}

// acquireGuard takes the guard file at path. It returns errGuardHeld while
// another holder has it. A nil guard with a nil error means the filesystem
// cannot lock files, and the caller continues with the directory protocol alone.
func acquireGuard(path string) (*lockGuard, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	switch err := lockFileExclusive(file); {
	case err == nil:
		return &lockGuard{file: file}, nil
	case errors.Is(err, errGuardUnsupported):
		_ = file.Close()
		return nil, nil
	default:
		_ = file.Close()
		return nil, err
	}
}

// release unlocks and closes the guard. It is safe on a nil guard and idempotent.
func (guard *lockGuard) release() {
	if guard == nil {
		return
	}
	guard.once.Do(func() {
		_ = unlockFile(guard.file)
		_ = guard.file.Close()
	})
}

// record stores token and this host in the guard file. A nil guard does nothing.
func (guard *lockGuard) record(token string) error {
	if guard == nil {
		return nil
	}
	host, _ := os.Hostname()
	body, err := json.Marshal(guardRecord{Token: token, Host: host})
	if err != nil {
		return err
	}
	if err := guard.file.Truncate(0); err != nil {
		return err
	}
	_, err = guard.file.WriteAt(body, 0)
	return err
}

// clear empties the record after its owner's lock directory is gone.
func (guard *lockGuard) clear() {
	if guard != nil {
		_ = guard.file.Truncate(0)
	}
}

// recorded returns the record the previous holder left, if it is readable.
func (guard *lockGuard) recorded() (guardRecord, bool) {
	var recorded guardRecord
	if guard == nil {
		return recorded, false
	}
	body := make([]byte, 4096)
	n, _ := guard.file.ReadAt(body, 0)
	if json.Unmarshal(body[:n], &recorded) != nil {
		return guardRecord{}, false
	}
	return recorded, true
}
