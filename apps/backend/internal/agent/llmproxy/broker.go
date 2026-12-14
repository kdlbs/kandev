package llmproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"go.uber.org/zap"
)

// HarnessGenerationMetadataKey is the fallback authoritative generation
// evidence read when no live verifier is wired.
const HarnessGenerationMetadataKey = "llm_proxy_harness_generation"

// Store is the narrow repository surface the broker needs.
type Store interface {
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	GetTask(ctx context.Context, id string) (*models.Task, error)
	SetSessionMetadataKeyIfAbsent(ctx context.Context, sessionID, key string, value interface{}) (bool, error)
	SetSessionMetadataKeyIfJSONValue(ctx context.Context, sessionID, key string, expectedValue, value interface{}) (bool, error)
}

// PeerEvidence is the authenticated transport evidence for one instance. It
// must come from a positive control authentication, never from request data.
type PeerEvidence struct {
	Authenticated  bool
	InstanceID     string
	Owner          llmproxy.Owner
	ActorUserID    string
	ActorRole      string
	ActorSynthetic bool
}

// BindingPeer pushes and reads binding state on one exact agentctl instance.
type BindingPeer interface {
	ProbeLLMProxyBinding(ctx context.Context, owner llmproxy.Owner) (llmproxy.BindingStatus, error)
	InstallLLMProxyBinding(ctx context.Context, req llmproxy.InstallRequest) (llmproxy.BindingStatus, error)
	RevokeLLMProxyBinding(ctx context.Context, req llmproxy.RevokeRequest) (llmproxy.BindingStatus, error)
}

// ResolveRequest carries the authorized live owner to a credential source.
type ResolveRequest struct {
	// TaskExposure marks credential material released to the task-owned peer.
	TaskExposure   bool
	Session        *models.TaskSession
	Task           *models.Task
	RouteID        string
	AuthKind       llmproxy.AuthKind
	Ref            CredentialRef
	ActorUserID    string
	ActorRole      string
	ActorSynthetic bool
}

type actorScope struct {
	userID    string
	role      string
	synthetic bool
}

func actorScopeFromEvidence(evidence PeerEvidence) actorScope {
	return actorScope{userID: evidence.ActorUserID, role: evidence.ActorRole, synthetic: evidence.ActorSynthetic}
}

func actorScopeFromRecord(record Record) actorScope {
	return actorScope{userID: record.ActorUserID, role: record.ActorRole, synthetic: record.ActorSynthetic}
}

// CredentialResolver resolves one authorized credential reference.
type CredentialResolver func(ctx context.Context, req ResolveRequest) (llmproxy.Credential, error)

// CredentialAuthorizer rechecks live account and workspace entitlement before
// the broker installs or resolves a credential reference.
type CredentialAuthorizer func(ctx context.Context, req ResolveRequest) error

// HandleResolver resolves one protected secret-use handle inside the backend.
type HandleResolver func(ctx context.Context, req ResolveRequest) (llmproxy.Credential, error)

// GenerationVerifier confirms the harness generation against live lifecycle
// state. Nil falls back to committed session metadata.
type GenerationVerifier func(ctx context.Context, session *models.TaskSession, owner llmproxy.Owner) (bool, error)

// BrokerConfig configures the credential broker.
type BrokerConfig struct {
	Store            Store
	Routes           *Registry
	Resolve          CredentialResolver
	VerifyGeneration GenerationVerifier
	Logger           *logger.Logger
	Now              func() time.Time
}

// Broker authorizes binding installs, revocations, and Mode A2 streams.
type Broker struct {
	store            Store
	routes           *Registry
	resolve          CredentialResolver
	verifyGeneration GenerationVerifier
	log              *logger.Logger
	now              func() time.Time
	metrics          *Metrics
	authorizeMu      sync.RWMutex
	authorizeRef     CredentialAuthorizer
	handleResolver   HandleResolver
	tunnelsMu        sync.Mutex
	tunnels          map[llmproxy.Owner]*brokerTunnel
	tunnelLimits     TunnelLimits
	tunnelTLS        *tls.Config
}

