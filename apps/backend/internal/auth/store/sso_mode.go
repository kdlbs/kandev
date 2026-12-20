package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type SSOMode string

const (
	SSOModeLegacy SSOMode = "legacy"
	SSOModeActive SSOMode = "active"
)

var (
	ErrSSOModeUnavailable        = errors.New("auth: SSO mode unavailable")
	ErrUnsupportedSSOMode        = errors.New("auth: unsupported SSO mode")
	ErrSSOAttemptExpired         = errors.New("auth: SSO attempt expired")
	ErrSSOProviderBindingChanged = errors.New("auth: SSO provider binding changed")
)

// GetSSOMode reads the durable login selection. Missing or unknown state must
// never select a login path implicitly.
func (s *Store) GetSSOMode(ctx context.Context) (SSOMode, error) {
	var mode SSOMode
	err := s.ro.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrSSOModeUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("read SSO mode: %w", err)
	}
	if mode != SSOModeLegacy && mode != SSOModeActive {
		return "", ErrUnsupportedSSOMode
	}
	return mode, nil
}
