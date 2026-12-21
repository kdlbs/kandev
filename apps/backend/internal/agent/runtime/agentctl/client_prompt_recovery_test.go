package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// refusingPromptServer answers the first `refusals` agent.prompt frames with
// the given error details and every later one with success.
type refusingPromptServer struct {
	server   *httptest.Server
	refusals int
	details  map[string]interface{}

	mu   sync.Mutex
	seen []string
}

func startRefusingPromptServer(t *testing.T, refusals int, details map[string]interface{}) *refusingPromptServer {
	t.Helper()
	rs := &refusingPromptServer{refusals: refusals, details: details}
	upgrader := websocket.Upgrader{}
	rs.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			out, ok := rs.answer(data)
			if !ok {
				continue
			}
			if err := conn.WriteMessage(websocket.TextMessage, out); err != nil {
				return
			}
		}
	}))
	t.Cleanup(rs.server.Close)
	return rs
}

func (rs *refusingPromptServer) answer(data []byte) ([]byte, bool) {
	var msg ws.Message
	if json.Unmarshal(data, &msg) != nil {
		return nil, false
	}
	if msg.Action == "agent.cancel" {
		resp, err := ws.NewResponse(msg.ID, msg.Action, CancelResponse{Success: true})
		if err != nil {
			return nil, false
		}
		out, err := json.Marshal(resp)
		return out, err == nil
	}
	if msg.Action != "agent.prompt" {
		return nil, false
	}
	var frame struct {
		SubmissionID string `json:"delivery_submission_id"`
	}
	_ = json.Unmarshal(msg.Payload, &frame)
	rs.mu.Lock()
	rs.seen = append(rs.seen, frame.SubmissionID)
	attempt := len(rs.seen)
	rs.mu.Unlock()
	var resp *ws.Message
	var err error
	if attempt <= rs.refusals {
		resp, err = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
			"prompt submission could not be admitted", rs.details)
	} else {
		resp, err = ws.NewResponse(msg.ID, msg.Action, struct {
			Success bool `json:"success"`
		}{Success: true})
	}
	if err != nil {
		return nil, false
	}
	out, err := json.Marshal(resp)
	return out, err == nil
}

func (rs *refusingPromptServer) attempts() []string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return append([]string(nil), rs.seen...)
}

