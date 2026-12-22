package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWorkflowCompletionReadBudget(t *testing.T) {
	ctx, cancel := withWorkflowCompletionReadBudget(context.Background())
	defer cancel()
	for request := 1; request <= workflowCompletionReadRequestLimit; request++ {
		if err := consumeWorkflowCompletionRead(ctx); err != nil {
			t.Fatalf("request %d failed inside budget: %v", request, err)
		}
	}
	if err := consumeWorkflowCompletionRead(ctx); !errors.Is(err, ErrWorkflowCompletionReadBudgetExceeded) {
		t.Fatalf("request beyond the budget error = %v, want budget exceeded", err)
	}
}

func TestWorkflowCompletionReadBudgetCountsHTTPRequests(t *testing.T) {
	ctx, cancel := withWorkflowCompletionReadBudget(context.Background())
	defer cancel()
	transport := &workflowCompletionBudgetRoundTripper{}
	client := &http.Client{Transport: transport}
	for request := 1; request <= workflowCompletionReadRequestLimit; request++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/api", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := doGitHubRequest(client, req)
		if err != nil {
			t.Fatalf("request %d failed inside budget: %v", request, err)
		}
		if transport.requestContext.Err() != nil {
			t.Fatalf("request %d context canceled before its response body was read: %v", request, transport.requestContext.Err())
		}
		if _, err := io.ReadAll(response.Body); err != nil {
			t.Fatalf("request %d body read failed: %v", request, err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatalf("request %d body close failed: %v", request, err)
		}
		if transport.requestContext.Err() != context.Canceled {
			t.Fatalf("request %d context after body close = %v, want canceled", request, transport.requestContext.Err())
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/api", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doGitHubRequest(client, req); !errors.Is(err, ErrWorkflowCompletionReadBudgetExceeded) {
		t.Fatalf("request beyond the budget error = %v, want budget exceeded", err)
	}
	if transport.calls != workflowCompletionReadRequestLimit {
		t.Fatalf("HTTP transport calls = %d, want %d", transport.calls, workflowCompletionReadRequestLimit)
	}
}

func TestWorkflowCompletionReadBudgetAppliesRequestAndEvaluationDeadlines(t *testing.T) {
	ctx, cancel := withWorkflowCompletionReadBudget(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > workflowCompletionReadTimeout {
		t.Fatalf("evaluation deadline = %v, valid=%v", deadline, ok)
	}
	requestCtx, cancelRequest := workflowCompletionRequestContext(ctx)
	defer cancelRequest()
	requestDeadline, ok := requestCtx.Deadline()
	if !ok || time.Until(requestDeadline) <= 0 || time.Until(requestDeadline) > workflowCompletionRequestTimeout {
		t.Fatalf("request deadline = %v, valid=%v", requestDeadline, ok)
	}
}

func TestWorkflowCompletionReadBudgetCancelsTimedOutHTTPRequest(t *testing.T) {
	parentCtx, cancelParent := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelParent()
	ctx, cancelBudget := withWorkflowCompletionReadBudget(parentCtx)
	defer cancelBudget()
	transport := &workflowCompletionDeadlineRoundTripper{}
	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/api", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doGitHubRequest(client, req); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed-out request error = %v, want deadline exceeded", err)
	}
	if transport.calls != 1 {
		t.Fatalf("HTTP transport calls = %d, want 1", transport.calls)
	}
}

type workflowCompletionBudgetRoundTripper struct {
	calls          int
	requestContext context.Context
}

type workflowCompletionDeadlineRoundTripper struct {
	calls int
}

func (transport *workflowCompletionDeadlineRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.calls++
	<-request.Context().Done()
	return nil, request.Context().Err()
}

func (transport *workflowCompletionBudgetRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.calls++
	transport.requestContext = request.Context()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("{}")),
	}, nil
}
