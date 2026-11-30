package plugins

import (
	"bytes"
	"fmt"
	"net/http"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
)

func TestSSOAdapterKeysAreNotGenericWebhooks(t *testing.T) {
	svc, _, _ := newTestService(t)
	var archive bytes.Buffer
	manifest := fmt.Sprintf(`
id: auth-adapter
api_version: 2
version: 1.0.0
display_name: Auth adapter
capabilities: {auth: true}
webhooks:
  - {key: begin, access: authenticated}
  - {key: complete, access: authenticated}
  - {key: ordinary, access: authenticated}
auth_providers:
  - {id: oidc, display_name: OIDC, initiate: begin, callback: complete}
runtime:
  type: binary
  executables:
    %s-%s: server/plugin
`, runtime.GOOS, runtime.GOARCH)
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifest),
		"server/plugin": []byte("#!/bin/sh\necho fixture\n"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Install(t.Context(), &archive); err != nil {
		t.Fatal(err)
	}
	invoker := &recordingWebhookInvoker{}
	ctrl := &Controller{svc: svc, log: testLogger(t), webhookInvoker: invoker}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/plugins/:id/webhooks/:key", ctrl.webhook)
	for _, key := range []string{"begin", "complete"} {
		resp := doAuthedRequest(router, http.MethodPost, "/api/plugins/auth-adapter/webhooks/"+key, "{}", nil)
		if resp.Code != http.StatusNotFound || invoker.calls != 0 {
			t.Errorf("adapter key %q: status = %d, RPCs = %d; want 404 without dispatch", key, resp.Code, invoker.calls)
		}
	}
	resp := doAuthedRequest(router, http.MethodPost, "/api/plugins/auth-adapter/webhooks/ordinary", "{}", nil)
	if resp.Code != http.StatusOK || invoker.calls != 1 {
		t.Errorf("ordinary webhook: status = %d, total RPCs = %d; want 200 with one dispatch", resp.Code, invoker.calls)
	}
}
