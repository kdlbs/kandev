package storeconformance

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/persistence/requiredstores"
	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

func TestStoreCatalogCompleteness(t *testing.T) {
	if err := testconformance.ValidateAdapters(requiredstores.Catalog(), Adapters()); err != nil {
		t.Fatalf("store catalog completeness: %v", err)
	}
}

func TestAdapterIDsMatchExpectedCatalogSet(t *testing.T) {
	want := map[string]struct{}{
		"agent-settings": {}, "analytics": {}, "auth": {}, "auth-hostnames": {}, "automation": {},
		"canvas": {}, "coordinator": {}, "delivery": {}, "editor": {},
		"github": {}, "gitlab": {}, "jira": {}, "linear": {}, "message-queue": {},
		"notification": {}, "office": {}, "office-config-sync": {}, "organization-units": {},
		"organizations": {}, "plugin-command-receipts": {}, "plugin-source-issue-links": {},
		"plugin-instance-state": {}, "plugin-instances": {},
		"plugin-marketplace": {}, "plugin-settings": {}, "plugin-state": {},
		"plugin-user-state": {}, "prompts": {}, "quick-terminal": {}, "runtime-flags": {},
		"ssh-connections": {}, "schema-meta": {}, "secrets": {}, "sentry": {}, "storage": {}, "system-settings": {},
		"task": {}, "task-share": {}, "telemetry-contract": {}, "terminal": {},
		"user": {}, "utility": {}, "workflow": {}, "workflow-sync": {}, "prompt-sync": {},
	}
	seen := make(map[string]struct{})
	for _, adapter := range Adapters() {
		seen[adapter.ID] = struct{}{}
	}
	if len(seen) != len(want) {
		t.Fatalf("adapter set has %d IDs, want exact set of %d", len(seen), len(want))
	}
	for id := range want {
		if _, ok := seen[id]; !ok {
			t.Errorf("adapter set is missing expected ID %q", id)
		}
	}
	for id := range seen {
		if _, ok := want[id]; !ok {
			t.Errorf("adapter set contains unexpected ID %q", id)
		}
	}
}

func TestSchemaInitializerRejectsUnmappedDescriptor(t *testing.T) {
	descriptor := requiredstores.Descriptor{
		ID: "unmapped", OwnerPackage: "test/unmapped", RequiredTables: []string{"unmapped"},
	}
	if err := schemaInitializerFor(descriptor)(testconformance.ScenarioContext{}); err == nil {
		t.Fatal("schemaInitializerFor() error = nil, want unmapped descriptor error")
	}
}

func TestOwnerBehaviorCoverage(t *testing.T) {
	for _, descriptor := range requiredstores.Catalog() {
		behavior, ok := ownerBehaviors[descriptor.ID]
		if !ok {
			t.Errorf("store %q has no owning API behavior", descriptor.ID)
			continue
		}
		if len(behavior.actions) == 0 {
			t.Errorf("store %q has no owning API actions", descriptor.ID)
		}
		for _, action := range behavior.actions {
			if action.create == nil || action.read == nil || action.update == nil || action.delete == nil {
				t.Errorf("store %q action %q is incomplete", descriptor.ID, action.name)
			}
		}
	}
}

func TestStoreConformance(t *testing.T) {
	testconformance.RunHarnessSelfTest(t, testconformance.RunOptions{})
	testconformance.Run(t, requiredstores.Catalog(), Adapters(), testconformance.RunOptions{})
}