// NewBroker builds a broker. A nil route registry fails closed for all
// operations.
func NewBroker(cfg BrokerConfig) *Broker {
	log := cfg.Logger
	if log == nil {
		log = logger.Default()
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	routes := cfg.Routes
	if routes == nil {
		routes = &Registry{routes: map[string]Route{}}
	}
	return &Broker{
		store:            cfg.Store,
		routes:           routes,
		resolve:          cfg.Resolve,
		verifyGeneration: cfg.VerifyGeneration,
		log:              log.WithFields(zap.String("component", "llm-proxy-broker")),
		now:              now,
		metrics:          NewMetrics(),
		tunnels:          make(map[llmproxy.Owner]*brokerTunnel),
		tunnelLimits:     DefaultTunnelLimits(),
	}
}

// Metrics returns the broker metric store.
func (b *Broker) Metrics() *Metrics { return b.metrics }

// SetCredentialAuthorizer wires the live workspace entitlement check used for
// ordinary workspace secrets and protected handles.
func (b *Broker) SetCredentialAuthorizer(authorizer CredentialAuthorizer) {
	b.authorizeMu.Lock()
	defer b.authorizeMu.Unlock()
	b.authorizeRef = authorizer
}

// SetCredentialResolver connects the live policy owner before serving requests.
func (b *Broker) SetCredentialResolver(resolver CredentialResolver) {
	b.authorizeMu.Lock()
	defer b.authorizeMu.Unlock()
	b.resolve = resolver
}

func (b *Broker) credentialResolver() CredentialResolver {
	b.authorizeMu.RLock()
	defer b.authorizeMu.RUnlock()
	return b.resolve
}

// SetHandleResolver wires the backend-only protected handle resolver.
func (b *Broker) SetHandleResolver(resolver HandleResolver) {
	b.authorizeMu.Lock()
	defer b.authorizeMu.Unlock()
	b.handleResolver = resolver
}

func (b *Broker) credentialAuthorizer() CredentialAuthorizer {
	b.authorizeMu.RLock()
	defer b.authorizeMu.RUnlock()
	return b.authorizeRef
}

func (b *Broker) protectedHandleResolver() HandleResolver {
	b.authorizeMu.RLock()
	defer b.authorizeMu.RUnlock()
	return b.handleResolver
}

// Routes exposes the immutable registry for tunnel egress.
func (b *Broker) Routes() *Registry { return b.routes }

// Authorize validates one live owner tuple. allowTerminal permits revoke-only
// transitions for sessions that already reached a terminal state.
func (b *Broker) Authorize(
	ctx context.Context,
	evidence PeerEvidence,
	allowTerminal bool,
) (*models.TaskSession, *models.Task, error) {
	if !evidence.Authenticated {
		return nil, nil, fmt.Errorf("%w: authenticated control is required", ErrDenied)
	}
	if strings.TrimSpace(evidence.InstanceID) == "" {
		return nil, nil, fmt.Errorf("%w: authenticated instance identity is required", ErrDenied)
	}
	if err := evidence.Owner.Validate(); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrDenied, err)
	}
	return b.authorize(ctx, evidence.Owner, allowTerminal)
}

func (b *Broker) authorize(
	ctx context.Context,
	owner llmproxy.Owner,
	allowTerminal bool,
) (*models.TaskSession, *models.Task, error) {
	if b.store == nil {
		return nil, nil, fmt.Errorf("%w: session store is unavailable", ErrUnavailable)
	}
	session, err := b.store.GetTaskSession(ctx, owner.SessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return nil, nil, fmt.Errorf("%w: session is unavailable", ErrDenied)
		}
		return nil, nil, fmt.Errorf("%w: read session: %v", ErrUnavailable, err)
	}
	if session == nil {
		return nil, nil, fmt.Errorf("%w: session is unavailable", ErrDenied)
	}
	if !allowTerminal {
		if err := validateAdmittedSessionState(session.State); err != nil {
			return nil, nil, err
		}
	}
	task, err := b.store.GetTask(ctx, session.TaskID)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: read task: %v", ErrUnavailable, err)
	}
	if task == nil || task.ID != session.TaskID {
		return nil, nil, fmt.Errorf("%w: task ownership does not match the session", ErrDenied)
	}
	if task.ArchivedAt != nil && !allowTerminal {
		return nil, nil, fmt.Errorf("%w: task is archived", ErrDenied)
	}
	if err := b.validateOwnerEvidence(ctx, session, owner, allowTerminal); err != nil {
		return nil, nil, err
	}
	return session, task, nil
}

func validateAdmittedSessionState(state models.TaskSessionState) error {
	switch state {
	case models.TaskSessionStateStarting,
		models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput:
		return nil
	default:
		return fmt.Errorf("%w: session state %s is not admitted", ErrDenied, state)
	}
}

func (b *Broker) validateOwnerEvidence(
	ctx context.Context,
	session *models.TaskSession,
	owner llmproxy.Owner,
	allowTerminal bool,
) error {
	if session.AgentExecutionID != "" && session.AgentExecutionID != owner.ExecutionID {
		return fmt.Errorf("%w: execution does not match the live session", ErrDenied)
	}
	if session.AgentExecutionID == "" && !allowTerminal && session.State != models.TaskSessionStateStarting {
		return fmt.Errorf("%w: live execution evidence is unavailable", ErrDenied)
	}
	if b.verifyGeneration != nil {
		ok, err := b.verifyGeneration(ctx, session, owner)
		if err != nil {
			return fmt.Errorf("%w: verify harness generation: %v", ErrUnavailable, err)
		}
		if !ok {
			return fmt.Errorf("%w: harness generation does not match", ErrDenied)
		}
		return nil
	}
	committed, ok := metadataUint64(session.Metadata, HarnessGenerationMetadataKey)
	if !ok || committed != owner.HarnessGeneration {
		return fmt.Errorf("%w: harness generation is unproven", ErrDenied)
	}
	return nil
}

