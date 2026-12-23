package auth

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// SSOBindingWriteFence identifies the durable suspension committed before a
// bound plugin configuration or vault write may begin.
type SSOBindingWriteFence struct {
	BindingID string
	Revision  int64
	WriteID   string
}

// RevokeSSOLink advances the selected link generation and ordering watermark
// while preserving manual rows and unrelated links.
func (s *Service) RevokeSSOLink(ctx context.Context, actor authn.Identity, freshPassword, bindingID, linkID string) error {
	var affectedUser string
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		binding, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		link, err := store.LookupSSOLinkByIDInTransaction(ctx, tx, linkID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && link.BindingID != binding.ID) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		updated, sequence, err := store.RevokeSSOLinkInTransaction(ctx, tx, link.ID)
		if err != nil {
			return err
		}
		affectedUser = updated.UserID
		return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "link_revoke",
			BindingID: binding.ID, UserID: updated.UserID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: binding.Revision, Sequence: sequence, TenantID: binding.OrgID,
		})
	})
	if err != nil {
		return err
	}
	s.notifyRevocation(ctx, affectedUser)
	return nil
}

// ClearRevokedLinkGrants removes only the selected link's retained managed
// references so deletion can proceed after an authorized revocation.
func (s *Service) ClearRevokedLinkGrants(ctx context.Context, actor authn.Identity, freshPassword, bindingID, linkID string) error {
	var affectedUser string
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		binding, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		link, err := store.LookupSSOLinkByIDInTransaction(ctx, tx, linkID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && link.BindingID != binding.ID) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if link.LinkGeneration <= 0 {
			return ErrSSOControlConflict
		}
		ready, err := unitAuthorityTablesReady(ctx, tx)
		if err != nil {
			return err
		}
		if ready {
			authority, err := loadLinkAuthorityInTransaction(ctx, tx, link.ID)
			if err != nil {
				return err
			}
			if authority != nil && authority.LinkGeneration >= link.LinkGeneration {
				return ErrSSOControlConflict
			}
			if err := orgunit.DeleteLinkGrantsAndAuthorityInTransaction(ctx, tx, link.ID); err != nil {
				return err
			}
		}
		sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		affectedUser = link.UserID
		return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "link_cleanup",
			BindingID: binding.ID, UserID: link.UserID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: binding.Revision, Sequence: sequence, TenantID: binding.OrgID,
		})
	})
	if err != nil {
		return err
	}
	s.notifyRevocation(ctx, affectedUser)
	return nil
}

