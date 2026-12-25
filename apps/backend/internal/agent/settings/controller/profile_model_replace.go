package controller

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
)

// Refusals of ReplaceProfileModel. A missing, deleted or workspace-owned profile
// is ErrAgentProfileNotFound.
var (
	ErrProfileModelRequest        = errors.New("a known model field, the expected model and the new model are required")
	ErrProfileModelNotReplaceable = errors.New("the profile's model cannot be replaced")
	ErrProfileModelExactRule      = errors.New("the exact model rule does not allow the model")
	ErrProfileModelNotOffered     = errors.New("the profile does not offer the model")
	ErrProfileModelsUnavailable   = errors.New("the profile's models cannot be checked now")
	ErrProfileChanged             = errors.New("the profile was saved during the check")
)

// profileModelRefreshAge is the age from which a model list that lacks the
// requested model is discovered again. A refreshed list replaces the old one, so
// this also limits how often a repeated request can start the agent.
const profileModelRefreshAge = time.Minute

// ProfileModelOutcome reports what ReplaceProfileModel did.
type ProfileModelOutcome string

const (
	ProfileModelReplaced  ProfileModelOutcome = "replaced"
	ProfileModelUnchanged ProfileModelOutcome = "unchanged"
	ProfileModelConflict  ProfileModelOutcome = "conflict"
)

// ReplaceProfileModelRequest asks to change one model of an instance-wide
// profile on behalf of a plugin.
type ReplaceProfileModelRequest struct {
	PluginID  string
	ProfileID string
	Field     models.ProfileModelField
	Expected  string
	Model     string
}

// ReplaceProfileModelResult holds the outcome and the saved value after the call.
type ReplaceProfileModelResult struct {
	Outcome      ProfileModelOutcome
	CurrentModel string
}

// ReplaceProfileModel saves req.Model only while the profile still holds
// req.Expected. The profile's own discovery runs before the conditional write,
// and any save during it stops the write: a new model wins, and another setting
// can change what the profile offers.
func (c *Controller) ReplaceProfileModel(
	ctx context.Context, req ReplaceProfileModelRequest,
) (*ReplaceProfileModelResult, error) {
	if req.Field != models.ProfileModelStart && req.Field != models.ProfileModelFallback ||
		strings.TrimSpace(req.Expected) == "" || strings.TrimSpace(req.Model) == "" {
		return nil, ErrProfileModelRequest
	}
	profile, err := c.instanceProfile(ctx, req.ProfileID)
	if err != nil {
		return nil, err
	}
	if profileKind(profile) == dynamicProfileKind || strings.TrimSpace(profile.ProviderKind) != "" {
		return nil, ErrProfileModelNotReplaceable
	}
	if current := savedProfileModel(profile, req.Field); current != req.Expected || current == req.Model {
		return settledProfileModel(profile, req), nil
	}
	if err := c.checkReplacementModel(ctx, profile, req); err != nil {
		return c.refuseReplacement(ctx, profile, req, err)
	}
	replacer, ok := c.repo.(store.AgentProfileModelReplacer)
	if !ok {
		return nil, errors.New("profile store cannot replace a model")
	}
	finishMutation := c.beginCatalogProfileMutation(profile.ID)
	defer finishMutation()
	replaced, err := replacer.ReplaceAgentProfileModel(ctx, profile.ID, models.ProfileModelReplacement{
		Field: req.Field, Expected: req.Expected, Model: req.Model, ReadAt: profile.UpdatedAt,
		UserModified: true,
	})
	if err != nil {
		return nil, fmt.Errorf("replace profile model: %w", err)
	}
	if !replaced {
		return c.profileSavedDuringCheck(ctx, req)
	}
	c.logger.Info("plugin replaced a profile model",
		zap.String("plugin_id", req.PluginID), zap.String("profile_id", profile.ID),
		zap.String("field", string(req.Field)),
		zap.String("old_model", req.Expected), zap.String("new_model", req.Model))
	// The change is saved, so browsers learn about it even if the caller left.
	c.broadcastProfileUpdated(context.WithoutCancel(ctx), profile.ID)
	return &ReplaceProfileModelResult{Outcome: ProfileModelReplaced, CurrentModel: req.Model}, nil
}

// refuseReplacement returns the refusal, unless another save replaced the
// settings that it was checked against.
func (c *Controller) refuseReplacement(
	ctx context.Context, checked *models.AgentProfile, req ReplaceProfileModelRequest, refusal error,
) (*ReplaceProfileModelResult, error) {
	latest, err := c.instanceProfile(ctx, req.ProfileID)
	if err != nil {
		return nil, err
	}
	if latest.UpdatedAt.Equal(checked.UpdatedAt) {
		return nil, refusal
	}
	return profileSavedDuringCheckWithProfile(latest, req)
}

