package backendapp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	gateways "github.com/kandev/kandev/internal/gateway/websocket"
	notificationservice "github.com/kandev/kandev/internal/notifications/service"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// pluginSSOBridge adapts the auth service to plugins.AuthLoginBridge: it
// authenticates a plugin-asserted external identity (OIDC/SAML) and sets the
// session cookie (name derived from the request host), so an auth-capable
// plugin can complete SSO login without ever holding the raw session token.
// AuthenticateExternal enforces that auth is enabled, so this returns an error
// (surfaced as 403 by the plugin webhook relay) when it is not.
type pluginSSOBridge struct {
	auth *auth.Service
}

// SessionCookieName returns the name of Kandev's own session cookie, used by
// the plugin webhook relay to strip it from headers forwarded to a plugin
// subprocess.
func (b pluginSSOBridge) SessionCookieName() string {
	return b.auth.CookieName()
}

func (b pluginSSOBridge) LoginExternal(c *gin.Context, provider, subject, email, displayName string) error {
	_, token, err := b.auth.AuthenticateExternal(c.Request.Context(), auth.ExternalIdentity{
		Provider:    provider,
		Subject:     subject,
		Email:       email,
		DisplayName: displayName,
	}, c.Request.UserAgent(), c.ClientIP())
	if err != nil {
		return err
	}
	authhttpapi.SetSessionCookie(c, b.auth.CookieNameForRequest(c.Request), token, b.auth.SessionTTL())
	return nil
}

type pluginSSOV2Adapter struct{ plugins *plugins.Service }

func (a pluginSSOV2Adapter) Resolve(
	ctx context.Context, binding authstore.SSOProviderBinding, redirectURI string,
) (auth.SSOV2BindingSnapshot, error) {
	candidate := plugins.SSOV2Binding{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		Binding: binding.ID, Revision: uint64(binding.Revision), Issuer: binding.Issuer,
		Endpoint: binding.AuthorizationEndpoint, ClientID: binding.ClientID,
		RedirectURI: redirectURI, GroupClaim: binding.GroupClaim,
	}
	resolved, err := a.plugins.ResolveSSOV2Runtime(ctx, candidate)
	if err != nil {
		return auth.SSOV2BindingSnapshot{}, err
	}
	return auth.SSOV2BindingSnapshot{
		PluginID: resolved.PluginID, PackageDigest: resolved.PackageDigest,
		ConfigSHA256: resolved.ConfigSHA256, ApprovedDigest: resolved.ApprovedDigest,
		RuntimeGeneration: resolved.RuntimeGeneration, BindingID: resolved.Binding,
		Revision: int64(resolved.Revision), Issuer: resolved.Issuer, Endpoint: resolved.Endpoint,
		ClientID: resolved.ClientID, RedirectURI: resolved.RedirectURI, GroupClaim: resolved.GroupClaim,
	}, nil
}

func (a pluginSSOV2Adapter) Start(
	ctx context.Context, binding auth.SSOV2BindingSnapshot, attemptID, state, nonce string,
) (string, error) {
	location, err := a.plugins.StartSSOV2(ctx, plugins.SSOV2Attempt{
		Binding: pluginBindingFromAuth(binding), ID: attemptID, State: state, Nonce: nonce,
	})
	return location, err
}

func (a pluginSSOV2Adapter) Finish(
	ctx context.Context, binding auth.SSOV2BindingSnapshot, attemptID, state, nonce, code string,
) (auth.SSOV2Assertion, error) {
	identity, err := a.plugins.FinishSSOV2(ctx, plugins.SSOV2Attempt{
		Binding: pluginBindingFromAuth(binding), ID: attemptID, State: state, Nonce: nonce,
	}, code)
	if err != nil {
		return auth.SSOV2Assertion{}, err
	}
	return auth.SSOV2Assertion{
		Issuer: identity.Issuer, Subject: identity.Subject, Email: identity.Email,
		EmailVerified: identity.EmailVerified, DisplayName: identity.DisplayName, Groups: identity.Groups,
	}, nil
}

func (a pluginSSOV2Adapter) Pin(ctx context.Context, binding auth.SSOV2BindingSnapshot) (func(), error) {
	return a.plugins.PinSSOV2Binding(ctx, pluginBindingFromAuth(binding))
}

func pluginBindingFromAuth(binding auth.SSOV2BindingSnapshot) plugins.SSOV2Binding {
	return plugins.SSOV2Binding{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: binding.RuntimeGeneration, Binding: binding.BindingID,
		Revision: uint64(binding.Revision), Issuer: binding.Issuer, Endpoint: binding.Endpoint,
		ClientID: binding.ClientID, RedirectURI: binding.RedirectURI, GroupClaim: binding.GroupClaim,
	}
}