// RetireSSOBinding disables the selected binding and clears only its managed
// references through the fresh-local-operator control path.
func (s *Service) RetireSSOBinding(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string, expectedRevision int64,
) (SSOControlBinding, error) {
	var updated store.SSOProviderBinding
	var affectedUsers []string
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		var err error
		updated, err = store.RetireSSOBindingInTransaction(ctx, tx, bindingID, expectedRevision, s.nowTime())
		if errors.Is(err, store.ErrSSOProviderBindingChanged) {
			return ErrSSOControlConflict
		}
		if err != nil {
			return err
		}
		ready, err := unitAuthorityTablesReady(ctx, tx)
		if err != nil {
			return err
		}
		if ready {
			if err := orgunit.DeleteBindingManagedReferencesInTransaction(ctx, tx, bindingID); err != nil {
				return err
			}
		}
		if err := store.ExpireSSOAttemptsForBindingInTransaction(ctx, tx, bindingID); err != nil {
			return err
		}
		links, err := store.ListSSOLinksByBindingInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		for _, link := range links {
			affectedUsers = append(affectedUsers, link.UserID)
			if err := store.RetireSSOLinkInTransaction(ctx, tx, link, s.nowTime()); err != nil {
				return err
			}
		}
		for _, userID := range affectedUsers {
			if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions
				WHERE user_id = ? AND credential_provenance = ?`), userID, store.CredentialProvenanceSSO); err != nil {
				return err
			}
		}
		sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "binding_retire",
			BindingID: bindingID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: updated.Revision, Sequence: sequence, TenantID: updated.OrgID,
		})
	})
	if err != nil {
		return SSOControlBinding{}, err
	}
	s.notifyRevocation(ctx, affectedUsers...)
	return s.ssoControlBindingResponse(ctx, updated), nil
}

// RecoverSSOBindingWrite clears an abandoned pending write marker only after
// verified exclusive configuration recovery, leaving suspension in force.
func (s *Service) RecoverSSOBindingWrite(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string, expectedRevision int64,
) (SSOControlBinding, error) {
	current, err := s.store.GetSSOProviderBinding(ctx, bindingID)
	if err != nil {
		return SSOControlBinding{}, err
	}
	var updated store.SSOProviderBinding
	err = s.withSSOBindingConfigFence(ctx, current.PluginID, func() error {
		configDigest, slotRevision, packageDigest := s.currentSSOBindingWriteInputs(ctx, bindingID)
		return s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
			var err error
			updated, err = store.RecoverSSOBindingWriteInTransaction(ctx, tx, bindingID, expectedRevision,
				configDigest, packageDigest, slotRevision, s.nowTime())
			if errors.Is(err, store.ErrSSOProviderBindingChanged) {
				return ErrSSOControlConflict
			}
			if err != nil {
				return err
			}
			sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
			if err != nil {
				return err
			}
			return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
				OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "binding_recovery",
				BindingID: bindingID, Outcome: "success", CreatedAt: s.nowTime(),
				BindingRevision: updated.Revision, Sequence: sequence, TenantID: updated.OrgID,
			})
		})
	})
	if err != nil {
		return SSOControlBinding{}, err
	}
	return s.ssoControlBindingResponse(ctx, updated), nil
}

// ReapproveSSOBinding requires fresh local operator proof and live readback
// before clearing suspension and advancing the approved binding revision.
// Trusted host callers use this form; HTTP clients must confirm the exact
// emitted group set through ReapproveSSOBindingConfirmed.
func (s *Service) ReapproveSSOBinding(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string, expectedRevision int64,
) (SSOControlBinding, error) {
	response, err := s.reapproveSSOBinding(ctx, actor, freshPassword, bindingID, expectedRevision, nil)
	if err != nil {
		return SSOControlBinding{}, err
	}
	return response, nil
}

// SSOCoverageConfirmation is the operator's acknowledgement of the exact group
// set and revision emitted by the binding readback.
type SSOCoverageConfirmation struct {
	CoverageSHA256    string
	CoverageConfirmed bool
}

// ReapproveSSOBindingConfirmed requires an explicit acknowledgement of the
// exact displayed group union in addition to fresh password proof.
func (s *Service) ReapproveSSOBindingConfirmed(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string, expectedRevision int64,
	confirmation SSOCoverageConfirmation,
) (SSOControlBinding, error) {
	return s.reapproveSSOBinding(ctx, actor, freshPassword, bindingID, expectedRevision, &confirmation)
}

func (s *Service) reapproveSSOBinding(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string, expectedRevision int64,
	confirmation *SSOCoverageConfirmation,
) (SSOControlBinding, error) {
	if s.ssoLiveConfig == nil {
		return SSOControlBinding{}, ErrSSODenied
	}
	current, err := s.store.GetSSOProviderBinding(ctx, bindingID)
	if err != nil {
		return SSOControlBinding{}, err
	}
	var updated store.SSOProviderBinding
	err = s.withSSOBindingConfigFence(ctx, current.PluginID, func() error {
		live, input, err := s.reapprovalLiveInputs(ctx, actor, bindingID, confirmation)
		if err != nil {
			return err
		}
		return s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
			locked, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
			if err != nil {
				return err
			}
			if err := s.validateReapprovalLocked(ctx, tx, locked, live, expectedRevision, input); err != nil {
				return err
			}
			updated, err = store.ReapproveSSOBindingInTransaction(ctx, tx, bindingID, expectedRevision,
				input.configDigest, locked.ApprovedDigest, input.slotRevision, input.coverage, s.nowTime())
			if errors.Is(err, store.ErrSSOProviderBindingChanged) {
				return ErrSSOControlConflict
			}
			if err != nil {
				return err
			}
			return s.finishReapproval(ctx, tx, actor, bindingID, updated)
		})
	})
	if err != nil {
		return SSOControlBinding{}, err
	}
	return s.ssoControlBindingResponse(ctx, updated), nil
}

type ssoReapprovalInput struct {
	configDigest  string
	slotRevision  string
	packageDigest string
	coverage      string
}

func (s *Service) reapprovalLiveInputs(
	ctx context.Context, actor authn.Identity, bindingID string, confirmation *SSOCoverageConfirmation,
) (store.SSOProviderBinding, ssoReapprovalInput, error) {
	live, err := s.store.GetSSOProviderBinding(ctx, bindingID)
	if err != nil {
		return store.SSOProviderBinding{}, ssoReapprovalInput{}, err
	}
	if err := s.validateSSOBindingForControl(ctx, nil, live, actor); err != nil {
		return store.SSOProviderBinding{}, ssoReapprovalInput{}, err
	}
	configDigest, slotRevision, packageDigest, err := s.ssoLiveConfig(ctx, live)
	if err != nil {
		return store.SSOProviderBinding{}, ssoReapprovalInput{}, ErrSSODenied
	}
	if !s.reapprovalLiveMatches(live, configDigest, slotRevision, packageDigest) {
		return store.SSOProviderBinding{}, ssoReapprovalInput{}, ErrSSODenied
	}
	coverage := store.SSOCoverageSHA256(live.AdmissionGroups, live.RoleRules)
	if err := validateCoverageConfirmation(confirmation, coverage); err != nil {
		return store.SSOProviderBinding{}, ssoReapprovalInput{}, err
	}
	return live, ssoReapprovalInput{
		configDigest: configDigest, slotRevision: slotRevision,
		packageDigest: packageDigest, coverage: coverage,
	}, nil
}

func (s *Service) reapprovalLiveMatches(
	live store.SSOProviderBinding, configDigest, slotRevision, packageDigest string,
) bool {
	if packageDigest == "" || configDigest == "" || slotRevision == "" ||
		packageDigest != live.PackageDigest {
		return false
	}
	// Disabled drafts and inactive bindings have no live authority. Completing
	// their adapter settings may update the live config before first approval.
	return !live.Enabled || configDigest == live.ConfigSHA256
}

func validateCoverageConfirmation(confirmation *SSOCoverageConfirmation, coverage string) error {
	if confirmation == nil {
		return nil
	}
	if !confirmation.CoverageConfirmed || confirmation.CoverageSHA256 == "" {
		return ErrSSODenied
	}
	if confirmation.CoverageSHA256 != coverage {
		return ErrSSOControlConflict
	}
	return nil
}

func (s *Service) validateReapprovalLocked(
	ctx context.Context, tx *sqlx.Tx, locked, live store.SSOProviderBinding,
	expectedRevision int64, input ssoReapprovalInput,
) error {
	if locked.Revision != expectedRevision || locked.PendingWriteID != "" {
		return ErrSSOControlConflict
	}
	if err := s.validateSSOBindingScopeInTransaction(ctx, tx, locked); err != nil {
		return err
	}
	if err := s.checkTenantDeletionFenceInTransaction(ctx, tx, locked.OrgID); err != nil {
		return err
	}
	if locked.Enabled {
		if err := validateSSOBindingRuleTargetsInTransaction(ctx, tx, locked); err != nil {
			return err
		}
	} else if err := validateSSOPolicyTargetsInTransaction(ctx, tx, locked.ID, locked.RoleRules); err != nil {
		return err
	}
	if store.SSOCoverageSHA256(locked.AdmissionGroups, locked.RoleRules) != input.coverage ||
		locked.PackageDigest != live.PackageDigest {
		return ErrSSOControlConflict
	}
	return nil
}

func (s *Service) finishReapproval(
	ctx context.Context, tx *sqlx.Tx, actor authn.Identity, bindingID string, updated store.SSOProviderBinding,
) error {
	if err := orgunit.UpdateBindingRuleTargetRevisionInTransaction(ctx, tx, bindingID, updated.Revision); err != nil {
		return err
	}
	if _, err := s.syncRuleTargetsInTransaction(ctx, tx, updated, updated.RoleRules); err != nil {
		return err
	}
	if err := store.ExpireSSOAttemptsForBindingInTransaction(ctx, tx, bindingID); err != nil {
		return err
	}
	sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
	if err != nil {
		return err
	}
	return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
		OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "binding_reapprove",
		BindingID: bindingID, Outcome: "success", CreatedAt: s.nowTime(),
		BindingRevision: updated.Revision, Sequence: sequence, TenantID: updated.OrgID,
	})
}

// SuspendSSOBindingsForPluginWrite commits durable suspension, advanced
// binding revision and redacted audit for every enabled SSO binding owned by
// the plugin before configuration or vault effects.
func (s *Service) SuspendSSOBindingsForPluginWrite(
	ctx context.Context, pluginID, writeID string,
) ([]SSOBindingWriteFence, error) {
	if s.SSOMode() != store.SSOModeActive {
		return nil, nil
	}
	if writeID == "" {
		return nil, ErrSSODenied
	}
	var fences []SSOBindingWriteFence
	var affectedUsers []string
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		bindings, err := store.ListSSOProviderBindingsInTransaction(ctx, tx, true)
		if err != nil {
			return err
		}
		matched := filterSSOBindings(bindings, func(binding store.SSOProviderBinding) bool {
			return binding.PluginID == pluginID
		})
		if len(matched) == 0 {
			return nil
		}
		actor, err := s.requireActiveSSOControlAuthorityInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		fences, affectedUsers, err = s.suspendPluginBindingsInTransaction(ctx, tx, matched, writeID, actor)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.notifyRevocation(ctx, affectedUsers...)
	return fences, nil
}

func filterSSOBindings(
	bindings []store.SSOProviderBinding, keep func(store.SSOProviderBinding) bool,
) []store.SSOProviderBinding {
	matched := make([]store.SSOProviderBinding, 0, 1)
	for _, binding := range bindings {
		if keep(binding) {
			matched = append(matched, binding)
		}
	}
	return matched
}

func (s *Service) requireActiveSSOControlAuthorityInTransaction(
	ctx context.Context, tx *sqlx.Tx,
) (authn.Identity, error) {
	actor, _ := authn.IdentityFromContext(ctx)
	allowed := false
	if err := s.checkActiveSSOControlAuthority(ctx, tx, actor, &allowed); err != nil || !allowed {
		return authn.Identity{}, ErrSSODenied
	}
	return actor, nil
}

func (s *Service) suspendPluginBindingsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindings []store.SSOProviderBinding, writeID string, actor authn.Identity,
) ([]SSOBindingWriteFence, []string, error) {
	fences := make([]SSOBindingWriteFence, 0, len(bindings))
	var affectedUsers []string
	for _, binding := range bindings {
		updated, affected, err := store.SuspendSSOBindingInTransaction(ctx, tx, binding.ID, writeID, s.nowTime())
		if err != nil {
			return nil, nil, err
		}
		if !affected {
			continue
		}
		if err := orgunit.UpdateBindingRuleTargetRevisionInTransaction(ctx, tx, binding.ID, updated.Revision); err != nil {
			return nil, nil, err
		}
		sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
		if err := store.ExpireSSOAttemptsForBindingInTransaction(ctx, tx, binding.ID); err != nil {
			return nil, nil, err
		}
		users, err := linkedUserIDsInTransaction(ctx, tx, binding.ID)
		if err != nil {
			return nil, nil, err
		}
		affectedUsers = append(affectedUsers, users...)
		if err := store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "binding_suspend",
			BindingID: binding.ID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: updated.Revision, Sequence: sequence, TenantID: updated.OrgID,
			SourceIDsJSON: `["` + writeID + `"]`,
		}); err != nil {
			return nil, nil, err
		}
		fences = append(fences, SSOBindingWriteFence{
			BindingID: binding.ID, Revision: updated.Revision, WriteID: writeID,
		})
	}
	return fences, affectedUsers, nil
}

// CompleteSSOBindingPluginWrite clears the pending write identity after the
// host write finishes while keeping suspension until explicit reapproval.
func (s *Service) CompleteSSOBindingPluginWrite(ctx context.Context, fences []SSOBindingWriteFence) error {
	if len(fences) == 0 {
		return nil
	}
	inputs := make(map[string][3]string, len(fences))
	for _, fence := range fences {
		if configDigest, slotRevision, packageDigest := s.currentSSOBindingWriteInputs(ctx, fence.BindingID); configDigest != "" {
			inputs[fence.BindingID] = [3]string{configDigest, packageDigest, slotRevision}
		}
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		for _, fence := range fences {
			live := inputs[fence.BindingID]
			if err := store.CompleteSSOBindingPluginWriteInTransaction(ctx, tx,
				fence.BindingID, fence.Revision, fence.WriteID,
				live[0], live[1], live[2], s.nowTime()); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) currentSSOBindingWriteInputs(ctx context.Context, bindingID string) (string, string, string) {
	if s.ssoLiveConfig == nil {
		return "", "", ""
	}
	binding, err := s.store.GetSSOProviderBinding(ctx, bindingID)
	if err != nil {
		return "", "", ""
	}
	configDigest, slotRevision, packageDigest, err := s.ssoLiveConfig(ctx, binding)
	if err != nil || configDigest == "" || slotRevision == "" || packageDigest == "" {
		return "", "", ""
	}
	return configDigest, slotRevision, packageDigest
}

// SuspendSSOBindingsForPluginSecretWrite fences only bindings whose approved
// secret reference is exactly the vault id the plugin host is about to write.
func (s *Service) SuspendSSOBindingsForPluginSecretWrite(
	ctx context.Context, pluginID, vaultID, writeID string,
) ([]SSOBindingWriteFence, error) {
	if s.SSOMode() != store.SSOModeActive {
		return nil, nil
	}
	if writeID == "" || vaultID == "" {
		return nil, ErrSSODenied
	}
	var fences []SSOBindingWriteFence
	var affectedUsers []string
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		bindings, err := store.ListSSOProviderBindingsInTransaction(ctx, tx, true)
		if err != nil {
			return err
		}
		matched := filterSSOBindings(bindings, func(binding store.SSOProviderBinding) bool {
			return binding.PluginID == pluginID && binding.ClientSecretRef == vaultID
		})
		if len(matched) == 0 {
			return nil
		}
		actor, err := s.requireActiveSSOControlAuthorityInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		fences, affectedUsers, err = s.suspendPluginBindingsInTransaction(ctx, tx, matched, writeID, actor)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.notifyRevocation(ctx, affectedUsers...)
	return fences, nil
}

// DisconnectSSOLink removes the selected link's managed sources and tombstones
// its subject. A sole-identity active account must be disabled first.
func (s *Service) DisconnectSSOLink(ctx context.Context, actor authn.Identity, freshPassword, bindingID, linkID string) error {
	var affectedUser string
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		binding, link, err := loadDisconnectLinkInTransaction(ctx, tx, bindingID, linkID)
		if err != nil {
			return err
		}
		user, err := disconnectTargetUserInTransaction(ctx, tx, link.UserID)
		if err != nil {
			return err
		}
		if err := clearLinkManagedReferencesInTransaction(ctx, tx, link.ID); err != nil {
			return err
		}
		sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions
			WHERE user_id = ? AND credential_provenance = ?`), user.ID, store.CredentialProvenanceSSO); err != nil {
			return err
		}
		if err := store.RetireSSOLinkInTransaction(ctx, tx, link, s.nowTime()); err != nil {
			return err
		}
		affectedUser = user.ID
		return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "link_disconnect",
			BindingID: binding.ID, UserID: user.ID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: binding.Revision, Sequence: sequence, TenantID: binding.OrgID,
		})
	})
	if err != nil {
		return err
	}
	s.notifyRevocation(ctx, affectedUser)
	return nil
}

func loadDisconnectLinkInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID, linkID string,
) (store.SSOProviderBinding, store.SSOLink, error) {
	binding, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	if err != nil {
		return store.SSOProviderBinding{}, store.SSOLink{}, err
	}
	link, err := store.LookupSSOLinkByIDInTransaction(ctx, tx, linkID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && link.BindingID != binding.ID) {
		return store.SSOProviderBinding{}, store.SSOLink{}, store.ErrNotFound
	}
	if err != nil {
		return store.SSOProviderBinding{}, store.SSOLink{}, err
	}
	return binding, link, nil
}

func disconnectTargetUserInTransaction(
	ctx context.Context, tx *sqlx.Tx, userID string,
) (*usermodels.User, error) {
	user, err := userstore.LockUserInAuthTransaction(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	_, localErr := store.GetLocalIdentityInTransaction(ctx, tx, user.ID)
	if localErr != nil && !errors.Is(localErr, store.ErrNotFound) {
		return nil, localErr
	}
	if localErr != nil && user.Status == usermodels.StatusActive {
		return nil, ErrSSODenied
	}
	return user, nil
}

func clearLinkManagedReferencesInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) error {
	ready, err := unitAuthorityTablesReady(ctx, tx)
	if err != nil || !ready {
		return err
	}
	return orgunit.DeleteLinkGrantsAndAuthorityInTransaction(ctx, tx, linkID)
}
