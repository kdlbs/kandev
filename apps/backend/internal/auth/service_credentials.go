package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// ErrCredentialLookupUnavailable reports that a required credential, account,
// or organization read failed, so authentication could not decide. It is not a
// definitive rejection: the credential may still be valid once storage
// recovers.
var ErrCredentialLookupUnavailable = errors.New("credential lookup unavailable")

// errAccountInactive marks a stored account that is no longer active. It is
// deliberately distinct from lookup failures so a disabled account remains a
// definitive rejection rather than an unavailable verification.
var errAccountInactive = errors.New("account inactive")

// Login verifies email+password and mints a browser session. The returned
// string is the raw session token to place in the cookie.
func (s *Service) Login(ctx context.Context, email, password, userAgent, ip string) (*usermodels.User, string, error) {
	user, credential, err := s.verifyPasswordLogin(ctx, email, password, ip)
	if err != nil {
		return nil, "", err
	}
	token, err := s.issueLegacyCredential(ctx, user.ID, userAgent, ip, s.guardPasswordLogin(user, credential))
	if err != nil {
		return nil, "", err
	}
	return user, token, nil
}

func (s *Service) verifyPasswordLogin(ctx context.Context, email, password, ip string) (*usermodels.User, *store.LoginIdentity, error) {
	email = normalizeEmail(email)
	limiterKey := ip + "|" + email
	if !s.limiter.Allow(limiterKey) {
		return nil, nil, ErrRateLimited
	}
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		// Equalize timing with the real verification path.
		_ = VerifyPassword(password, s.dummyHash)
		return nil, nil, ErrInvalidCredentials
	}
	if user.Status != usermodels.StatusActive {
		_ = VerifyPassword(password, s.dummyHash)
		return nil, nil, ErrInvalidCredentials
	}
	identity, err := s.store.GetLocalIdentity(ctx, user.ID)
	if err != nil {
		_ = VerifyPassword(password, s.dummyHash)
		return nil, nil, ErrInvalidCredentials
	}
	if err := VerifyPassword(password, identity.PasswordHash); err != nil {
		return nil, nil, ErrInvalidCredentials
	}
	s.limiter.Reset(limiterKey)
	// A suspended organization refuses login outright rather than handing out
	// a session that fails on the very next request. The message is distinct
	// from ErrInvalidCredentials on purpose: the credentials were correct, and
	// telling the user their password is wrong would send them to reset it.
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil || !usable {
		return nil, nil, ErrOrgUnavailable
	}
	return user, identity, nil
}

func (s *Service) guardPasswordLogin(verified *usermodels.User, password *store.LoginIdentity) func(context.Context, *sqlx.Tx) error {
	return func(ctx context.Context, tx *sqlx.Tx) error {
		current, err := userstore.LockUserInAuthTransaction(ctx, tx, verified.ID)
		if err != nil {
			return err
		}
		if current.Status != usermodels.StatusActive || current.OrgID != verified.OrgID || current.Email != verified.Email {
			return ErrInvalidCredentials
		}
		identity, err := store.GetLocalPasswordInTransaction(ctx, tx, current.ID)
		if err != nil {
			return err
		}
		if password.ID != identity.ID || password.PasswordHash != identity.PasswordHash {
			return ErrInvalidCredentials
		}
		if err := s.guardLocalLogin(ctx, tx, current.Role, current.IsOperator); err != nil {
			return err
		}
		*verified = *current
		if current.IsOperator {
			return nil
		}
		return s.guardCredentialTenant(ctx, tx, current.OrgID)
	}
}

func (s *Service) guardCredentialTenant(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	if !s.cfg.Features.MultiTenancy {
		return nil
	}
	if orgID == "" || s.tenantGuard == nil {
		return ErrOrgUnavailable
	}
	active, err := s.tenantGuard(ctx, tx, orgID)
	if err != nil {
		return err
	}
	if !active {
		return ErrOrgUnavailable
	}
	return nil
}

// Logout deletes the session backing the current cookie.
func (s *Service) Logout(ctx context.Context, sessionID, userID string) error {
	return s.store.DeleteSession(ctx, sessionID, userID)
}

// ChangePassword verifies the current password, stores the new hash, and
// revokes every other session of the user.
func (s *Service) ChangePassword(ctx context.Context, userID, currentSessionID, current, newPassword string) error {
	change, err := s.preparePasswordChange(ctx, userID, current, newPassword)
	if err != nil {
		return err
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return change(ctx, tx, currentSessionID)
	})
}

