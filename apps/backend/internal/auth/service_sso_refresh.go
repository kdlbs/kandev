package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const ssoManagedDeadline = 8 * time.Hour

func (s *Service) ssov2LiveApproval(ctx context.Context, binding store.SSOProviderBinding) bool {
	if !binding.Enabled || binding.Suspended || binding.Revision <= 0 || !store.SSOCoverageApproved(binding) {
		return false
	}
	if s.ssoLiveConfig == nil {
		return true
	}
	configDigest, slotRevision, packageDigest, err := s.ssoLiveConfig(ctx, binding)
	if err != nil {
		return false
	}
	return configDigest != "" && configDigest == binding.ConfigSHA256 &&
		slotRevision == binding.SlotRevision && packageDigest == binding.PackageDigest
}

// SSOBindingLiveApproved applies the same live approval decision used by
// sign-in discovery and reapproval to binding fields already read from the
// authoritative binding row (including inside a guarded writer transaction).
func (s *Service) SSOBindingLiveApproved(
	ctx context.Context, bindingID, pluginID, clientSecretRef, packageDigest,
	configSHA256, approvedDigest, slotRevision string, revision int64,
) bool {
	if s.SSOMode() != store.SSOModeActive || bindingID == "" || revision <= 0 {
		return false
	}
	if s.ssoLiveConfig == nil {
		return true
	}
	configDigest, liveSlot, livePackage, err := s.ssoLiveConfig(ctx, store.SSOProviderBinding{
		ID: bindingID, PluginID: pluginID, ClientSecretRef: clientSecretRef, PackageDigest: packageDigest,
		ConfigSHA256: configSHA256, ApprovedDigest: approvedDigest,
		SlotRevision: slotRevision, Revision: revision, Enabled: true,
	})
	return err == nil && configDigest != "" && configDigest == configSHA256 &&
		liveSlot == slotRevision && livePackage == packageDigest
}

func (s *Service) tenantDeletionInProgress(ctx context.Context, orgID string) (bool, error) {
	if orgID == "" {
		return false, nil
	}
	exists, err := db.TableExistsContext(ctx, s.store.Reader(), "org_deletions")
	if err != nil || !exists {
		return false, err
	}
	var deleting bool
	if err := s.store.Reader().GetContext(ctx, &deleting, s.store.Reader().Rebind(`SELECT EXISTS (
		SELECT 1 FROM org_deletions WHERE org_id = ?
	)`), orgID); err != nil {
		return false, err
	}
	return deleting, nil
}

