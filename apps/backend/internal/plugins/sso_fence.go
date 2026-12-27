package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/auth"
)

// SetSSOBindingWriteFence wires the host auth fence for bound plugin
// configuration and vault writes. Nil keeps legacy-mode config behavior.
func (s *Service) SetSSOBindingWriteFence(
	suspend func(context.Context, string, string) ([]auth.SSOBindingWriteFence, error),
	complete func(context.Context, []auth.SSOBindingWriteFence) error,
) {
	s.ssoWriteFenceSuspend = suspend
	s.ssoWriteFenceComplete = complete
}

func (s *Service) suspendSSOBindingWrite(ctx context.Context, pluginID string) ([]auth.SSOBindingWriteFence, string, error) {
	if s.ssoWriteFenceSuspend == nil {
		return nil, "", nil
	}
	writeID := uuid.NewString()
	fences, err := s.ssoWriteFenceSuspend(ctx, pluginID, writeID)
	return fences, writeID, err
}

func (s *Service) suspendSSOSecretWrite(
	ctx context.Context, pluginID, vaultID string,
) ([]auth.SSOBindingWriteFence, string, error) {
	if s.ssoWriteFenceSuspend == nil {
		return nil, "", nil
	}
	// The plugin host path can only address a bound slot when the exact vault
	// id matches the approved binding secret reference. Reuse the same durable
	// suspension method through the auth service callback below.
	if s.ssoSecretFenceSuspend == nil {
		return nil, "", nil
	}
	writeID := uuid.NewString()
	fences, err := s.ssoSecretFenceSuspend(ctx, pluginID, vaultID, writeID)
	return fences, writeID, err
}

func (s *Service) completeSSOBindingWrite(ctx context.Context, fences []auth.SSOBindingWriteFence) error {
	if len(fences) == 0 || s.ssoWriteFenceComplete == nil {
		return nil
	}
	return s.ssoWriteFenceComplete(ctx, fences)
}

// SetSSOBindingSecretWriteFence wires the exact-slot plugin host secret fence.
func (s *Service) SetSSOBindingSecretWriteFence(
	suspend func(context.Context, string, string, string) ([]auth.SSOBindingWriteFence, error),
) {
	s.ssoSecretFenceSuspend = suspend
}

// SSOConfigDigest returns a deterministic digest of the currently persisted
// nonsecret plugin configuration and loaded package identity for live
// approval comparison. Secret fields remain vault references, so no plaintext
// enters the digest.
func (s *Service) SSOConfigDigest(pluginID string) (string, error) {
	rec, err := s.Get(pluginID)
	if err != nil {
		return "", err
	}
	config, err := s.store.GetConfig(pluginID)
	if err != nil {
		return "", err
	}
	payload := struct {
		ID                     string         `json:"id"`
		Version                string         `json:"version"`
		InstallationID         string         `json:"installation_id"`
		AgentToolPolicyVersion string         `json:"agent_tool_policy_version"`
		AuthContract           int            `json:"auth_contract"`
		Config                 map[string]any `json:"config"`
	}{
		ID: rec.ID, Version: rec.Version, InstallationID: rec.InstallationID,
		AgentToolPolicyVersion: rec.AgentToolPolicyVersion, AuthContract: rec.AuthContract, Config: config,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// SSOConfigSecretRef returns the raw vault ID for one manifest-declared
// secret config field after confirming the persisted config uses its exact
// plugin-owned reference.
func (s *Service) SSOConfigSecretRef(pluginID, field string) (string, error) {
	rec, err := s.Get(pluginID)
	if err != nil {
		return "", err
	}
	if !secretPropertyKeys(rec.ConfigSchema)[field] {
		return "", ErrSSOV2Unavailable
	}
	config, err := s.store.GetConfig(pluginID)
	if err != nil {
		return "", err
	}
	if !isConfigVaultRef(pluginID, field, config[field]) {
		return "", ErrSSOV2Unavailable
	}
	return pluginConfigSecretID(pluginID, field), nil
}

// WithSSOBindingConfigFence runs fn while holding the same host
// configuration/dispatch write fence used by config, install and uninstall
// mutations. Auth takes its durable revision lock inside fn, preserving the
// host-fence-before-auth-writer order.
func (s *Service) WithSSOBindingConfigFence(ctx context.Context, pluginID string, fn func() error) error {
	if fn == nil {
		return errors.New("plugins: SSO config fence callback is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	lock := s.lifecycleLocks.lockFor(pluginID)
	lock.Lock()
	defer lock.Unlock()
	captureLock := s.formatterLifecycleLock(pluginID)
	captureLock.Lock()
	defer captureLock.Unlock()
	dispatchLock := s.dispatchLocks.lockFor(pluginID)
	dispatchLock.Lock()
	defer dispatchLock.Unlock()
	return fn()
}
