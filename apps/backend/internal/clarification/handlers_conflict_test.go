package clarification

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestWriteResolutionResultPreClaimTimeoutReturnsRetryable503(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handlers{}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	h.writeResolutionResult(c, "p1", nil, false, ErrPreClaimTimeout)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response body: %v", err)
	}
	if got := body["code"]; got != "temporarily_unavailable" {
		t.Fatalf("code = %v, want temporarily_unavailable", got)
	}
}

func TestWriteResolutionResultRestoreErrorsUseTyped503Codes(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code string
	}{
		{name: "session resuming", err: ErrClarificationSessionResuming, code: clarificationSessionResumingCode},
		{name: "recovery required", err: ErrClarificationSessionRecoveryRequired, code: clarificationSessionRecoveryRequiredCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			h := &Handlers{}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			h.writeResolutionResult(c, "p1", nil, false, tc.err)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response body: %v", err)
			}
			if got := body["code"]; got != tc.code {
				t.Fatalf("code = %v, want %q", got, tc.code)
			}
		})
	}
}

func TestRespondOutlivesServerWriteTimeout(t *testing.T) {
	const pendingID = "respond-after-server-write-timeout"
	store := NewStore(time.Minute)
	repo := &stubMessageStore{messages: map[string][]*taskmodels.Message{
		pendingID: {resolverDeliveryMessage(pendingID, "message-"+pendingID, "turn-1")},
	}}
	creator := &resolverDeliveryMessageCreator{repo: repo}
	resumer := &restoreWaitTestResumer{waitFn: func(ctx context.Context, _, _ string) error {
		timer := time.NewTimer(40 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	resolver := NewResolver(store, repo, creator, &stubAuthorizer{}, resumer, &stubEventBus{}, nil, logger.Default())
	router := gin.New()
	RegisterRoutes(router, store, nil, creator, repo, &stubEventBus{}, resolver, logger.Default(), nil, nil, false)
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = 5 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	body := `{"answers":[{"question_id":"q1","selected_options":["yes"]}]}`
	request, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/clarification/%s/respond", server.URL, pendingID), strings.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("POST /respond: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
}

func TestWriteResolutionResultCallerCancellationRemainsInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handlers{logger: logger.Default()}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	h.writeResolutionResult(c, "p1", nil, false, context.Canceled)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// TestWriteResolutionResultNotActiveConflictIncludesMachineReadableCode covers
// Defect 2: the frontend used to map every 409 from /respond to a silent
// "submitted successfully" state, on the now-disproven assumption that a 409
// only ever means "you already submitted". The only 409 this handler actually
// produces is IsNotActiveError (the bundle expired/was superseded), so the
// response must carry a stable machine-readable `code` the client can branch
// on -- additive alongside the existing human-readable `error` string, which
// must not change (older clients still read it).
func TestWriteResolutionResultNotActiveConflictIncludesMachineReadableCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handlers{}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	h.writeResolutionResult(c, "p1", nil, false, errClarificationNotActive)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response body: %v", err)
	}
	if got := body["code"]; got != clarificationConflictNotActive {
		t.Fatalf("code = %v, want %q", got, clarificationConflictNotActive)
	}
	if got := body["error"]; got != "clarification request is no longer active" {
		t.Fatalf("error = %v, want unchanged human-readable message", got)
	}
}
