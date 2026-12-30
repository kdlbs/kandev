// Package compatibility replays raw ACP frames through both adapters and
// compares the result with output recorded on the original SDK pin. It uses no
// SDK types, so the same test runs on any pin.
package compatibility

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acpv2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const recordEnv = "KANDEV_RECORD_ACP_COMPATIBILITY"

// The frozen files. Editing a golden therefore also means editing this test,
// which a reviewer sees.
var frozenDigests = map[string]string{
	"baseline.json": "2dca3dde2cf4e5d8597d55b89447e8697711e272bf0ffc9b85a6164e5eb9462d",
	"corpus.json":   "be1bb89488c0d9907519cde43ea69396ac3b5db8590bc3654b7a543719c04976",
}

type object = map[string]any

// fixture is one scripted session. Each turn step is an update, a notification
// or a request that the peer sends while the prompt runs.
type fixture struct {
	ID          string            `json:"id"`
	Agent       string            `json:"agent"`
	Protocol    int               `json:"protocol"`
	Initialize  object            `json:"initialize"`
	Session     object            `json:"session"`
	Load        bool              `json:"load"`
	Replay      []object          `json:"replay"`
	Model       string            `json:"model"`
	Mode        string            `json:"mode"`
	Options     map[string]string `json:"options"`
	OptionReply object            `json:"optionReply"`
	Turn        []step            `json:"turn"`
	Prompt      object            `json:"prompt"`
	PromptError object            `json:"promptError"`
}

type step struct {
	Update  object `json:"update"`
	Session string `json:"session"`
	Notify  string `json:"notify"`
	Request string `json:"request"`
	Params  object `json:"params"`
}

type outcome struct {
	Outbound []object `json:"outbound"`
	Events   []object `json:"events"`
	Results  []string `json:"results"`
}

type sessionAdapter interface {
	Connect(stdin io.Writer, stdout io.Reader) error
	Initialize(ctx context.Context) error
	NewSession(ctx context.Context, servers []types.McpServer) (string, error)
	LoadSession(ctx context.Context, id string, servers []types.McpServer) error
	SetModel(ctx context.Context, id string) error
	SetMode(ctx context.Context, id string) (streams.ModeResult, error)
	SetConfigOption(ctx context.Context, id, value string) error
	Prompt(ctx context.Context, message string, attachments []v1.MessageAttachment, generation uint64) error
	SetPermissionHandler(handler types.PermissionHandler)
	Updates() <-chan streams.AgentEvent
	Close() error
}

// peer is a scripted agent process.
type peer struct {
	fixture fixture
	writer  io.Writer
	replies chan object
	emitted *atomic.Int64

	mu       sync.Mutex
	writes   sync.Mutex
	outbound []object
}

func (p *peer) send(frame object) {
	p.writes.Lock()
	defer p.writes.Unlock()
	frame["jsonrpc"] = "2.0"
	data, err := json.Marshal(frame)
	if err == nil {
		_, _ = p.writer.Write(append(data, '\n'))
	}
}

func (p *peer) update(session string, update object) {
	if session == "" {
		session = "session-1"
	}
	p.send(object{"method": "session/update", "params": object{"sessionId": session, "update": update}})
}

func (p *peer) serve(reader io.Reader) {
	lines := bufio.NewReader(reader)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return
		}
		var frame object
		if json.Unmarshal(line, &frame) != nil {
			return
		}
		id, method := frame["id"], frame["method"]
		delete(frame, "jsonrpc")
		delete(frame, "id")
		p.mu.Lock()
		p.outbound = append(p.outbound, frame)
		p.mu.Unlock()
		if method == nil {
			p.replies <- frame
			continue
		}
		p.answer(id, method.(string))
	}
}

func (p *peer) answer(id any, method string) {
	var result object
	switch method {
	case "initialize":
		result = p.fixture.Initialize
	case "session/new":
		result = p.fixture.Session
	case "session/load", "session/resume":
		for _, update := range p.fixture.Replay {
			p.update("", update)
		}
		result = p.fixture.Session
	case "session/set_model", "session/set_mode":
		result = object{}
	case "session/set_config_option":
		result = p.fixture.OptionReply
	case "session/prompt":
		// The read loop must stay free for replies to the peer's own requests.
		go p.runTurn(id)
		return
	default:
		if id != nil {
			p.send(object{"id": id, "error": object{"code": -32601, "message": "Method not found"}})
		}
		return
	}
	if result == nil {
		result = object{}
	}
	p.send(object{"id": id, "result": result})
}

