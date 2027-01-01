package mcpconfig

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestResolverComposesSelectionsAndAccumulatesOrigins(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	first, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "github", DisplayName: "GitHub",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP,
		Configuration: MCPServerConfiguration{URL: "https://github.example.test/mcp"},
	})
	if err != nil {
		t.Fatalf("create first definition: %v", err)
	}
	second, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "linear", DisplayName: "Linear",
		ExecutionMode: ExecutionModeExistingExecutable, Transport: ServerTypeStdio,
		Configuration: MCPServerConfiguration{Command: "linear-mcp"},
	})
	if err != nil {
		t.Fatalf("create second definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selections := NewSelectionService(selectionRepo, catalogRepo)
	if err := selections.Replace(context.Background(), SelectionScopeRepository, "workspace-1", "repo-1", []string{first.ID}); err != nil {
		t.Fatalf("repository selection: %v", err)
	}
	if err := selections.Replace(context.Background(), SelectionScopeProfile, "workspace-1", "profile-1", []string{first.ID, second.ID}); err != nil {
		t.Fatalf("profile selection: %v", err)
	}
	if err := selections.Replace(context.Background(), SelectionScopeTaskSession, "workspace-1", "session-1", []string{second.ID}); err != nil {
		t.Fatalf("session selection: %v", err)
	}

	resolver := NewResolver(catalogRepo, selectionRepo)
	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", RepositoryIDs: []string{"repo-1"},
		ProfileID: "profile-1", SessionID: "session-1",
	}, Policy{AllowHTTP: true, AllowStdio: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(result.Servers) != 2 || result.Servers[0].Name != "github" || result.Servers[1].Name != "linear" {
		t.Fatalf("resolved servers = %#v", result.Servers)
	}
	if len(result.Servers[0].Origins) != 2 || len(result.Servers[1].Origins) != 2 {
		t.Fatalf("origins = %#v", result.Servers)
	}
	if result.Servers[0].DefinitionID != first.ID || result.Servers[0].DefinitionRevision != first.Revision {
		t.Fatalf("first identity = %#v", result.Servers[0])
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var safe struct {
		Setup struct {
			Version int `json:"version"`
			Servers []struct {
				ID   string `json:"definition_id"`
				Name string `json:"display_name"`
			} `json:"servers"`
		} `json:"setup"`
	}
	if err := json.Unmarshal(encoded, &safe); err != nil {
		t.Fatal(err)
	}
	if safe.Setup.Version != 1 || len(safe.Setup.Servers) != 2 || safe.Setup.Servers[0].ID == "" || safe.Setup.Servers[0].Name == "" {
		t.Fatalf("missing safe setup descriptors: %s", encoded)
	}
}

func TestResolverFiltersDisabledAndReportsPolicyDecisions(t *testing.T) {
	catalog := newCatalogRepositoryFake()
	selections := newSelectionRepositoryFake()
	key := selections.key(SelectionScopeProfile, "workspace-1", "profile-1")
	for _, name := range []string{"disabled", "allowed", "transport-tools", "docs", "missing-url", "allow-invalid", "unknown"} {
		def := &MCPServerDefinition{
			ID: name, WorkspaceID: "workspace-1", RuntimeName: name, NormalizedRuntimeName: name,
			Enabled: name != "disabled", ExecutionMode: ExecutionModeExistingExecutable,
			Transport: ServerTypeStdio, Configuration: MCPServerConfiguration{Command: "tools"},
		}
		switch name {
		case "docs":
			def.ExecutionMode, def.Transport = ExecutionModeRemote, ServerTypeSSE
			def.Configuration = MCPServerConfiguration{URL: "https://private.invalid", Headers: map[string]string{"X-Test": "secret"}}
		case "missing-url":
			def.ExecutionMode, def.Transport = ExecutionModeRemote, ServerTypeSSE
			def.Configuration = MCPServerConfiguration{}
		case "unknown":
			def.Transport = "unknown"
		case "allow-invalid":
			def.Configuration.Command = ""
		}
		catalog.definitions[name] = def
		selections.values[key] = append(selections.values[key], name)
	}
	result, err := NewResolver(catalog, selections).Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowStdio: true, DenylistServers: []string{"transport-tools", "disabled"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Servers) != 1 || result.Servers[0].Name != "allowed" {
		t.Fatal("only the allowed server should reach the agent")
	}
	want := map[string]string{
		"disabled":        "definition_disabled",
		"transport-tools": "executor_server_policy",
		"docs":            "executor_transport_policy",
		"missing-url":     "invalid_transport",
		"allow-invalid":   "invalid_transport",
		"unknown":         "invalid_transport",
	}
	for _, decision := range result.Decisions {
		if decision.ReasonCode != want[decision.RuntimeName] {
			t.Errorf("%s: got %q, want %q", decision.RuntimeName, decision.ReasonCode, want[decision.RuntimeName])
		}
		delete(want, decision.RuntimeName)
	}
	if len(want) != 0 {
		t.Errorf("missing decisions: %v", want)
	}
}

func TestResolverRejectsEffectiveRuntimeNameCollision(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	first, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "first", DisplayName: "First",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP,
		Configuration: MCPServerConfiguration{URL: "https://one.example.test"},
	})
	if err != nil {
		t.Fatalf("create first definition: %v", err)
	}
	second := cloneDefinition(first)
	second.ID = "second"
	second.RuntimeName = "second"
	second.NormalizedRuntimeName = "first"
	catalogRepo.definitions[second.ID] = second
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{first.ID, second.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	_, err = resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowHTTP: true})
	if !errors.Is(err, ErrMCPEffectiveNameCollision) {
		t.Fatalf("Resolve error = %v, want name collision", err)
	}
}