func metadataUint64(metadata map[string]interface{}, key string) (uint64, bool) {
	value, ok := metadata[key]
	if !ok {
		return 0, false
	}
	switch typed := value.(type) {
	case uint64:
		return typed, typed > 0
	case int64:
		return uint64(typed), typed > 0
	case int:
		return uint64(typed), typed > 0
	case float64:
		if typed <= 0 || typed != float64(uint64(typed)) {
			return 0, false
		}
		return uint64(typed), true
	default:
		return 0, false
	}
}

// RouteSelection chooses one route and optional auth header kind.
type RouteSelection struct {
	RouteID  string
	AuthKind llmproxy.AuthKind
}

// InstallOptions describes one binding install.
type InstallOptions struct {
	Mode        llmproxy.Mode
	Adapter     llmproxy.AdapterID
	Generation  uint64
	Routes      []RouteSelection
	Credentials []CredentialRef
}

// Install authorizes and pushes one binding snapshot.
func (b *Broker) Install(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
	opts InstallOptions,
) (status llmproxy.BindingStatus, err error) {
	provider := llmproxy.ProviderUnknown
	if len(opts.Routes) > 0 {
		provider = llmproxy.ProviderForRouteID(opts.Routes[0].RouteID)
	}
	defer func() { b.metrics.Request(provider, opts.Mode, metricsOutcome(err)) }()
	if err := validateInstallOptions(opts); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if peer == nil {
		return llmproxy.BindingStatus{}, fmt.Errorf("%w: binding peer is unavailable", ErrUnavailable)
	}
	session, task, record, err := b.loadAuthorizedRecord(ctx, evidence, false)
	if err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if err := b.validateCredentialRefs(ctx, session, task, evidence, opts); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if opts.Generation == 0 {
		opts.Generation = nextBindingGeneration(record)
	}
	if err := validateInstallRecord(record, evidence, opts.Generation); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	status, err = peer.ProbeLLMProxyBinding(ctx, evidence.Owner)
	if err != nil {
		return llmproxy.BindingStatus{}, classifyPeerError("probe", err)
	}
	if err := validatePeerStatus(status, evidence.Owner, opts.Generation); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	binding, refs, err := b.buildBinding(ctx, session, evidence, opts)
	if err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if err := b.reauthorizeInstallRecord(ctx, evidence, session.ID, record, opts.Generation); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	next, write, err := b.installRecord(ctx, session, record, evidence.Owner, opts, binding, refs)
	if err != nil {
		return llmproxy.BindingStatus{}, err
	}
	next.InstanceID = evidence.InstanceID
	next.ActorUserID = evidence.ActorUserID
	next.ActorRole = evidence.ActorRole
	next.ActorSynthetic = evidence.ActorSynthetic
	if write {
		if err := b.casRecord(ctx, session.ID, record, next); err != nil {
			return llmproxy.BindingStatus{}, err
		}
	}
	return b.pushBinding(ctx, peer, session.ID, evidence.Owner, status, binding, next)
}

func validateInstallOptions(opts InstallOptions) error {
	if !opts.Mode.Valid() {
		return fmt.Errorf("%w: unsupported delivery mode", ErrDenied)
	}
	if err := validateRouteSelections(opts.Routes, opts.Credentials); err != nil {
		return err
	}
	hasHandle := false
	for _, ref := range opts.Credentials {
		if err := ref.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrDenied, err)
		}
		if ref.HasHandle() {
			hasHandle = true
		}
	}
	if hasHandle && opts.Mode != llmproxy.ModeA2 {
		return fmt.Errorf("%w: protected handles require mode a2", ErrDenied)
	}
	return nil
}

