package secretstore

import (
	"errors"
	"strings"
	"syscall"
)

func classifyWindowsError(err error) State {
	var code syscall.Errno
	if errors.As(err, &code) {
		switch uintptr(code) {
		case 1312, 1365, 1394:
			return StateLocked
		case 5, 1314, 1380, 1385:
			return StateDenied
		}
	}

	message := strings.ToLower(err.Error())
	switch {
	case containsAny(message, "logon session does not exist", "session is locked", "no user session key"):
		return StateLocked
	case containsAny(message, "access is denied", "access denied", "privilege is not held", "not been granted"):
		return StateDenied
	default:
		return StateUnavailable
	}
}
