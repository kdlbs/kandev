package service

import (
	"context"
	"errors"
	"testing"
)

func httpAuthoritativeRepositoryInput(TaskRepositoryInput) (TaskRepositoryInput, error) {
	return TaskRepositoryInput{
		RemoteURL: "http://forge.internal:3000/team/widgets.git", Provider: "forgejo",
		ProviderHost: "http://forge.internal:3000", ProviderRepoID: "repo-1",
		ProviderOwner: "team", ProviderName: "widgets", DefaultBranch: "main",
		TrustedProviderDescriptor: true,
	}, nil
}

func TestPreflightRepositorySelectionRejectsHTTPUntilOptedIn(t *testing.T) {
	svc, _, _ := createTestService(t)
	svc.SetRepositorySelectionResolver(&repositorySelectionResolverStub{resolve: httpAuthoritativeRepositoryInput})
	inputs := []TaskRepositoryInput{{
		RemoteURL: "http://forge.internal:3000/team/widgets", Provider: "forgejo",
	}}

	err := svc.preflightRepositoryInputs(context.Background(), "ws-1", inputs)
	var selectionErr *RepositorySelectionError
	if !errors.As(err, &selectionErr) || selectionErr.Code != RepositorySelectionErrorInsecureHTTP {
		t.Fatalf("preflight error = %v, want repository_selection_insecure_http", err)
	}

	svc.SetPluginInsecureHTTPPolicy(func(providerID string) bool { return providerID == "forgejo" })
	if err := svc.preflightRepositoryInputs(context.Background(), "ws-1", inputs); err != nil {
		t.Fatalf("opted-in preflight: %v", err)
	}
	if inputs[0].RemoteURL != "http://forge.internal:3000/team/widgets.git" ||
		inputs[0].ProviderHost != "http://forge.internal:3000" {
		t.Fatalf("resolved input = %+v, want the exact HTTP descriptor", inputs[0])
	}
}

func TestValidatePluginRepositoryRemoteURLRejectsHTTPSDowngrade(t *testing.T) {
	svc, _, repo := createTestService(t)
	createRepositorySelectionWorkspace(t, repo)
	ctx := context.Background()
	stored, _, err := svc.FindOrCreateRepository(ctx, &FindOrCreateRepositoryRequest{
		WorkspaceID: "ws-1", Provider: "forgejo", ProviderHost: "https://forge.internal:3000",
		ProviderRepoID: "repo-1", ProviderOwner: "team", ProviderName: "widgets",
		RemoteURL: "https://forge.internal:3000/team/widgets.git", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatalf("FindOrCreateRepository: %v", err)
	}
	svc.SetPluginInsecureHTTPPolicy(func(providerID string) bool { return providerID == "forgejo" })

	_, err = svc.validateRepositoryRemoteURL(ctx, stored, "http://forge.internal:3000/team/widgets.git")
	if err == nil {
		t.Fatalf("HTTPS-to-HTTP repair error = %v, want rejection", err)
	}
	var selectionErr *RepositorySelectionError
	if errors.As(err, &selectionErr) && selectionErr.Code == RepositorySelectionErrorInsecureHTTP {
		t.Fatalf("downgrade returned insecure-HTTP policy code, want generic invalid")
	}
}

func TestValidatePluginRepositoryRemoteURLRequiresOptInForSavedHTTP(t *testing.T) {
	svc, _, repo := createTestService(t)
	createRepositorySelectionWorkspace(t, repo)
	ctx := context.Background()
	stored, _, err := svc.FindOrCreateRepository(ctx, &FindOrCreateRepositoryRequest{
		WorkspaceID: "ws-1", Provider: "forgejo", ProviderHost: "http://forge.internal:3000",
		ProviderRepoID: "repo-1", ProviderOwner: "team", ProviderName: "widgets",
		RemoteURL: "http://forge.internal:3000/team/widgets.git", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatalf("FindOrCreateRepository: %v", err)
	}

	_, err = svc.validateRepositoryRemoteURL(ctx, stored, "http://forge.internal:3000/team/widgets.git")
	var selectionErr *RepositorySelectionError
	if !errors.As(err, &selectionErr) || selectionErr.Code != RepositorySelectionErrorInsecureHTTP {
		t.Fatalf("disabled policy repair error = %v, want repository_selection_insecure_http", err)
	}
}

func TestValidatePluginRepositoryRemoteURLKeepsHTTPSDowngradeGenericWhileDisabled(t *testing.T) {
	svc, _, repo := createTestService(t)
	createRepositorySelectionWorkspace(t, repo)
	ctx := context.Background()
	stored, _, err := svc.FindOrCreateRepository(ctx, &FindOrCreateRepositoryRequest{
		WorkspaceID: "ws-1", Provider: "forgejo", ProviderHost: "https://forge.internal:3000",
		ProviderRepoID: "repo-1", ProviderOwner: "team", ProviderName: "widgets",
		RemoteURL: "https://forge.internal:3000/team/widgets.git", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatalf("FindOrCreateRepository: %v", err)
	}

	_, err = svc.validateRepositoryRemoteURL(ctx, stored, "http://forge.internal:3000/team/widgets.git")
	if !errors.Is(err, ErrInvalidRepositorySettings) {
		t.Fatalf("HTTPS-to-HTTP downgrade error = %v, want ErrInvalidRepositorySettings", err)
	}
	var selectionErr *RepositorySelectionError
	if errors.As(err, &selectionErr) && selectionErr.Code == RepositorySelectionErrorInsecureHTTP {
		t.Fatal("HTTPS-to-HTTP downgrade incorrectly returned repository_selection_insecure_http")
	}
}

func TestValidatePluginRepositoryRemoteURLKeepsHTTPHostMismatchGenericWhileDisabled(t *testing.T) {
	svc, _, repo := createTestService(t)
	createRepositorySelectionWorkspace(t, repo)
	ctx := context.Background()
	stored, _, err := svc.FindOrCreateRepository(ctx, &FindOrCreateRepositoryRequest{
		WorkspaceID: "ws-1", Provider: "forgejo", ProviderHost: "http://forge.internal:3000",
		ProviderRepoID: "repo-1", ProviderOwner: "team", ProviderName: "widgets",
		RemoteURL: "http://forge.internal:3000/team/widgets.git", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatalf("FindOrCreateRepository: %v", err)
	}

	_, err = svc.validateRepositoryRemoteURL(ctx, stored, "http://evil.example/team/widgets.git")
	if !errors.Is(err, ErrInvalidRepositorySettings) {
		t.Fatalf("host-mismatched HTTP repair error = %v, want ErrInvalidRepositorySettings", err)
	}
	var selectionErr *RepositorySelectionError
	if errors.As(err, &selectionErr) && selectionErr.Code == RepositorySelectionErrorInsecureHTTP {
		t.Fatal("host-mismatched HTTP repair incorrectly returned repository_selection_insecure_http")
	}
}
