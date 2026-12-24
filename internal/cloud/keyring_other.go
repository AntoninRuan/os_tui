//go:build !linux

package cloud

import (
	"errors"
	"time"
)

var errNoKeyring = errors.New("no kernel keyring")

func keyringSave(string, []byte, time.Duration) error { return errNoKeyring }
func keyringLoad(string) ([]byte, error)              { return nil, errNoKeyring }
