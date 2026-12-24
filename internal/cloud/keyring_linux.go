package cloud

import (
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// keyringSave stores a key in the per-user keyring. It is created in the
// process keyring first, so that its timeout and permissions are set before
// anything else can reach it.
func keyringSave(name string, data []byte, ttl time.Duration) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	id, err := unix.AddKey("user", name, data, unix.KEY_SPEC_PROCESS_KEYRING)
	if err != nil {
		return err
	}
	const possessorAndUser = 0x3f3f0000
	if err := unix.KeyctlSetperm(id, possessorAndUser); err != nil {
		return err
	}
	if _, err := unix.KeyctlInt(unix.KEYCTL_SET_TIMEOUT, id, max(int(ttl.Seconds()), 1), 0, 0); err != nil {
		return err
	}
	_, err = unix.KeyctlInt(unix.KEYCTL_LINK, id, unix.KEY_SPEC_USER_KEYRING, 0, 0)
	return err
}

func keyringLoad(name string) ([]byte, error) {
	id, err := unix.KeyctlSearch(unix.KEY_SPEC_USER_KEYRING, "user", name, 0)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 32767)
	n, err := unix.KeyctlBuffer(unix.KEYCTL_READ, id, buf, 0)
	if err != nil {
		return nil, err
	}
	return buf[:min(n, len(buf))], nil
}
