package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

const workflowInvocationQueryKey = "workflow_invocation_token"

type workflowInvocationContextKey struct{}

// RegisterWorkflowInvocation creates an unguessable endpoint token for one
// persisted turn. The token stays in the server and is resolved only at MCP
// transport dispatch, before the trusted backend request is built.
func (s *Server) RegisterWorkflowInvocation(turnID string) (string, error) {
	turnID = strings.TrimSpace(turnID)
	if turnID == "" {
		return "", errors.New("workflow invocation turn ID is required")
	}
	if s == nil {
		return "", errors.New("workflow invocation MCP server is unavailable")
	}
	token, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	value := token.String()
	s.workflowInvocationMu.Lock()
	if s.workflowInvocationTokens == nil {
		s.workflowInvocationTokens = make(map[string]string)
	}
	s.workflowInvocationTokens[value] = turnID
	s.workflowInvocationMu.Unlock()
	return value, nil
}

func (s *Server) bindWorkflowInvocationFromRequest(ctx context.Context, request *http.Request) context.Context {
	if request == nil {
		return ctx
	}
	token := strings.TrimSpace(request.URL.Query().Get(workflowInvocationQueryKey))
	if token == "" || s == nil {
		return ctx
	}
	s.workflowInvocationMu.RLock()
	turnID := s.workflowInvocationTokens[token]
	s.workflowInvocationMu.RUnlock()
	if turnID == "" {
		return ctx
	}
	return context.WithValue(ctx, workflowInvocationContextKey{}, turnID)
}

func workflowInvocationIDFromContext(ctx context.Context) string {
	turnID, _ := ctx.Value(workflowInvocationContextKey{}).(string)
	return turnID
}
