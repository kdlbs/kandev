package remotemachines

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

func pairingRouter(env testEnv) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPairingRoutes(router, env.svc)
	return router
}

func TestPairingEndpoints(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	helperDir := t.TempDir()
	writeFakeHelper(t, helperDir, "linux/amd64")
	env.svc.SetHelperCatalog(NewHelperCatalog(fakeHelperSource{dir: helperDir}))
	link, err := createWithEnding(env, "lab-boxes")
	if err != nil {
		t.Fatal(err)
	}
	if helpers := link.Link.Setup.Helpers; len(helpers) != 1 || helpers[0].Platform != "linux/amd64" {
		t.Fatalf("link creation must list helper downloads: %+v", helpers)
	}
	router := pairingRouter(env)

	rec := doJSON(t, router, http.MethodGet, "/m/"+strings.ToUpper(link.Link.Code), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "KANDEV_CODE='"+link.Link.Code+"'") || strings.Contains(rec.Body.String(), link.Secret) {
		t.Fatalf("bootstrap = %d\n%s", rec.Code, rec.Body)
	}
	unknown := doJSON(t, router, http.MethodGet, "/m/zzzzzz", nil)
	if unknown.Code != http.StatusOK || unknown.Body.String() != renderUnavailableBootstrap() {
		t.Fatalf("unknown bootstrap = %d %s", unknown.Code, unknown.Body)
	}

	if rec = doJSON(t, router, http.MethodGet, "/api/v1/remote-machines/helpers/linux-amd64", nil); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "#!/bin/sh") {
		t.Fatalf("helper download = %d", rec.Code)
	}
	if rec = doJSON(t, router, http.MethodGet, "/api/v1/remote-machines/helpers/windows-amd64", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unsupported helper = %d", rec.Code)
	}

	claim, _ := newClaim(t, link)
	rec = doJSON(t, router, http.MethodPost, wire.ClaimPath, claim)
	var resp wire.ClaimResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &resp) != nil || resp.State != StatusPending {
		t.Fatalf("claim = %d %s", rec.Code, rec.Body)
	}
	claim.ClaimID = "00000000-0000-0000-0000-000000000001"
	if rec = doJSON(t, router, http.MethodPost, wire.ClaimPath, claim); rec.Code != http.StatusConflict {
		t.Fatalf("conflicting claim = %d", rec.Code)
	}
	bad, _ := newClaim(t, link)
	bad.Secret = "nope"
	rec = doJSON(t, router, http.MethodPost, wire.ClaimPath, bad)
	if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte(wire.RejectedCode)) {
		t.Fatalf("rejected claim = %d %s", rec.Code, rec.Body)
	}
	for range maxRejectsPerAddress {
		doJSON(t, router, http.MethodPost, wire.ClaimPath, bad)
	}
	if rec = doJSON(t, router, http.MethodPost, wire.ClaimPath, bad); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limited claim = %d", rec.Code)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.1
func TestMalformedClaimsAreRejectedAndCounted(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	router := pairingRouter(env)
	bodies := []string{`{`, `{"code":"` + link.Link.Code + `","extra":1}`, `{} {}`, `[]`}
	for i := range maxRejectsPerAddress {
		req := httptest.NewRequest(http.MethodPost, wire.ClaimPath, strings.NewReader(bodies[i%len(bodies)]))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte(wire.RejectedCode)) {
			t.Fatalf("malformed claim %q = %d %s", bodies[i%len(bodies)], rec.Code, rec.Body)
		}
	}
	claim, _ := newClaim(t, link)
	if rec := doJSON(t, router, http.MethodPost, wire.ClaimPath, claim); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("claim after %d malformed claims = %d, want 429", maxRejectsPerAddress, rec.Code)
	}
}
