package secretstore

import (
	"errors"
	"strings"
)

type exitCoder interface {
	ExitCode() int
}

func classifyDarwinError(err error) State {
	var exitErr exitCoder
	if errors.As(err, &exitErr) {
		switch exitErr.ExitCode() {
		case 36:
			return StateLocked
		case 51, 128:
			return StateDenied
		case 50, 127:
			return StateUnavailable
		}
	}

	message := strings.ToLower(err.Error())
	switch {
	case containsAny(message, "errsecinteractionnotallowed", "interaction is not allowed", "user interaction is not allowed", "keychain is locked"):
		return StateLocked
	case containsAny(message, "errsecauthfailed", "authorization denied", "permission denied", "user canceled", "user cancelled"):
		return StateDenied
	case containsAny(message, "errsecnosuchkeychain", "no such keychain", "executable file not found"):
		return StateUnavailable
	default:
		return StateUnavailable
	}
}
