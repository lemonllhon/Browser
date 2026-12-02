package apppath

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tokenElevationDefault = 1
	tokenElevationFull    = 2
	tokenElevationLimited = 3
)

func windowsStandardDirWritable(dir string) bool {
	current := windows.GetCurrentProcessToken()
	elevation, err := windowsTokenElevationType(current)
	if err != nil {
		return false
	}
	if elevation == tokenElevationDefault || elevation == tokenElevationLimited {
		return dirWritable(dir)
	}
	if elevation != tokenElevationFull {
		return false
	}

	standard, err := current.GetLinkedToken()
	if err != nil {
		return false
	}
	defer standard.Close()
	currentUser, err := current.GetTokenUser()
	if err != nil {
		return false
	}
	standardUser, err := standard.GetTokenUser()
	if err != nil || !standardUser.User.Sid.Equals(currentUser.User.Sid) {
		return false
	}
	return directoryWritableWithWindowsToken(dir, standard)
}

func windowsTokenElevationType(token windows.Token) (uint32, error) {
	var elevation, returned uint32
	err := windows.GetTokenInformation(token, windows.TokenElevationType, (*byte)(unsafe.Pointer(&elevation)), uint32(unsafe.Sizeof(elevation)), &returned)
	return elevation, err
}

func directoryWritableWithWindowsToken(dir string, token windows.Token) bool {
	var impersonationToken windows.Token
	if err := windows.DuplicateTokenEx(token, windows.TOKEN_IMPERSONATE, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &impersonationToken); err != nil {
		return false
	}
	defer impersonationToken.Close()

	result := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		if err := windows.SetThreadToken(nil, impersonationToken); err != nil {
			runtime.UnlockOSThread()
			result <- false
			return
		}
		writable := dirWritable(dir)
		if err := windows.RevertToSelf(); err != nil {
			// Exiting while locked discards this OS thread without returning it
			// to the Go scheduler with a different security context.
			result <- false
			return
		}
		runtime.UnlockOSThread()
		result <- writable
	}()
	return <-result
}
