package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/ownershipproof"
	"github.com/kandev/kandev/internal/common/processidentity"
)

// provingServer answers challenges with a proof for held and counts the
// requests that carry a credential.
func provingServer(t *testing.T, held string, authorized *atomic.Int32) *ProvenControlClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if credential := r.Header.Get("Authorization"); credential != "" {
			authorized.Add(1)
			if credential != "Bearer secret" {
				t.Errorf("%s carried %q", r.URL.Path, credential)
			}
		}
		switch r.URL.Path {
		case "/identity":
			_ = json.NewEncoder(w).Encode(IdentityInfo{ServerIdentity: "server-a"})
		case "/ownership/prove":
			var req struct {
				Challenge string `json:"challenge"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string][]string{
				"proofs": {ownershipproof.Derive(held, req.Challenge, "home")},
			})
		case "/api/v1/ownership/details":
			_ = json.NewEncoder(w).Encode(ServerDetails{})
		}
	}))
	t.Cleanup(server.Close)
	host, port := splitTestServer(t, server)
	return NewProvenControlClient(host, port, logger.Default(), "secret", "home")
}

func TestProvenControlClientWithholdsCredentialFromUnprovenPeer(t *testing.T) {
	var authorized atomic.Int32
	client := provingServer(t, "guessed", &authorized)

	observation := AssessAdoptedRuntime(context.Background(), client, "server-a", processidentity.Identity{}, nil)
	if observation.Evidence != RuntimeEvidenceForeignOwner {
		t.Fatalf("evidence = %q, want foreign owner", observation.Evidence)
	}
	if err := client.ClaimOwnership(context.Background()); !errors.Is(err, ErrOwnershipUnproven) {
		t.Fatalf("ClaimOwnership() = %v, want unproven", err)
	}
	if got := authorized.Load(); got != 0 {
		t.Fatalf("%d requests carried the credential", got)
	}
}

func TestProvenControlClientCallsProvenServer(t *testing.T) {
	var authorized atomic.Int32
	client := provingServer(t, "secret", &authorized)

	if _, err := client.GetServerDetails(context.Background()); err != nil {
		t.Fatalf("GetServerDetails() = %v", err)
	}
	if err := client.ClaimOwnership(context.Background()); err != nil {
		t.Fatalf("ClaimOwnership() = %v", err)
	}
	if got := authorized.Load(); got != 2 {
		t.Fatalf("authenticated requests = %d, want details and claim", got)
	}
}
