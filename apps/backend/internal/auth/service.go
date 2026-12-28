// Package auth implements kandev's opt-in user authentication: local
// email+password identities (OIDC-ready schema), DB-backed browser sessions,
// personal access tokens, invites, and the auth-mode state machine.
//
// Opt-in contract: when the feature is disabled the HTTP/WS middleware injects
// a synthetic admin identity for the pre-auth single user, so downstream code
// is identity-aware while behavior stays byte-identical to the unauthenticated
// product.
package auth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/httpcookie"
	"github.com/kandev/kandev/internal/common/logger"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// Mode is the effective authentication mode of the instance.
type Mode string

const (
	// ModeDisabled preserves today's unauthenticated single-user behavior.
	ModeDisabled Mode = "disabled"
	// ModeSetup means auth is required but no admin identity exists yet: the
	// first visitor completes the setup wizard and becomes the admin.
	ModeSetup Mode = "setup"
	// ModeEnabled means auth is fully enforced.
	ModeEnabled Mode = "enabled"
)

const (
	minPasswordLength = 8

	loginRateWindow   = 5 * time.Minute
	loginRateAttempts = 10

	// sessionTouchInterval throttles sliding-expiry writes.
	sessionTouchInterval = time.Minute

	maxUserAgentLen = 256

	// baseSessionCookieName is the session cookie base name. The effective
	// name is request-host derived (see CookieNameForRequest): port-scoped on
	// a ported host so multiple instances on one host keep isolated sessions,
	// plain on a default-port host. An explicit auth.cookieName config value
	// replaces the base name entirely (verbatim, never suffixed).
	baseSessionCookieName    = "kandev_session"
	baseSSOBrowserCookieName = "kandev_sso_browser"
)

// Sentinel errors surfaced to HTTP handlers.
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrRateLimited        = errors.New("too many attempts; try again later")
	ErrSetupNotAvailable  = errors.New("setup is not available")
	ErrInviteInvalid      = errors.New("invite is invalid, expired, or already used")
	ErrLastAdmin          = errors.New("cannot remove or disable the last active admin")
	ErrEmailTaken         = errors.New("email is already in use")
	ErrValidation         = errors.New("invalid input")
	ErrUserNotFound       = errors.New("user not found")
	ErrInviteNotFound     = errors.New("invite not found")
	// ErrOrganizationScopeRequired refuses account administration when
	// organizations are active but the caller carries no organization.
	ErrOrganizationScopeRequired = errors.New("organization scope is required")
)

// BackfillFunc claims pre-auth unowned resources (workspaces, secrets) for the
// admin created by the setup wizard. Wired in backendapp to avoid coupling the
// auth service to the task/secrets packages.
type BackfillFunc func(ctx context.Context, ownerID string) error

// Deps are the service dependencies.
type Deps struct {
	Cfg       *config.Config
	Store     *store.Store
	Users     userstore.AccountRepository
	Backfills []BackfillFunc
	Log       *logger.Logger
}

// Service implements authentication flows and mode resolution.
//
// Authentication is turned on/off through the `features.auth` runtime feature
// flag (Settings > System > Feature Toggles, or KANDEV_FEATURES_AUTH). The
// effective flag value has already been resolved into cfg.Features.Auth at
// startup (env > DB override > profile default), so the service simply reads
// it — there is no separate auth-enable setting.
type Service struct {
	cfg       *config.Config
	store     *store.Store
	users     userstore.AccountRepository
	backfills []BackfillFunc
	log       *logger.Logger
	limiter   *loginLimiter
	mode      atomic.Value // Mode
	ssoMode   atomic.Value // store.SSOMode

	// setupMu serializes the setup wizard so two concurrent first-visitors
	// cannot both mutate the shared default-user profile before the identity
	// insert commits.
	setupMu sync.Mutex

	// dummyHash equalizes login timing for unknown emails.
	dummyHash string

	// orgStatus fails sessions and tokens closed for a suspended
	// organization. Nil when organizations are off.
	orgStatus OrgStatusChecker

	// adminCreated places the first admin and grants the operator tier before
	// setup creates the identity that switches authentication into enabled mode.
	adminCreated func(ctx context.Context, userID string) error

	// ssoTenantGuard locks and validates the bound organization inside the
	// account credential transaction when multi-tenancy is enabled.
	ssoTenantGuard func(context.Context, *sqlx.Tx, string) (bool, error)
	ssoAdapter     SSOV2Adapter

	// externalWorkspaceAccess validates external agent token issuance and
	// computes account-list status without coupling Auth to Tasks.
	externalWorkspaceAccess *ExternalWorkspaceAccess

	now                func() time.Time
	ssoLiveConfig      func(context.Context, store.SSOProviderBinding) (configDigest, slotRevision, packageDigest string, err error)
	ssoConfigFence     func(context.Context, string, func() error) error
	revocationNotifier func(context.Context, string)
}