func authBindingFromPlugin(binding plugins.SSOV2Binding) auth.SSOV2BindingSnapshot {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: binding.RuntimeGeneration, BindingID: binding.Binding,
		Revision: int64(binding.Revision), Issuer: binding.Issuer, Endpoint: binding.Endpoint,
		ClientID: binding.ClientID, RedirectURI: binding.RedirectURI, GroupClaim: binding.GroupClaim,
	}
}

// provideAuthService wires the opt-in authentication service. Whether auth is
// enforced is read from cfg.Features.Auth (the `features.auth` runtime flag,
// already resolved at startup); credentials come from the auth store, accounts
// from the user store, and the setup-wizard ownership backfills from task +
// secrets. dbPool is retained for signature symmetry with the other providers.
func provideAuthService(
	ctx context.Context,
	cfg *config.Config,
	_ *db.Pool,
	repos *Repositories,
	log *logger.Logger,
) (*auth.Service, error) {
	if err := validateProductionSSOMode(ctx, repos.Auth); err != nil {
		return nil, err
	}
	backfills := []auth.BackfillFunc{
		// Pre-auth workspaces (owner_id='') become the admin's at setup.
		repos.Task.ClaimUnownedWorkspaces,
	}
	// Notification providers deliberately have no entry here. Unlike
	// workspaces and secrets, every provider row has always been written with
	// a concrete owner (userstore.DefaultUserID) rather than an empty one, and
	// Setup promotes that very row into the admin account, so pre-auth
	// providers already belong to the admin and there is nothing to claim.
	//
	// Pre-auth secrets (user_id='') are claimed the same way. Interface
	// assertion keeps SecretStore mocks free of the method.
	if claimer, ok := repos.Secrets.(interface {
		ClaimUnowned(context.Context, string) error
	}); ok {
		backfills = append(backfills, claimer.ClaimUnowned)
	}
	service, err := auth.NewService(ctx, auth.Deps{
		Cfg:       cfg,
		Store:     repos.Auth,
		Users:     repos.UserAccounts,
		Backfills: backfills,
		Log:       log,
	})
	if err != nil {
		return nil, err
	}
	service.SetSSOTenantGuard(org.ActiveInAuthTransaction)
	return service, nil
}

func validateProductionSSOMode(ctx context.Context, authStore *authstore.Store) error {
	mode, err := authStore.GetSSOMode(ctx)
	if err != nil {
		return fmt.Errorf("read durable auth SSO mode: %w", err)
	}
	if mode != authstore.SSOModeLegacy {
		return fmt.Errorf("unsupported production auth SSO mode %q", mode)
	}
	return nil
}

func validateSSOStoragePair(authVersion, grantVersion int) error {
	if (authVersion == 1 && grantVersion == 1) ||
		(authVersion == 2 && grantVersion == 2) ||
		(authVersion == 3 && grantVersion == 2) {
		return nil
	}
	return fmt.Errorf("unsupported SSO schema pair auth=%d grants=%d; stop all hosts and inspect with kandev maintenance auth prepare-sso --home-dir <path>", authVersion, grantVersion)
}

// notificationAuthEnforced tells the notification service whether more than
// one account can exist. It decides what an unresolvable notification owner
// means: with authentication enforced the notification is dropped, because
// falling back to the default user would deliver another user's task title and
// session state to the administrator's webhook. A nil auth service is a build
// with authentication unavailable, which is the single-user case.
func notificationAuthEnforced(authSvc *auth.Service) notificationservice.AuthEnforced {
	return func() bool { return authSvc != nil && authSvc.Mode() != auth.ModeDisabled }
}

// gatewayAuthPolicy assembles the WS gateway scoping hooks from the auth and
// task services. The workspace-owner resolver performs an authoritative lookup
// for fallback routing and owner-only delivery authorization.
func gatewayAuthPolicy(
	authSvc *auth.Service, taskSvc *taskservice.Service, taskRepo *sqliterepo.Repository, officeRepo *officesqlite.Repository,
) gateways.AuthPolicy {
	var chatWorkspace func(context.Context, string, bool) (string, error)
	if officeRepo != nil {
		chatWorkspace = cachedChatWorkspace(officeRepo.AgentChatWorkspace)
	}
	return gateways.AuthPolicy{
		OfficeChatWorkspace:   chatWorkspace,
		ExecutorConfiguration: taskSvc.AuthorizeExecutorConfiguration,
		Enforced:              func() bool { return authSvc.Mode() != auth.ModeDisabled },
		ResolveToken:          authSvc.ResolveBearer,
		// A restored subtree-capability identity must pass the same live
		// account gate as cookie/PAT auth: IdentityForUser fails when the
		// account is missing or no longer active.
		ActiveUser: func(ctx context.Context, userID string) bool {
			_, ok := authSvc.IdentityForUser(ctx, userID)
			return ok
		},
		Subscriptions: gateways.SubscriptionAccessPolicy{
			Task:    taskSvc.AuthorizeTaskAccess,
			Session: taskSvc.AuthorizeSessionAccess,
			Run:     runSubscriptionCheck(taskSvc, officeRepo),
		},
		WorkspaceOwner:   newWorkspaceOwnerResolver(taskRepo),
		WorkspaceReaders: taskSvc.WorkspaceReaderIDs,
		// The user-shell actions name a task environment and treat task_id as
		// optional, so the dispatch backstop needs an environment-keyed check.
		ActionEnvironment: taskSvc.AuthorizeEnvironmentAccess,
		Revalidate:        authSvc.RevalidateIdentity,
	}
}