func (b *Broker) validateCredentialRefs(
	ctx context.Context,
	session *models.TaskSession,
	task *models.Task,
	evidence PeerEvidence,
	opts InstallOptions,
) error {
	if session == nil || task == nil {
		return fmt.Errorf("%w: task evidence is unavailable", ErrDenied)
	}
	authorizer := b.credentialAuthorizer()
	routeKinds := make(map[string]llmproxy.AuthKind, len(opts.Routes))
	for _, route := range opts.Routes {
		routeKinds[route.RouteID] = route.AuthKind
	}
	for _, ref := range opts.Credentials {
		if ref.HasHandle() {
			if ref.WorkspaceID != "" && ref.WorkspaceID != task.WorkspaceID {
				return fmt.Errorf("%w: credential handle belongs to another workspace", ErrDenied)
			}
			if b.protectedHandleResolver() == nil {
				return fmt.Errorf("%w: protected handle resolution is unavailable", ErrUnavailable)
			}
		}
		if authorizer == nil {
			continue
		}
		_, effectiveKind, err := b.routes.Lookup(ref.RouteID, routeKinds[ref.RouteID])
		if err != nil {
			return fmt.Errorf("%w: %v", ErrDenied, err)
		}
		err = authorizer(ctx, ResolveRequest{
			Session: session, Task: task, RouteID: ref.RouteID,
			AuthKind: effectiveKind, Ref: ref,
			ActorUserID: evidence.ActorUserID, ActorRole: evidence.ActorRole,
			ActorSynthetic: evidence.ActorSynthetic,
		})
		if err != nil {
			return classifyAuthorizationError("authorize credential", err)
		}
	}
	return nil
}

func nextBindingGeneration(record Record) uint64 {
	generation := record.Generation
	if record.RevokedThrough > generation {
		generation = record.RevokedThrough
	}
	return generation + 1
}

func validateInstallRecord(record Record, evidence PeerEvidence, generation uint64) error {
	owner := evidence.Owner
	if record.Installed && record.InstanceID != "" && record.InstanceID != evidence.InstanceID {
		return fmt.Errorf("%w: another instance holds the current binding", ErrConflict)
	}
	if generation <= record.RevokedThrough {
		return fmt.Errorf("%w: generation is at or below the revocation marker", ErrConflict)
	}
	if record.Owner != (llmproxy.Owner{}) && record.Owner != owner && record.Installed {
		return fmt.Errorf("%w: another owner holds the current binding", ErrConflict)
	}
	if record.Installed && record.Generation > generation {
		return fmt.Errorf("%w: installed generation is newer", ErrConflict)
	}
	if record.Installed && record.Generation == generation &&
		(record.ActorUserID != evidence.ActorUserID || record.ActorRole != evidence.ActorRole ||
			record.ActorSynthetic != evidence.ActorSynthetic) {
		return fmt.Errorf("%w: generation is bound to another actor", ErrConflict)
	}
	return nil
}

func validatePeerStatus(status llmproxy.BindingStatus, owner llmproxy.Owner, generation uint64) error {
	if status.Installed && status.Owner != owner {
		return fmt.Errorf("%w: peer holds another owner's binding", ErrConflict)
	}
	if status.Generation > generation {
		return fmt.Errorf("%w: peer generation is newer", ErrConflict)
	}
	return nil
}

func (b *Broker) reauthorizeInstallRecord(ctx context.Context, evidence PeerEvidence, sessionID string, record Record, generation uint64) error {
	if _, _, err := b.Authorize(ctx, evidence, false); err != nil {
		return err
	}
	latestSession, err := b.store.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("%w: reauthorize binding: %v", ErrUnavailable, err)
	}
	latest := readRecord(latestSession)
	if err := validateInstallRecord(latest, evidence, generation); err != nil {
		return err
	}
	if !recordEqual(latest, record) {
		if !latest.Installed && latest.RevokedThrough > record.RevokedThrough {
			return fmt.Errorf("%w: binding was revoked during credential resolution", ErrAuthRequired)
		}
		return fmt.Errorf("%w: binding changed during credential resolution", ErrConflict)
	}
	return nil
}

func (b *Broker) pushBinding(
	ctx context.Context,
	peer BindingPeer,
	sessionID string,
	owner llmproxy.Owner,
	status llmproxy.BindingStatus,
	binding llmproxy.Binding,
	next Record,
) (llmproxy.BindingStatus, error) {
	expectedGeneration := uint64(0)
	if status.Installed {
		expectedGeneration = status.Generation
	}
	installed, err := peer.InstallLLMProxyBinding(ctx, llmproxy.InstallRequest{
		ExpectedGeneration: expectedGeneration,
		Binding:            binding,
	})
	if err != nil {
		return llmproxy.BindingStatus{}, classifyPeerError("install", err)
	}
	acked := next
	acked.UpdatedAt = b.now().UTC()
	if err := b.casRecord(ctx, sessionID, next, acked); err != nil {
		return installed, err
	}
	return installed, nil
}

func validateRouteSelections(routes []RouteSelection, refs []CredentialRef) error {
	if len(routes) == 0 {
		return fmt.Errorf("%w: at least one route is required", ErrDenied)
	}
	seen := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		if err := llmproxy.ValidateRouteID(route.RouteID); err != nil {
			return fmt.Errorf("%w: %v", ErrDenied, err)
		}
		if _, exists := seen[route.RouteID]; exists {
			return fmt.Errorf("%w: duplicate route %q", ErrDenied, route.RouteID)
		}
		seen[route.RouteID] = struct{}{}
	}
	if len(refs) != len(routes) {
		return fmt.Errorf("%w: every route requires one credential reference", ErrDenied)
	}
	refRoutes := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		if _, exists := refRoutes[ref.RouteID]; exists {
			return fmt.Errorf("%w: duplicate credential reference %q", ErrDenied, ref.RouteID)
		}
		refRoutes[ref.RouteID] = struct{}{}
		if _, ok := seen[ref.RouteID]; !ok {
			return fmt.Errorf("%w: credential reference %q is not a selected route", ErrDenied, ref.RouteID)
		}
	}
	return nil
}