// ExternalWorkspaceAccess adapts the task service to the external token
// surface. Authorize enforces the current user's scopes on a workspace; Lookup
// returns the workspace name only when the current user can still read it.
type ExternalWorkspaceAccess struct {
	Authorize             func(ctx context.Context, workspaceID string, scope authz.Scope) error
	Lookup                func(ctx context.Context, workspaceID string) (name string, readable bool, err error)
	List                  func(ctx context.Context) ([]ExternalWorkspace, error)
	AuthorizeOrganization func(ctx context.Context, scope authz.Scope) error
	OfficeWorkspace       func(ctx context.Context, workspaceID string) (bool, error)
}

// ExternalWorkspace is the safe discovery projection used while validating
// all-accessible token grants and building the account token list.
type ExternalWorkspace struct {
	ID   string
	Name string
}

// SetExternalWorkspaceAccess installs the workspace guard used by external
// agent token issuance and listing.
func (s *Service) SetExternalWorkspaceAccess(access *ExternalWorkspaceAccess) {
	s.externalWorkspaceAccess = access
}

// SetAdminCreatedHook installs the pre-commit setup callback.
func (s *Service) SetAdminCreatedHook(hook func(ctx context.Context, userID string) error) {
	s.adminCreated = hook
}

// SetSSOTenantGuard installs the same-transaction tenant check used by seeded
// SSO account admission.
func (s *Service) SetSSOTenantGuard(guard func(context.Context, *sqlx.Tx, string) (bool, error)) {
	s.ssoTenantGuard = guard
}

func (s *Service) SetSSOV2Adapter(adapter SSOV2Adapter) { s.ssoAdapter = adapter }

// SetNow installs the trusted UTC host clock used by SSO ordering, expiry and
// audit decisions. Production defaults to time.Now.
func (s *Service) SetNow(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	s.now = now
}

func (s *Service) nowTime() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// SetSSOBindingLiveConfig installs the host readback that computes the live
// bound configuration digest, secret slot revision and loaded package digest
// for approval checks.
func (s *Service) SetSSOBindingLiveConfig(
	live func(context.Context, store.SSOProviderBinding) (configDigest, slotRevision, packageDigest string, err error),
) {
	s.ssoLiveConfig = live
}

// SetSSOBindingConfigFence installs the host configuration/dispatch fence used
// around reapproval and recovery so live readback and the auth revision commit
// are serialized with plugin config, install and uninstall writes.
func (s *Service) SetSSOBindingConfigFence(
	fence func(ctx context.Context, pluginID string, apply func() error) error,
) {
	s.ssoConfigFence = fence
}

func (s *Service) withSSOBindingConfigFence(ctx context.Context, pluginID string, apply func() error) error {
	if s.ssoConfigFence == nil {
		return apply()
	}
	return s.ssoConfigFence(ctx, pluginID, apply)
}

// SetRevocationNotifier installs the post-commit notification hook for
// revalidating or closing live sockets after authority changes.
func (s *Service) SetRevocationNotifier(notify func(context.Context, string)) {
	s.revocationNotifier = notify
}