// organizationStatusChecker adapts the organization service to the auth gate.
// A missing or suspended organization is a definitive rejection; any other
// read error is unavailable and must not be reported as an invalid credential.
// The interface keeps the mapping testable without constructing the full
// organization service.
func organizationStatusChecker(orgs interface {
	Get(context.Context, string) (*org.Org, error)
}) auth.OrgStatusChecker {
	return func(ctx context.Context, orgID string) (bool, error) {
		record, err := orgs.Get(ctx, orgID)
		if errors.Is(err, org.ErrOrgNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !record.Active() {
			return false, nil
		}
		if deleting, ok := orgs.(interface {
			HasDeletionIntent(context.Context, string) (bool, error)
		}); ok {
			marked, err := deleting.HasDeletionIntent(ctx, orgID)
			if err != nil {
				return false, err
			}
			if marked {
				return false, nil
			}
		}
		return true, nil
	}
}

// runSubscriptionCheck resolves a run's owning workspace (via its agent
// profile) and defers to the task service's workspace reach rule.
// Unlike WorkspaceOwner (which runs on every workspace broadcast), this
// runs once per run.subscribe — a rare control message — so it is not
// cached.
//
// An ordinary (non-Office) Kanban agent profile has workspace_id=""
// (schema default, never backfilled) — the dominant case, since the run
// processor and workflow-engine queue_run dispatch run for every backend,
// not just Office. AuthorizeWorkspaceAccess's workspaceID=="" branch means
// "no workspace scoping applies" (used for dangling references elsewhere
// in the task service), which would silently allow subscribing to these
// runs; that meaning does not apply here, so an empty resolution is denied
// outright before it ever reaches that helper. officeRepo==nil fails
// closed for the same reason: this is a security check, not a visibility
// fallback.
func runSubscriptionCheck(taskSvc *taskservice.Service, officeRepo *officesqlite.Repository) func(context.Context, string) error {
	return func(ctx context.Context, runID string) error {
		if officeRepo == nil {
			return repoerrors.ErrWorkspaceNotFound
		}
		workspaceID, err := officeRepo.GetRunWorkspaceID(ctx, runID)
		if err != nil {
			return err
		}
		if workspaceID == "" {
			return repoerrors.ErrWorkspaceNotFound
		}
		chatWS, err := officeRepo.AgentChatWorkspace(ctx, runID, true)
		if err != nil {
			return err
		}
		if chatWS != "" {
			return taskSvc.AuthorizeWorkspaceScope(ctx, chatWS, authz.ScopeWorkspaceManage)
		}
		return taskSvc.AuthorizeWorkspaceAccess(ctx, workspaceID)
	}
}

// ownerCacheTTL bounds staleness of cached chat-workspace classification.
const ownerCacheTTL = 30 * time.Second

// Streaming events often repeat the same task and run IDs. Cache successful
// classifications briefly and bound the number of records kept by the gateway.
func cachedChatWorkspace(resolve func(context.Context, string, bool) (string, error)) func(context.Context, string, bool) (string, error) {
	type resource struct {
		id  string
		run bool
	}
	var mu sync.Mutex
	entries := make(map[resource]string)
	expires := time.Now().Add(ownerCacheTTL)
	return func(ctx context.Context, id string, run bool) (string, error) {
		key := resource{id, run}
		mu.Lock()
		if time.Now().After(expires) || len(entries) >= 1024 {
			clear(entries)
			expires = time.Now().Add(ownerCacheTTL)
		}
		workspace, found := entries[key]
		mu.Unlock()
		if found {
			return workspace, nil
		}
		workspace, err := resolve(ctx, id, run)
		if err == nil {
			mu.Lock()
			entries[key] = workspace
			mu.Unlock()
		}
		return workspace, err
	}
}

// newWorkspaceOwnerResolver reads the committed workspace owner on every call;
// owner fallback routing and delivery authorization must observe transfers
// immediately rather than a cached owner.
func newWorkspaceOwnerResolver(taskRepo *sqliterepo.Repository) gateways.WorkspaceOwnerResolver {
	return func(ctx context.Context, workspaceID string) (string, error) {
		workspace, err := taskRepo.GetWorkspace(ctx, workspaceID)
		if err != nil {
			return "", err
		}
		return workspace.OwnerID, nil
	}
}

// warnIfExposedWithoutAuth surfaces the fail-closed nudge promised by
// ServerConfig.NonLoopbackBinds: a server reachable off-box without
// authentication gets a prominent startup warning.
func warnIfExposedWithoutAuth(cfg *config.Config, svc *auth.Service, log *logger.Logger) {
	if svc == nil || svc.Mode() != auth.ModeDisabled {
		return
	}
	binds, err := cfg.Server.NonLoopbackBinds()
	if err != nil || len(binds) == 0 {
		return
	}
	log.Warn("server is reachable on non-loopback interfaces WITHOUT authentication; "+
		"enable the Authentication feature toggle (Settings > System > Feature Toggles) "+
		"or set KANDEV_FEATURES_AUTH=true",
		zap.Strings("binds", binds))
}

// wireExternalAgentTokenAccess gives Auth the current user's workspace guard
// and name lookup without importing Tasks into the auth package.
func wireExternalAgentTokenAccess(authSvc *auth.Service, taskSvc *taskservice.Service) {
	if authSvc == nil || taskSvc == nil {
		return
	}
	profileWorkspaceAccess := externalProfileWorkspaceAccess{tasks: taskSvc}
	organizationAccess := externalProfileOrganizationAccess{}
	authSvc.SetExternalWorkspaceAccess(&auth.ExternalWorkspaceAccess{
		Authorize: func(ctx context.Context, workspaceID string, scope authz.Scope) error {
			err := taskSvc.AuthorizeWorkspaceScope(ctx, workspaceID, scope)
			if taskservice.IsForbidden(err) {
				return auth.ErrExternalAgentWorkspaceForbidden
			}
			if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
				return auth.ErrExternalAgentWorkspaceNotFound
			}
			return err
		},
		Lookup: func(ctx context.Context, workspaceID string) (string, bool, error) {
			workspace, err := taskSvc.GetWorkspace(ctx, workspaceID)
			if err != nil {
				if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || taskservice.IsForbidden(err) {
					return "", false, nil
				}
				return "", false, err
			}
			if workspace == nil {
				return "", false, nil
			}
			return workspace.Name, true, nil
		},
		List: func(ctx context.Context) ([]auth.ExternalWorkspace, error) {
			workspaces, err := taskSvc.ListWorkspacesWithAccessErrors(ctx)
			if err != nil {
				return nil, err
			}
			result := make([]auth.ExternalWorkspace, 0, len(workspaces))
			for _, workspace := range workspaces {
				if workspace == nil {
					continue
				}
				result = append(result, auth.ExternalWorkspace{ID: workspace.ID, Name: workspace.Name})
			}
			return result, nil
		},
		OfficeWorkspace: func(ctx context.Context, workspaceID string) (bool, error) {
			office, err := profileWorkspaceAccess.IsOfficeWorkspace(ctx, workspaceID)
			if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
				return false, nil
			}
			return office, err
		},
		AuthorizeOrganization: func(ctx context.Context, scope authz.Scope) error {
			if err := organizationAccess.AuthorizeOrganization(ctx, scope); err != nil {
				return auth.ErrExternalAgentWorkspaceForbidden
			}
			return nil
		},
	})
}

func wireExecutorAdmission(authSvc *auth.Service, taskSvc *taskservice.Service, manager interface {
	SetExecutorAdmission(func(context.Context, string, string, string) (context.Context, error))
}) {
	taskSvc.SetExecutorIdentityResolver(func(ctx context.Context, userID string) (authn.Identity, bool) {
		if authSvc.Mode() == auth.ModeDisabled {
			return authhttpmw.SyntheticIdentity(), true
		}
		return authSvc.IdentityForUser(ctx, userID)
	})
	manager.SetExecutorAdmission(taskSvc.PrepareExecutorAdmission)
}

// githubInstallationActorContextFor resolves the durable initiator at each callback admission.
func githubInstallationActorContextFor(authSvc *auth.Service) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, userID string) (context.Context, error) {
		if authSvc == nil {
			return nil, taskservice.ErrForbidden
		}
		if authSvc.Mode() == auth.ModeDisabled {
			return authn.WithIdentity(ctx, authhttpmw.SyntheticIdentity()), nil
		}
		identity, ok := authSvc.IdentityForUser(ctx, userID)
		if !ok {
			return nil, taskservice.ErrForbidden
		}
		return authn.WithIdentity(ctx, identity), nil
	}
}
