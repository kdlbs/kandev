// Package hostusage owns the subscription login files that the host Claude and
// Codex CLIs write under the backend process home directory. Quota readers
// consume access-only resolver interfaces, so provider clients never touch a
// credential file or a refresh grant.
package hostusage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	claudeDirName  = ".claude"
	claudeFileName = ".credentials.json"
	codexDirName   = ".codex"
	codexFileName  = "auth.json"

	claudeRefreshEndpoint = "https://platform.claude.com/v1/oauth/token"
	codexRefreshEndpoint  = "https://auth.openai.com/oauth/token"

	// claudeExpiryMargin refreshes a Claude access token before the host CLI
	// would consider it unusable.
	claudeExpiryMargin = 60 * time.Second
	defaultHTTPTimeout = 10 * time.Second
)

// ErrNoRefreshGrant reports that a host login cannot be rotated because the
// CLI file has no refresh grant.
var ErrNoRefreshGrant = errors.New("no refresh grant")

// ClaudeCredential is the access-only view a Claude quota read needs. It never
// carries the refresh grant.
type ClaudeCredential struct {
	AccessToken string
	Plan        string
}

// CodexCredential is the access-only view a Codex quota read needs. It never
// carries the refresh grant.
type CodexCredential struct {
	AccessToken string
	AccountID   string
}

// ClaudeResolver supplies a usable Claude subscription access token.
type ClaudeResolver interface {
	ResolveClaude(ctx context.Context) (ClaudeCredential, error)
}

// CodexResolver supplies a Codex subscription access token and rotates it
// after a rejected request.
type CodexResolver interface {
	ResolveCodex(ctx context.Context) (CodexCredential, error)
	RefreshCodex(ctx context.Context, rejectedAccessToken string) (CodexCredential, error)
}

// Adapter reads and refreshes the host CLIs' subscription logins. It is the
// only component that reads those files or writes rotated grants back.
type Adapter struct {
	homeDir          string
	claudeRefreshURL string
	codexRefreshURL  string
	httpClient       *http.Client
	logf             func(format string, args ...any)

	pendingMu     sync.Mutex
	pendingClaude map[string]pendingClaudeRefresh
	pendingCodex  map[string]pendingCodexRefresh
}

// New creates an adapter over the host home directory and the fixed provider
// refresh endpoints.
func New(homeDir string) *Adapter {
	return newAdapter(homeDir, claudeRefreshEndpoint, codexRefreshEndpoint)
}

// NewWithRefreshEndpoints creates an adapter that points its refresh exchanges
// at local fixtures. Production code uses New.
func NewWithRefreshEndpoints(homeDir, claudeURL, codexURL string) *Adapter {
	return newAdapter(homeDir, claudeURL, codexURL)
}

func newAdapter(homeDir, claudeURL, codexURL string) *Adapter {
	return &Adapter{
		homeDir:          homeDir,
		claudeRefreshURL: claudeURL,
		codexRefreshURL:  codexURL,
		httpClient:       &http.Client{Timeout: defaultHTTPTimeout},
		logf: func(format string, args ...any) {
			_, _ = fmt.Fprintf(os.Stderr, format, args...)
		},
	}
}

// FromEnvironment resolves the backend process home directory. It returns nil
// when no home directory is available.
func FromEnvironment() *Adapter {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return New(home)
}

// ClaudeCredentialsPath is the host Claude CLI's login file. It is also the
// stable cache identity for the Claude quota source.
func (a *Adapter) ClaudeCredentialsPath() string {
	return filepath.Join(a.homeDir, claudeDirName, claudeFileName)
}

// CodexAuthPath is the host Codex CLI's login file. It is also the stable cache
// identity for the Codex quota source.
func (a *Adapter) CodexAuthPath() string {
	return filepath.Join(a.homeDir, codexDirName, codexFileName)
}

func (a *Adapter) logError(format string, err error) {
	if a.logf != nil {
		a.logf(format, err)
	}
}
