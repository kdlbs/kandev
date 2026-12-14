package backendapp

import (
	"context"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
)

type lifecycleAutomationCredentialBindingReader struct {
	service *automation.Service
}

func (r lifecycleAutomationCredentialBindingReader) ResolveAutomationCredentialBindings(
	ctx context.Context,
	taskID, automationID, runID string,
) ([]agentruntime.AutomationCredentialBinding, error) {
	return r.resolveAutomationCredentialBindings(ctx, taskID, automationID, runID, false)
}

// ResolveAutomationPersonalCredentialBindings reads the protected run snapshot
// without resolving repository grants that recovery will not consume.
func (r lifecycleAutomationCredentialBindingReader) ResolveAutomationPersonalCredentialBindings(ctx context.Context, taskID, automationID, runID string) ([]agentruntime.AutomationCredentialBinding, error) {
	return r.resolveAutomationCredentialBindings(ctx, taskID, automationID, runID, true)
}

func (r lifecycleAutomationCredentialBindingReader) resolveAutomationCredentialBindings(ctx context.Context, taskID, automationID, runID string, personalOnly bool) ([]agentruntime.AutomationCredentialBinding, error) {
	choices, err := r.credentialChoicesForRun(ctx, taskID, automationID, runID)
	if err != nil {
		return nil, err
	}
	if choices == nil {
		return nil, nil
	}
	bindings := make([]agentruntime.AutomationCredentialBinding, 0, len(choices))
	for _, choice := range choices {
		if personalOnly && choice.Kind != automation.CredentialChoicePersonal {
			continue
		}
		binding := agentruntime.AutomationCredentialBinding{
			Kind: string(choice.Kind), ProfileID: choice.ProfileID, RepositoryID: choice.RepositoryID,
			Key: choice.Key, SecretID: choice.SecretID, SourceSecretID: choice.SourceSecretID,
			SourceUpdatedAt: choice.SourceUpdatedAt, State: string(choice.State),
		}
		if choice.Kind == automation.CredentialChoiceWorkspace {
			// A non-granted workspace choice is resolved by the runtime policy
			// path, which also handles a Shared secret that became available
			// after the saved grant went stale or was revoked.
			if choice.State != automation.CredentialChoiceGranted {
				continue
			}
			value, err := r.service.ResolveAutomationCredentialBindingValue(
				ctx, taskID, automationID, runID, choice.RepositoryID, choice.Key,
			)
			if err != nil {
				return nil, err
			}
			binding.Value = value
		} else if choice.Kind != automation.CredentialChoicePersonal {
			return nil, automation.ErrCredentialChoiceUnavailable
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}

func (r lifecycleAutomationCredentialBindingReader) credentialChoicesForRun(ctx context.Context, taskID, automationID, runID string) ([]automation.AutomationCredentialChoice, error) {
	if r.service == nil {
		return nil, automation.ErrCredentialChoiceUnavailable
	}
	a, run, choices, err := r.service.CredentialChoicesForRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if a == nil || run == nil || a.ID != automationID || run.TaskID != taskID {
		return nil, automation.ErrCredentialChoiceUnavailable
	}
	if run.ProtectedCreatorUserID == "" {
		return nil, nil
	}
	if run.ProtectedCreatorUserID != a.CreatedByUserID || len(choices) == 0 {
		return nil, automation.ErrCredentialChoiceUnavailable
	}
	if err := automation.ValidateCredentialChoiceSettingsForRuntime(a, run.TriggerType); err != nil {
		return nil, err
	}
	return choices, nil
}
