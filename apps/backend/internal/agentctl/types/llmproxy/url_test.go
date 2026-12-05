package llmproxy

import (
	"net/url"
	"testing"
)

func TestJoinUpstreamURLKeepsGatewayBasePath(t *testing.T) {
	base, _ := url.Parse("https://gateway.example/api/v1/")
	for _, tc := range []struct {
		suffix string
		want   string
	}{
		{"", "/api/v1/"},
		{"/", "/api/v1/"},
		{"/models", "/api/v1/models"},
	} {
		joined, err := JoinUpstreamURL(base, tc.suffix)
		if err != nil {
			t.Fatalf("suffix %q: %v", tc.suffix, err)
		}
		if joined.Path != tc.want {
			t.Fatalf("suffix %q path = %q, want %q", tc.suffix, joined.Path, tc.want)
		}
	}
}

func TestValidateEncodedPath(t *testing.T) {
	for _, path := range []string{"/openai/models%2Ffoo", "/openai/models%5cfoo"} {
		if err := ValidateEncodedPath(path); err == nil {
			t.Fatalf("encoded separator %q was accepted", path)
		}
	}
	for _, path := range []string{"/openai/models", "/openai/100%25"} {
		if err := ValidateEncodedPath(path); err != nil {
			t.Fatalf("ordinary path %q rejected: %v", path, err)
		}
	}
}

func TestRejectCredentialQuery(t *testing.T) {
	for _, query := range []string{"api_key=x", "token=x", "api-version=1&x-goog-api-key=x"} {
		if err := RejectCredentialQuery(query); err == nil {
			t.Fatalf("query %q was accepted", query)
		}
	}
	if err := RejectCredentialQuery("api-version=1&alt=sse"); err != nil {
		t.Fatalf("ordinary query rejected: %v", err)
	}
}

func TestBindingRejectsUnparsablePinnedAddress(t *testing.T) {
	route := Route{
		ID: "/openai", Provider: ProviderOpenAI, AuthKind: AuthBearer,
		UpstreamURL: "https://api.openai.com", PinnedAddresses: []string{"not-an-ip"},
	}
	binding := Binding{
		Mode: ModeA1Static, Owner: Owner{SessionID: "s", ExecutionID: "e", HarnessGeneration: 1}, Generation: 1,
		Routes: []Route{route},
		Credentials: []RouteCredential{{
			Route: route, Credential: Credential{Value: "token"},
		}},
	}
	if err := binding.Validate(); err == nil {
		t.Fatal("binding accepted an unparsable pinned address")
	}
	binding.Routes[0].PinnedAddresses = []string{"10.0.0.1", "2001:db8::1"}
	binding.Credentials[0].Route = binding.Routes[0]
	if err := binding.Validate(); err != nil {
		t.Fatalf("valid pinned addresses rejected: %v", err)
	}
}

func TestBindingRequiresExpiryForModeA1(t *testing.T) {
	route := Route{ID: "/openai", Provider: ProviderOpenAI, AuthKind: AuthBearer, UpstreamURL: "https://api.openai.com"}
	binding := Binding{
		Mode: ModeA1, Owner: Owner{SessionID: "s", ExecutionID: "e", HarnessGeneration: 1}, Generation: 1,
		Routes: []Route{route},
		Credentials: []RouteCredential{{
			Route: route, Credential: Credential{Value: "token"},
		}},
	}
	if err := binding.Validate(); err == nil {
		t.Fatal("mode a1 accepted a credential without expiry")
	}
	binding.Mode = ModeA1Static
	if err := binding.Validate(); err != nil {
		t.Fatalf("a1-static rejected without expiry: %v", err)
	}
}
