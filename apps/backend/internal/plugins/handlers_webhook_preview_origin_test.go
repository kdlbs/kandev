package plugins

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
)

func TestWebhookSameOriginRequestConfiguredPreviewOrigin(t *testing.T) {
	policy, err := httpmw.ParseOriginPolicy("https://preview.example")
	if err != nil {
		t.Fatalf("ParseOriginPolicy: %v", err)
	}

	tests := []struct {
		name   string
		origin string
		want   bool
	}{
		{"assigned preview origin", "https://preview.example", true},
		{"assigned preview origin default port", "https://preview.example:443", true},
		{"internal request origin", "http://internal.example:38429", false},
		{"foreign origin", "https://attacker.example", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			req.Host = "internal.example:38429"
			req = req.WithContext(httpmw.WithOriginPolicy(req.Context(), policy))
			req.Header.Set("Origin", tt.origin)
			ctx.Request = req

			if got := webhookSameOriginRequest(ctx); got != tt.want {
				t.Fatalf("webhookSameOriginRequest(%q) = %v, want %v", tt.origin, got, tt.want)
			}
		})
	}
}