func (s *Service) preparePasswordChange(ctx context.Context, userID, current, newPassword string) (func(context.Context, *sqlx.Tx, string) error, error) {
	if len(newPassword) < minPasswordLength {
		return nil, ErrValidation
	}
	identity, err := s.store.GetLocalIdentity(ctx, userID)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if err := VerifyPassword(current, identity.PasswordHash); err != nil {
		return nil, ErrInvalidCredentials
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, tx *sqlx.Tx, keepSessionID string) error {
		now, err := store.GetLocalPasswordInTransaction(ctx, tx, userID)
		if err != nil {
			return err
		}
		if now.ID != identity.ID || now.PasswordHash != identity.PasswordHash {
			return ErrInvalidCredentials
		}
		if err := store.UpdateLocalPasswordInTransaction(ctx, tx, userID, hash); err != nil {
			return err
		}
		return store.RevokeUserSessionsInTransaction(ctx, tx, userID, keepSessionID)
	}, nil
}

// ResolveSessionToken authenticates a raw session-cookie value. The passed
// ip is the request's resolved client IP: on the throttled touch path it
// refreshes the stored session IP, but only when non-empty and differing
// from the recorded value (an empty ip never overwrites; same-IP requests
// only touch timestamps).
//
// A known-invalid credential returns ok=false with a nil error. A required
// store read that failed returns an error wrapping
// ErrCredentialLookupUnavailable and no identity.
func (s *Service) ResolveSessionToken(ctx context.Context, token, ip string) (authn.Identity, bool, error) {
	return s.resolveSessionToken(ctx, token, ip, false)
}

// ReadSessionToken verifies a browser session without touching or deleting it.
func (s *Service) ReadSessionToken(ctx context.Context, token string) (authn.Identity, bool, error) {
	return s.resolveSessionToken(ctx, token, "", true)
}

func (s *Service) resolveSessionToken(ctx context.Context, token, ip string, readOnly bool) (authn.Identity, bool, error) {
	if token == "" {
		return authn.Identity{}, false, nil
	}
	sess, err := s.store.GetUnboundSessionByTokenHash(ctx, HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("session", "session_read", err)
	}
	return s.verifySessionRecord(ctx, sess, ip, readOnly)
}

func (s *Service) verifySessionRecord(ctx context.Context, sess *store.Session, ip string, readOnly bool) (authn.Identity, bool, error) {
	now := time.Now().UTC()
	if sess.ExpiresAt.Before(now) {
		if !readOnly {
			_ = s.store.DeleteSession(ctx, sess.ID, sess.UserID)
		}
		return authn.Identity{}, false, nil
	}
	user, err := s.activeUser(ctx, sess.UserID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("session", "account_read", err)
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable("session", "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	if !readOnly && now.Sub(sess.LastSeenAt) > sessionTouchInterval {
		refreshIP := ""
		if ip != "" && ip != sess.IP {
			refreshIP = ip
		}
		_ = s.store.TouchSession(ctx, sess.ID, now, now.Add(s.SessionTTL()), refreshIP)
	}
	return identityOf(user, sess.ID, ""), true, nil
}

// ResolveBearer authenticates an Authorization bearer credential when it is a
// kandev personal access token. Non-PAT bearers (e.g. office agent JWTs)
// return false with a nil error so the caller can defer to their own
// validators.
func (s *Service) ResolveBearer(ctx context.Context, token string) (authn.Identity, bool, error) {
	if !IsPATFormat(token) {
		return authn.Identity{}, false, nil
	}
	record, err := s.store.GetAPITokenByHash(ctx, HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("pat", "token_read", err)
	}
	now := time.Now().UTC()
	if record.ExpiresAt != nil && record.ExpiresAt.Before(now) {
		return authn.Identity{}, false, nil
	}
	user, err := s.activeUser(ctx, record.UserID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("pat", "account_read", err)
	}
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) > sessionTouchInterval {
		_ = s.store.TouchAPIToken(ctx, record.ID, now)
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable("pat", "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	return identityOf(user, "", record.ID), true, nil
}

// lookupUnavailable records one bounded diagnostic for a failed required read
// and returns the uncertain result. Error text and request material stay out
// of the log: store errors can contain DSNs, SQL, or values.
func (s *Service) lookupUnavailable(credentialKind, operation string, err error) error {
	if s.log != nil {
		s.log.Warn("auth.credential_lookup_failed",
			zap.String("credential_kind", credentialKind),
			zap.String("operation", operation),
			zap.String("category", lookupErrorCategory(err)))
	}
	return errors.Join(ErrCredentialLookupUnavailable, err)
}

func lookupErrorCategory(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "store_error"
	}
}

// IdentityForUser resolves a stored user ID to the identity that user carries
// on an authenticated request, without needing one of their credentials.
//
// It exists for callers that already know *whose* work they are performing but
// have no request to authenticate: in-session agent MCP calls arrive over the
// agent's own WebSocket stream, so the owning user is derived from the stream's
// task rather than from a cookie or PAT (see internal/mcp/scope). The returned
// identity is real — never synthetic — so per-user scoping applies to it.
//
// Returns false while authentication is disabled (callers keep the pre-auth
// unscoped behavior) and when the account is missing or no longer active.
func (s *Service) IdentityForUser(ctx context.Context, userID string) (authn.Identity, bool) {
	if s == nil || userID == "" || s.Mode() == ModeDisabled {
		return authn.Identity{}, false
	}
	user, err := s.activeUser(ctx, userID)
	if err != nil {
		return authn.Identity{}, false
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil || !usable {
		return authn.Identity{}, false
	}
	return identityOf(user, "", ""), true
}

// ListSessions returns the user's sessions for the account page.
func (s *Service) ListSessions(ctx context.Context, userID string) ([]*store.Session, error) {
	return s.store.ListSessionsByUser(ctx, userID)
}

// SessionIPs returns each distinct raw session IP belonging to the user.
func (s *Service) SessionIPs(ctx context.Context, userID string) ([]string, error) {
	sessions, err := s.ListSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(sessions))
	ips := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session.IP == "" {
			continue
		}
		if _, exists := seen[session.IP]; exists {
			continue
		}
		seen[session.IP] = struct{}{}
		ips = append(ips, session.IP)
	}
	return ips, nil
}