func (s *Service) notifyRevocation(ctx context.Context, userIDs ...string) {
	if s.revocationNotifier == nil {
		return
	}
	seen := map[string]bool{}
	for _, userID := range userIDs {
		if userID == "" || seen[userID] {
			continue
		}
		seen[userID] = true
		s.revocationNotifier(ctx, userID)
	}
}

// NewService constructs the service and computes the initial mode.
func NewService(ctx context.Context, deps Deps) (*Service, error) {
	ssoMode, err := deps.Store.GetSSOMode(ctx)
	if err != nil {
		return nil, err
	}
	dummy, err := HashPassword("kandev-timing-equalizer")
	if err != nil {
		return nil, err
	}
	s := &Service{
		cfg:       deps.Cfg,
		store:     deps.Store,
		users:     deps.Users,
		backfills: deps.Backfills,
		log:       deps.Log,
		limiter:   newLoginLimiter(loginRateWindow, loginRateAttempts, nil),
		dummyHash: dummy,
	}
	s.ssoMode.Store(ssoMode)
	if err := s.refreshMode(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// SSOMode returns the durable, startup-loaded SSO login selection.
func (s *Service) SSOMode() store.SSOMode {
	if mode, ok := s.ssoMode.Load().(store.SSOMode); ok {
		return mode
	}
	return ""
}

// Mode returns the cached effective auth mode.
func (s *Service) Mode() Mode {
	if v, ok := s.mode.Load().(Mode); ok {
		return v
	}
	return ModeDisabled
}

// CookieName returns the configured session cookie name (request-less form).
// An explicitly configured auth.cookieName is returned verbatim; the empty
// default resolves to the base name. Contexts without a request (tests) must
// pass this form or use CookieNameForRequest with a request.
func (s *Service) CookieName() string {
	if name := strings.TrimSpace(s.cfg.Auth.CookieName); name != "" {
		return name
	}
	return baseSessionCookieName
}

// CookieNameForRequest returns the session cookie name for a specific
// request. A non-empty configured auth.cookieName is returned verbatim —
// custom names disable automatic port isolation and must be unique per
// cookie host. The empty default is port-scoped from the request host
// (kandev_session_<port> on a ported host, plain kandev_session otherwise)
// so two instances on one host (same IP, different ports) keep isolated
// sessions instead of overwriting each other's token.
func (s *Service) CookieNameForRequest(r *http.Request) string {
	if name := strings.TrimSpace(s.cfg.Auth.CookieName); name != "" {
		return name
	}
	return httpcookie.ScopedName(r, baseSessionCookieName)
}

// SSOBrowserCookieNameForRequest scopes the SSO browser owner to the same
// request port as the session cookie.
func (s *Service) SSOBrowserCookieNameForRequest(r *http.Request) string {
	return httpcookie.ScopedName(r, baseSSOBrowserCookieName)
}

// SessionCookieNameForBrowser selects a generation-specific cookie after SSO
// mode is active. Older unbound sessions retain the established name.
func (s *Service) SessionCookieNameForBrowser(ctx context.Context, r *http.Request, browserSecret string) (string, error) {
	base := s.CookieNameForRequest(r)
	if s.SSOMode() != store.SSOModeActive || browserSecret == "" {
		return base, nil
	}
	if !validSSOBrowserSecret(browserSecret) {
		return "", ErrValidation
	}
	generation, err := s.store.CurrentSSOBrowserGeneration(ctx, HashToken(browserSecret))
	if err != nil {
		return "", err
	}
	return s.SessionCookieNameForGeneration(r, generation), nil
}

func (s *Service) SessionCookieNameForGeneration(r *http.Request, generation int64) string {
	return s.CookieNameForRequest(r) + "_g" + strconv.FormatInt(generation, 10)
}

// SessionTTL returns the sliding session lifetime.
func (s *Service) SessionTTL() time.Duration {
	hours := s.cfg.Auth.SessionTTLHours
	if hours <= 0 {
		hours = 720
	}
	return time.Duration(hours) * time.Hour
}

// refreshMode recomputes the mode cache from the effective `features.auth`
// flag and the presence of an admin identity:
//
//	flag off              → Disabled (single-user, today's behavior)
//	flag on, no admin yet → Setup    (first visitor runs the wizard)
//	flag on, admin exists → Enabled
func (s *Service) refreshMode(ctx context.Context) error {
	if !s.cfg.Features.Auth {
		s.mode.Store(ModeDisabled)
		return nil
	}
	count, err := s.store.CountAdminIdentities(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		s.mode.Store(ModeSetup)
	} else {
		s.mode.Store(ModeEnabled)
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateEmailPassword(email, password string) error {
	if email == "" || !strings.Contains(email, "@") {
		return ErrValidation
	}
	if len(password) < minPasswordLength {
		return ErrValidation
	}
	return nil
}

// identityOf builds the request identity from the account record. The org and
// the operator tier come from the stored user and from nowhere else, so no
// caller-supplied value can influence which tenant a request belongs to.
// ErrOrgUnavailable reports a correct credential whose organization is
// suspended. It is deliberately distinct from ErrInvalidCredentials: the
// password was right, and saying otherwise would send the user to reset it.
var ErrOrgUnavailable = errors.New("your organization is currently unavailable")

// OrgStatusChecker reports whether an organization may serve requests. Wired
// from backendapp; nil on instances without organizations. A non-nil error
// means the organization could not be read, which callers treat as unavailable
// rather than as a definitive rejection.
type OrgStatusChecker func(ctx context.Context, orgID string) (bool, error)

// SetOrgStatusChecker installs the suspended-organization gate.
func (s *Service) SetOrgStatusChecker(check OrgStatusChecker) { s.orgStatus = check }

// orgUsable reports whether the identity's organization may serve requests.
// A suspended org fails every session and token closed, which is what makes
// suspension a real lever rather than a label.
func (s *Service) orgUsable(ctx context.Context, orgID string) (bool, error) {
	if s.orgStatus == nil || orgID == "" {
		return true, nil
	}
	return s.orgStatus(ctx, orgID)
}

// callerOrgID returns the requesting user's organization, or "" when
// organizations are off. Accounts and invites created by an admin inherit it,
// which is why neither path takes an org parameter.
func callerOrgID(ctx context.Context) string {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return ""
	}
	return identity.OrgID
}

// tenancyEnabled reports whether organizations are active in this process.
// Assignment rows survive disabling the feature, so callers must gate scoping
// on the flag rather than on a non-empty stored org ID.
func (s *Service) tenancyEnabled() bool {
	return s.cfg != nil && s.cfg.Features.MultiTenancy
}

// adminOrgScope returns the caller's organization when tenancy is active, or
// "" with a nil error on the unscoped single-team path. A missing organization
// is rejected before any lookup.
func (s *Service) adminOrgScope(ctx context.Context) (string, error) {
	if !s.tenancyEnabled() {
		return "", nil
	}
	orgID := callerOrgID(ctx)
	if orgID == "" {
		return "", ErrOrganizationScopeRequired
	}
	return orgID, nil
}

func (s *Service) tenantAccounts() (userstore.TenantAccountRepository, bool) {
	repo, ok := s.users.(userstore.TenantAccountRepository)
	return repo, ok
}

func identityOf(user *usermodels.User, sessionID, tokenID string) authn.Identity {
	return authn.Identity{
		UserID:    user.ID,
		Role:      roleOf(user),
		OrgID:     user.OrgID,
		Instance:  user.IsOperator,
		SessionID: sessionID,
		TokenID:   tokenID,
	}
}

// roleOf carries the STORED role through unchanged. It deliberately does not
// normalize: authz.NormalizeOrgRole maps an unrecognized role to guest, the
// least privileged one, whereas usermodels.NormalizeRole defaults to member
// for write paths. Normalizing here would turn an unknown stored value into a
// collaborator on every org-visible workspace.
func roleOf(user *usermodels.User) authn.Role {
	return authn.Role(user.Role)
}

func truncateUserAgent(ua string) string {
	if len(ua) > maxUserAgentLen {
		return ua[:maxUserAgentLen]
	}
	return ua
}
