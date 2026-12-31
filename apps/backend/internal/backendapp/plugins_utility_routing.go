package backendapp

import (
	"context"
	"errors"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/utility/profilebinding"
	utilityservice "github.com/kandev/kandev/internal/utility/service"
)

// pluginUtilityRouteResolver is the shared execution boundary a plugin host
// utility call uses. It keeps the plugin caller on one logical profile ID while
// selecting, fencing, and attributing the concrete execution behind it.
type pluginUtilityRouteResolver interface {
	ResolveExecutionDetails(context.Context, string, string) (agentruntime.ProfileExecution, error)
	ResolveExecutionAfterFailure(
		context.Context, string, string, string, int64, *routingerr.Error,
	) (agentruntime.ProfileExecution, error)
}

func executePluginUtilityPrompt(
	ctx context.Context,
	resolver pluginUtilityRouteResolver,
	runner pluginHostUtilityManager,
	profileID, prompt string,
) (string, error) {
	if runner == nil {
		return "", errors.New("plugin utility runner is not configured")
	}
	if resolver == nil {
		result, err := runner.ExecuteProfilePrompt(ctx, profileID, prompt)
		if result == nil {
			return "", err
		}
		return result.Response, err
	}
	execution, err := resolver.ResolveExecutionDetails(ctx, "", profileID)
	if err != nil {
		if errors.Is(err, agentruntime.ErrDynamicRoutingDisabled) {
			return "", profilebinding.ErrProfileIneligible
		}
		return "", err
	}
	prepared := &utilityservice.PromptRequest{
		AgentProfileID:     profileID,
		ExecutionProfileID: execution.ExecutionProfileID,
		AgentCLI:           execution.AgentName,
		RouteSessionID:     execution.RouteSessionID,
		RouteGeneration:    execution.Generation,
	}
	if execution.Profile != nil {
		prepared.Model = execution.Profile.Model
		if prepared.AgentCLI == "" {
			prepared.AgentCLI = execution.Profile.AgentID
		}
	}
	response, err := utilityservice.ExecuteProfilePrompt(ctx, resolver, prepared,
		func(attempt context.Context, concreteID string) (*agentctlutil.PromptResponse, error) {
			result, callErr := runner.ExecuteProfilePrompt(attempt, concreteID, prompt)
			if result == nil {
				return nil, callErr
			}
			return &agentctlutil.PromptResponse{
				Success: callErr == nil, Response: result.Response, Model: result.Model,
				PromptTokens: result.PromptTokens, ResponseTokens: result.ResponseTokens,
				DurationMs: result.DurationMs,
			}, callErr
		})
	if err != nil {
		return "", err
	}
	if response == nil {
		return "", errors.New("plugin utility returned no response")
	}
	if !response.Success {
		return "", errors.New(response.Error)
	}
	return response.Response, nil
}
