package plugins

import (
	"testing"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

func TestManifestCapabilityDigestBindsSubscriptionSources(t *testing.T) {
	legacy := manifest.Manifest{
		Capabilities: manifest.Capabilities{APIWrite: []string{"agent_subscription_sources"}},
	}
	capabilities, err := ManifestCapabilityIDs(legacy)
	if err != nil {
		t.Fatalf("ManifestCapabilityIDs: %v", err)
	}
	if got, want := ManifestCapabilityDigest(legacy), CanonicalApprovalDigest(capabilities...); got != want {
		t.Fatalf("manifest without sources changed legacy digest: got %q want %q", got, want)
	}

	first := subscriptionSourceDigestManifest([]manifest.SubscriptionSource{
		digestTestSource("build", []string{"completed", "failed"}, "string"),
		digestTestSource("deploy", []string{"succeeded"}, "string"),
	})
	firstDigest := ManifestCapabilityDigest(first)
	if firstDigest == ManifestCapabilityDigest(legacy) {
		t.Fatal("declaring subscription sources did not change the approval digest")
	}

	reordered := subscriptionSourceDigestManifest([]manifest.SubscriptionSource{
		digestTestSource("deploy", []string{"succeeded"}, "string"),
		digestTestSource("build", []string{"failed", "completed"}, "string"),
	})
	if got := ManifestCapabilityDigest(reordered); got != firstDigest {
		t.Fatalf("reordering declarations changed digest: got %q want %q", got, firstDigest)
	}

	changedSource := first.Clone()
	changedSource.SubscriptionSources[0].Label = "Build run"
	assertSubscriptionDigestChanged(t, firstDigest, changedSource, "source")

	changedEvent := first.Clone()
	changedEvent.SubscriptionSources[0].Events = append(changedEvent.SubscriptionSources[0].Events,
		manifest.SubscriptionSourceEvent{Name: "queued", Label: "Queued"})
	assertSubscriptionDigestChanged(t, firstDigest, changedEvent, "event")

	changedSchema := first.Clone()
	changedSchema.SubscriptionSources[0].RefSchema["properties"].(map[string]any)["target"].(map[string]any)["type"] = "boolean"
	assertSubscriptionDigestChanged(t, firstDigest, changedSchema, "ref schema")
}

func assertSubscriptionDigestChanged(t *testing.T, original string, changed manifest.Manifest, field string) {
	t.Helper()
	if got := ManifestCapabilityDigest(changed); got == original {
		t.Errorf("changing %s did not change the approval digest", field)
	}
}

func subscriptionSourceDigestManifest(sources []manifest.SubscriptionSource) manifest.Manifest {
	return manifest.Manifest{
		Capabilities:        manifest.Capabilities{APIWrite: []string{"agent_subscription_sources"}},
		SubscriptionSources: sources,
	}
}

func digestTestSource(key string, events []string, fieldType string) manifest.SubscriptionSource {
	sourceEvents := make([]manifest.SubscriptionSourceEvent, 0, len(events))
	for _, name := range events {
		sourceEvents = append(sourceEvents, manifest.SubscriptionSourceEvent{Name: name, Label: name})
	}
	return manifest.SubscriptionSource{
		Key: key, Label: key, Description: key + " targets",
		Events: sourceEvents, RefSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target": map[string]any{"type": fieldType},
			},
		},
	}
}
