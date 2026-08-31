package secretstore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

const (
	ServiceName                  = "trace-browser/rpa-ai"
	DefaultProviderAccountPrefix = "default-provider/v1/"
	AttachmentKeyReference       = Reference("attachment-store/v1")
)

type State string

const (
	StateUnconfigured           State = "unconfigured"
	StateAvailable              State = "available"
	StateLocked                 State = "locked"
	StateDenied                 State = "denied"
	StateUnavailable            State = "unavailable"
	StateMemoryOnly             State = "memory_only"
	StateKeyMissingAfterRestart State = "key_missing_after_restart"
)

type Reference string

func (Reference) String() string {
	return "[credential-reference]"
}

func (Reference) GoString() string {
	return "[credential-reference]"
}

func (Reference) MarshalJSON() ([]byte, error) {
	return nil, errors.New("credential references cannot be serialized")
}

type Secret []byte

func (Secret) String() string {
	return "[secret]"
}

func (Secret) GoString() string {
	return "[secret]"
}

func (Secret) MarshalJSON() ([]byte, error) {
	return nil, errors.New("secrets cannot be serialized")
}

type SecretStore interface {
	Get(reference Reference) (Secret, State, error)
	Set(reference Reference, secret []byte) (State, error)
	Delete(reference Reference) (State, error)
	Clear()
	Shutdown()
}

type Operation string

const (
	OperationGet      Operation = "get"
	OperationSet      Operation = "set"
	OperationDelete   Operation = "delete"
	OperationShutdown Operation = "shutdown"
)

type Error struct {
	operation Operation
	state     State
}

func (e *Error) Error() string {
	return "secret store " + string(e.operation) + " failed: " + string(e.state)
}

func (e *Error) State() State {
	return e.state
}

func StateOf(err error) State {
	if err == nil {
		return StateAvailable
	}
	var storeErr *Error
	if errors.As(err, &storeErr) {
		return storeErr.State()
	}
	return StateUnavailable
}

func NewDefaultProviderAccountReference() (Reference, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", &Error{operation: OperationSet, state: StateUnavailable}
	}
	return Reference(DefaultProviderAccountPrefix + hex.EncodeToString(id[:])), nil
}

func validReference(reference Reference) bool {
	value := string(reference)
	if reference == AttachmentKeyReference {
		return true
	}
	if len(value) != len(DefaultProviderAccountPrefix)+32 || value[:len(DefaultProviderAccountPrefix)] != DefaultProviderAccountPrefix {
		return false
	}
	_, err := hex.DecodeString(value[len(DefaultProviderAccountPrefix):])
	return err == nil
}

func storeError(operation Operation, state State) error {
	return &Error{operation: operation, state: state}
}

func zero(secret []byte) {
	for i := range secret {
		secret[i] = 0
	}
}
