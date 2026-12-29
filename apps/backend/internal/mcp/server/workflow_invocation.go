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
type workflowInvocationTokenContextKey struct{}

type workflowInvocationRegistration struct {
	turnID    string
	connected chan struct{}
	ready     bool
}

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
		s.workflowInvocationTokens = make(map[string]*workflowInvocationRegistration)
	}
	if s.workflowInvocationTurnTokens == nil {
		s.workflowInvocationTurnTokens = make(map[string]string)
	}
	s.workflowInvocationTokens[value] = &workflowInvocationRegistration{
		turnID: turnID, connected: make(chan struct{}),
	}
	s.workflowInvocationTurnTokens[turnID] = value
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
	registration := s.workflowInvocationTokens[token]
	s.workflowInvocationMu.RUnlock()
	if registration == nil {
		return ctx
	}
	ctx = context.WithValue(ctx, workflowInvocationContextKey{}, registration.turnID)
	return context.WithValue(ctx, workflowInvocationTokenContextKey{}, token)
}

func workflowInvocationIDFromContext(ctx context.Context) string {
	turnID, _ := ctx.Value(workflowInvocationContextKey{}).(string)
	return turnID
}

func workflowInvocationTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(workflowInvocationTokenContextKey{}).(string)
	return token
}

func (s *Server) workflowInvocationIsConnected(ctx context.Context) bool {
	token := workflowInvocationTokenFromContext(ctx)
	if s == nil || token == "" {
		return false
	}
	s.workflowInvocationMu.RLock()
	registration := s.workflowInvocationTokens[token]
	connected := registration != nil && registration.ready &&
		s.workflowInvocationTurnTokens[registration.turnID] == token
	s.workflowInvocationMu.RUnlock()
	return connected
}

func (s *Server) markWorkflowInvocationConnected(ctx context.Context) {
	token := workflowInvocationTokenFromContext(ctx)
	if s == nil || token == "" {
		return
	}
	s.workflowInvocationMu.Lock()
	defer s.workflowInvocationMu.Unlock()
	registration := s.workflowInvocationTokens[token]
	if registration == nil || registration.ready {
		return
	}
	registration.ready = true
	close(registration.connected)
}

// WaitForWorkflowInvocationConnected reports whether the latest registered
// endpoint for a turn received an MCP initialize request before ctx expired.
func (s *Server) WaitForWorkflowInvocationConnected(ctx context.Context, turnID string) bool {
	if s == nil || turnID == "" {
		return false
	}
	s.workflowInvocationMu.RLock()
	token := s.workflowInvocationTurnTokens[turnID]
	registration := s.workflowInvocationTokens[token]
	if registration == nil {
		s.workflowInvocationMu.RUnlock()
		return false
	}
	connected := registration.connected
	ready := registration.ready
	s.workflowInvocationMu.RUnlock()
	if ready {
		return true
	}
	select {
	case <-connected:
		return true
	case <-ctx.Done():
		return false
	}
}
