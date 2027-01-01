package hostcli

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"time"
)

const (
	loginFailed      = "failed"
	loginUnsupported = "unsupported"
	loginCancelled   = "cancelled"
	loginVerifying   = "verifying"
)

// LoginProgress is private to the client that started the login.
type LoginProgress struct {
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
	Code  string `json:"code,omitempty"`
}

type loginReply struct {
	Type            string
	LoginID         string
	AuthURL         string
	VerificationURL string
	UserCode        string
}
type completion struct {
	LoginID string
	Success bool
}

var deviceCode = regexp.MustCompile(`^[A-Za-z0-9-]{4,32}$`)

func (r loginReply) interaction(method string) (LoginProgress, bool) {
	p := LoginProgress{State: "waiting", URL: r.AuthURL}
	if method == "chatgptDeviceCode" {
		if !deviceCode.MatchString(r.UserCode) {
			return LoginProgress{}, false
		}
		p.URL, p.Code = r.VerificationURL, r.UserCode
	}
	u, err := url.Parse(p.URL)
	valid := err == nil && u.Scheme == "https" && u.User == nil && len(p.URL) <= 8192 &&
		(u.Host == "auth.openai.com" || u.Host == "chatgpt.com") &&
		r.Type == method && r.LoginID != "" && len(r.LoginID) <= 128
	return p, valid
}

// RunCodexLogin owns a dedicated app server. Let cancellation reach the RPC
// before closing the pipes, including when a child stops reading stdin.
func RunCodexLogin(ctx context.Context, runner Runner, argv []string, method string, emit func(LoginProgress)) string {
	if ctx.Err() != nil {
		return loginCancelled
	}
	kind := "chatgpt"
	if method == "device" {
		kind = "chatgptDeviceCode"
	} else if method != "browser" {
		return loginUnsupported
	}
	child, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	proc, err := runner.Start(child, argv)
	if err != nil {
		return loginUnsupported
	}
	done := make(chan string, 1)
	id := make(chan string, 1)
	go func() { done <- exchangeLogin(proc, kind, id, emit) }()
	select {
	case result := <-done:
		_ = proc.Kill()
		_ = proc.Wait()
		return result
	case <-ctx.Done():
		select {
		case loginID := <-id:
			timer := time.AfterFunc(500*time.Millisecond, stop)
			cancelID := 4
			_ = writeJSONLine(proc, jsonRPCRequest{JSONRPC: "2.0", ID: &cancelID, Method: "account/login/cancel", Params: map[string]string{"loginId": loginID}})
			timer.Stop()
		default:
		}
		_ = proc.Kill()
		<-done
		_ = proc.Wait()
		return loginCancelled
	}
}

func exchangeLogin(proc Process, kind string, id chan<- string, emit func(LoginProgress)) string {
	scanner := bufio.NewScanner(io.LimitReader(proc.Stdout(), 1<<20))
	scanner.Buffer(make([]byte, 4096), maxAuthResponseBytes)
	send := func(n int, method string, params any) error {
		return writeJSONLine(proc, jsonRPCRequest{JSONRPC: "2.0", ID: &n, Method: method, Params: params})
	}
	if send(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "kandev", "version": "0"}}) != nil {
		return loginUnsupported
	}
	if _, err := readRPCResponse(scanner, 1); err != nil {
		return loginUnsupported
	}
	if writeJSONLine(proc, jsonRPCRequest{JSONRPC: "2.0", Method: "initialized"}) != nil ||
		send(2, "account/login/start", map[string]string{"type": kind}) != nil {
		return loginFailed
	}
	result := awaitLogin(scanner, kind, id, emit)
	if result != loginVerifying {
		return result
	}
	emit(LoginProgress{State: loginVerifying})
	if send(3, "account/read", map[string]bool{"refreshToken": false}) != nil {
		return loginFailed
	}
	account, err := readRPCResponse(scanner, 3)
	if err != nil || parseCodexAccountRead(account).State != AuthStateSignedIn {
		return loginFailed
	}
	return "succeeded"
}

func awaitLogin(scanner *bufio.Scanner, kind string, id chan<- string, emit func(LoginProgress)) string {
	// Completion may precede the response that identifies this attempt.
	early := map[string]bool{}
	var started loginReply
	for scanner.Scan() {
		var msg struct {
			jsonRPCMessage
			Params completion
		}
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			continue
		}
		switch {
		case msg.Method == "account/login/completed" && msg.Params.LoginID != "":
			if started.LoginID != "" && started.LoginID != msg.Params.LoginID {
				continue
			}
			early[msg.Params.LoginID] = msg.Params.Success
		case msg.ID != nil && *msg.ID == 2 && started.LoginID == "":
			p, failure := started.parse(msg.jsonRPCMessage, kind)
			if failure != "" {
				return failure
			}
			id <- started.LoginID
			emit(p)
		default:
			continue
		}
		if ok, found := early[started.LoginID]; found {
			if !ok {
				return loginFailed
			}
			return loginVerifying
		}
	}
	return loginFailed
}

func (r *loginReply) parse(msg jsonRPCMessage, kind string) (LoginProgress, string) {
	if msg.Error != nil {
		if msg.Error.Code == -32600 || msg.Error.Code == -32601 || msg.Error.Code == -32602 {
			return LoginProgress{}, loginUnsupported
		}
		return LoginProgress{}, loginFailed
	}
	if json.Unmarshal(msg.Result, r) != nil {
		return LoginProgress{}, loginFailed
	}
	p, valid := r.interaction(kind)
	if !valid {
		return LoginProgress{}, loginFailed
	}
	return p, ""
}