func (s *Service) checkTenantDeletionFenceInTransaction(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	if orgID == "" {
		return nil
	}
	exists, err := db.TableExistsContext(ctx, tx, "org_deletions")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	var deleting bool
	if err := tx.GetContext(ctx, &deleting, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM org_deletions WHERE org_id = ?
	)`), orgID); err != nil {
		return err
	}
	if deleting {
		return ErrSSODenied
	}
	return nil
}

func unitAuthorityTablesReady(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	for _, table := range []string{"sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations"} {
		exists, err := db.TableExistsContext(ctx, tx, table)
		if err != nil || !exists {
			return false, err
		}
	}
	return true, nil
}

func (s *Service) resolveOrProvisionSSOUser(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, assertion SSOV2Assertion, now time.Time,
) (*usermodels.User, *store.SSOLink, error) {
	retired, err := store.SSOSubjectRetiredInTransaction(ctx, tx, binding.ID, assertion.Issuer, assertion.Subject)
	if err != nil {
		return nil, nil, err
	}
	if retired {
		return nil, nil, ErrSSODenied
	}
	link, err := store.LookupSSOLinkBySubjectInTransaction(ctx, tx, binding.ID, assertion.Issuer, assertion.Subject)
	if err == nil {
		user, err := userstore.LockUserInAuthTransaction(ctx, tx, link.UserID)
		if err != nil || user.Status != usermodels.StatusActive || !ssoUserInBindingScope(user, binding) {
			return nil, nil, ErrSSODenied
		}
		return user, &link, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, nil, err
	}
	email := normalizeEmail(assertion.Email)
	collision, err := hasNormalizedEmailCollisionInTransaction(ctx, tx, email)
	if err != nil {
		return nil, nil, err
	}
	if collision {
		return nil, nil, ErrSSODenied
	}
	user := &usermodels.User{
		ID: uuid.NewString(), Email: email, DisplayName: assertion.DisplayName,
		Role: usermodels.RoleMember, Status: usermodels.StatusActive,
		OrgID: binding.OrgID,
	}
	inserted, err := userstore.InsertUserIfEmailAvailable(ctx, tx, user)
	if err != nil {
		return nil, nil, err
	}
	if !inserted {
		return nil, nil, ErrSSODenied
	}
	link = store.SSOLink{
		BindingID: binding.ID, Issuer: assertion.Issuer, Subject: assertion.Subject,
		UserID: user.ID, MappedOrgAdmin: false,
		CredentialProvenance: store.CredentialProvenanceSSO, CreatedAt: now,
	}
	if err := store.InsertSSOLinkInTransaction(ctx, tx, &link); err != nil {
		return nil, nil, err
	}
	return user, &link, nil
}

func (s *Service) commitSSOSignIn(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, attempt store.SSOAttempt,
	assertion SSOV2Assertion, tokenHash, userAgent, ip string, now, verifiedAt time.Time,
	operation, token string, result *SSOV2FinishResult,
) error {
	user, link, err := s.resolveOrProvisionSSOUser(ctx, tx, binding, assertion, now)
	if err != nil {
		return err
	}
	watermark, ready, err := prepareSSOSignInAuthorityInTransaction(ctx, tx, user.ID)
	if err != nil {
		return err
	}
	sequence, err := resolveSSOSignInSequenceInTransaction(ctx, tx, attempt, link, watermark)
	if err != nil {
		return err
	}
	mapped, grants, err := buildSSOManagedAccess(binding, link, user, assertion.Groups)
	if err != nil {
		return err
	}
	if verifiedAt.IsZero() {
		verifiedAt = now
	}
	verifiedAt = verifiedAt.UTC()
	validUntil := verifiedAt.Add(ssoManagedDeadline)
	managedSnapshot, err := writeSSOManagedSnapshotInTransaction(ctx, tx, binding, link, user, watermark,
		mapped, grants, verifiedAt, validUntil, ready)
	if err != nil {
		return err
	}
	accessChanged := managedSnapshot.AccessChanged
	if err := store.UpdateSSOLinkRefreshInTransaction(ctx, tx, link.ID, mapped, sequence); err != nil {
		return err
	}
	if err := capSSOSessionsInTransaction(ctx, tx, user.ID, accessChanged, validUntil); err != nil {
		return err
	}
	generation, err := store.AdvanceSSOBrowserGeneration(ctx, tx, attempt.BrowserSHA256, attempt.ID, now)
	if err != nil {
		return err
	}
	expiresAt := now.Add(s.SessionTTL())
	if expiresAt.After(validUntil) {
		expiresAt = validUntil
	}
	session := &store.Session{
		UserID: user.ID, TokenHash: tokenHash, SSOBrowserSHA256: attempt.BrowserSHA256,
		SSOGeneration: generation, CredentialProvenance: store.CredentialProvenanceSSO,
		CreatedAt: now, ExpiresAt: expiresAt, LastSeenAt: now,
		UserAgent: truncateUserAgent(userAgent), IP: ip,
	}
	if err := store.InsertSessionInTransaction(ctx, tx, session); err != nil {
		return err
	}
	roleChangesJSON, err := json.Marshal(managedSnapshot.AuditRoleChanges)
	if err != nil {
		return err
	}
	sourceJSON, err := json.Marshal(managedSnapshot.AuditSourceIDs)
	if err != nil {
		return err
	}
	if err := store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
		OperationID: operation, Kind: "signin", BindingID: binding.ID, UserID: user.ID, Outcome: "success",
		CreatedAt: now, BindingRevision: binding.Revision, Sequence: sequence, TenantID: binding.OrgID,
		SourceIDsJSON: string(sourceJSON), RoleChangesJSON: string(roleChangesJSON),
	}); err != nil {
		return err
	}
	*result = SSOV2FinishResult{User: user, SessionToken: token, SessionGeneration: generation}
	return nil
}

func prepareSSOSignInAuthorityInTransaction(
	ctx context.Context, tx *sqlx.Tx, userID string,
) (store.SSOUserWatermark, bool, error) {
	watermark, err := store.EnsureSSOUserWatermarkInTransaction(ctx, tx, userID)
	if err != nil {
		return store.SSOUserWatermark{}, false, err
	}
	ready, err := unitAuthorityTablesReady(ctx, tx)
	if err != nil {
		return store.SSOUserWatermark{}, false, err
	}
	if ready {
		if err := orgunit.SetUserGrantGenerationInTransaction(ctx, tx, userID, watermark.Generation); err != nil {
			return store.SSOUserWatermark{}, false, err
		}
	}
	return watermark, ready, nil
}

func resolveSSOSignInSequenceInTransaction(
	ctx context.Context, tx *sqlx.Tx, attempt store.SSOAttempt, link *store.SSOLink, watermark store.SSOUserWatermark,
) (int64, error) {
	sequence := attempt.StartSequence
	if sequence <= 0 {
		var err error
		sequence, err = store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return 0, err
		}
	}
	if sequence <= link.LastSequence || sequence <= watermark.LastSequence {
		return 0, ErrSSOAttemptInvalid
	}
	return sequence, nil
}

func writeSSOManagedSnapshotInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, link *store.SSOLink,
	user *usermodels.User, watermark store.SSOUserWatermark, mapped bool, grants []orgunit.UnitGrant,
	verifiedAt, validUntil time.Time, ready bool,
) (ssoManagedSnapshot, error) {
	oldMapped := link.MappedOrgAdmin
	if !ready {
		sourceIDs, roleChanges := buildSSOAuditDelta(oldMapped, nil, mapped, grants)
		return ssoManagedSnapshot{
			AccessChanged:    oldMapped != mapped || len(grants) != 0,
			AuditSourceIDs:   sourceIDs,
			AuditRoleChanges: roleChanges,
		}, nil
	}
	oldGrants, err := listLinkGrantsInTransaction(ctx, tx, link.ID)
	if err != nil {
		return ssoManagedSnapshot{}, err
	}
	oldAuthority, err := loadLinkAuthorityInTransaction(ctx, tx, link.ID)
	if err != nil {
		return ssoManagedSnapshot{}, err
	}
	sourceIDs, roleChanges := buildSSOAuditDelta(oldMapped, oldGrants, mapped, grants)
	if err := orgunit.SetUnitLinkAuthorityInTransaction(ctx, tx, &orgunit.UnitLinkAuthority{
		LinkID: link.ID, BindingID: binding.ID, BindingRevision: binding.Revision,
		VerifiedAt: verifiedAt, ValidUntil: &validUntil, LinkGeneration: link.LinkGeneration,
		UserGeneration: watermark.Generation, MappedOrgAdmin: mapped,
	}); err != nil {
		return ssoManagedSnapshot{}, err
	}
	if err := orgunit.ReplaceLinkGrantsInTransaction(ctx, tx, link.ID, grants); err != nil {
		return ssoManagedSnapshot{}, err
	}
	return ssoManagedSnapshot{
		AccessChanged: oldMapped != mapped || !sameGrantSet(oldGrants, grants) ||
			!authorityCurrent(oldAuthority, binding.Revision, link.LinkGeneration, watermark.Generation, verifiedAt),
		AuditSourceIDs:   sourceIDs,
		AuditRoleChanges: roleChanges,
	}, nil
}

func capSSOSessionsInTransaction(ctx context.Context, tx *sqlx.Tx, userID string, accessChanged bool, validUntil time.Time) error {
	if accessChanged {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions
			WHERE user_id = ? AND credential_provenance = ?`), userID, store.CredentialProvenanceSSO); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sessions SET expires_at = ?
		WHERE user_id = ? AND credential_provenance = ? AND expires_at > ?`),
		validUntil, userID, store.CredentialProvenanceSSO, validUntil)
	return err
}

func isSSOUnitGrantRole(role string) bool {
	switch authz.WorkspaceRole(role) {
	case authz.WorkspaceRoleViewer, authz.WorkspaceRoleCollaborator, authz.WorkspaceRoleMaintainer:
		return true
	default:
		return false
	}
}

func buildSSOManagedAccess(
	binding store.SSOProviderBinding, link *store.SSOLink, user *usermodels.User,
	groups []string,
) (bool, []orgunit.UnitGrant, error) {
	mapped := mappedSSOAdmin(binding, groups)
	members := make(map[string]bool, len(groups))
	for _, group := range groups {
		members[group] = true
	}
	var grants []orgunit.UnitGrant
	for _, rule := range binding.RoleRules {
		if !isSSOUnitGrantRole(rule.Role) || !members[rule.Group] {
			continue
		}
		if rule.ID == "" || rule.UnitID == "" {
			return false, nil, ErrSSODenied
		}
		grants = append(grants, orgunit.UnitGrant{
			BindingID: binding.ID, LinkID: link.ID, RuleID: rule.ID, UserID: user.ID,
			OrgID: binding.OrgID, ScopeKind: binding.ScopeKind, UnitID: rule.UnitID,
			Role: rule.Role, BindingRevision: binding.Revision, LinkGeneration: link.LinkGeneration,
		})
	}
	sort.Slice(grants, func(i, j int) bool { return grants[i].RuleID < grants[j].RuleID })
	return mapped, grants, nil
}

func listLinkGrantsInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) ([]orgunit.UnitGrant, error) {
	var grants []orgunit.UnitGrant
	err := tx.SelectContext(ctx, &grants, tx.Rebind(`SELECT binding_id, link_id, rule_id,
		user_id, org_id, scope_kind, unit_id, role, binding_revision, link_generation
		FROM sso_unit_grants WHERE link_id = ? ORDER BY rule_id`), linkID)
	return grants, err
}

func loadLinkAuthorityInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) (*orgunit.UnitLinkAuthority, error) {
	var authority orgunit.UnitLinkAuthority
	err := tx.GetContext(ctx, &authority, tx.Rebind(`SELECT link_id, binding_id, binding_revision,
		verified_at, valid_until, link_generation, user_generation, mapped_org_admin
		FROM sso_unit_link_authority WHERE link_id = ?`), linkID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &authority, nil
}

func sameGrantSet(oldGrants, newGrants []orgunit.UnitGrant) bool {
	if len(oldGrants) != len(newGrants) {
		return false
	}
	oldByID := make(map[string]orgunit.UnitGrant, len(oldGrants))
	for _, grant := range oldGrants {
		oldByID[grant.RuleID] = grant
	}
	for _, grant := range newGrants {
		old, ok := oldByID[grant.RuleID]
		if !ok || old.UnitID != grant.UnitID || old.Role != grant.Role || old.OrgID != grant.OrgID ||
			old.ScopeKind != grant.ScopeKind || old.BindingRevision != grant.BindingRevision ||
			old.LinkGeneration != grant.LinkGeneration {
			return false
		}
	}
	return true
}

func authorityCurrent(
	authority *orgunit.UnitLinkAuthority, bindingRevision, linkGeneration, userGeneration int64, now time.Time,
) bool {
	if authority == nil || authority.BindingRevision != bindingRevision ||
		authority.LinkGeneration != linkGeneration || authority.UserGeneration != userGeneration ||
		authority.ValidUntil == nil {
		return false
	}
	verifiedAt := authority.VerifiedAt.UTC()
	validUntil := authority.ValidUntil.UTC()
	if !validUntil.After(verifiedAt) || validUntil.Sub(verifiedAt) > ssoManagedDeadline {
		return false
	}
	return !now.Before(verifiedAt) && now.Before(validUntil)
}

func (s *Service) managedDeadline(
	ctx context.Context, user *usermodels.User, now time.Time,
) (time.Time, error) {
	if user == nil || user.ID == "" {
		return time.Time{}, nil
	}
	reader := s.store.Reader()
	ready, err := db.TableExistsContext(ctx, reader, "sso_unit_link_authority")
	if err != nil || !ready {
		return time.Time{}, err
	}
	rows, err := reader.QueryxContext(ctx, reader.Rebind(`SELECT a.verified_at, a.valid_until
		FROM auth_sso_links l
		JOIN auth_sso_bindings b ON b.id = l.binding_id
		JOIN auth_sso_binding_revisions rev ON rev.binding_id = b.id AND rev.revision = b.revision
		JOIN sso_unit_link_authority a ON a.link_id = l.id AND a.binding_id = l.binding_id
		JOIN auth_sso_user_watermarks w ON w.user_id = l.user_id
		JOIN auth_sso_mode m ON m.id = 1 AND m.mode = 'active'
		WHERE l.user_id = ? AND b.enabled = TRUE AND b.suspended = FALSE
		AND b.revision = a.binding_revision AND l.link_generation = a.link_generation
		AND w.generation = a.user_generation AND a.valid_until IS NOT NULL
		AND a.verified_at <= ? AND a.valid_until > ?
		AND ((b.scope_kind = 'organization' AND b.org_id <> '' AND b.org_id = ?)
			OR (b.scope_kind = 'instance' AND b.org_id = ''))`),
		user.ID, now.UTC(), now.UTC(), user.OrgID)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = rows.Close() }()
	var earliest time.Time
	for rows.Next() {
		var verifiedAt, validUntil time.Time
		if err := rows.Scan(&verifiedAt, &validUntil); err != nil {
			return time.Time{}, err
		}
		if !validUntil.After(verifiedAt) || validUntil.Sub(verifiedAt) > ssoManagedDeadline {
			continue
		}
		if earliest.IsZero() || validUntil.Before(earliest) {
			earliest = validUntil.UTC()
		}
	}
	return earliest, rows.Err()
}

func (s *Service) RevalidateIdentity(ctx context.Context, identity authn.Identity) (authn.Identity, bool) {
	if identity.Synthetic {
		return identity, true
	}
	if identity.UserID == "" {
		return authn.Identity{}, false
	}
	now := s.nowTime()
	if identity.SessionID != "" {
		return s.revalidateSessionIdentity(ctx, identity, now)
	}
	if identity.TokenID != "" {
		return s.revalidateTokenIdentity(ctx, identity, now)
	}
	return s.IdentityForUser(ctx, identity.UserID)
}

func (s *Service) revalidateSessionIdentity(ctx context.Context, identity authn.Identity, now time.Time) (authn.Identity, bool) {
	session, err := s.store.GetSessionByID(ctx, identity.SessionID)
	if err != nil || session.UserID != identity.UserID || !session.ExpiresAt.After(now) {
		return authn.Identity{}, false
	}
	if s.SSOMode() == store.SSOModeActive {
		current, err := s.store.IsCurrentSSOBrowserSession(ctx, session)
		if err != nil || !current {
			return authn.Identity{}, false
		}
	}
	return s.revalidateUserIdentity(ctx, session.UserID, session.ID, "", session.CredentialProvenance, now)
}

func (s *Service) revalidateTokenIdentity(ctx context.Context, identity authn.Identity, now time.Time) (authn.Identity, bool) {
	token, err := s.store.GetAPITokenByID(ctx, identity.TokenID)
	if err != nil || token.UserID != identity.UserID || (token.ExpiresAt != nil && token.ExpiresAt.Before(now)) {
		return authn.Identity{}, false
	}
	return s.revalidateUserIdentity(ctx, token.UserID, "", token.ID, credentialProvenancePAT, now)
}

func (s *Service) revalidateUserIdentity(
	ctx context.Context, userID, sessionID, tokenID, provenance string, now time.Time,
) (authn.Identity, bool) {
	user, err := s.activeUser(ctx, userID)
	if err != nil {
		return authn.Identity{}, false
	}
	usable, err := s.orgUsable(ctx, user.OrgID)
	if err != nil || !usable {
		return authn.Identity{}, false
	}
	resolved := identityOf(user, sessionID, tokenID)
	resolved.CredentialProvenance = provenance
	resolved, err = s.populateManagedIdentity(ctx, resolved, user, now)
	return resolved, err == nil
}

func (s *Service) populateManagedIdentity(
	ctx context.Context, identity authn.Identity, user *usermodels.User, now time.Time,
) (authn.Identity, error) {
	if s.SSOMode() != store.SSOModeActive {
		return identity, nil
	}
	ready, err := db.TableExistsContext(ctx, s.store.Reader(), "sso_unit_link_authority")
	if err != nil {
		return authn.Identity{}, fmt.Errorf("managed authority schema: %w", err)
	}
	if !ready {
		mapped, err := s.store.HasMappedOrgAdminAt(ctx, user.ID, user.OrgID, now)
		if err != nil {
			return authn.Identity{}, fmt.Errorf("mapped admin: %w", err)
		}
		identity.MappedOrgAdmin = mapped
		deadline, err := s.managedDeadline(ctx, user, now)
		if err != nil {
			return authn.Identity{}, fmt.Errorf("deadline: %w", err)
		}
		identity.ManagedUntil = deadline
		return identity, nil
	}
	authorities, err := s.store.ManagedBindingAuthorities(ctx, user.ID, user.OrgID, now)
	if err != nil {
		return authn.Identity{}, fmt.Errorf("managed authority: %w", err)
	}
	mapped := false
	var earliest time.Time
	for _, authority := range authorities {
		if !s.ssov2LiveApproval(ctx, authority.Binding) {
			continue
		}
		if authority.MappedOrgAdmin {
			mapped = true
		}
		if earliest.IsZero() || authority.ValidUntil.Before(earliest) {
			earliest = authority.ValidUntil.UTC()
		}
	}
	identity.MappedOrgAdmin = mapped
	identity.ManagedUntil = earliest
	return identity, nil
}
