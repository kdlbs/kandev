package github

import (
	"context"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/credentialrefresh"
)

// ResolveCopilotAppGrant returns the current committed access token after
// rechecking actor, workspace, purpose, and the live grant revision.
func (s *Service) ResolveCopilotAppGrant(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
) (CopilotAppGrantAccess, error) {
	if s == nil || s.connectionSecrets == nil || s.credentialRefresh == nil {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantRequired
	}
	if req.Purpose != copilotGrantPurpose || strings.TrimSpace(req.GrantID) == "" {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantRequired
	}
	if err := s.authorizeWorkspaceAccess(ctx, req.WorkspaceID); err != nil {
		return CopilotAppGrantAccess{}, err
	}
	bundle, err := s.loadOwnedCopilotGrant(ctx, req)
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	if bundle.Status == copilotGrantStatusPending {
		access, err := s.verifyPendingCopilotGrant(ctx, bundle)
		if err != nil {
			return CopilotAppGrantAccess{}, err
		}
		return s.recheckCopilotGrantRelease(ctx, req, access)
	}
	if !copilotGrantNeedsRefresh(bundle, req) {
		return bundle.access(), nil
	}
	observedRevision := bundle.Revision
	value, err := s.credentialRefresh.Do(ctx, s.copilotGrantRefreshKey(bundle), func(refreshCtx context.Context) (any, error) {
		return s.refreshCopilotGrant(refreshCtx, req, observedRevision)
	})
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	access, _ := value.(CopilotAppGrantAccess)
	if access.AccessToken == "" {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantInvalid
	}
	return s.recheckCopilotGrantRelease(ctx, req, access)
}

func (s *Service) nowUTC() time.Time { return time.Now().UTC() }

func (s *Service) copilotGrantRefreshKey(bundle copilotGrantBundle) string {
	return credentialrefresh.ProviderGitHub + ":" +
		copilotGrantCanonicalKey(bundle.Host, bundle.AppClientID, bundle.GitHubUserID)
}

func (s *Service) loadOwnedCopilotGrant(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
) (copilotGrantBundle, error) {
	_, bundle, err := s.findCopilotGrantByID(ctx, req.GrantID)
	if err != nil {
		return copilotGrantBundle{}, err
	}
	if bundle.WorkspaceID != req.WorkspaceID || bundle.UserID != req.ActorUserID {
		return copilotGrantBundle{}, ErrCopilotAppGrantForbidden
	}
	switch bundle.Status {
	case copilotGrantStatusActive, copilotGrantStatusPending:
		return bundle, nil
	default:
		return copilotGrantBundle{}, ErrCopilotAppGrantRequired
	}
}

func copilotGrantNeedsRefresh(bundle copilotGrantBundle, req CopilotAppGrantResolveRequest) bool {
	if bundle.RejectedRevision > 0 && bundle.RejectedRevision >= bundle.Revision {
		return true
	}
	if req.RejectedRevision > 0 && req.RejectedRevision >= bundle.Revision {
		return true
	}
	return !copilotGrantAccessFresh(bundle, time.Now().UTC())
}

func (s *Service) recheckCopilotGrantRelease(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
	access CopilotAppGrantAccess,
) (CopilotAppGrantAccess, error) {
	if err := s.authorizeWorkspaceAccess(ctx, req.WorkspaceID); err != nil {
		return CopilotAppGrantAccess{}, err
	}
	current, err := s.loadOwnedCopilotGrant(ctx, req)
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	if current.Revision == access.Revision && current.AccessToken == access.AccessToken {
		return access, nil
	}
	if current.Status == copilotGrantStatusActive && copilotGrantAccessFresh(current, s.nowUTC()) &&
		current.RejectedRevision < current.Revision {
		return current.access(), nil
	}
	return CopilotAppGrantAccess{}, ErrCopilotAppGrantConflict
}

func copilotGrantAccessFresh(bundle copilotGrantBundle, now time.Time) bool {
	return bundle.Status == copilotGrantStatusActive && bundle.AccessToken != "" &&
		(bundle.AccessExpiresAt.IsZero() || bundle.AccessExpiresAt.After(now.Add(copilotGrantRefreshMargin)))
}

func (bundle copilotGrantBundle) access() CopilotAppGrantAccess {
	return CopilotAppGrantAccess{
		AccessToken: bundle.AccessToken, Revision: bundle.Revision, ExpiresAt: bundle.AccessExpiresAt,
	}
}

