package plugins

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

func authAssertionHeader() string {
	return `{"provider":"oidc:iss","subject":"sub-1","email":"a@b.dev","display_name":"Alice"}`
}

func newTestContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/api/plugins/p/webhooks/cb", nil)
	return c, rec
}

func authCapableRecord() *store.Record {
	return &store.Record{Manifest: manifest.Manifest{
		ID:           "p",
		Capabilities: manifest.Capabilities{Auth: true},
	}}
}

func TestTakeAuthLoginDirective(t *testing.T) {
	headers := map[string]string{
		"Location":            "/",
		"x-kandev-auth-login": "payload", // case-insensitive match
	}
	raw, present, ambiguous := takeAuthLoginDirective(headers)
	if !present || ambiguous || raw != "payload" {
		t.Fatalf("directive = %q present=%v ambiguous=%v", raw, present, ambiguous)
	}
	if _, stillThere := headers["x-kandev-auth-login"]; stillThere {
		t.Fatal("directive header was not stripped")
	}
	if _, present, _ := takeAuthLoginDirective(map[string]string{"Location": "/"}); present {
		t.Fatal("no directive should report absent")
	}
}

func TestTakeAuthLoginDirectiveMultipleVariantsAmbiguous(t *testing.T) {
	// Two case variants are distinct Go map keys; picking one is nondeterministic
	// and would leak/relay the other. Must be reported ambiguous with BOTH stripped.
	headers := map[string]string{
		"X-Kandev-Auth-Login": "a",
		"x-kandev-auth-login": "b",
		"Location":            "/",
	}
	_, present, ambiguous := takeAuthLoginDirective(headers)
	if !present || !ambiguous {
		t.Fatalf("present=%v ambiguous=%v, want both true", present, ambiguous)
	}
	for k := range headers {
		if k != "Location" {
			t.Fatalf("directive variant %q not stripped", k)
		}
	}
}

// @covers AC-AUTH-SINGLE-SIGN-ON-001.7
func TestGenericWebhookRejectsLoginDirective(t *testing.T) {
	ctrl := &Controller{svc: &Service{}, log: testLogger(t)}
	c, rec := newTestContext(t)
	ctrl.writeWebhookResponse(c, authCapableRecord(), &pluginsdk.WebhookResponse{
		Status: 302,
		Headers: map[string]string{
			"Location":      "/app",
			authLoginHeader: authAssertionHeader(),
			setCookieHeader: "plugin=example",
		},
		Body: []byte("adapter response"),
	})
	if rec.Code != 403 || rec.Body.String() != `{"error":"auth login rejected"}` {
		t.Errorf("generic relay returned status %d, body %s; want generic rejection", rec.Code, rec.Body)
	}
	for _, header := range []string{"Location", authLoginHeader, setCookieHeader} {
		if got := rec.Header().Get(header); got != "" {
			t.Errorf("%s unexpectedly relayed", header)
		}
	}
}

func TestWriteWebhookResponseNoDirectiveRelayedVerbatim(t *testing.T) {
	ctrl := &Controller{svc: &Service{}, log: testLogger(t)}

	c, rec := newTestContext(t)
	resp := &pluginsdk.WebhookResponse{
		Status:  200,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    []byte(`{"ok":true}`),
	}
	ctrl.writeWebhookResponse(c, authCapableRecord(), resp)

	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != `{"ok":true}` {
		t.Fatalf("plain webhook not relayed: code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}