// RevokeSession deletes one of the user's sessions.
func (s *Service) RevokeSession(ctx context.Context, sessionID, userID string) error {
	return s.store.DeleteSession(ctx, sessionID, userID)
}

func (s *Service) activeUser(ctx context.Context, userID string) (*usermodels.User, error) {
	user, err := s.users.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != usermodels.StatusActive {
		return nil, errAccountInactive
	}
	return user, nil
}

func (s *Service) issueLegacyCredential(ctx context.Context, userID, userAgent, ip string, apply func(context.Context, *sqlx.Tx) error) (string, error) {
	session, token, err := s.prepareSession(userID, userAgent, ip)
	if err != nil {
		return "", err
	}
	if err := s.store.CommitLegacyCredential(ctx, session, apply); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) prepareSession(userID, userAgent, ip string) (*store.Session, string, error) {
	token, hash, err := GenerateSessionToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	return &store.Session{
		UserID:     userID,
		TokenHash:  hash,
		CreatedAt:  now,
		ExpiresAt:  now.Add(s.SessionTTL()),
		LastSeenAt: now,
		UserAgent:  truncateUserAgent(userAgent),
		IP:         ip,
	}, token, nil
}

// ErrIdentityUnavailable reports that a user lookup could not decide: a store
// failure, or authentication being disabled.
var ErrIdentityUnavailable = errors.New("identity lookup unavailable")

// ResolveUserIdentity is IdentityForUser with the failure kinds separated:
// ok is false with a nil error when the account is missing, disabled or its
// organization is unusable, and the error is ErrIdentityUnavailable when the
// lookup itself could not decide.
func (s *Service) ResolveUserIdentity(ctx context.Context, userID string) (authn.Identity, bool, error) {
	if s == nil || userID == "" || s.Mode() == ModeDisabled {
		return authn.Identity{}, false, ErrIdentityUnavailable
	}
	user, err := s.users.GetUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return authn.Identity{}, false, nil
	}
	if err != nil {
		return authn.Identity{}, false, errors.Join(ErrIdentityUnavailable, err)
	}
	if user.Status != usermodels.StatusActive {
		return authn.Identity{}, false, nil
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, errors.Join(ErrIdentityUnavailable, err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	return identityOf(user, "", ""), true, nil
}

// UserDisplayName returns the name shown for a user, falling back to the email
// when no display name is set. ok is false with a nil error when the account
// does not exist.
func (s *Service) UserDisplayName(ctx context.Context, userID string) (string, bool, error) {
	if s == nil || userID == "" {
		return "", false, nil
	}
	user, err := s.users.GetUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if user.DisplayName != "" {
		return user.DisplayName, true, nil
	}
	return user.Email, true, nil
}
