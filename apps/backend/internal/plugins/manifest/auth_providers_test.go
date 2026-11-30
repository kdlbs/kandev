package manifest

import (
	"strings"
	"testing"
)

func TestValidateSSOAdapterDeclarations(t *testing.T) {
	const first = "  - {id: oidc, display_name: OIDC, initiate: begin, callback: complete}\n"
	const second = "  - {id: other, display_name: Other, initiate: begin-other, callback: complete-other}\n"
	for _, tc := range []struct {
		name      string
		providers string
		wantError string
	}{
		{"distinct pairs", first + second, ""},
		{"duplicate IDs", first + strings.Replace(second, "id: other", "id: oidc", 1), "duplicate provider ID"},
		{"reused key", first + strings.Replace(second, "callback: complete-other", "callback: begin", 1), "shared webhook key"},
		{"same start and callback", strings.Replace(first, "callback: complete", "callback: begin", 1), "shared webhook key"},
		{"undeclared callback", strings.Replace(first, "callback: complete", "callback: missing", 1), "undeclared webhook"},
		{"public callback", strings.Replace(first, "callback: complete", "callback: public", 1), "must require authenticated access"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(`
id: auth-adapter
api_version: 2
version: 1.0.0
display_name: Auth adapter
description: Auth adapter
author: Test
base_url: http://localhost:9000
endpoints:
  health: /health
  events: /events
  webhooks: /webhooks/{webhook_key}
capabilities:
  auth: true
webhooks:
  - {key: begin, access: authenticated}
  - {key: complete, access: authenticated}
  - {key: begin-other, access: authenticated}
  - {key: complete-other, access: authenticated}
  - {key: public, access: public}
auth_providers:
` + tc.providers))
			if err != nil {
				t.Fatal(err)
			}
			err = m.Validate()
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("Validate() = %v; want %q", err, tc.wantError)
			}
		})
	}
}
