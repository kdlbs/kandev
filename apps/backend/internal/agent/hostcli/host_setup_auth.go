package hostcli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

const authCheckTimeout = 15 * time.Second

const maxAuthResponseBytes = 64 * 1024

const (
	authReasonVerified           = "verified"
	authReasonNotSignedIn        = "not_signed_in"
	authReasonUnsupportedContext = "unsupported_context"
	authReasonMalformedResponse  = "malformed_response"
	authReasonCommandUnavailable = "command_unavailable"
	authReasonCheckFailed        = "check_failed"
	authReasonTimeout            = "timeout"
)

type AuthState string

const (
	AuthStateUnknown   AuthState = "unknown"
	AuthStateSignedIn  AuthState = "signed_in"
	AuthStateSignedOut AuthState = "signed_out"
)

type AuthEvidence struct {
	State      AuthState
	ReasonCode string
}

// CheckClaudeAuth reads only Claude Code's documented status fields. A valid
// result is accepted only when the command exits successfully.
func CheckClaudeAuth(ctx context.Context, runner Runner, path string) AuthEvidence {
	if runner == nil || strings.TrimSpace(path) == "" {
		return authEvidence(AuthStateUnknown, authReasonCommandUnavailable)
	}
	checkCtx, cancel := context.WithTimeout(ctx, authCheckTimeout)
	defer cancel()
	output, err := runner.Output(checkCtx, []string{path, "auth", "status"})
	if err != nil {
		if isClaudeSignedOutExit(err) {
			evidence := parseClaudeAuthStatus(output)
			if evidence.State == AuthStateSignedOut {
				return evidence
			}
		}
		if errors.Is(err, ErrNotLoggedIn) {
			return authEvidence(AuthStateUnknown, authReasonCheckFailed)
		}
		return authCheckFailure(checkCtx, err)
	}
	return parseClaudeAuthStatus(output)
}

func isClaudeSignedOutExit(err error) bool {
	var exitError interface{ ExitCode() int }
	return errors.As(err, &exitError) && exitError.ExitCode() == 1
}

// CheckCodexAuth reads the account from the installed host Codex app-server
// without requesting a proactive token refresh.
func CheckCodexAuth(ctx context.Context, runner Runner, path string) AuthEvidence {
	if runner == nil || strings.TrimSpace(path) == "" {
		return authEvidence(AuthStateUnknown, authReasonCommandUnavailable)
	}
	checkCtx, cancel := context.WithTimeout(ctx, authCheckTimeout)
	defer cancel()
	proc, err := runner.Start(checkCtx, []string{path, "app-server"})
	if err != nil {
		return authCheckFailure(checkCtx, err)
	}
	defer func() {
		_ = proc.Kill()
		_ = proc.Wait()
	}()
	done := make(chan AuthEvidence, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- readCodexAuthEvidence(proc)
	}()
	var evidence AuthEvidence
	select {
	case evidence = <-done:
	case <-checkCtx.Done():
		evidence = authCheckFailure(checkCtx, checkCtx.Err())
	}
	_ = proc.Kill()
	select {
	case <-finished:
	case <-time.After(time.Second):
	}
	return evidence
}

func authCheckFailure(ctx context.Context, err error) AuthEvidence {
	if errors.Is(err, ErrNotInstalled) {
		return authEvidence(AuthStateUnknown, authReasonCommandUnavailable)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return authEvidence(AuthStateUnknown, authReasonTimeout)
	}
	if errors.Is(err, ErrNotLoggedIn) {
		return authEvidence(AuthStateSignedOut, authReasonNotSignedIn)
	}
	return authEvidence(AuthStateUnknown, authReasonCheckFailed)
}

func parseClaudeAuthStatus(output string) AuthEvidence {
	var status struct {
		LoggedIn    *bool  `json:"loggedIn"`
		AuthMethod  string `json:"authMethod"`
		APIProvider string `json:"apiProvider"`
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(output)))
	if err := decoder.Decode(&status); err != nil || status.LoggedIn == nil {
		return authEvidence(AuthStateUnknown, authReasonMalformedResponse)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return authEvidence(AuthStateUnknown, authReasonMalformedResponse)
	}
	if status.APIProvider != "firstParty" {
		return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
	}
	if *status.LoggedIn {
		switch status.AuthMethod {
		case "claude.ai", "oauth_token":
			return authEvidence(AuthStateSignedIn, authReasonVerified)
		default:
			return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
		}
	}
	if status.AuthMethod == "none" {
		return authEvidence(AuthStateSignedOut, authReasonNotSignedIn)
	}
	return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
}

func readCodexAuthEvidence(proc Process) AuthEvidence {
	scanner := bufio.NewScanner(io.LimitReader(proc.Stdout(), maxAuthResponseBytes))
	scanner.Buffer(make([]byte, 0, 4096), maxAuthResponseBytes)
	initID := 1
	if err := writeJSONLine(proc, jsonRPCRequest{
		JSONRPC: "2.0", ID: &initID, Method: "initialize", Params: map[string]any{
			"clientInfo": map[string]any{"name": "kandev", "title": "Kandev", "version": "0"},
		},
	}); err != nil {
		return authEvidence(AuthStateUnknown, authReasonCheckFailed)
	}
	if _, err := readRPCResponse(scanner, initID); err != nil {
		return authCheckFailure(context.Background(), err)
	}
	if err := writeJSONLine(proc, jsonRPCRequest{JSONRPC: "2.0", Method: "initialized"}); err != nil {
		return authEvidence(AuthStateUnknown, authReasonCheckFailed)
	}
	accountID := 2
	params := map[string]bool{"refreshToken": false}
	if err := writeJSONLine(proc, jsonRPCRequest{
		JSONRPC: "2.0", ID: &accountID, Method: "account/read", Params: params,
	}); err != nil {
		return authEvidence(AuthStateUnknown, authReasonCheckFailed)
	}
	response, err := readRPCResponse(scanner, accountID)
	if err != nil {
		return authCheckFailure(context.Background(), err)
	}
	return parseCodexAccountRead(response)
}

func parseCodexAccountRead(response json.RawMessage) AuthEvidence {
	var result struct {
		Account            json.RawMessage `json:"account"`
		RequiresOpenAIAuth *bool           `json:"requiresOpenaiAuth"`
	}
	if err := json.Unmarshal(response, &result); err != nil || result.RequiresOpenAIAuth == nil {
		return authEvidence(AuthStateUnknown, authReasonMalformedResponse)
	}
	if len(result.Account) == 0 {
		return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
	}
	if strings.TrimSpace(string(result.Account)) == "null" {
		if *result.RequiresOpenAIAuth {
			return authEvidence(AuthStateSignedOut, authReasonNotSignedIn)
		}
		return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
	}
	var account struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(result.Account, &account); err != nil {
		return authEvidence(AuthStateUnknown, authReasonMalformedResponse)
	}
	if account.Type == "chatgpt" {
		return authEvidence(AuthStateSignedIn, authReasonVerified)
	}
	return authEvidence(AuthStateUnknown, authReasonUnsupportedContext)
}

func isExplicitCodexAuthRejection(message string) bool {
	lower := strings.ToLower(message)
	for _, marker := range []string{
		"not logged in", "not authenticated", "authentication required", "auth required",
		"unauthorized", "status 401", "http 401", "please sign in", "sign-in required", "login required",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func authEvidence(state AuthState, reason string) AuthEvidence {
	return AuthEvidence{State: state, ReasonCode: reason}
}