func (rs *refusingPromptServer) client(t *testing.T, ctx context.Context) *Client {
	t.Helper()
	c := &Client{
		baseURL:         rs.server.URL,
		httpClient:      &http.Client{Timeout: 5 * time.Second},
		logger:          newTestLogger(),
		pendingRequests: make(map[string]chan *ws.Message),
	}
	t.Cleanup(c.Close)
	if err := c.StreamUpdates(ctx, func(AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("connect agent stream: %v", err)
	}
	return c
}

func shortPromptBackoff(t *testing.T, delays ...time.Duration) {
	t.Helper()
	saved := promptRecoveryBackoff
	promptRecoveryBackoff = delays
	t.Cleanup(func() { promptRecoveryBackoff = saved })
}

var recoveringDetails = map[string]interface{}{"kind": streams.PromptRefusalDeliveryRecovering}

func TestPromptRetriesSameSubmissionWhileDeliveryRecovers(t *testing.T) {
	shortPromptBackoff(t, time.Millisecond, time.Millisecond, time.Millisecond)
	rs := startRefusingPromptServer(t, 2, recoveringDetails)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := rs.client(t, ctx).PromptWithSubmissionID(ctx, "go", nil, 3, "sub-1"); err != nil {
		t.Fatalf("prompt must succeed once recovery ends: %v", err)
	}
	got := rs.attempts()
	if len(got) != 3 {
		t.Fatalf("expected 3 attempts, got %d", len(got))
	}
	for _, id := range got {
		if id != "sub-1" {
			t.Fatalf("every attempt must reuse the submission id, got %v", got)
		}
	}
}

func TestPromptGivesUpAfterBoundedRecoveringRetries(t *testing.T) {
	shortPromptBackoff(t, time.Millisecond, time.Millisecond)
	rs := startRefusingPromptServer(t, 10, recoveringDetails)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := rs.client(t, ctx).Prompt(ctx, "go", nil, 1)
	if !errors.Is(err, ErrDeliveryRecovering) {
		t.Fatalf("expected ErrDeliveryRecovering after retries, got %v", err)
	}
	if n := len(rs.attempts()); n != 3 {
		t.Fatalf("expected 3 attempts, got %d", n)
	}
}

func TestPromptMapsDeferredAdmissionToUnsentError(t *testing.T) {
	shortPromptBackoff(t, time.Millisecond, time.Millisecond)
	rs := startRefusingPromptServer(t, 1, map[string]interface{}{"kind": streams.PromptRefusalAdmissionDeferred})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := rs.client(t, ctx).Prompt(ctx, "go", nil, 1)
	if !errors.Is(err, streams.ErrPromptAdmissionDeferred) {
		t.Fatalf("expected deferred admission sentinel, got %v", err)
	}
	var notSent *RequestNotSentError
	if !errors.As(err, &notSent) {
		t.Fatalf("deferred admission must be an unsent refusal, got %v", err)
	}
	if n := len(rs.attempts()); n != 1 {
		t.Fatalf("expected 1 attempt, got %d", n)
	}
}

func TestPromptDoesNotRetryOtherRefusals(t *testing.T) {
	shortPromptBackoff(t, time.Millisecond, time.Millisecond)
	rs := startRefusingPromptServer(t, 10, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := rs.client(t, ctx).Prompt(ctx, "go", nil, 1)
	if err == nil || errors.Is(err, ErrDeliveryRecovering) {
		t.Fatalf("expected a terminal refusal, got %v", err)
	}
	if n := len(rs.attempts()); n != 1 {
		t.Fatalf("expected 1 attempt, got %d", n)
	}
}

func TestPromptStopsRetryingWhenContextEnds(t *testing.T) {
	shortPromptBackoff(t, time.Hour)
	rs := startRefusingPromptServer(t, 10, recoveringDetails)
	streamCtx, streamCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer streamCancel()
	c := rs.client(t, streamCtx)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := c.Prompt(ctx, "go", nil, 1)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrDeliveryRecovering) {
		t.Fatalf("expected the refusal joined with the context error, got %v", err)
	}
	if n := len(rs.attempts()); n != 1 {
		t.Fatalf("expected 1 attempt, got %d", n)
	}
}

func TestPromptDoesNotRetryWhenContextCancelledWithReadyTimer(t *testing.T) {
	shortPromptBackoff(t, 0, 0, 0)
	rs := startRefusingPromptServer(t, 10, recoveringDetails)
	streamCtx, streamCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer streamCancel()
	c := rs.client(t, streamCtx)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.Prompt(ctx, "go", nil, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if n := len(rs.attempts()); n != 0 {
		t.Fatalf("cancelled context must not write any prompt frame, got %d attempts", n)
	}

	// Verify waitPromptRecoveryRetry rejects a ready timer when ctx is already cancelled.
	if waitErr := waitPromptRecoveryRetry(ctx, make(chan struct{}), 0); !errors.Is(waitErr, context.Canceled) {
		t.Fatalf("ready timer with cancelled ctx must return context.Canceled, got %v", waitErr)
	}
}

func TestPromptAbortsRecoveryRetryWhenCancelIsCalled(t *testing.T) {
	shortPromptBackoff(t, time.Hour)
	rs := startRefusingPromptServer(t, 1, recoveringDetails)
	streamCtx, streamCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer streamCancel()
	c := rs.client(t, streamCtx)

	promptDone := make(chan error, 1)
	go func() {
		promptDone <- c.Prompt(streamCtx, "go", nil, 1)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for len(rs.attempts()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for first prompt attempt")
		}
		time.Sleep(time.Millisecond)
	}

	if err := c.Cancel(streamCtx); err != nil {
		t.Fatalf("Cancel(): %v", err)
	}

	select {
	case err := <-promptDone:
		if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrDeliveryRecovering) {
			t.Fatalf("expected recovering refusal joined with context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Prompt did not abort retry after Cancel")
	}
	if n := len(rs.attempts()); n != 1 {
		t.Fatalf("cancelled prompt must not retry after Cancel, got %d attempts", n)
	}
}
