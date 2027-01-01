package settingscatalog

import "testing"

func TestDefaultRegistryContainsEveryRequiredResourceType(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"agent_profile", "agent_profile_mcp", "agent", "user_settings", "workflow", "workflow_step",
		"workspace", "repository", "repository_script", "repository_set", "executor", "executor_profile",
		"environment", "task", "prompt", "utility_agent", "editor", "notification_provider",
		"issue_integration", "code_host_integration", "automation", "automation_trigger", "runtime_flag",
		"storage_maintenance",
	}
	for _, resourceType := range want {
		if _, ok := registry.Domain(resourceType); !ok {
			t.Errorf("resource type %q is missing", resourceType)
		}
	}
}

func TestDefaultProfileFieldsAreWritableAndBound(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	domain, ok := registry.Domain("agent_profile")
	if !ok {
		t.Fatal("agent_profile descriptor missing")
	}
	if len(domain.Fields) < 14 {
		t.Fatalf("profile field count = %d, want complete profile contract", len(domain.Fields))
	}
	cursorMCPAuthFound := false
	for _, field := range domain.Fields {
		if !field.Writable || field.Validator == "" || field.Authority == "" {
			t.Errorf("profile field %q is not bound for writes: %#v", field.Key, field)
		}
		if field.Key == "agent_profile.cursor_mcp_auth_enabled" {
			cursorMCPAuthFound = true
			if field.DefaultBehavior != "true for new profiles" {
				t.Errorf("Cursor MCP auth default behavior = %q, want true for new profiles", field.DefaultBehavior)
			}
		}
	}
	if !cursorMCPAuthFound {
		t.Error("Cursor MCP auth preference field is missing")
	}
}

func TestJiraDefaultViewPreferenceIsCallerOwnedString(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	domain, ok := registry.Domain("user_settings")
	if !ok {
		t.Fatal("user_settings descriptor missing")
	}
	for _, field := range domain.Fields {
		if field.Key != "user_settings.jira_default_view_id" {
			continue
		}
		if field.JSONType != "string" || field.FieldPath != "jira_default_view_id" || field.Authority != "user.self" || field.Owner != "user-settings" {
			t.Fatalf("Jira default view descriptor = %+v, want caller-owned string preference", field)
		}
		return
	}
	t.Fatal("Jira default view preference is missing from user settings catalog")
}

func TestWritableDomainsExposeConcreteOperationAuthorities(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range registry.Domains() {
		writable := false
		for _, field := range domain.Fields {
			writable = writable || field.Writable
		}
		if !writable {
			continue
		}
		for _, operation := range domain.Operations {
			if operation.Name == "update" && (operation.Authority == "" || operation.Authority == "domain.owner") {
				t.Errorf("%s update authority = %q, want concrete field authority", domain.ResourceType, operation.Authority)
			}
		}
	}
}

func TestCatalogOperationsNeverUsePlaceholderAuthorities(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range registry.Domains() {
		for _, operation := range domain.Operations {
			if operation.Authority == "domain.owner" {
				t.Fatalf("%s operation %q uses placeholder authority", domain.ResourceType, operation.Name)
			}
		}
	}
}

func TestWorkflowCompletionConditionsAreOutsideTheSettingsCatalogWriteAllowlist(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	domain, ok := registry.Domain("workflow_step")
	if !ok {
		t.Fatal("workflow_step descriptor missing")
	}
	for _, field := range domain.Fields {
		if field.Key != "workflow_step.completion_conditions" {
			continue
		}
		if field.Writable || field.Support != SupportException || field.Recovery == "" {
			t.Fatalf("completion_conditions descriptor = %+v, want a non-writable exception with recovery guidance", field)
		}
		return
	}
	t.Fatal("completion_conditions must be explicitly outside the settings catalog write allowlist")
}

func TestWorkflowEarlyStopIsWritableFromConfigurationTools(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	domain, ok := registry.Domain("workflow_step")
	if !ok {
		t.Fatal("workflow_step descriptor missing")
	}
	for _, field := range domain.Fields {
		if field.Key != "workflow_step.early_stop" {
			continue
		}
		if !field.Writable || field.Support != SupportSupported || field.JSONType != "object" || !field.Nullable {
			t.Fatalf("early_stop descriptor = %+v, want writable nullable supported object", field)
		}
		return
	}
	t.Fatal("early_stop must be writable through configuration tools")
}
