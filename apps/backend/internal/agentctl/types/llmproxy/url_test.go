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
