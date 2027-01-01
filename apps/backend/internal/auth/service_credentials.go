package auth

import (
	"context"
	"database/sql"
	"errors"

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

const credentialProvenancePAT = "pat"

// errAccountInactive marks a stored account that is no longer active. It is
// deliberately distinct from lookup failures so a disabled account remains a
// definitive rejection rather than an unavailable verification.
var errAccountInactive = errors.New("account inactive")

// Login verifies email+password and mints a browser session. The returned
// string is the raw session token to place in the cookie.
func (s *Service) Login(ctx context.Context, email, password, userAgent, ip string) (*usermodels.User, string, error) {
	user, token, _, _, err := s.LoginWithBrowser(ctx, email, password, userAgent, ip, "")
	return user, token, err
}

// LoginWithBrowser records local-password session provenance. In the seeded
// active mode it also binds the new session to a stable browser owner and
// advances that owner's generation before the cookie is returned.
func (s *Service) LoginWithBrowser(ctx context.Context, email, password, userAgent, ip, browserSecret string) (*usermodels.User, string, string, int64, error) {
	email = normalizeEmail(email)
	limiterKey := ip + "|" + email
	if !s.limiter.Allow(limiterKey) {
		return nil, "", "", 0, ErrRateLimited
	}
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		// Equalize timing with the real verification path.
		_ = VerifyPassword(password, s.dummyHash)
		return nil, "", "", 0, ErrInvalidCredentials
	}
	if user.Status != usermodels.StatusActive {
		_ = VerifyPassword(password, s.dummyHash)
		return nil, "", "", 0, ErrInvalidCredentials
	}
	identity, err := s.store.GetLocalIdentity(ctx, user.ID)
	if err != nil {
		_ = VerifyPassword(password, s.dummyHash)
		return nil, "", "", 0, ErrInvalidCredentials
	}
	if err := VerifyPassword(password, identity.PasswordHash); err != nil {
		return nil, "", "", 0, ErrInvalidCredentials
	}
	s.limiter.Reset(limiterKey)
	// A suspended organization refuses login outright rather than handing out
	// a session that fails on the very next request. The message is distinct
	// from ErrInvalidCredentials on purpose: the credentials were correct, and
	// telling the user their password is wrong would send them to reset it.
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil || !usable {
		return nil, "", "", 0, ErrOrgUnavailable
	}
	if s.SSOMode() == store.SSOModeActive {
		token, browserSecret, generation, err := s.createActiveModeLoginSession(ctx, user, identity.PasswordHash, browserSecret, userAgent, ip)
		if err != nil {
			return nil, "", "", 0, err
		}
		return user, token, browserSecret, generation, nil
	}
	token, err := s.createSessionWithProvenance(ctx, user.ID, userAgent, ip, store.CredentialProvenanceLocalPassword)
	if err != nil {
		return nil, "", "", 0, err
	}
	return user, token, "", 0, nil
}

func (s *Service) createActiveModeLoginSession(
	ctx context.Context, user *usermodels.User, passwordHash, browserSecret, userAgent, ip string,
) (string, string, int64, error) {
	if browserSecret == "" {
		var err error
		browserSecret, err = randomToken(tokenSecretBytes)
		if err != nil {
			return "", "", 0, err
		}
	} else if !validSSOBrowserSecret(browserSecret) {
		return "", "", 0, ErrValidation
	}
	token, generation, err := s.createLocalBrowserSession(ctx, user, passwordHash, browserSecret, userAgent, ip)
	return token, browserSecret, generation, err
}

// Logout deletes the session backing the current cookie.
func (s *Service) Logout(ctx context.Context, sessionID, userID string) error {
	return s.store.DeleteSession(ctx, sessionID, userID)
}