func (s *Service) refreshCopilotGrant(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
	observedRevision int64,
) (any, error) {
	bundle, err := s.loadOwnedCopilotGrant(ctx, req)
	if err != nil {
		return nil, err
	}
	if bundle.Status == copilotGrantStatusPending {
		access, err := s.verifyPendingCopilotGrant(ctx, bundle)
		if err != nil {
			return nil, err
		}
		return access, nil
	}
	if bundle.Revision != observedRevision {
		if copilotGrantAccessFresh(bundle, s.nowUTC()) && bundle.RejectedRevision < bundle.Revision {
			return bundle.access(), nil
		}
		observedRevision = bundle.Revision
	}
	if bundle.RefreshToken == "" ||
		(bundle.RefreshExpiresAt != nil && !bundle.RefreshExpiresAt.After(s.nowUTC())) {
		return nil, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
	}
	outcome := credentialrefresh.OutcomeUnavailable
	defer func() { s.credentialRefresh.Record(credentialrefresh.ProviderGitHub, outcome) }()
	client := s.copilotGrantClient(bundle.AppClientID, bundle.AppClientSecret)
	refreshed, err := client.RefreshUserToken(ctx, bundle.RefreshToken)
	if err != nil {
		if isDefinitivePersonalAuthFailure(err) {
			outcome = credentialrefresh.OutcomeAuthRequired
			return nil, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
		}
		return nil, ErrCopilotAppGrantUnavailable
	}
	if err := validatePersonalTokens(refreshed, s.nowUTC()); err != nil {
		outcome = credentialrefresh.OutcomeAuthRequired
		return nil, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
	}
	pending, staged, err := s.stageCopilotGrantRotation(ctx, bundle, observedRevision, refreshed)
	if err != nil {
		return nil, err
	}
	if !staged {
		return s.settleConcurrentCopilotRotation(ctx, req, pending)
	}
	return s.completeCopilotGrantRotation(ctx, pending, &outcome)
}

func (s *Service) settleConcurrentCopilotRotation(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
	current copilotGrantBundle,
) (any, error) {
	if current.Status == copilotGrantStatusPending {
		return s.verifyPendingCopilotGrant(ctx, current)
	}
	if copilotGrantAccessFresh(current, s.nowUTC()) && current.RejectedRevision < current.Revision {
		return current.access(), nil
	}
	return nil, ErrCopilotAppGrantConflict
}

func (s *Service) stageCopilotGrantRotation(
	ctx context.Context,
	bundle copilotGrantBundle,
	observedRevision int64,
	refreshed GitHubOAuthTokens,
) (copilotGrantBundle, bool, error) {
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	_, current, err := s.findCopilotGrantByID(ctx, bundle.ID)
	if err != nil {
		return copilotGrantBundle{}, false, err
	}
	if current.Revision != observedRevision {
		return current, false, nil
	}
	current.Pending = &copilotGrantTokens{
		AccessToken:      refreshed.AccessToken,
		RefreshToken:     refreshed.RefreshToken,
		AccessExpiresAt:  refreshed.AccessExpiresAt,
		RefreshExpiresAt: refreshed.RefreshExpiresAt,
	}
	current.Status = copilotGrantStatusPending
	current.Revision++
	current.UpdatedAt = s.nowUTC()
	if err := s.writeCopilotGrant(ctx, s.copilotGrantKey(current), current); err != nil {
		current.Revision--
		return copilotGrantBundle{}, false, ErrCopilotAppGrantUnavailable
	}
	return current, true, nil
}

func (s *Service) completeCopilotGrantRotation(
	ctx context.Context,
	pending copilotGrantBundle,
	outcome *string,
) (any, error) {
	if pending.Pending == nil {
		return nil, ErrCopilotAppGrantUnavailable
	}
	definitive, verifyErr := s.verifyCopilotGrantUser(
		ctx, pending.AppClientID, pending.AppClientSecret,
		pending.Pending.AccessToken, pending.GitHubUserID,
	)
	if verifyErr != nil {
		if definitive {
			*outcome = credentialrefresh.OutcomeAuthRequired
			return nil, s.invalidateCopilotGrant(ctx, pending, ErrCopilotAppGrantRequired)
		}
		return nil, ErrCopilotAppGrantUnavailable
	}
	activated, err := s.activateCopilotGrant(ctx, pending)
	if err != nil {
		return nil, err
	}
	*outcome = credentialrefresh.OutcomeOK
	return activated.access(), nil
}