func (b *Broker) buildBinding(
	ctx context.Context,
	session *models.TaskSession,
	evidence PeerEvidence,
	opts InstallOptions,
) (llmproxy.Binding, []CredentialRef, error) {
	refs := append([]CredentialRef(nil), opts.Credentials...)
	binding := llmproxy.Binding{Mode: opts.Mode, Owner: evidence.Owner, Generation: opts.Generation}
	for _, selection := range opts.Routes {
		route, kind, err := b.routes.Lookup(selection.RouteID, selection.AuthKind)
		if err != nil {
			return llmproxy.Binding{}, nil, err
		}
		wireRoute := llmproxy.Route{
			ID:                      route.Entry.ID,
			Provider:                route.Entry.Provider,
			AuthKind:                kind,
			VersionPrefix:           route.Entry.VersionPrefix,
			AllowPrivateDestination: route.Entry.AllowPrivateDestination,
			PinnedAddresses:         append([]string(nil), route.Entry.PinnedAddresses...),
		}
		if opts.Mode.Direct() {
			wireRoute.UpstreamURL = route.Upstream.String()
			ref, ok := credentialRefForRoute(refs, route.Entry.ID)
			if !ok {
				return llmproxy.Binding{}, nil, fmt.Errorf("%w: missing credential for route %q", ErrDenied, route.Entry.ID)
			}
			credential, err := b.resolveCredential(
				ctx, session, actorScopeFromEvidence(evidence), route.Entry.ID, kind, ref, true)
			if err != nil {
				return llmproxy.Binding{}, nil, err
			}
			binding.Credentials = append(binding.Credentials, llmproxy.RouteCredential{
				Route:      wireRoute,
				Credential: credential,
			})
		}
		binding.Routes = append(binding.Routes, wireRoute)
	}
	if err := binding.Validate(); err != nil {
		return llmproxy.Binding{}, nil, fmt.Errorf("%w: %v", ErrDenied, err)
	}
	return binding, refs, nil
}

func sameRouteStatuses(saved []llmproxy.RouteStatus, routes []llmproxy.Route) bool {
	if len(saved) != len(routes) {
		return false
	}
	want := make(map[string]llmproxy.RouteStatus, len(routes))
	for _, route := range routes {
		want[route.ID] = llmproxy.RouteStatus{ID: route.ID, Provider: route.Provider, AuthKind: route.AuthKind}
	}
	for _, route := range saved {
		if want[route.ID] != route {
			return false
		}
	}
	return true
}

func credentialRefForRoute(refs []CredentialRef, routeID string) (CredentialRef, bool) {
	for _, ref := range refs {
		if ref.RouteID == routeID {
			return ref, true
		}
	}
	return CredentialRef{}, false
}

func (b *Broker) resolveCredential(
	ctx context.Context,
	session *models.TaskSession,
	actor actorScope,
	routeID string,
	authKind llmproxy.AuthKind,
	ref CredentialRef,
	taskExposure bool,
) (llmproxy.Credential, error) {
	task, err := b.store.GetTask(ctx, session.TaskID)
	if err != nil {
		return llmproxy.Credential{}, fmt.Errorf("%w: read task for credential: %v", ErrUnavailable, err)
	}
	req := ResolveRequest{
		TaskExposure: taskExposure,
		Session:      session, Task: task, RouteID: routeID, AuthKind: authKind, Ref: ref,
		ActorUserID: actor.userID, ActorRole: actor.role, ActorSynthetic: actor.synthetic,
	}
	if authorizer := b.credentialAuthorizer(); authorizer != nil {
		if err := authorizer(ctx, req); err != nil {
			return llmproxy.Credential{}, classifyAuthorizationError("authorize credential", err)
		}
	}
	resolve := b.credentialResolver()
	if ref.HasHandle() {
		if handleResolver := b.protectedHandleResolver(); handleResolver != nil {
			resolve = CredentialResolver(handleResolver)
		} else {
			resolve = nil
		}
	}
	if resolve == nil {
		return llmproxy.Credential{}, fmt.Errorf("%w: credential source is unavailable", ErrUnavailable)
	}
	credential, err := resolve(ctx, req)
	if err != nil {
		if errors.Is(err, ErrAuthRequired) {
			return llmproxy.Credential{}, fmt.Errorf("%w: resolve credential: %v", ErrAuthRequired, err)
		}
		return llmproxy.Credential{}, fmt.Errorf("%w: resolve credential: %v", ErrUnavailable, err)
	}
	if strings.TrimSpace(credential.Value) == "" {
		return llmproxy.Credential{}, fmt.Errorf("%w: empty credential material", ErrUnavailable)
	}
	if credential.ExpiresAt != nil && !b.now().Before(*credential.ExpiresAt) {
		return llmproxy.Credential{}, fmt.Errorf("%w: credential expired", ErrAuthRequired)
	}
	return credential, nil
}