// LogoutWithBrowser advances the active-mode browser generation and deletes
// the current session in one serialized transaction. Even when sessionID is
// empty (for example, an unauthenticated browser logging out while an SSO
// callback is in flight), a valid browser secret still advances the generation.
func (s *Service) LogoutWithBrowser(ctx context.Context, sessionID, userID, browserSecret string) error {
	if s.SSOMode() != store.SSOModeActive || !validSSOBrowserSecret(browserSecret) {
		if sessionID == "" {
			return nil
		}
		return s.Logout(ctx, sessionID, userID)
	}
	browserHash := HashToken(browserSecret)
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if _, err := store.AdvanceSSOBrowserGeneration(ctx, tx, browserHash, "", s.nowTime()); err != nil {
			return err
		}
		if sessionID == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions WHERE id = ? AND user_id = ?`), sessionID, userID)
		return err
	})
}

// RevokeLegacySessionToken deletes an unbound generation-0 session matching
// rawToken so a superseded pre-active cookie cannot resurface after an
// active-mode login or logout.
func (s *Service) RevokeLegacySessionToken(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.store.DeleteUnboundSessionByTokenHash(ctx, HashToken(rawToken))
}

// ChangePassword verifies the current password, stores the new hash, and
// revokes every other session of the user.
func (s *Service) ChangePassword(ctx context.Context, userID, currentSessionID, current, newPassword string) error {
	if len(newPassword) < minPasswordLength {
		return ErrValidation
	}
	identity, err := s.store.GetLocalIdentity(ctx, userID)
	if err != nil {
		return ErrInvalidCredentials
	}
	if err := VerifyPassword(current, identity.PasswordHash); err != nil {
		return ErrInvalidCredentials
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.store.UpdatePasswordHash(ctx, userID, hash); err != nil {
		return err
	}
	return s.store.DeleteSessionsByUser(ctx, userID, currentSessionID)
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
	if token == "" {
		return authn.Identity{}, false, nil
	}
	sess, err := s.store.GetSessionByTokenHash(ctx, HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("session", "session_read", err)
	}
	now := s.nowTime()
	if !sess.ExpiresAt.After(now) {
		_ = s.store.DeleteSession(ctx, sess.ID, sess.UserID)
		return authn.Identity{}, false, nil
	}
	if s.SSOMode() == store.SSOModeActive {
		current, err := s.store.IsCurrentSSOBrowserSession(ctx, sess)
		if err != nil {
			return authn.Identity{}, false, s.lookupUnavailable("session", "browser_generation", err)
		}
		if !current {
			return authn.Identity{}, false, nil
		}
	}
	user, err := s.activeUser(ctx, sess.UserID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable("session", "account_read", err)
	}
	if now.Sub(sess.LastSeenAt) > sessionTouchInterval {
		refreshIP := ""
		if ip != "" && ip != sess.IP {
			refreshIP = ip
		}
		expires := now.Add(s.SessionTTL())
		if s.SSOMode() == store.SSOModeActive && sess.CredentialProvenance == store.CredentialProvenanceSSO {
			expires = sess.ExpiresAt
		}
		_ = s.store.TouchSession(ctx, sess.ID, now, expires, refreshIP)
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable("session", "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	identity := identityOf(user, sess.ID, "")
	identity.CredentialProvenance = sess.CredentialProvenance
	identity, err = s.populateManagedIdentity(ctx, identity, user, now)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable("session", "managed_authority", err)
	}
	return identity, true, nil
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
		return authn.Identity{}, false, s.lookupUnavailable(credentialProvenancePAT, "token_read", err)
	}
	now := s.nowTime()
	if record.ExpiresAt != nil && record.ExpiresAt.Before(now) {
		return authn.Identity{}, false, nil
	}
	user, err := s.activeUser(ctx, record.UserID)
	if err != nil {
		if errors.Is(err, errAccountInactive) || errors.Is(err, sql.ErrNoRows) {
			return authn.Identity{}, false, nil
		}
		return authn.Identity{}, false, s.lookupUnavailable(credentialProvenancePAT, "account_read", err)
	}
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) > sessionTouchInterval {
		_ = s.store.TouchAPIToken(ctx, record.ID, now)
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable(credentialProvenancePAT, "organization_read", err)
	}
	if !usable {
		return authn.Identity{}, false, nil
	}
	identity := identityOf(user, "", record.ID)
	identity.CredentialProvenance = credentialProvenancePAT
	identity, err = s.populateManagedIdentity(ctx, identity, user, now)
	if err != nil {
		return authn.Identity{}, false, s.lookupUnavailable(credentialProvenancePAT, "managed_authority", err)
	}
	return identity, true, nil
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
	identity := identityOf(user, "", "")
	identity, err = s.populateManagedIdentity(ctx, identity, user, s.nowTime())
	if err != nil {
		return authn.Identity{}, false
	}
	return identity, true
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

func (s *Service) createSession(ctx context.Context, userID, userAgent, ip string) (string, error) {
	return s.createSessionWithProvenance(ctx, userID, userAgent, ip, store.CredentialProvenanceLocalPassword)
}

func (s *Service) createSessionWithProvenance(ctx context.Context, userID, userAgent, ip, provenance string) (string, error) {
	token, hash, err := GenerateSessionToken()
	if err != nil {
		return "", err
	}
	now := s.nowTime()
	session := &store.Session{
		UserID:               userID,
		TokenHash:            hash,
		CredentialProvenance: provenance,
		CreatedAt:            now,
		ExpiresAt:            now.Add(s.SessionTTL()),
		LastSeenAt:           now,
		UserAgent:            truncateUserAgent(userAgent),
		IP:                   ip,
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) createLocalBrowserSession(ctx context.Context, user *usermodels.User, verifiedPasswordHash, browserSecret, userAgent, ip string) (string, int64, error) {
	token, tokenHash, err := GenerateSessionToken()
	if err != nil {
		return "", 0, err
	}
	browserHash := HashToken(browserSecret)
	now := s.nowTime()
	var committedGeneration int64
	err = s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		lockedUser, err := userstore.LockUserInAuthTransaction(ctx, tx, user.ID)
		if err != nil || lockedUser.Status != usermodels.StatusActive || lockedUser.OrgID != user.OrgID {
			return ErrInvalidCredentials
		}
		localIdentity, err := store.GetLocalIdentityInTransaction(ctx, tx, user.ID)
		if err != nil || localIdentity.PasswordHash != verifiedPasswordHash {
			return ErrInvalidCredentials
		}
		generation, err := store.AdvanceSSOBrowserGeneration(ctx, tx, browserHash, "", now)
		if err != nil {
			return err
		}
		committedGeneration = generation
		session := &store.Session{
			UserID: user.ID, TokenHash: tokenHash, SSOBrowserSHA256: browserHash,
			SSOGeneration: generation, CredentialProvenance: store.CredentialProvenanceLocalPassword,
			CreatedAt: now, ExpiresAt: now.Add(s.SessionTTL()), LastSeenAt: now,
			UserAgent: truncateUserAgent(userAgent), IP: ip,
		}
		return store.InsertSessionInTransaction(ctx, tx, session)
	})
	if err != nil {
		return "", 0, err
	}
	return token, committedGeneration, nil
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
	identity := identityOf(user, "", "")
	identity, err = s.populateManagedIdentity(ctx, identity, user, s.nowTime())
	if err != nil {
		return authn.Identity{}, false, errors.Join(ErrIdentityUnavailable, err)
	}
	return identity, true, nil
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
