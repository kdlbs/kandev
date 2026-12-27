package opencode

import (
	"errors"
	"strings"
)

const (
	CredentialErrorCodeStorePathUnresolved = "store_path_unresolved"
	CredentialErrorCodeExportFailed        = "credential_export_failed"
	CredentialErrorCodeImportFailed        = "import_failed"
	CredentialErrorCodeStoreLocked         = "credential_store_locked"
	CredentialErrorCodeAgentNotIdle        = "agent_not_idle"
	CredentialErrorCodeUnsupportedRuntime  = "unsupported_runtime"
)

var credentialErrorCodes = map[string]struct{}{
	CredentialErrorCodeStorePathUnresolved: {},
	CredentialErrorCodeExportFailed:        {},
	CredentialErrorCodeImportFailed:        {},
	CredentialErrorCodeStoreLocked:         {},
	CredentialErrorCodeAgentNotIdle:        {},
	CredentialErrorCodeUnsupportedRuntime:  {},
}

// IsCredentialErrorCode reports whether code is an allowlisted safe
// OpenCode credential failure category.
func IsCredentialErrorCode(code string) bool {
	_, ok := credentialErrorCodes[strings.TrimSpace(code)]
	return ok
}

// CredentialError is a safe, allowlisted credential operation failure. Its
// Error() value is only the code; raw command output stays in Cause.
type CredentialError struct {
	Code  string
	Cause error
}

func NewCredentialError(code string, cause error) *CredentialError {
	if !IsCredentialErrorCode(code) {
		code = CredentialErrorCodeExportFailed
	}
	return &CredentialError{Code: code, Cause: cause}
}

func (e *CredentialError) Error() string {
	if e == nil {
		return "OpenCode credential operation failed"
	}
	return e.Code
}

func (e *CredentialError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// CredentialErrorCodeOf extracts an allowlisted code from an error chain.
func CredentialErrorCodeOf(err error) (string, bool) {
	var credentialErr *CredentialError
	if errors.As(err, &credentialErr) && credentialErr != nil && IsCredentialErrorCode(credentialErr.Code) {
		return credentialErr.Code, true
	}
	if errors.Is(err, ErrCredentialRuntime) {
		return CredentialErrorCodeUnsupportedRuntime, true
	}
	return "", false
}
