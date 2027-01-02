package automation

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/authz"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestAutomationAuthorizationRequiresTaskWriteScope(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	a := &Automation{WorkspaceID: "ws-scoped", Name: "before", Enabled: true}
	require.NoError(t, svc.store.CreateAutomation(ctx, a))
	trigger := &AutomationTrigger{AutomationID: a.ID, Type: TriggerTypeManual, Enabled: true}
	require.NoError(t, svc.store.CreateTrigger(ctx, trigger))
	run := &AutomationRun{AutomationID: a.ID, TriggerType: TriggerTypeManual, Status: RunStatusTriggered}
	require.NoError(t, svc.store.CreateRun(ctx, run))
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	var deniedScopes []authz.Scope
	svc.SetWorkspaceScopeAuthorizer(func(_ context.Context, workspaceID string, scope authz.Scope) error {
		if workspaceID != a.WorkspaceID {
			t.Errorf("scope authorizer workspace = %q, want %q", workspaceID, a.WorkspaceID)
		}
		deniedScopes = append(deniedScopes, scope)
		return taskservice.ErrForbidden
	})

	name := "after"
	no := false
	checks := []struct {
		name string
		call func() error
	}{
		{"create", func() error {
			_, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{WorkspaceID: a.WorkspaceID, Name: "new"})
			return err
		}},
		{"update", func() error {
			_, err := svc.UpdateAutomation(ctx, a.ID, &UpdateAutomationRequest{Name: &name})
			return err
		}},
		{"delete", func() error { return svc.DeleteAutomation(ctx, a.ID) }},
		{"enable", func() error { return svc.EnableAutomation(ctx, a.ID) }},
		{"disable", func() error { return svc.DisableAutomation(ctx, a.ID) }},
		{"add trigger", func() error {
			_, err := svc.AddTrigger(ctx, &AddTriggerRequest{AutomationID: a.ID, Type: TriggerTypeManual, Enabled: true})
			return err
		}},
		{"update trigger", func() error { return svc.UpdateTrigger(ctx, trigger.ID, &UpdateTriggerRequest{Enabled: &no}) }},
		{"delete trigger", func() error { return svc.DeleteTrigger(ctx, trigger.ID) }},
		{"manual run", func() error {
			_, err := svc.FireManualTrigger(ctx, a.ID, "manual:"+a.ID, nil, DedupKey("denied"))
			return err
		}},
		{"stop run", func() error { _, err := svc.StopRun(ctx, a.ID, run.ID); return err }},
		{"delete run", func() error { return svc.DeleteRun(ctx, run.ID) }},
		{"delete all runs", func() error { return svc.DeleteAllRuns(ctx, a.ID) }},
		{"delete workspace automations", func() error { _, err := svc.DeleteAutomationsByWorkspace(ctx, a.WorkspaceID); return err }},
		{"reveal webhook secret", func() error { _, err := svc.GetWebhookSecret(ctx, a.ID); return err }},
		{"grant workspace secret", func() error { _, err := svc.GrantWorkspaceSecret(ctx, a.ID, nil); return err }},
		{"revoke workspace secret", func() error { _, err := svc.RevokeWorkspaceSecret(ctx, a.ID, nil); return err }},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if err := check.call(); !errors.Is(err, taskservice.ErrForbidden) {
				t.Fatalf("mutation without task.write = %v, want ErrForbidden", err)
			}
		})
	}
	require.Len(t, deniedScopes, len(checks))
	for _, scope := range deniedScopes {
		require.Equal(t, authz.ScopeTaskWrite, scope)
	}

	stored, err := svc.store.GetAutomation(ctx, a.ID)
	require.NoError(t, err)
	require.Equal(t, "before", stored.Name, "denied update must not change the stored automation")
	require.True(t, stored.Enabled, "denied disable must not change the stored automation")
	storedTrigger, err := svc.store.GetTrigger(ctx, trigger.ID)
	require.NoError(t, err)
	require.NotNil(t, storedTrigger, "denied delete must preserve the trigger")
	require.True(t, storedTrigger.Enabled, "denied update must preserve the trigger")
	storedRun, err := svc.store.GetRun(ctx, run.ID)
	require.NoError(t, err)
	require.NotNil(t, storedRun, "denied run changes must preserve run history")
	require.Equal(t, RunStatusTriggered, storedRun.Status)

	if _, err := svc.GetAutomation(ctx, a.ID); err != nil {
		t.Fatalf("read access should remain available: %v", err)
	}
}