// profileSavedDuringCheck reports what another save left behind.
func (c *Controller) profileSavedDuringCheck(
	ctx context.Context, req ReplaceProfileModelRequest,
) (*ReplaceProfileModelResult, error) {
	profile, err := c.instanceProfile(ctx, req.ProfileID)
	if err != nil {
		return nil, err
	}
	return profileSavedDuringCheckWithProfile(profile, req)
}

func profileSavedDuringCheckWithProfile(
	profile *models.AgentProfile, req ReplaceProfileModelRequest,
) (*ReplaceProfileModelResult, error) {
	if savedProfileModel(profile, req.Field) == req.Expected {
		return nil, ErrProfileChanged
	}
	return settledProfileModel(profile, req), nil
}

// instanceProfile loads a live profile that no workspace owns.
func (c *Controller) instanceProfile(ctx context.Context, id string) (*models.AgentProfile, error) {
	profile, err := c.repo.GetAgentProfile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAgentProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load profile: %w", err)
	}
	if profile == nil || profile.WorkspaceID != "" {
		return nil, ErrAgentProfileNotFound
	}
	return profile, nil
}

func savedProfileModel(profile *models.AgentProfile, field models.ProfileModelField) string {
	if field == models.ProfileModelFallback {
		return profile.FallbackModel
	}
	return profile.Model
}

func settledProfileModel(profile *models.AgentProfile, req ReplaceProfileModelRequest) *ReplaceProfileModelResult {
	current := savedProfileModel(profile, req.Field)
	if current == req.Model {
		return &ReplaceProfileModelResult{Outcome: ProfileModelUnchanged, CurrentModel: current}
	}
	return &ReplaceProfileModelResult{Outcome: ProfileModelConflict, CurrentModel: current}
}

func (c *Controller) checkReplacementModel(
	ctx context.Context, profile *models.AgentProfile, req ReplaceProfileModelRequest,
) error {
	agent, err := c.repo.GetAgent(ctx, profile.AgentID)
	if err != nil {
		return fmt.Errorf("load profile agent: %w", err)
	}
	// Copilot Fusion chooses the model itself and works only with its Auto model.
	if req.Field == models.ProfileModelStart && agent.Name == agents.CopilotACPAgentID &&
		cliflags.ValidateFusion(profile.CLIFlags, req.Model, profile.ConfigOptions, profile.CLIPassthrough) != nil {
		return ErrProfileModelNotReplaceable
	}
	offered, checkedAt, err := c.profileOffersModel(ctx, agent.Name, req, false)
	if err == nil && !offered && time.Since(checkedAt) >= profileModelRefreshAge {
		offered, _, err = c.profileOffersModel(ctx, agent.Name, req, true)
	}
	if err != nil {
		return err
	}
	if !offered {
		return ErrProfileModelNotOffered
	}
	startModel := profile.Model
	if req.Field == models.ProfileModelStart {
		startModel = req.Model
	}
	if err := validateRequireExactModelPolicy(startModel, profile.RequireExactModel, profile.CLIPassthrough, false); err != nil {
		return ErrProfileModelExactRule
	}
	if err := validateClaudeExactModelAliasConflict(agent.Name, startModel, profile.RequireExactModel, profile.EnvVars); err != nil {
		return ErrProfileModelExactRule
	}
	return nil
}

// profileOffersModel reports whether the profile's own discovery lists req.Model
// and when that discovery ran.
func (c *Controller) profileOffersModel(
	ctx context.Context, agentName string, req ReplaceProfileModelRequest, refresh bool,
) (bool, time.Time, error) {
	// probeProfileModels leaves out the host account's command-line models, which
	// this profile's account may not offer.
	list, err := c.probeProfileModels(ctx, agentName, dto.ProfileCapabilityRequest{
		ProfileID: req.ProfileID, AuthorizationScope: "plugin:" + req.PluginID, Refresh: refresh,
	}, nil)
	if errors.Is(err, ErrProfileDiscoveryMissing) {
		return false, time.Time{}, ErrAgentProfileNotFound
	}
	if err != nil {
		c.logger.Warn("profile models could not be checked for a plugin",
			zap.String("plugin_id", req.PluginID), zap.String("profile_id", req.ProfileID), zap.Error(err))
		return false, time.Time{}, ErrProfileModelsUnavailable
	}
	if list.Status != string(hostutility.StatusOK) {
		return false, time.Time{}, ErrProfileModelsUnavailable
	}
	offered := slices.ContainsFunc(list.Models, func(m dto.ModelEntryDTO) bool { return m.ID == req.Model })
	return offered, list.CheckedAt, nil
}