func (b *Broker) installRecord(
	ctx context.Context,
	session *models.TaskSession,
	current Record,
	owner llmproxy.Owner,
	opts InstallOptions,
	binding llmproxy.Binding,
	refs []CredentialRef,
) (Record, bool, error) {
	if current.Installed && recordMatchesGeneration(current, owner, opts.Generation) {
		if current.Mode != opts.Mode || !sameCredentialRefs(current.CredentialRefs, refs) ||
			!sameRouteStatuses(current.Routes, binding.Routes) {
			return Record{}, false, fmt.Errorf("%w: generation already describes a different binding", ErrConflict)
		}
		return current, false, nil
	}
	if current.Installed && current.Owner == owner && current.Generation > opts.Generation {
		return Record{}, false, fmt.Errorf("%w: committed generation is newer", ErrConflict)
	}
	next := Record{
		Owner:          owner,
		ActorUserID:    current.ActorUserID,
		ActorRole:      current.ActorRole,
		ActorSynthetic: current.ActorSynthetic,
		Mode:           opts.Mode,
		Adapter:        opts.Adapter,
		Generation:     opts.Generation,
		Revision:       current.Revision + 1,
		RevokedThrough: current.RevokedThrough,
		Installed:      true,
		CredentialRefs: refs,
		UpdatedAt:      b.now().UTC(),
	}
	for _, route := range binding.Routes {
		next.Routes = append(next.Routes, llmproxy.RouteStatus{
			ID:       route.ID,
			Provider: route.Provider,
			AuthKind: route.AuthKind,
		})
	}
	_ = session
	_ = ctx
	return next, true, nil
}

// Revoke advances the authoritative revocation marker and pushes it when the
// exact peer is reachable.
func (b *Broker) Revoke(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
	generation uint64,
) (status llmproxy.BindingStatus, pushed bool, err error) {
	mode := llmproxy.Mode("unknown")
	defer func() { b.metrics.Request(llmproxy.ProviderUnknown, mode, metricsOutcome(err)) }()
	if generation == 0 {
		return llmproxy.BindingStatus{}, false, fmt.Errorf("%w: revocation generation is required", ErrDenied)
	}
	session, _, record, err := b.loadAuthorizedRecord(ctx, evidence, true)
	if err != nil {
		return llmproxy.BindingStatus{}, false, err
	}
	mode = record.Mode
	if record.Installed && (record.Owner != evidence.Owner || record.InstanceID != evidence.InstanceID) {
		return llmproxy.BindingStatus{}, false, fmt.Errorf("%w: another owner holds the current binding", ErrConflict)
	}
	if generation < record.RevokedThrough || generation < record.Generation {
		if generation == record.RevokedThrough && !record.Installed {
			return bindingStatus(record, time.Time{}), true, nil
		}
		return llmproxy.BindingStatus{}, false, fmt.Errorf("%w: stale revocation generation", ErrConflict)
	}
	next := record
	next.Owner = evidence.Owner
	next.Installed = false
	next.RevokedThrough = generation
	next.UpdatedAt = b.now().UTC()
	if err := b.casRecord(ctx, session.ID, record, next); err != nil {
		return llmproxy.BindingStatus{}, false, err
	}
	b.closeTunnel(evidence.Owner)
	status = bindingStatus(next, time.Time{})
	status.Generation = generation
	if peer == nil {
		return status, false, nil
	}
	if _, err := peer.RevokeLLMProxyBinding(ctx, llmproxy.RevokeRequest{
		Owner:      evidence.Owner,
		Generation: generation,
	}); err != nil {
		b.log.Warn("llm proxy revocation push failed; marker retained for reconnect", zap.Error(err))
		return status, false, classifyPeerError("revoke", err)
	}
	return status, true, nil
}

// Reconcile reauthorizes the exact owner, rebuilds the persisted binding from
// its current revision, and re-installs it on the peer without rotating the
// credential generation. It is used after reconnect, adoption, and process
// replacement.
func (b *Broker) Reconcile(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
) (llmproxy.BindingStatus, error) {
	return b.reconcile(ctx, evidence, peer, false)
}

