package agents

import (
	"context"
	"errors"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	vibeAdvapi32 = windows.NewLazySystemDLL("advapi32.dll")
	vibeCredRead = vibeAdvapi32.NewProc("CredReadW")
	vibeCredFree = vibeAdvapi32.NewProc("CredFree")
)

// vibeWindowsCredential mirrors CREDENTIALW.
type vibeWindowsCredential struct {
	_, _     uint32  // Flags, Type
	_, _     *uint16 // TargetName, Comment
	_        windows.Filetime
	blobSize uint32
	blob     *byte
	_, _     uint32         // Persist, AttributeCount
	_        unsafe.Pointer // Attributes
	_        *uint16        // TargetAlias
	username *uint16
}

func mistralVibeWindowsLookup(ctx context.Context, service, account string) (string, error) {
	// Python keyring uses the service as the primary target and a compound
	// target when several accounts share a service.
	for _, target := range []string{service, account + "@" + service} {
		if ctx.Err() != nil {
			return "", errMistralVibeKeyringUnconsultable
		}
		value, err := readVibeWindowsCredential(target, account)
		if !errors.Is(err, errMistralVibeKeyringNotFound) {
			return value, err
		}
	}
	return "", errMistralVibeKeyringNotFound
}

func readVibeWindowsCredential(target, account string) (string, error) {
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", errMistralVibeKeyringUnconsultable
	}
	const genericCredential = 1
	var credential *vibeWindowsCredential
	ok, _, callErr := vibeCredRead.Call(uintptr(unsafe.Pointer(name)), genericCredential, 0, uintptr(unsafe.Pointer(&credential)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return "", errMistralVibeKeyringNotFound
		}
		return "", errMistralVibeKeyringUnconsultable
	}
	defer func() {
		// CredFree has no return value.
		_, _, _ = vibeCredFree.Call(uintptr(unsafe.Pointer(credential)))
	}()
	if windows.UTF16PtrToString(credential.username) != account || credential.blobSize == 0 {
		return "", errMistralVibeKeyringNotFound
	}
	if credential.blobSize%2 == 0 {
		words := unsafe.Slice((*uint16)(unsafe.Pointer(credential.blob)), credential.blobSize/2)
		return windows.UTF16ToString(words), nil
	}
	blob := unsafe.Slice(credential.blob, credential.blobSize)
	if utf8.Valid(blob) {
		return string(blob), nil
	}
	return "", errMistralVibeKeyringUnconsultable
}