// settle waits until the adapter stops emitting events. Inbound requests run
// concurrently with queued updates, so their relative order is not defined.
func (p *peer) settle() {
	for last, quiet := p.emitted.Load(), 0; quiet < 5; {
		time.Sleep(10 * time.Millisecond)
		if now := p.emitted.Load(); now != last {
			last, quiet = now, 0
			continue
		}
		quiet++
	}
}

func (p *peer) runTurn(id any) {
	if p.fixture.Protocol == 2 {
		p.send(object{"id": id, "result": p.fixture.Prompt})
	}
	for index, step := range p.fixture.Turn {
		switch {
		case step.Update != nil:
			p.update(step.Session, step.Update)
		case step.Notify != "":
			p.send(object{"method": step.Notify, "params": step.Params})
		case step.Request != "":
			p.settle()
			p.send(object{"id": fmt.Sprintf("peer-%d", index), "method": step.Request, "params": step.Params})
			<-p.replies
			p.settle()
		}
	}
	if p.fixture.Protocol == 2 {
		return
	}
	if p.fixture.PromptError != nil {
		p.send(object{"id": id, "error": p.fixture.PromptError})
		return
	}
	p.send(object{"id": id, "result": p.fixture.Prompt})
}

func newAdapter(f fixture, workDir string) sessionAdapter {
	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stderr"})
	cfg := &shared.Config{
		AgentID: f.Agent, WorkDir: workDir,
		UsageAccountID: "account-fixture", UsageCounterEpoch: "epoch-fixture",
	}
	if f.Protocol == 2 {
		return acpv2.NewAdapter(cfg, log)
	}
	return acp.NewAdapter(cfg, log)
}

func approveFirst(_ context.Context, request *types.PermissionRequest) (*types.PermissionResponse, error) {
	return &types.PermissionResponse{OptionID: request.Options[0].OptionID}, nil
}

func replay(t *testing.T, f fixture) outcome {
	t.Helper()
	workDir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	agentIn, clientOut := io.Pipe()
	clientIn, agentOut := io.Pipe()
	script := &peer{fixture: f, writer: agentOut, replies: make(chan object, 8), emitted: &atomic.Int64{}}
	go script.serve(agentIn)

	adapter := newAdapter(f, workDir)
	adapter.SetPermissionHandler(approveFirst)
	require.NoError(t, adapter.Connect(clientOut, clientIn))
	var events []object
	terminal := make(chan struct{}, 8)
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		for event := range adapter.Updates() {
			events = append(events, toObject(event))
			script.emitted.Add(1)
			if event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError {
				terminal <- struct{}{}
			}
		}
	}()

	var results []string
	record := func(name string, err error) {
		result := name + ": ok"
		if err != nil {
			result = name + ": " + err.Error()
		}
		results = append(results, result)
	}
	record("initialize", adapter.Initialize(ctx))
	if f.Load {
		record("load", adapter.LoadSession(ctx, "session-1", nil))
	} else {
		_, err := adapter.NewSession(ctx, nil)
		record("new", err)
	}
	if f.Mode != "" {
		_, err := adapter.SetMode(ctx, f.Mode)
		record("mode", err)
	}
	if f.Model != "" {
		record("model", adapter.SetModel(ctx, f.Model))
	}
	for _, id := range slices.Sorted(maps.Keys(f.Options)) {
		record("option "+id, adapter.SetConfigOption(ctx, id, f.Options[id]))
	}
	err := adapter.Prompt(streams.WithPromptSubmissionID(ctx, "submission-fixture"), "Explain the fixture.", nil, 1)
	record("prompt", err)
	if err == nil {
		select {
		case <-terminal:
		case <-ctx.Done():
			t.Error("the turn produced no terminal event")
		}
	}
	require.NoError(t, adapter.Close())
	_ = agentOut.Close()
	_ = clientOut.Close()
	<-collected
	script.mu.Lock()
	defer script.mu.Unlock()
	return scrub(t, outcome{Outbound: script.outbound, Events: events, Results: results}, workDir)
}

