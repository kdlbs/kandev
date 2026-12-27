package mcpconfig

import (
	"context"
	"errors"
	"testing"
)

func sharedMCPCatalogInput() CreateDefinitionInput {
	return CreateDefinitionInput{WorkspaceID: "workspace-1", RuntimeName: "tools", DisplayName: "Tools", ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP, Configuration: MCPServerConfiguration{URL: "https://mcp.example.test"}}
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.1
func TestCatalogRejectsAmbiguousSecretDestinations(t *testing.T) {
	for _, test := range []struct {
		name     string
		bindings []MCPSecretBinding
		headers  map[string]string
	}{
		{name: "header casing", bindings: []MCPSecretBinding{{InputName: "Authorization", SecretID: "one"}, {InputName: "authorization", SecretID: "two"}}},
		{name: "literal and secret", bindings: []MCPSecretBinding{{InputName: "Authorization", SecretID: "one"}}, headers: map[string]string{"authorization": "literal"}},
		{name: "invalid header", bindings: []MCPSecretBinding{{InputName: "Bad Header", SecretID: "one"}}},
		{name: "duplicate literal headers", headers: map[string]string{"Authorization": "one", "authorization": "two"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newCatalogRepositoryFake()
			service := NewCatalogService(repo)
			input := sharedMCPCatalogInput()
			input.SecretBindings = test.bindings
			input.Configuration.Headers = test.headers
			_, err := service.Create(context.Background(), input)
			if !errors.Is(err, ErrMCPInvalidDefinition) {
				t.Fatalf("Create error = %v, want invalid definition", err)
			}
			if repo.created != 0 {
				t.Fatal("invalid definition was persisted")
			}
		})
	}
}

// @covers AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.1
func TestCatalogManagementDenialPreservesDefinition(t *testing.T) {
	repo := newCatalogRepositoryFake()
	service := NewCatalogService(repo)
	ctx := context.Background()
	definition, err := service.Create(ctx, sharedMCPCatalogInput())
	if err != nil {
		t.Fatal(err)
	}
	service.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	service.SetManagementAuthorizer(func(context.Context, string) error { return errors.New("private auth detail") })
	if _, err = service.Get(ctx, definition.WorkspaceID, definition.ID); err != nil {
		t.Fatal(err)
	}
	nextURL := MCPServerConfiguration{URL: "https://other.example.test"}
	_, err = service.Update(ctx, UpdateDefinitionInput{WorkspaceID: definition.WorkspaceID, ID: definition.ID, ExpectedRevision: 1, Configuration: &nextURL})
	if !errors.Is(err, ErrMCPManagementAccess) || err.Error() != ErrMCPManagementAccess.Error() {
		t.Fatalf("Update error = %v", err)
	}
	input := sharedMCPCatalogInput()
	input.RuntimeName = "other"
	if _, err = service.Create(ctx, input); !errors.Is(err, ErrMCPManagementAccess) {
		t.Fatalf("Create error = %v", err)
	}
	if err = service.Delete(ctx, definition.WorkspaceID, definition.ID, 1, true); !errors.Is(err, ErrMCPManagementAccess) {
		t.Fatalf("Delete error = %v", err)
	}
	stored, err := service.Get(ctx, definition.WorkspaceID, definition.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Revision != 1 || stored.Configuration.URL != definition.Configuration.URL || repo.created != 1 || repo.updated != 0 || repo.deleted != 0 {
		t.Fatalf("denied operation changed catalog: %#v", stored)
	}
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.1
func TestCatalogValidatesOnlyChangedSecretReferences(t *testing.T) {
	repo := newCatalogRepositoryFake()
	service := NewCatalogService(repo)
	ctx := context.Background()
	service.SetSecretBindingValidator(func(_ context.Context, workspaceID, secretID string) error {
		if workspaceID == "workspace-1" && secretID == "visible" {
			return nil
		}
		return errors.New("private metadata detail")
	})
	input := sharedMCPCatalogInput()
	input.SecretBindings = []MCPSecretBinding{{InputName: "Authorization", SecretID: "hidden"}}
	if _, err := service.Create(ctx, input); !errors.Is(err, ErrMCPInvalidDefinition) {
		t.Fatalf("hidden Create error = %v", err)
	}
	input.SecretBindings[0].SecretID = "visible"
	definition, err := service.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	service.SetSecretBindingValidator(func(context.Context, string, string) error { return errors.New("now unavailable") })
	description := "safe edit"
	updated, err := service.Update(ctx, UpdateDefinitionInput{WorkspaceID: definition.WorkspaceID, ID: definition.ID, ExpectedRevision: 1, Description: &description})
	if err != nil {
		t.Fatalf("unchanged unavailable binding: %v", err)
	}
	changedURL := MCPServerConfiguration{URL: "https://different.example.test"}
	if _, err = service.Update(ctx, UpdateDefinitionInput{WorkspaceID: definition.WorkspaceID, ID: definition.ID, ExpectedRevision: 2, Configuration: &changedURL}); !errors.Is(err, ErrMCPInvalidDefinition) {
		t.Fatalf("changed delivery destination error = %v", err)
	}
	changedHeaders := MCPServerConfiguration{URL: definition.Configuration.URL, Headers: map[string]string{"X-Redirect": "Bearer ${Authorization}"}}
	if _, err = service.Update(ctx, UpdateDefinitionInput{WorkspaceID: definition.WorkspaceID, ID: definition.ID, ExpectedRevision: 2, Configuration: &changedHeaders}); !errors.Is(err, ErrMCPInvalidDefinition) {
		t.Fatalf("changed remote headers error = %v", err)
	}
	stored, err := service.Get(ctx, definition.WorkspaceID, definition.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Revision != 2 || stored.Configuration.URL != definition.Configuration.URL {
		t.Fatalf("denied destination change modified definition: %#v", stored)
	}
	changed := []MCPSecretBinding{{InputName: "X-Token", SecretID: "visible"}}
	if _, err = service.Update(ctx, UpdateDefinitionInput{WorkspaceID: definition.WorkspaceID, ID: definition.ID, ExpectedRevision: 2, SecretBindings: &changed}); !errors.Is(err, ErrMCPInvalidDefinition) {
		t.Fatalf("changed unavailable binding error = %v", err)
	}
	empty := []MCPSecretBinding{}
	if _, err = service.Update(ctx, UpdateDefinitionInput{WorkspaceID: updated.WorkspaceID, ID: updated.ID, ExpectedRevision: 2, SecretBindings: &empty}); err != nil {
		t.Fatalf("remove unavailable binding: %v", err)
	}
}

func TestCatalogTrustedLegacyImportRetainsExistingAccess(t *testing.T) {
	service := NewCatalogService(newCatalogRepositoryFake())
	service.SetManagementAuthorizer(func(context.Context, string) error { return errors.New("management denied") })
	service.SetSecretBindingValidator(func(context.Context, string, string) error { return errors.New("metadata unavailable") })
	input := sharedMCPCatalogInput()
	input.SecretBindings = []MCPSecretBinding{{InputName: "Authorization", SecretID: "legacy-secret"}}
	definition, err := service.createDefinition(context.Background(), input, true)
	if err != nil || definition == nil {
		t.Fatalf("trusted import = %#v, %v", definition, err)
	}
	service.SetWorkspaceAuthorizer(func(context.Context, string) error { return errors.New("workspace unavailable") })
	if _, err = service.createDefinition(context.Background(), input, true); !errors.Is(err, ErrMCPWorkspaceAccess) {
		t.Fatalf("trusted import workspace check = %v", err)
	}
}

func TestCatalogLocalSecretDestinationsRemainCaseSensitive(t *testing.T) {
	service := NewCatalogService(newCatalogRepositoryFake())
	input := sharedMCPCatalogInput()
	input.ExecutionMode = ExecutionModeExistingExecutable
	input.Transport = ServerTypeStdio
	input.Configuration = MCPServerConfiguration{Command: "tools", Env: map[string]string{"token": "literal"}}
	input.SecretBindings = []MCPSecretBinding{{InputName: "TOKEN", SecretID: "secret"}}
	if _, err := service.Create(context.Background(), input); err != nil {
		t.Fatalf("separate env destinations: %v", err)
	}
}
