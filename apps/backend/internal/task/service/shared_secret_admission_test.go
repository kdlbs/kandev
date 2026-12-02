package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

func TestPromptAndExecDeniedAfterPolicyNarrows(t *testing.T) {
	svc := &Service{sharedSecretUse: func(context.Context, string, string) error {
		return errors.New("shared secret not usable")
	}}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collab"})

	for _, scope := range []authz.Scope{authz.ScopeSessionPrompt, authz.ScopeSessionExec} {
		err := svc.authorizeAutomationCredentialScope(ctx, "task-1", scope)
		if !errors.Is(err, ErrForbidden) || !errors.Is(err, ErrSharedSecretNotPermitted) {
			t.Fatalf("scope %s = %v, want shared-secret forbidden", scope, err)
		}
	}
}

func TestReadAccessKeptWhenUseDenied(t *testing.T) {
	svc := &Service{sharedSecretUse: func(context.Context, string, string) error {
		return errors.New("shared secret not usable")
	}}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collab"})
	if err := svc.authorizeAutomationCredentialScope(ctx, "task-1", authz.ScopeWorkspaceRead); err != nil {
		t.Fatalf("read scope = %v, want nil", err)
	}
}

func TestSharedSecretAdmissionAllowsEligibleCaller(t *testing.T) {
	var gotTask, gotUser string
	svc := &Service{sharedSecretUse: func(_ context.Context, taskID, userID string) error {
		gotTask, gotUser = taskID, userID
		return nil
	}}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collab"})
	if err := svc.authorizeAutomationCredentialScope(ctx, "task-1", authz.ScopeSessionPrompt); err != nil {
		t.Fatalf("prompt scope = %v", err)
	}
	if gotTask != "task-1" || gotUser != "collab" {
		t.Fatalf("checker got task=%q user=%q", gotTask, gotUser)
	}
}
