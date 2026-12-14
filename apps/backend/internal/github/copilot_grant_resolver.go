package github

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/credentialrefresh"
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
	if bundle.Status != copilotGrantStatusPending && !copilotGrantNeedsRefresh(bundle, req) {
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
	if req.RejectedRevision >= current.Revision || current.RejectedRevision >= current.Revision {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantConflict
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
	if access, ok, retryErr := s.stagedCopilotGrantRetry(ctx, bundle); ok || retryErr != nil {
		return access, retryErr
	}
	if access, ok, pendingErr := s.pendingCopilotGrantAccess(ctx, bundle); ok {
		return access, pendingErr
	}
	if bundle.Revision != observedRevision {
		if copilotGrantAccessFresh(bundle, s.nowUTC()) && bundle.RejectedRevision < bundle.Revision {
			return bundle.access(), nil
		}
		observedRevision = bundle.Revision
	}
	if !copilotGrantCanRefresh(bundle, s.nowUTC()) {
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
	if err := validateCopilotRotationTokens(refreshed, s.nowUTC()); err != nil {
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

func (s *Service) stagedCopilotGrantRetry(
	ctx context.Context,
	bundle copilotGrantBundle,
) (CopilotAppGrantAccess, bool, error) {
	retried, ok, err := s.retryCopilotGrantStage(ctx, bundle.ID)
	if err != nil || !ok {
		return CopilotAppGrantAccess{}, ok, err
	}
	access, err := s.verifyPendingCopilotGrant(ctx, retried)
	return access, true, err
}

func (s *Service) pendingCopilotGrantAccess(
	ctx context.Context,
	bundle copilotGrantBundle,
) (CopilotAppGrantAccess, bool, error) {
	if bundle.Status != copilotGrantStatusPending {
		return CopilotAppGrantAccess{}, false, nil
	}
	access, err := s.verifyPendingCopilotGrant(ctx, bundle)
	return access, true, err
}

func copilotGrantCanRefresh(bundle copilotGrantBundle, now time.Time) bool {
	return bundle.RefreshToken != "" &&
		(bundle.RefreshExpiresAt == nil || bundle.RefreshExpiresAt.After(now))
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
		s.rememberCopilotGrantRetry(current)
		return copilotGrantBundle{}, false, ErrCopilotAppGrantUnavailable
	}
	s.clearCopilotGrantRetry(current.ID)
	return current, true, nil
}

func (s *Service) completeCopilotGrantRotation(
	ctx context.Context,
	pending copilotGrantBundle,
	outcome *string,
) (any, error) {
	activated, err := s.verifyAndActivatePending(ctx, pending, outcome)
	if err != nil {
		return nil, err
	}
	return activated.access(), nil
}

func (s *Service) verifyAndActivatePending(
	ctx context.Context,
	pending copilotGrantBundle,
	outcome *string,
) (copilotGrantBundle, error) {
	if pending.Pending == nil {
		return copilotGrantBundle{}, ErrCopilotAppGrantUnavailable
	}
	definitive, verifyErr := s.verifyCopilotGrantUser(
		ctx, pending.AppClientID, pending.AppClientSecret,
		pending.Pending.AccessToken, pending.GitHubUserID,
	)
	if verifyErr != nil {
		if definitive {
			*outcome = credentialrefresh.OutcomeAuthRequired
			return copilotGrantBundle{}, s.invalidateCopilotGrant(ctx, pending, ErrCopilotAppGrantRequired)
		}
		return copilotGrantBundle{}, ErrCopilotAppGrantUnavailable
	}
	activated, err := s.activateCopilotGrant(ctx, pending)
	if err != nil {
		return copilotGrantBundle{}, err
	}
	*outcome = credentialrefresh.OutcomeOK
	return activated, nil
}

func (s *Service) verifyPendingCopilotGrant(
	ctx context.Context,
	bundle copilotGrantBundle,
) (CopilotAppGrantAccess, error) {
	if bundle.Pending == nil {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantUnavailable
	}
	if bundle.Pending.AccessExpiresAt.Before(s.nowUTC()) {
		return s.recoverExpiredPendingCopilotGrant(ctx, bundle)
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

func (s *Service) recoverExpiredPendingCopilotGrant(
	ctx context.Context,
	bundle copilotGrantBundle,
) (CopilotAppGrantAccess, error) {
	if bundle.Pending == nil || bundle.Pending.RefreshToken == "" ||
		(bundle.Pending.RefreshExpiresAt != nil && !bundle.Pending.RefreshExpiresAt.After(s.nowUTC())) {
		return CopilotAppGrantAccess{}, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
	}
	outcome := credentialrefresh.OutcomeUnavailable
	defer func() { s.credentialRefresh.Record(credentialrefresh.ProviderGitHub, outcome) }()
	client := s.copilotGrantClient(bundle.AppClientID, bundle.AppClientSecret)
	refreshed, err := client.RefreshUserToken(ctx, bundle.Pending.RefreshToken)
	if err != nil {
		if isDefinitivePersonalAuthFailure(err) {
			outcome = credentialrefresh.OutcomeAuthRequired
			return CopilotAppGrantAccess{}, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
		}
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantUnavailable
	}
	if err := validateCopilotRotationTokens(refreshed, s.nowUTC()); err != nil {
		outcome = credentialrefresh.OutcomeAuthRequired
		return CopilotAppGrantAccess{}, s.invalidateCopilotGrant(ctx, bundle, ErrCopilotAppGrantRequired)
	}
	staged, ok, err := s.stageCopilotGrantRotation(ctx, bundle, bundle.Revision, refreshed)
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	if !ok {
		return CopilotAppGrantAccess{}, ErrCopilotAppGrantConflict
	}
	activated, err := s.verifyAndActivatePending(ctx, staged, &outcome)
	if err != nil {
		return CopilotAppGrantAccess{}, err
	}
	return activated.access(), nil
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
	s.clearCopilotGrantRetry(current.ID)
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
	s.clearCopilotGrantRetry(current.ID)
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

func (s *Service) rememberCopilotGrantRetry(bundle copilotGrantBundle) {
	s.copilotRetryMu.Lock()
	defer s.copilotRetryMu.Unlock()
	if s.copilotRetry == nil {
		s.copilotRetry = make(map[string]copilotGrantBundle)
	}
	s.copilotRetry[bundle.ID] = bundle
}

func (s *Service) clearCopilotGrantRetry(grantID string) {
	s.copilotRetryMu.Lock()
	defer s.copilotRetryMu.Unlock()
	delete(s.copilotRetry, grantID)
}

func (s *Service) retryCopilotGrantStage(
	ctx context.Context,
	grantID string,
) (copilotGrantBundle, bool, error) {
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	s.copilotRetryMu.Lock()
	bundle, ok := s.copilotRetry[grantID]
	s.copilotRetryMu.Unlock()
	if !ok {
		return copilotGrantBundle{}, false, nil
	}
	_, current, err := s.findCopilotGrantByID(ctx, grantID)
	if errors.Is(err, ErrCopilotAppGrantRequired) {
		s.clearCopilotGrantRetry(grantID)
		return copilotGrantBundle{}, false, ErrCopilotAppGrantRequired
	}
	if err != nil {
		return copilotGrantBundle{}, false, ErrCopilotAppGrantUnavailable
	}
	if current.Revision != bundle.Revision-1 {
		s.clearCopilotGrantRetry(grantID)
		return copilotGrantBundle{}, false, ErrCopilotAppGrantConflict
	}
	if err := s.writeCopilotGrant(ctx, s.copilotGrantKey(bundle), bundle); err != nil {
		return copilotGrantBundle{}, false, ErrCopilotAppGrantUnavailable
	}
	s.clearCopilotGrantRetry(grantID)
	return bundle, true, nil
}

func validateCopilotRotationTokens(tokens GitHubOAuthTokens, now time.Time) error {
	if tokens.AccessToken == "" || tokens.RefreshToken == "" ||
		tokens.AccessExpiresAt.IsZero() || !tokens.AccessExpiresAt.After(now) {
		return ErrCopilotAppGrantRequired
	}
	if tokens.RefreshExpiresAt != nil && !tokens.RefreshExpiresAt.After(now) {
		return ErrCopilotAppGrantRequired
	}
	return nil
}
