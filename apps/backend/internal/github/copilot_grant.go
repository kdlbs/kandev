package github

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/githubhost"
)

const (
	copilotGrantSecretPrefix  = "github:copilot:"
	copilotGrantRecordPrefix  = "github:copilot:grant:"
	copilotGrantPurpose       = "copilot"
	copilotGrantRefreshMargin = 5 * time.Minute
	copilotGrantStatusActive  = "active"
	copilotGrantStatusPending = "pending"
	copilotGrantStatusInvalid = "invalid"
)

var (
	ErrCopilotAppGrantRequired           = errors.New("a Copilot App grant is required; reauthorize the grant")
	ErrCopilotAppGrantInvalid            = errors.New("the Copilot App grant is no longer usable")
	ErrCopilotAppGrantForbidden          = errors.New("the Copilot App grant is not owned by this actor and workspace")
	ErrCopilotAppGrantConflict           = errors.New("the Copilot App grant changed during rotation")
	ErrCopilotAppGrantVerificationFailed = errors.New("the Copilot App grant could not be verified")
	ErrCopilotAppGrantUnavailable        = errors.New("copilot App grant storage is temporarily unavailable")
)

// CopilotAppGrantImportRequest is an operator-supplied, separately issued
// GitHub App user-to-server grant for Copilot.
type CopilotAppGrantImportRequest struct {
	WorkspaceID      string    `json:"workspace_id"`
	AppClientID      string    `json:"app_client_id"`
	AppClientSecret  string    `json:"app_client_secret"`
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// CopilotAppGrantInfo is safe metadata. It never contains token material.
type CopilotAppGrantInfo struct {
	ID               string    `json:"id"`
	AppClientID      string    `json:"app_client_id"`
	Login            string    `json:"login"`
	GitHubUserID     int64     `json:"github_user_id"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	Revision         int64     `json:"revision"`
}

// CopilotAppGrantResolveRequest authorizes one Copilot consumer against a
// stored grant. RejectedRevision is the exact access revision that the provider
// rejected; it forces a rotation even before the local expiry.
type CopilotAppGrantResolveRequest struct {
	ActorUserID      string
	WorkspaceID      string
	GrantID          string
	Purpose          string
	TaskID           string
	SessionID        string
	ExecutionID      string
	RejectedRevision int64
}

// CopilotAppGrantAccess is the single committed access value for a grant.
type CopilotAppGrantAccess struct {
	AccessToken string
	Revision    int64
	ExpiresAt   time.Time
}

type copilotGrantTokens struct {
	AccessToken      string     `json:"access_token"`
	RefreshToken     string     `json:"refresh_token"`
	AccessExpiresAt  time.Time  `json:"access_expires_at"`
	RefreshExpiresAt *time.Time `json:"refresh_expires_at,omitempty"`
}

type copilotGrantBundle struct {
	ID               string              `json:"id"`
	WorkspaceID      string              `json:"workspace_id"`
	UserID           string              `json:"user_id"`
	Host             string              `json:"host"`
	AppClientID      string              `json:"app_client_id"`
	AppClientSecret  string              `json:"app_client_secret"`
	GitHubUserID     int64               `json:"github_user_id"`
	Login            string              `json:"login"`
	AccessToken      string              `json:"access_token"`
	RefreshToken     string              `json:"refresh_token"`
	AccessExpiresAt  time.Time           `json:"access_expires_at"`
	RefreshExpiresAt *time.Time          `json:"refresh_expires_at,omitempty"`
	Status           string              `json:"status"`
	RejectedRevision int64               `json:"rejected_revision,omitempty"`
	Pending          *copilotGrantTokens `json:"pending,omitempty"`
	Revision         int64               `json:"revision"`
	CreatedAt        time.Time           `json:"created_at"`
	UpdatedAt        time.Time           `json:"updated_at"`
}

func copilotGrantCanonicalKey(host, appClientID string, githubUserID int64) string {
	sum := sha256.Sum256([]byte(
		strings.ToLower(strings.TrimSpace(host)) + "\x00" +
			strings.TrimSpace(appClientID) + "\x00" +
			fmt.Sprintf("%d", githubUserID),
	))
	return copilotGrantRecordPrefix + hex.EncodeToString(sum[:16])
}

func newCopilotGrantID() (string, error) {
	buffer := make([]byte, 18)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return "cpg_" + base64.RawURLEncoding.EncodeToString(buffer), nil
}

func (s *Service) copilotGrantClient(clientID, clientSecret string) *GitHubOAuthClient {
	if s != nil && s.newCopilotGrantClient != nil {
		return s.newCopilotGrantClient(clientID, clientSecret)
	}
	return NewGitHubOAuthClientForHost(clientID, clientSecret, githubhost.Public())
}

// ImportCopilotAppGrant verifies and stores one operator-supplied grant under
// an opaque reference owned by the caller and workspace.
func (s *Service) ImportCopilotAppGrant(
	ctx context.Context,
	userID string,
	req CopilotAppGrantImportRequest,
) (CopilotAppGrantInfo, error) {
	if s == nil || s.connectionSecrets == nil {
		return CopilotAppGrantInfo{}, ErrCopilotAppGrantUnavailable
	}
	if err := requireDeploymentAppOperator(ctx, userID); err != nil {
		return CopilotAppGrantInfo{}, err
	}
	req.AppClientID = strings.TrimSpace(req.AppClientID)
	req.AccessToken = strings.TrimSpace(req.AccessToken)
	req.RefreshToken = strings.TrimSpace(req.RefreshToken)
	workspaceID := strings.TrimSpace(req.WorkspaceID)
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return CopilotAppGrantInfo{}, err
	}
	if err := validateCopilotGrantImport(req); err != nil {
		return CopilotAppGrantInfo{}, err
	}
	client := s.copilotGrantClient(req.AppClientID, req.AppClientSecret)
	identity, err := client.CheckToken(ctx, req.AccessToken)
	if err != nil {
		s.logCopilotGrantVerificationFailure(err)
		return CopilotAppGrantInfo{}, ErrCopilotAppGrantVerificationFailed
	}
	registeredClients, err := s.registeredAppClientIDs(ctx)
	if err != nil {
		return CopilotAppGrantInfo{}, ErrCopilotAppGrantUnavailable
	}
	appClientID := strings.TrimSpace(identity.App.ClientID)
	if err := validateCopilotGrantIdentity(req, identity, registeredClients); err != nil {
		return CopilotAppGrantInfo{}, err
	}
	return s.storeCopilotGrant(ctx, userID, workspaceID, req, appClientID, identity)
}

func (s *Service) logCopilotGrantVerificationFailure(err error) {
	if s.logger == nil {
		return
	}
	s.logger.Warn("Copilot App grant verification failed",
		zap.Bool("definitive_rejection", isDefinitivePersonalAuthFailure(err)))
}

func validateCopilotGrantImport(req CopilotAppGrantImportRequest) error {
	if strings.TrimSpace(req.WorkspaceID) == "" ||
		req.AppClientID == "" ||
		strings.TrimSpace(req.AppClientSecret) == "" ||
		req.AccessToken == "" ||
		req.RefreshToken == "" {
		return errors.New("workspace, App client, access token, and refresh token are required")
	}
	if !strings.HasPrefix(req.AccessToken, "ghu_") {
		return errors.New("the grant must be an expiring GitHub App user-to-server token")
	}
	if !req.RefreshExpiresAt.After(time.Now().UTC()) {
		return errors.New("the grant refresh expiry must be in the future")
	}
	return nil
}

func validateCopilotGrantIdentity(
	req CopilotAppGrantImportRequest,
	identity GitHubOAuthTokenIdentity,
	registeredClients map[string]bool,
) error {
	if identity.User.ID <= 0 || strings.TrimSpace(identity.User.Login) == "" {
		return errors.New("GitHub did not verify the grant's authorizing user")
	}
	appClientID := strings.TrimSpace(identity.App.ClientID)
	if appClientID == "" || appClientID != req.AppClientID {
		return errors.New("the grant was issued to a different GitHub App")
	}
	if identity.ExpiresAt.IsZero() || !identity.ExpiresAt.After(time.Now().UTC()) {
		return errors.New("the grant must be an expiring user-to-server token")
	}
	if registeredClients[appClientID] {
		return errors.New("the grant must come from a dedicated Copilot App, not a Kandev integration App")
	}
	return nil
}

func (s *Service) registeredAppClientIDs(ctx context.Context) (map[string]bool, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("GitHub App registration store is unavailable")
	}
	registrations, err := s.store.ListAppRegistrations(ctx)
	if err != nil {
		return nil, err
	}
	clients := map[string]bool{}
	for _, registration := range registrations {
		if registration != nil && registration.ClientID != "" {
			clients[registration.ClientID] = true
		}
	}
	return clients, nil
}

func (s *Service) storeCopilotGrant(
	ctx context.Context,
	userID, workspaceID string,
	req CopilotAppGrantImportRequest,
	appClientID string,
	identity GitHubOAuthTokenIdentity,
) (CopilotAppGrantInfo, error) {
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	host := githubhost.Public().String()
	key := copilotGrantCanonicalKey(host, appClientID, identity.User.ID)
	existing, found, err := s.readCopilotGrant(ctx, key)
	if err != nil {
		return CopilotAppGrantInfo{}, ErrCopilotAppGrantUnavailable
	}
	now := time.Now().UTC()
	grantID, revision, createdAt := "", int64(1), now
	if found {
		if existing.WorkspaceID != workspaceID || existing.UserID != userID {
			return CopilotAppGrantInfo{}, ErrCopilotAppGrantForbidden
		}
		grantID, revision, createdAt = existing.ID, existing.Revision+1, existing.CreatedAt
	} else {
		grantID, err = newCopilotGrantID()
		if err != nil {
			return CopilotAppGrantInfo{}, ErrCopilotAppGrantUnavailable
		}
	}
	bundle := copilotGrantBundle{
		ID: grantID, WorkspaceID: workspaceID, UserID: userID,
		Host: host, AppClientID: appClientID, AppClientSecret: req.AppClientSecret,
		GitHubUserID: identity.User.ID, Login: identity.User.Login,
		AccessToken: req.AccessToken, RefreshToken: req.RefreshToken,
		AccessExpiresAt:  identity.ExpiresAt,
		RefreshExpiresAt: timePointer(req.RefreshExpiresAt),
		Status:           copilotGrantStatusActive,
		Revision:         revision, CreatedAt: createdAt, UpdatedAt: now,
	}
	if err := s.writeCopilotGrant(ctx, key, bundle); err != nil {
		return CopilotAppGrantInfo{}, ErrCopilotAppGrantUnavailable
	}
	return bundle.info(), nil
}

func timePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func (s *Service) readCopilotGrant(ctx context.Context, key string) (copilotGrantBundle, bool, error) {
	exists, err := s.connectionSecrets.Exists(ctx, key)
	if err != nil {
		return copilotGrantBundle{}, false, err
	}
	if !exists {
		return copilotGrantBundle{}, false, nil
	}
	raw, err := s.connectionSecrets.Reveal(ctx, key)
	if err != nil {
		return copilotGrantBundle{}, false, err
	}
	var bundle copilotGrantBundle
	if err := json.Unmarshal([]byte(raw), &bundle); err != nil {
		return copilotGrantBundle{}, false, err
	}
	return bundle, true, nil
}

func (s *Service) writeCopilotGrant(ctx context.Context, key string, bundle copilotGrantBundle) error {
	raw, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	return s.connectionSecrets.Set(ctx, key, "GitHub Copilot App grant", string(raw))
}

func (bundle copilotGrantBundle) info() CopilotAppGrantInfo {
	refreshExpiry := time.Time{}
	if bundle.RefreshExpiresAt != nil {
		refreshExpiry = *bundle.RefreshExpiresAt
	}
	return CopilotAppGrantInfo{
		ID: bundle.ID, AppClientID: bundle.AppClientID, Login: bundle.Login,
		GitHubUserID: bundle.GitHubUserID, AccessExpiresAt: bundle.AccessExpiresAt,
		RefreshExpiresAt: refreshExpiry, Revision: bundle.Revision,
	}
}

// RevokeCopilotAppGrant deletes the exact grant owned by the caller.
func (s *Service) RevokeCopilotAppGrant(ctx context.Context, userID, grantID string) error {
	if s == nil || s.connectionSecrets == nil {
		return ErrCopilotAppGrantRequired
	}
	if err := requireDeploymentAppOperator(ctx, userID); err != nil {
		return err
	}
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	key, bundle, err := s.findCopilotGrantByID(ctx, grantID)
	if err != nil {
		return err
	}
	if bundle.UserID != userID {
		return ErrCopilotAppGrantForbidden
	}
	if err := s.authorizeWorkspaceAccess(ctx, bundle.WorkspaceID); err != nil {
		return err
	}
	if err := s.connectionSecrets.Delete(ctx, key); err != nil {
		return ErrCopilotAppGrantUnavailable
	}
	return nil
}

func (s *Service) findCopilotGrantByID(
	ctx context.Context,
	grantID string,
) (string, copilotGrantBundle, error) {
	lister, ok := s.connectionSecrets.(interface {
		ListIDs(context.Context) ([]string, error)
	})
	if !ok {
		return "", copilotGrantBundle{}, ErrCopilotAppGrantRequired
	}
	ids, err := lister.ListIDs(ctx)
	if err != nil {
		return "", copilotGrantBundle{}, ErrCopilotAppGrantUnavailable
	}
	for _, key := range ids {
		if !strings.HasPrefix(key, copilotGrantRecordPrefix) {
			continue
		}
		bundle, found, err := s.readCopilotGrant(ctx, key)
		if err != nil {
			return "", copilotGrantBundle{}, ErrCopilotAppGrantUnavailable
		}
		if found && bundle.ID == grantID {
			return key, bundle, nil
		}
	}
	return "", copilotGrantBundle{}, ErrCopilotAppGrantRequired
}

// DeleteWorkspaceCopilotGrants removes every grant owned by a deleted
// workspace.
func (s *Service) DeleteWorkspaceCopilotGrants(ctx context.Context, workspaceID string) error {
	if s == nil || s.connectionSecrets == nil || workspaceID == "" {
		return nil
	}
	lister, ok := s.connectionSecrets.(interface {
		ListIDs(context.Context) ([]string, error)
	})
	if !ok {
		return nil
	}
	s.copilotGrantMu.Lock()
	defer s.copilotGrantMu.Unlock()
	ids, err := lister.ListIDs(ctx)
	if err != nil {
		return err
	}
	for _, key := range ids {
		if !strings.HasPrefix(key, copilotGrantRecordPrefix) {
			continue
		}
		bundle, found, err := s.readCopilotGrant(ctx, key)
		if err != nil {
			return err
		}
		if !found || bundle.WorkspaceID != workspaceID {
			continue
		}
		if err := s.connectionSecrets.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}