func TestResolverKeepsSecretValuesOutOfDecisionsAndUsesDeliveryOnly(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "private", DisplayName: "Private",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP,
		Configuration:  MCPServerConfiguration{URL: "https://private.example.test"},
		SecretBindings: []MCPSecretBinding{{InputName: "Authorization", SecretID: "secret-1"}},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	resolver.SetSecretResolver(func(context.Context, MCPSecretRequest) (string, error) {
		return "Bearer top-secret", nil
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowHTTP: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if result.Servers[0].Headers["Authorization"] != "Bearer top-secret" {
		t.Fatalf("delivery headers = %#v", result.Servers[0].Headers)
	}
	if len(result.Servers[0].Origins) != 1 || result.Servers[0].Origins[0].OwnerID != "profile-1" {
		t.Fatalf("origins = %#v", result.Servers[0].Origins)
	}
}

func TestResolverExpandsSecretBindingPlaceholdersInHeaders(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "atlassian", DisplayName: "Atlassian",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeStreamableHTTP,
		Configuration: MCPServerConfiguration{
			URL: "https://mcp.example.test/v2/mcp",
			Headers: map[string]string{
				"Authorization": "Bearer ${ACCESS_TOKEN}",
				"X-Combined":    "${ACCESS_TOKEN}:${OTHER_TOKEN}",
				"X-Undeclared":  "${NOT_BOUND}",
			},
		},
		SecretBindings: []MCPSecretBinding{
			{InputName: "ACCESS_TOKEN", SecretID: "secret-1"},
			{InputName: "OTHER_TOKEN", SecretID: "secret-2"},
		},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	resolver.SetSecretResolver(func(_ context.Context, request MCPSecretRequest) (string, error) {
		switch request.InputName {
		case "ACCESS_TOKEN":
			return "header-secret-${OTHER_TOKEN}", nil
		default:
			return "other-secret", nil
		}
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowStreamableHTTP: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	headers := result.Servers[0].Headers
	if headers["Authorization"] != "Bearer header-secret-${OTHER_TOKEN}" {
		t.Fatalf("Authorization = %q, want single-pass expansion", headers["Authorization"])
	}
	if headers["X-Combined"] != "header-secret-${OTHER_TOKEN}:other-secret" {
		t.Fatalf("X-Combined = %q", headers["X-Combined"])
	}
	if headers["X-Undeclared"] != "${NOT_BOUND}" {
		t.Fatalf("X-Undeclared = %q, want unresolved placeholder preserved", headers["X-Undeclared"])
	}
	for _, key := range []string{"ACCESS_TOKEN", "OTHER_TOKEN"} {
		if _, exists := headers[key]; exists {
			t.Fatalf("referenced binding %q must not be injected as a separate header: %#v", key, headers)
		}
	}
}

func TestResolverExpandsPlaceholderAfterUnclosedOrNestedPrefix(t *testing.T) {
	expanded, referenced := expandSecretPlaceholders(
		"${literal ${ACCESS_TOKEN} and ${${OTHER_TOKEN}}",
		map[string]string{
			"ACCESS_TOKEN": "token-a",
			"OTHER_TOKEN":  "token-b",
		},
	)
	want := "${literal token-a and ${token-b}"
	if expanded != want {
		t.Fatalf("expanded = %q, want %q", expanded, want)
	}
	if !referenced["ACCESS_TOKEN"] || !referenced["OTHER_TOKEN"] {
		t.Fatalf("referenced = %#v, want both ACCESS_TOKEN and OTHER_TOKEN", referenced)
	}
}

func TestResolverExpandsSecretBindingPlaceholdersInStdioEnv(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "tools", DisplayName: "Tools",
		ExecutionMode: ExecutionModeExistingExecutable, Transport: ServerTypeStdio,
		Configuration: MCPServerConfiguration{
			Command: "tools-mcp",
			Env: map[string]string{
				"API_AUTH": "Bearer ${API_TOKEN}",
				"PLAIN":    "value",
			},
		},
		SecretBindings: []MCPSecretBinding{{InputName: "API_TOKEN", SecretID: "secret-1"}},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	resolver.SetSecretResolver(func(context.Context, MCPSecretRequest) (string, error) {
		return "env-secret", nil
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowStdio: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	env := result.Servers[0].Env
	if env["API_AUTH"] != "Bearer env-secret" || env["PLAIN"] != "value" {
		t.Fatalf("env = %#v", env)
	}
	if _, exists := env["API_TOKEN"]; exists {
		t.Fatalf("referenced binding must not be injected as a separate env var: %#v", env)
	}
}

func TestResolverLeavesPolicyInjectedEnvPlaceholdersLiteral(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "tools", DisplayName: "Tools",
		ExecutionMode: ExecutionModeExistingExecutable, Transport: ServerTypeStdio,
		Configuration: MCPServerConfiguration{
			Command: "tools-mcp",
			Env:     map[string]string{"DEF_AUTH": "Bearer ${API_TOKEN}"},
		},
		SecretBindings: []MCPSecretBinding{
			{InputName: "API_TOKEN", SecretID: "secret-1"},
			{InputName: "EXTRA_TOKEN", SecretID: "secret-2"},
		},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	resolver.SetSecretResolver(func(_ context.Context, request MCPSecretRequest) (string, error) {
		switch request.InputName {
		case "API_TOKEN":
			return "api-secret", nil
		default:
			return "extra-secret", nil
		}
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowStdio: true, EnvInjection: map[string]string{
		"POLICY_AUTH":  "Bearer ${EXTRA_TOKEN}",
		"POLICY_PLAIN": "policy-value",
	}})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	env := result.Servers[0].Env
	if env["DEF_AUTH"] != "Bearer api-secret" {
		t.Fatalf("DEF_AUTH = %q, want definition placeholder expanded", env["DEF_AUTH"])
	}
	if env["POLICY_AUTH"] != "Bearer ${EXTRA_TOKEN}" || env["POLICY_PLAIN"] != "policy-value" {
		t.Fatalf("policy env = %#v, want literal policy values", env)
	}
	if env["EXTRA_TOKEN"] != "extra-secret" {
		t.Fatalf("policy-referenced binding EXTRA_TOKEN = %q, want standalone delivery", env["EXTRA_TOKEN"])
	}
	if _, exists := env["API_TOKEN"]; exists {
		t.Fatalf("definition-referenced binding API_TOKEN must not be injected separately: %#v", env)
	}
}

func TestResolverDoesNotDuplicateTypedSelectionDuringLegacyFallback(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "github", DisplayName: "GitHub",
		ExecutionMode: ExecutionModeExistingExecutable, Transport: ServerTypeStdio,
		Configuration: MCPServerConfiguration{Command: "github-mcp"},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	resolver.SetLegacyProvider(&legacyConfigReaderFake{config: &ProfileConfig{
		Enabled: true, Servers: map[string]ServerDef{
			"GitHub": {Type: ServerTypeStdio, Command: "legacy-github"},
		},
	}}, nil)

	result, err := resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowStdio: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(result.Servers) != 1 || result.Servers[0].DefinitionID != definition.ID {
		t.Fatalf("resolved servers = %#v", result.Servers)
	}
}

func TestResolverRejectsInternalCopilotGrantSecretReferences(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	definition, err := catalog.Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "private", DisplayName: "Private",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP,
		Configuration:  MCPServerConfiguration{URL: "https://private.example.test"},
		SecretBindings: []MCPSecretBinding{{InputName: "Authorization", SecretID: "github:copilot:grant:" + "abc"}},
	})
	if err != nil {
		t.Fatalf("create definition: %v", err)
	}
	selectionRepo := newSelectionRepositoryFake()
	selectionRepo.values[selectionRepo.key(SelectionScopeProfile, "workspace-1", "profile-1")] = []string{definition.ID}
	resolver := NewResolver(catalogRepo, selectionRepo)
	called := false
	resolver.SetSecretResolver(func(context.Context, MCPSecretRequest) (string, error) {
		called = true
		return "leaked", nil
	})
	_, err = resolver.Resolve(context.Background(), ResolutionContext{
		WorkspaceID: "workspace-1", ProfileID: "profile-1",
	}, Policy{AllowHTTP: true})
	if !errors.Is(err, ErrMCPSecretResolution) {
		t.Fatalf("Resolve error = %v, want secret resolution rejection", err)
	}
	if called {
		t.Fatal("internal Copilot grant reference reached the MCP secret resolver")
	}
}