// ReconcileReplacement installs the committed generation on a replacement
// helper instance. The committed actor authorizes credential references; the
// incoming request still proves the exact owner tuple. Stale or revoked
// records fail closed.
func (b *Broker) ReconcileReplacement(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
) (llmproxy.BindingStatus, error) {
	return b.reconcile(ctx, evidence, peer, true)
}

func (b *Broker) reconcile(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
	allowInstanceReplacement bool,
) (llmproxy.BindingStatus, error) {
	if peer == nil {
		return llmproxy.BindingStatus{}, fmt.Errorf("%w: binding peer is unavailable", ErrUnavailable)
	}
	session, task, record, err := b.loadAuthorizedRecord(ctx, evidence, true)
	if err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if !record.Installed || record.RevokedThrough >= record.Generation {
		deliverRevocation(ctx, peer, evidence, record)
		return llmproxy.BindingStatus{}, fmt.Errorf("%w: binding is revoked", ErrAuthRequired)
	}
	if err := validateReconcileRecord(evidence, record, allowInstanceReplacement); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if _, _, err := b.Authorize(ctx, evidence, false); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	opts := reconcileInstallOptions(record)
	resolveEvidence := evidenceWithCommittedActor(evidence, record)
	if err := b.validateCredentialRefs(ctx, session, task, resolveEvidence, opts); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	binding, _, err := b.buildBinding(ctx, session, resolveEvidence, opts)
	if err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if err := b.reauthorizeResolvedRecord(ctx, evidence, session.ID, record); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	return b.installReconcileBinding(ctx, session, evidence, peer, record, binding, allowInstanceReplacement)
}

func validateReconcileRecord(evidence PeerEvidence, record Record, allowInstanceReplacement bool) error {
	if record.Owner != evidence.Owner {
		return fmt.Errorf("%w: binding is not installed for this owner", ErrAuthRequired)
	}
	if !allowInstanceReplacement && record.InstanceID != evidence.InstanceID {
		return fmt.Errorf("%w: binding is not installed for this peer", ErrAuthRequired)
	}
	return nil
}

func reconcileInstallOptions(record Record) InstallOptions {
	opts := InstallOptions{
		Mode:        record.Mode,
		Adapter:     record.Adapter,
		Generation:  record.Generation,
		Credentials: append([]CredentialRef(nil), record.CredentialRefs...),
	}
	for _, route := range record.Routes {
		opts.Routes = append(opts.Routes, RouteSelection{RouteID: route.ID, AuthKind: route.AuthKind})
	}
	return opts
}

func evidenceWithCommittedActor(evidence PeerEvidence, record Record) PeerEvidence {
	evidence.ActorUserID = record.ActorUserID
	evidence.ActorRole = record.ActorRole
	evidence.ActorSynthetic = record.ActorSynthetic
	return evidence
}

func (b *Broker) installReconcileBinding(
	ctx context.Context,
	session *models.TaskSession,
	evidence PeerEvidence,
	peer BindingPeer,
	record Record,
	binding llmproxy.Binding,
	allowInstanceReplacement bool,
) (llmproxy.BindingStatus, error) {
	status, err := peer.ProbeLLMProxyBinding(ctx, evidence.Owner)
	if err != nil {
		return llmproxy.BindingStatus{}, classifyPeerError("probe", err)
	}
	expected := uint64(0)
	if status.Installed {
		expected = status.Generation
	}
	if expected > record.Generation {
		return llmproxy.BindingStatus{}, fmt.Errorf("%w: peer generation is newer", ErrConflict)
	}
	installed, err := peer.InstallLLMProxyBinding(ctx, llmproxy.InstallRequest{
		ExpectedGeneration: expected,
		Binding:            binding,
	})
	if err != nil {
		return llmproxy.BindingStatus{}, classifyPeerError("reconcile", err)
	}
	if allowInstanceReplacement && record.InstanceID != evidence.InstanceID {
		next := record
		next.InstanceID = evidence.InstanceID
		next.UpdatedAt = b.now().UTC()
		if err := b.casRecord(ctx, session.ID, record, next); err != nil {
			return installed, err
		}
	}
	return installed, nil
}

// RevokeNext advances the revocation marker to the next generation. It is a
// no-op when no binding or marker exists for the owner.
func (b *Broker) RevokeNext(
	ctx context.Context,
	evidence PeerEvidence,
	peer BindingPeer,
) (llmproxy.BindingStatus, bool, error) {
	_, _, record, err := b.loadAuthorizedRecord(ctx, evidence, true)
	if err != nil {
		return llmproxy.BindingStatus{}, false, err
	}
	if !record.Installed && record.Generation == 0 && record.RevokedThrough == 0 {
		return llmproxy.BindingStatus{Generation: 0}, false, nil
	}
	return b.Revoke(ctx, evidence, peer, nextBindingGeneration(record))
}

// StreamRoute is one authorized Mode A2 route resolved for egress.
type StreamRoute struct {
	Route      Route
	AuthKind   llmproxy.AuthKind
	Credential llmproxy.Credential
	Generation uint64
}