func toObject(value any) object {
	data, err := json.Marshal(value)
	if err != nil {
		return object{"unencodable": err.Error()}
	}
	var out object
	_ = json.Unmarshal(data, &out)
	return out
}

var occurredAt = regexp.MustCompile(`"occurred_at":"[^"]+"`)

// scrub replaces only the run-specific directory and error times.
func scrub(t *testing.T, result outcome, workDir string) outcome {
	t.Helper()
	data, err := json.Marshal(result)
	require.NoError(t, err)
	// Match the encoded form, which escapes Windows separators.
	encodedDir, err := json.Marshal(workDir)
	require.NoError(t, err)
	data = []byte(strings.ReplaceAll(string(data), strings.Trim(string(encodedDir), `"`), "<workdir>"))
	data = occurredAt.ReplaceAll(data, []byte(`"occurred_at":"<time>"`))
	var out outcome
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func readJSON(t *testing.T, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, into))
}

// goldenDigest hashes a frozen golden with checkout line endings normalized.
func goldenDigest(data []byte) string {
	sum := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
	return hex.EncodeToString(sum[:])
}

// verifyFrozenGoldens checks the checked-in goldens against the recorded
// digests and, when they already exist at the merge base, against that
// committed copy too. Editing an adapter and a golden together therefore still
// fails on later upgrades.
func verifyFrozenGoldens(t *testing.T) {
	t.Helper()
	for name, want := range frozenDigests {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		require.NoError(t, err)
		require.Equal(t, want, goldenDigest(data), "%s is frozen", name)
	}
	// A source archive has no history to compare against.
	rootOut, err := gitOutput("rev-parse", "--show-toplevel")
	if err != nil {
		return
	}
	root := strings.TrimSpace(string(rootOut))
	var base string
	for _, ref := range []string{"origin/main", "main"} {
		out, err := gitOutput("-C", root, "merge-base", "HEAD", ref)
		if err == nil {
			base = strings.TrimSpace(string(out))
			break
		}
	}
	if base == "" {
		return
	}
	for name, want := range frozenDigests {
		path := "apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/" + name
		data, err := gitOutput("-C", root, "show", base+":"+path)
		if err != nil {
			// The baseline was introduced after this merge base.
			continue
		}
		require.Equal(t, want, goldenDigest(data), "%s matches the merge base", name)
	}
}

func gitOutput(args ...string) ([]byte, error) {
	return exec.Command("git", args...).Output()
}

// TestACPCompatibilityBaseline compares every fixture with the output recorded
// on SDK 6e5770a2bfe2. approved.json lists each intended difference with its
// full replacement output, and baseline.json must never be recorded again.
func TestACPCompatibilityBaseline(t *testing.T) {
	if os.Getenv(recordEnv) == "" {
		verifyFrozenGoldens(t)
	}
	var corpus []fixture
	readJSON(t, "corpus.json", &corpus)
	if path := os.Getenv(recordEnv); path != "" {
		recorded := make(map[string]outcome, len(corpus))
		for _, f := range corpus {
			recorded[f.ID] = replay(t, f)
		}
		data, err := json.MarshalIndent(recorded, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, append(data, '\n'), 0o600))
		return
	}
	var baseline map[string]outcome
	readJSON(t, "baseline.json", &baseline)
	var approved map[string]struct {
		Order   string  `json:"order"`
		Reason  string  `json:"reason"`
		Outcome outcome `json:"outcome"`
	}
	readJSON(t, "approved.json", &approved)
	require.Len(t, baseline, len(corpus), "every fixture needs recorded output")
	for _, f := range corpus {
		t.Run(f.ID, func(t *testing.T) {
			want, recorded := baseline[f.ID]
			require.True(t, recorded)
			if change, ok := approved[f.ID]; ok {
				require.NotEmpty(t, change.Order)
				require.NotEmpty(t, change.Reason)
				require.NotEqual(t, want, change.Outcome, "remove an approval that changes nothing")
				want = change.Outcome
			}
			require.Equal(t, want, replay(t, f))
		})
	}
}