func (s *Service) verifyPendingCopilotGrant(
	ctx context.Context,
	bundle copilotGrantBundle,
) (CopilotAppGrantAccess, error) {
	if bundle.Pending == nil {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantUnavailable
	}
	definitive, err := s.verifyCopilotGrantUser(
		ctx, bundle.AppClientID, bundle.AppClientSecret,
		bundle.Pending.AccessToken, bundle.GitHubUserID,
	)
	if err != nil {
		if definitive {
			return CopilotAppGrantAccess{}, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
		}
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantUnavailable
	}
	activated, err := s.activateCopilotGrant(ctx, bundle)
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	if activated.Status == copilotGrantStatusActive && activated.AccessToken != "" {
		return activated.access(), nil
	}
	return CopilotAppGrantAccess{}, ErrCopilotAppGrantConflict
}

func (s *Service) verifyCopilotGrantUser(
	ctx context.Context,
	appClientID, appClientSecret, accessToken string,
	expectedUserID int64,
) (bool, error) {
	client := s.copilotGrantClient(appClientID, appClientSecret)
	user, err := client.GetOAuthUser(ctx, accessToken)
	if err != nil {
		return isDefinitivePersonalAuthFailure(err), err
	}
	if user.ID != expectedUserID {
		return true, ErrCopilotAppGrantInvalid
	}
	return false, nil
}

func (s *Service) activateCopilotGrant(
	ctx context.Context,
	pending copilotGrantBundle,
) (copilotGrantBundle, error) {
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	_, current, err := s.findCopilotGrantByID(ctx, pending.ID)
	if err != nil {
		return copilotGrantBundle{}, err
	}
	if current.Revision != pending.Revision || current.Pending == nil {
		return current, nil
	}
	current.AccessToken = current.Pending.AccessToken
	current.RefreshToken = current.Pending.RefreshToken
	current.AccessExpiresAt = current.Pending.AccessExpiresAt
	current.RefreshExpiresAt = current.Pending.RefreshExpiresAt
	current.Pending = nil
	current.Status = copilotGrantStatusActive
	current.RejectedRevision = 0
	current.UpdatedAt = s.nowUTC()
	if err := s.writeCopilotGrant(ctx, s.copilotGrantKey(current), current); err != nil {
		return copilotGrantBundle{}, ErrCopilotAppGrantUnavailable
	}
	return current, nil
}

func (s *Service) copilotGrantKey(bundle copilotGrantBundle) string {
	return copilotGrantCanonicalKey(bundle.Host, bundle.AppClientID, bundle.GitHubUserID)
}

func (s *Service) invalidateCopilotGrant(
	ctx context.Context,
	bundle copilotGrantBundle,
	cause error,
) error {
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	_, current, err := s.findCopilotGrantByID(ctx, bundle.ID)
	if err != nil {
		return ErrCopilotAppGrantUnavailable
	}
	if current.Revision != bundle.Revision {
		return cause
	}
	current.Status = copilotGrantStatusInvalid
	current.Pending = nil
	current.Revision++
	current.UpdatedAt = s.nowUTC()
	if err := s.writeCopilotGrant(ctx, s.copilotGrantKey(current), current); err != nil {
		return ErrCopilotAppGrantUnavailable
	}
	return cause
}

// RejectCopilotAppGrant records that a Copilot process rejected the exact
// access revision it was launched with. The next resolution rotates the grant
// even if the locally recorded expiry has not passed.
func (s *Service) RejectCopilotAppGrant(
	ctx context.Context,
	req CopilotAppGrantResolveRequest,
) error {
	if s == nil || s.connectionSecrets == nil || req.RejectedRevision <= 0 ||
		req.Purpose != copilotGrantPurpose || strings.TrimSpace(req.GrantID) == "" {
		return nil
	}
	if err := s.authorizeWorkspaceAccess(ctx, req.WorkspaceID); err != nil {
		return err
	}
	bundle, err := s.loadOwnedCopilotGrant(ctx, req)
	if err != nil {
		return err
	}
	if bundle.Revision != req.RejectedRevision || bundle.RejectedRevision >= req.RejectedRevision {
		return nil
	}
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	_, current, err := s.findCopilotGrantByID(ctx, req.GrantID)
	if err != nil {
		return err
	}
	if current.Revision != req.RejectedRevision {
		return nil
	}
	current.RejectedRevision = req.RejectedRevision
	current.UpdatedAt = s.nowUTC()
	if err := s.writeCopilotGrant(ctx, s.copilotGrantKey(current), current); err != nil {
		return ErrCopilotAppGrantUnavailable
	}
	return nil
}
