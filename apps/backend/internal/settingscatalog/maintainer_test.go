package settingscatalog

import "testing"

func TestMaintainerAuthoringAuthorities(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for resource, authority := range map[string]string{
		"workspace": "workspace.configure", "workflow": "workspace.configure", "workflow_step": "workspace.configure",
		"automation": "workspace.configure", "automation_trigger": "workspace.configure",
		"repository": "repository.manage", "repository_script": "repository.manage", "repository_set": "repository.manage",
	} {
		domain, ok := registry.Domain(resource)
		if !ok {
			t.Fatalf("missing resource %s", resource)
		}
		for _, field := range domain.Fields {
			if field.Writable && field.Authority != authority {
				t.Errorf("%s authority = %s, want %s", field.Key, field.Authority, authority)
			}
		}
	}
}
