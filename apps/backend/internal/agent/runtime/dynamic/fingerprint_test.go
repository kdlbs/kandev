package dynamic

import "testing"

func TestCredentialBindingFingerprintOmitsEmptyModelProvider(t *testing.T) {
	resolver := NewCredentialBindingResolver([]byte("installation-secret"))
	descriptor := CredentialBindingDescriptor{
		Version:              1,
		AgentFamilyID:        "omp-acp",
		AuthenticationMethod: "profile_secret",
		CredentialSourceKind: "profile_secret",
		CredentialLocator:    "secret-1,secret-2",
		ExecutorNamespace:    "local",
		AuthorizationScope:   "agent_runtime",
		WorkspaceScope:       "workspace-1",
	}
	// Expected HMAC over the pre-change JSON shape: model_provider must not
	// appear in the payload while it is empty.
	const legacyFingerprint = "5cf9d067bb1c6599885e162341c26635b26989988b63860adf78b244c5ea1558"
	if got := resolver.Fingerprint(descriptor); got != legacyFingerprint {
		t.Fatalf("empty model provider fingerprint = %q, want the unchanged legacy key %q", got, legacyFingerprint)
	}

	anthropic := descriptor
	anthropic.ModelProvider = "anthropic"
	first := resolver.Fingerprint(anthropic)
	if first == "" || first == legacyFingerprint {
		t.Fatalf("provider-qualified fingerprint = %q, want a new key", first)
	}
	anthropic.ModelProvider = "  Anthropic  "
	if got := resolver.Fingerprint(anthropic); got != first {
		t.Fatalf("case and whitespace changed the provider fingerprint: %q != %q", got, first)
	}
	litellm := descriptor
	litellm.ModelProvider = "litellm"
	if got := resolver.Fingerprint(litellm); got == first {
		t.Fatal("different model providers shared a fingerprint")
	}
}