// ResolveStream reauthorizes one Mode A2 request and resolves its credential.
func (b *Broker) ResolveStream(
	ctx context.Context,
	evidence PeerEvidence,
	routeID string,
) (result *StreamRoute, err error) {
	provider := llmproxy.ProviderForRouteID(routeID)
	mode := llmproxy.Mode("unknown")
	defer func() { b.metrics.Request(provider, mode, metricsOutcome(err)) }()
	session, _, record, err := b.loadAuthorizedRecord(ctx, evidence, false)
	if err != nil {
		return nil, err
	}
	if err := validateA2Record(record, evidence.Owner); err != nil {
		return nil, err
	}
	mode = record.Mode
	statusRoute, err := boundRoute(record, routeID)
	if err != nil {
		return nil, err
	}
	route, kind, err := b.routes.Lookup(routeID, statusRoute.AuthKind)
	if err != nil {
		return nil, err
	}
	ref, ok := credentialRefForRoute(record.CredentialRefs, routeID)
	if !ok {
		return nil, fmt.Errorf("%w: missing credential reference", ErrDenied)
	}
	credential, err := b.resolveCredential(
		ctx, session, actorScopeFromRecord(record), routeID, kind, ref, false)
	if err != nil {
		return nil, err
	}
	if err := b.reauthorizeResolvedRecord(ctx, evidence, session.ID, record); err != nil {
		return nil, err
	}
	return &StreamRoute{Route: route, AuthKind: kind, Credential: credential, Generation: record.Generation}, nil
}

func validateA2Record(record Record, owner llmproxy.Owner) error {
	if !record.Installed || record.Mode != llmproxy.ModeA2 || record.Owner != owner {
		return fmt.Errorf("%w: mode a2 binding is not installed", ErrAuthRequired)
	}
	if record.RevokedThrough >= record.Generation {
		return fmt.Errorf("%w: binding revoked", ErrAuthRequired)
	}
	return nil
}

func boundRoute(record Record, routeID string) (*llmproxy.RouteStatus, error) {
	for i := range record.Routes {
		if record.Routes[i].ID == routeID {
			return &record.Routes[i], nil
		}
	}
	return nil, fmt.Errorf("%w: route %q is not in the binding", ErrDenied, routeID)
}

func deliverRevocation(ctx context.Context, peer BindingPeer, evidence PeerEvidence, record Record) {
	if record.InstanceID != evidence.InstanceID || record.RevokedThrough == 0 {
		return
	}
	_, _ = peer.RevokeLLMProxyBinding(ctx, llmproxy.RevokeRequest{
		Owner: evidence.Owner, Generation: record.RevokedThrough,
	})
}

func (b *Broker) reauthorizeResolvedRecord(ctx context.Context, evidence PeerEvidence, sessionID string, record Record) error {
	if _, _, err := b.Authorize(ctx, evidence, false); err != nil {
		return err
	}
	latestSession, err := b.store.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("%w: reauthorize binding: %v", ErrUnavailable, err)
	}
	latest := readRecord(latestSession)
	if latest.Revision != record.Revision || latest.Generation != record.Generation ||
		latest.RevokedThrough != record.RevokedThrough || !latest.Installed {
		return fmt.Errorf("%w: binding changed during credential resolution", ErrUnavailable)
	}
	return nil
}

// RecordReachableHint confirms the persisted Mode A2 generation for a live
// tunnel.
func (b *Broker) RecordGeneration(ctx context.Context, evidence PeerEvidence) (uint64, error) {
	_, _, record, err := b.loadAuthorizedRecord(ctx, evidence, false)
	if err != nil {
		return 0, err
	}
	if !record.Installed || !recordMatchesGeneration(record, evidence.Owner, record.Generation) {
		return 0, fmt.Errorf("%w: binding is not installed", ErrAuthRequired)
	}
	return record.Generation, nil
}

func classifyAuthorizationError(operation string, err error) error {
	if errors.Is(err, ErrAuthRequired) {
		return fmt.Errorf("%w: %s: %v", ErrAuthRequired, operation, err)
	}
	if errors.Is(err, ErrUnavailable) {
		return fmt.Errorf("%w: %s: %v", ErrUnavailable, operation, err)
	}
	return fmt.Errorf("%w: %s: %v", ErrUnavailable, operation, err)
}

func classifyPeerError(operation string, err error) error {
	if errors.Is(err, ErrAuthRequired) {
		return fmt.Errorf("%w: %s: %v", ErrAuthRequired, operation, err)
	}
	if errors.Is(err, ErrConflict) {
		return fmt.Errorf("%w: %s: %v", ErrConflict, operation, err)
	}
	return fmt.Errorf("%w: %s: %v", ErrUnavailable, operation, err)
}
