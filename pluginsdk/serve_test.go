package pluginsdk

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	hcplugin "github.com/hashicorp/go-plugin"
	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// fakeAuthorPlugin is a minimal author-facing Plugin used to exercise the
// real go-plugin gRPC + broker wiring end to end (no subprocess spawn —
// hcplugin.TestPluginGRPCConn wires a real unix-socket grpc.Server/Client
// pair with a real GRPCBroker, matching production transport behavior).
type fakeAuthorPlugin struct {
	UnimplementedPlugin
	events  []*Event
	actions []*PluginActionRequest
}

func (p *fakeAuthorPlugin) OnEvent(_ context.Context, e *Event) error {
	p.events = append(p.events, e)
	return nil
}

func (p *fakeAuthorPlugin) HandleWebhook(_ context.Context, req *WebhookRequest) (*WebhookResponse, error) {
	return &WebhookResponse{Status: 200, Body: append([]byte("got:"), req.Body...)}, nil
}

func (p *fakeAuthorPlugin) HandleAction(_ context.Context, req *PluginActionRequest) (*PluginActionResponse, error) {
	p.actions = append(p.actions, req)
	return &PluginActionResponse{Body: append([]byte(req.Context.ActorID+":"), req.Body...), Headers: map[string]string{"Content-Type": "application/json"}}, nil
}

func (*fakeAuthorPlugin) SearchEntityReferences(_ context.Context, req *SearchEntityReferencesRequest) (*SearchEntityReferencesResponse, error) {
	return &SearchEntityReferencesResponse{Candidates: []EntityReferenceCandidate{{ProviderLocalID: req.Source + "-1", Title: "PR 1", Attributes: map[string]any{"query": req.Query}}}}, nil
}

func (*fakeAuthorPlugin) AuthorizeEntityReference(_ context.Context, req *AuthorizeEntityReferenceRequest) (*AuthorizeEntityReferenceResponse, error) {
	return &AuthorizeEntityReferenceResponse{Allowed: req.Purpose == "submission"}, nil
}

func (*fakeAuthorPlugin) ResolveGitCredential(_ context.Context, req *ResolveGitCredentialRequest) (*ResolveGitCredentialResponse, error) {
	return &ResolveGitCredentialResponse{Username: req.ProviderID, Secret: "transient", ExpiresAt: "2026-07-31T12:00:00Z"}, nil
}

func (*fakeAuthorPlugin) GetGitCredentialBinding(_ context.Context, _ *GitCredentialBindingRequest) (*GitCredentialBindingResponse, error) {
	return &GitCredentialBindingResponse{Binding: "connection:7"}, nil
}

func (*fakeAuthorPlugin) StartAuthV2(_ context.Context, req *AuthV2StartRequest) (*AuthV2StartResponse, error) {
	return &AuthV2StartResponse{Success: &AuthV2StartSuccess{
		Attempt: req.Attempt, AuthorizationURL: "https://id.example/oauth2/default/v1/authorize?state=" + req.State,
	}}, nil
}

func (*fakeAuthorPlugin) FinishAuthV2(_ context.Context, req *AuthV2FinishRequest) (*AuthV2FinishResponse, error) {
	return &AuthV2FinishResponse{Success: &AuthV2FinishSuccess{
		Version: AuthV2Version, Attempt: req.Attempt, Issuer: "https://id.example/oauth2/default",
		Subject: "00u7", Email: "a@example.org", EmailVerified: true, DisplayName: "A",
		Groups: &AuthV2GroupSet{Status: AuthV2GroupSetStatusComplete, Values: []string{"team", "platform-admin"}},
	}}, nil
}

func (p *fakeAuthorPlugin) InvokeAgentTool(_ context.Context, req *AgentToolRequest) (*AgentToolResult, error) {
	return &AgentToolResult{
		Text: "called:" + req.Context.TaskID,
		StructuredContent: map[string]any{
			"name": req.Name, "value": req.Arguments["value"],
			"execution_id": req.Context.ExecutionID, "installation_id": req.Context.InstallationID,
			"conversation_revision": req.Context.ConversationRevision,
			"approval_revision":     req.Context.ApprovalRevision,
			"manifest_digest":       req.Context.ManifestDigest,
			"agent_tool_names":      []any{"read_task"},
		},
	}, nil
}

type nilAgentToolPlugin struct{ UnimplementedPlugin }

func (*nilAgentToolPlugin) InvokeAgentTool(context.Context, *AgentToolRequest) (*AgentToolResult, error) {
	return nil, nil
}

func TestGRPCPluginServerRejectsNilAgentToolResult(t *testing.T) {
	server := &grpcPluginServer{impl: &nilAgentToolPlugin{}}
	_, err := server.InvokeAgentTool(context.Background(), &pluginv1.AgentToolRequest{Name: "echo"})
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))
}

// TestServe_EndToEnd exercises the same GRPCPlugin wiring Serve() (plugin
// side) and kandev's runtime manager (host side, via plugin.NewClient)
// use, over a real go-plugin gRPC connection + broker
// (hcplugin.TestPluginGRPCConn). It covers both Plugin RPCs plus the
// Host broker round trip (§3/§4 of docs/plans/plugins/GRPC-CONTRACT.md).
func TestServe_EndToEnd(t *testing.T) {
	author := &fakeAuthorPlugin{}
	hostImpl := &recordingHost{
		getStateFn: func(_ context.Context, scope, scopeID, key string) (map[string]any, bool, error) {
			if scope == "task" && scopeID == "t1" && key == "k1" {
				return map[string]any{"greeting": "hi"}, true, nil
			}
			return nil, false, nil
		},
	}
	// hcplugin.TestPluginGRPCConn dispenses/serves the SAME Plugin value on
	// both ends of the harness (there's no real process boundary), so one
	// GRPCPlugin with both Impl and Host set plays both roles: GRPCServer
	// runs as the "plugin subprocess" would, GRPCClient runs as "kandev"
	// would. In production these are two separate processes each setting
	// only one of Impl/Host.
	gp := &GRPCPlugin{Impl: author, Host: hostImpl, HostDialTimeout: 5 * time.Second}

	client, server := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		PluginMapKey: gp,
	})
	defer func() { _ = client.Close() }()
	defer server.Stop()

	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	remote, ok := raw.(*RemotePlugin)
	require.True(t, ok, "Dispense(%q) should return *RemotePlugin, got %T", PluginMapKey, raw)

	t.Run("DeliverEvent", func(t *testing.T) {
		err := remote.DeliverEvent(context.Background(), &Event{
			EventID:   "e1",
			EventType: "task.created",
			Payload:   map[string]any{"a": float64(1)},
		})
		require.NoError(t, err)
		require.Len(t, author.events, 1)
		require.Equal(t, "e1", author.events[0].EventID)
		require.Equal(t, map[string]any{"a": float64(1)}, author.events[0].Payload)
	})

	t.Run("HandleWebhook", func(t *testing.T) {
		resp, err := remote.HandleWebhook(context.Background(), &WebhookRequest{Body: []byte("hi")})
		require.NoError(t, err)
		require.Equal(t, int32(200), resp.Status)
		require.Equal(t, []byte("got:hi"), resp.Body)
	})

	t.Run("OptionalPluginExtensions", func(t *testing.T) {
		action, err := remote.HandleAction(context.Background(), &PluginActionRequest{
			ActionKey: "connection.get",
			Context: VerifiedActionContext{
				ActorID: "user-1", WorkspaceID: "ws-1", TaskID: "task-1",
				RepositoryID: "repository-1", SessionID: "session-1", HeadBranch: "feature/native-create",
			},
			Body: []byte(`{"connected":true}`),
		})
		require.NoError(t, err)
		require.Equal(t, []byte(`user-1:{"connected":true}`), action.Body)
		require.Equal(t, "application/json", action.Headers["Content-Type"])
		require.Equal(t, "session-1", author.actions[0].Context.SessionID)
		require.Equal(t, "feature/native-create", author.actions[0].Context.HeadBranch)

		search, err := remote.SearchEntityReferences(context.Background(), &SearchEntityReferencesRequest{Source: "bitbucket", WorkspaceID: "ws-1", Query: "build", Limit: 5})
		require.NoError(t, err)
		require.Equal(t, []EntityReferenceCandidate{{ProviderLocalID: "bitbucket-1", Title: "PR 1", Attributes: map[string]any{"query": "build"}}}, search.Candidates)

		authorized, err := remote.AuthorizeEntityReference(context.Background(), &AuthorizeEntityReferenceRequest{Source: "bitbucket", WorkspaceID: "ws-1", Purpose: "submission", Reference: map[string]any{"id": "1"}})
		require.NoError(t, err)
		require.True(t, authorized.Allowed)

		credential, err := remote.ResolveGitCredential(context.Background(), &ResolveGitCredentialRequest{ProviderID: "bitbucket", WorkspaceID: "ws-1", Host: "bitbucket.org", Path: "/team/repo.git"})
		require.NoError(t, err)
		require.Equal(t, &ResolveGitCredentialResponse{Username: "bitbucket", Secret: "transient", ExpiresAt: "2026-07-31T12:00:00Z"}, credential)

		binding, err := remote.GetGitCredentialBinding(context.Background(), &GitCredentialBindingRequest{ProviderID: "bitbucket", WorkspaceID: "ws-1", Host: "bitbucket.org", Path: "/team/repo.git"})
		require.NoError(t, err)
		require.Equal(t, "connection:7", binding.Binding)

		startReq := &AuthV2StartRequest{
			Version: AuthV2Version, Binding: "b7", Revision: 4, Attempt: "a9",
			Issuer: "https://id.example/oauth2/default", ClientID: "web7",
			RedirectURI: "https://team.example/api/v1/sso/b7/callback", State: "r1", Nonce: "n2", GroupClaim: "groups",
		}
		start, err := remote.StartAuthV2(context.Background(), startReq)
		require.NoError(t, err)
		require.Equal(t, &AuthV2StartSuccess{
			Attempt: "a9", AuthorizationURL: "https://id.example/oauth2/default/v1/authorize?state=r1",
		}, start.Success)
		require.Nil(t, start.Error)

		finishReq := &AuthV2FinishRequest{Version: AuthV2Version, Binding: "b7", Revision: 4, Attempt: "a9", State: "r1", Code: "q4"}
		finish, err := remote.FinishAuthV2(context.Background(), finishReq)
		require.NoError(t, err)
		require.Equal(t, &AuthV2FinishSuccess{
			Version: AuthV2Version, Attempt: "a9", Issuer: "https://id.example/oauth2/default",
			Subject: "00u7", Email: "a@example.org", EmailVerified: true, DisplayName: "A",
			Groups: &AuthV2GroupSet{Status: AuthV2GroupSetStatusComplete, Values: []string{"team", "platform-admin"}},
		}, finish.Success)
		require.Nil(t, finish.Error)
	})

	t.Run("InvokeAgentTool", func(t *testing.T) {
		resp, err := remote.InvokeAgentTool(context.Background(), &AgentToolRequest{
			InvocationID: "inv-1", Name: "echo", Arguments: map[string]any{"value": "ok"},
			Context: AgentToolContext{
				TaskID: "task-1", SessionID: "session-1", WorkspaceID: "workspace-1", Surface: "managed-conversation",
				ExecutionID: "execution-1", InstallationID: "installation-1", ConversationRevision: 4,
				ApprovalRevision: 7, ManifestDigest: "manifest-digest", AgentToolNames: []string{"read_task"},
			},
		})
		require.NoError(t, err)
		require.Equal(t, "called:task-1", resp.Text)
		require.Equal(t, "echo", resp.StructuredContent["name"])
		require.Equal(t, "execution-1", resp.StructuredContent["execution_id"])
		require.Equal(t, "installation-1", resp.StructuredContent["installation_id"])
		require.Equal(t, float64(4), resp.StructuredContent["conversation_revision"])
		require.Equal(t, float64(7), resp.StructuredContent["approval_revision"])
		require.Equal(t, "manifest-digest", resp.StructuredContent["manifest_digest"])
		require.Equal(t, []any{"read_task"}, resp.StructuredContent["agent_tool_names"])
	})

	t.Run("HostBrokerRoundTrip", func(t *testing.T) {
		require.Eventually(t, func() bool {
			return author.Host() != nil
		}, 5*time.Second, 10*time.Millisecond, "Serve-equivalent GRPCServer should inject Host via the broker")

		value, found, err := author.Host().GetState(context.Background(), "task", "t1", "k1")
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, map[string]any{"greeting": "hi"}, value)

		_, found, err = author.Host().GetState(context.Background(), "task", "t1", "missing")
		require.NoError(t, err)
		require.False(t, found)
	})
}

// TestServe_LegacyPluginGetsClearUnsupportedExtensionErrors confirms that
// adding optional RPCs does not force existing Plugin implementations to add
// methods. Calls to an extension they did not opt into fail explicitly rather
// than looking like transport failure or a successful empty response.
func TestServe_LegacyPluginGetsClearUnsupportedExtensionErrors(t *testing.T) {
	gp := &GRPCPlugin{Impl: &UnimplementedPlugin{}}
	client, server := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		PluginMapKey: gp,
	})
	defer func() { _ = client.Close() }()
	defer server.Stop()

	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	remote, ok := raw.(*RemotePlugin)
	require.True(t, ok)

	_, err = remote.HandleAction(context.Background(), &PluginActionRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement action handler")

	_, err = remote.SearchEntityReferences(context.Background(), &SearchEntityReferencesRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement entity reference searcher")

	_, err = remote.AuthorizeEntityReference(context.Background(), &AuthorizeEntityReferenceRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement entity reference authorizer")

	_, err = remote.ResolveGitCredential(context.Background(), &ResolveGitCredentialRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement git credential resolver")

	_, err = remote.GetGitCredentialBinding(context.Background(), &GitCredentialBindingRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement git credential binder")

	_, err = remote.StartAuthV2(context.Background(), &AuthV2StartRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement auth v2 handler")

	_, err = remote.FinishAuthV2(context.Background(), &AuthV2FinishRequest{})
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Contains(t, err.Error(), "plugin does not implement auth v2 handler")
}

type errorAuthV2Plugin struct {
	UnimplementedPlugin
}

func (*errorAuthV2Plugin) StartAuthV2(_ context.Context, req *AuthV2StartRequest) (*AuthV2StartResponse, error) {
	if req.Attempt == "mixed" {
		return &AuthV2StartResponse{Success: &AuthV2StartSuccess{}, Error: &AuthV2Error{Error: "unavailable"}}, nil
	}
	return &AuthV2StartResponse{Error: &AuthV2Error{Error: "unavailable"}}, nil
}

func (*errorAuthV2Plugin) FinishAuthV2(_ context.Context, req *AuthV2FinishRequest) (*AuthV2FinishResponse, error) {
	if req.Attempt == "mixed" {
		return &AuthV2FinishResponse{Success: &AuthV2FinishSuccess{}, Error: &AuthV2Error{Error: "unavailable"}}, nil
	}
	return &AuthV2FinishResponse{Error: &AuthV2Error{Error: "invalid_token"}}, nil
}

func TestServe_AuthV2ErrorOneofRoundTrip(t *testing.T) {
	plugin := &errorAuthV2Plugin{}
	client, server := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		PluginMapKey: &GRPCPlugin{Impl: plugin},
	})
	defer func() { _ = client.Close() }()
	defer server.Stop()
	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	remote := raw.(*RemotePlugin)

	start, err := remote.StartAuthV2(context.Background(), &AuthV2StartRequest{Version: 2})
	require.NoError(t, err)
	require.Nil(t, start.Success)
	require.Equal(t, &AuthV2Error{Error: "unavailable"}, start.Error)

	finish, err := remote.FinishAuthV2(context.Background(), &AuthV2FinishRequest{Version: 2})
	require.NoError(t, err)
	require.Nil(t, finish.Success)
	require.Equal(t, &AuthV2Error{Error: "invalid_token"}, finish.Error)

	start, err = remote.StartAuthV2(context.Background(), &AuthV2StartRequest{Version: 2, Attempt: "mixed"})

	require.Equal(t, codes.Internal, status.Code(err))
	require.Nil(t, start)
	finish, err = remote.FinishAuthV2(context.Background(), &AuthV2FinishRequest{Version: 2, Attempt: "mixed"})
	require.Equal(t, codes.Internal, status.Code(err))
	require.Nil(t, finish)
}

func TestServe_ManagedAgentInputHostMethodsRoundTrip(t *testing.T) {
	author := &fakeAuthorPlugin{}
	hostImpl := &exactHostFixture{}
	gp := &GRPCPlugin{Impl: author, Host: hostImpl, HostDialTimeout: 5 * time.Second}
	client, server := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{PluginMapKey: gp})
	defer func() { _ = client.Close() }()
	defer server.Stop()

	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	_, ok := raw.(*RemotePlugin)
	require.True(t, ok)
	require.Eventually(t, func() bool { return author.Host() != nil }, 5*time.Second, 10*time.Millisecond)

	exact, ok := HostV2(author.Host())
	require.True(t, ok)
	manager := exact.ManagedAgentConversations()

	enqueue := ManagedAgentInputEnqueue{
		RequestID: "request-enqueue", IdempotencyKey: "idempotency-enqueue", WorkspaceID: "workspace-1",
		InstanceKey: "lead", ExpectedConversationRevision: 4, ApprovalRevision: 7, ManifestDigest: "digest-7",
		OccurrenceKey: "occurrence-human-1", Origin: ManagedAgentInputHuman, Payload: "Please review task 42",
	}
	result, receipt, err := manager.EnqueueInput(context.Background(), enqueue)
	require.NoError(t, err)
	require.Equal(t, CommandApplied, result.Status)
	require.Equal(t, ManagedAgentInputReceipt{
		HostInputID: "input-1", OccurrenceKey: enqueue.OccurrenceKey, Sequence: 11,
		Origin: ManagedAgentInputHuman, Payload: enqueue.Payload, ConversationRevision: 4,
		State: ManagedAgentInputAccepted, CreatedAt: "2026-09-25T12:00:00Z",
		UpdatedAt: "2026-09-25T12:00:00Z", QueueEntryID: "queue-1",
	}, receipt)
	require.Equal(t, enqueue, hostImpl.managed.lastEnqueue)

	getQuery := ManagedAgentInputQuery{
		WorkspaceID: "workspace-1", InstanceKey: "lead", HostInputID: "input-1",
		ApprovalRevision: 7, ManifestDigest: "digest-7",
	}
	got, err := manager.GetInput(context.Background(), getQuery)
	require.NoError(t, err)
	require.Equal(t, getQuery, hostImpl.managed.lastGet)
	require.Equal(t, ManagedAgentInputReceipt{
		HostInputID: "input-1", OccurrenceKey: "occurrence-1", Sequence: 11,
		Origin: ManagedAgentInputHuman, Payload: "queued text", ConversationRevision: 4,
		State: ManagedAgentInputRunning, CreatedAt: "2026-09-25T12:00:00Z",
		UpdatedAt: "2026-09-25T12:01:00Z", QueueEntryID: "queue-1",
		ExecutionID: "execution-1", TurnID: "turn-1",
	}, got)

	listQuery := ManagedAgentInputListQuery{
		WorkspaceID: "workspace-1", InstanceKey: "lead", SequenceCursor: 9, Limit: 17,
		ApprovalRevision: 7, ManifestDigest: "digest-7",
	}
	page, err := manager.ListInputs(context.Background(), listQuery)
	require.NoError(t, err)
	require.Equal(t, listQuery, hostImpl.managed.lastList)
	require.Equal(t, ManagedAgentInputPage{
		Inputs: []ManagedAgentInputReceipt{{
			HostInputID: "input-2", OccurrenceKey: "occurrence-2", Sequence: 10,
			Origin: ManagedAgentInputPeriodic, Payload: "tick", CoalesceKey: "schedule-1",
			ConversationRevision: 6, State: ManagedAgentInputCompleted,
			CreatedAt: "2026-09-25T12:02:00Z", UpdatedAt: "2026-09-25T12:03:00Z",
			QueueEntryID: "queue-2", ExecutionID: "execution-2", TurnID: "turn-2", SupersededBy: "input-3",
		}},
		NextSequenceCursor: 10, HasMore: true,
	}, page)

	cancel := ManagedAgentInputCancel{
		RequestID: "request-cancel", IdempotencyKey: "idempotency-cancel", WorkspaceID: "workspace-1",
		InstanceKey: "lead", HostInputID: "input-1", ExpectedConversationRevision: 4,
		ExpectedExecutionID: "execution-1", ApprovalRevision: 7, ManifestDigest: "digest-7",
	}
	result, cancelled, err := manager.CancelInput(context.Background(), cancel)
	require.NoError(t, err)
	require.Equal(t, CommandApplied, result.Status)
	require.Equal(t, cancel, hostImpl.managed.lastCancel)
	require.Equal(t, ManagedAgentInputReceipt{
		HostInputID: cancel.HostInputID, OccurrenceKey: "occurrence-1", Sequence: 11,
		Origin: ManagedAgentInputHuman, Payload: "queued text", ConversationRevision: 4,
		State: ManagedAgentInputCancelled, CreatedAt: "2026-09-25T12:00:00Z",
		UpdatedAt: "2026-09-25T12:04:00Z", QueueEntryID: "queue-1",
		ExecutionID: "execution-1", TurnID: "turn-1",
	}, cancelled)

	dispatch := ManagedAgentConversationDispatch{
		RequestID: "request-dispatch", IdempotencyKey: "idempotency-dispatch", WorkspaceID: "workspace-1",
		InstanceKey: "lead", ExpectedConversationRevision: 4, ApprovalRevision: 7, ManifestDigest: "digest-7",
		OccurrenceKey: "occurrence-automation-1", Origin: ManagedAgentInputAutomation, Payload: "Inspect assigned work",
	}
	result, dispatchStatus, conversation, err := manager.Dispatch(context.Background(), dispatch)
	require.NoError(t, err)
	require.Equal(t, dispatch, hostImpl.managed.lastDispatch)
	require.Equal(t, CommandConflict, result.Status)
	require.Equal(t, ManagedAgentDispatchBusy, dispatchStatus)
	require.Equal(t, "task-managed-1", conversation.TaskID)
	require.Equal(t, "workspace-1", conversation.WorkspaceID)
}

type classifiedHost struct {
	*recordingHost
	enabled bool
}

func (h *classifiedHost) HostCallContextEnabled() bool { return h.enabled }

func (h *classifiedHost) ValidateHostCallContext(context.Context, bool) error { return nil }

func (h *classifiedHost) UsageHistory() UsageHistoryReader {
	return &recordingUsageHistoryReader{}
}

type hostCallProbe struct {
	UnimplementedPlugin
	mu      sync.Mutex
	host    Host
	results chan probeResult
}

type probeResult struct {
	call string
	err  error
}

func (p *hostCallProbe) SetHost(host Host) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.host = host
}

func (p *hostCallProbe) OnEvent(ctx context.Context, event *Event) error {
	p.mu.Lock()
	host := p.host
	p.mu.Unlock()
	if host == nil {
		return status.Error(codes.Unavailable, "host not injected")
	}
	call, _ := event.Payload["call"].(string)
	if call == "reference-visibility" {
		incoming, _ := metadata.FromIncomingContext(ctx)
		if refs := incoming.Get(pluginCallMetadata); len(refs) != 0 {
			p.results <- probeResult{call: call, err: status.Error(codes.Internal, "call reference visible in metadata")}
			return nil
		}
		if get, ok := ctx.Value(pluginHandlerReferenceKey{}).(pluginHandlerReference); ok {
			if ref := get(); ref != "" && strings.Contains(fmt.Sprint(ctx), ref) {
				p.results <- probeResult{call: call, err: status.Error(codes.Internal, "call reference visible in context string")}
				return nil
			}
		}
		p.results <- probeResult{call: call}
		return nil
	}
	use := ctx
	switch call {
	case "background-preview", "background-task", "dropped-task", "background-usage":
		use = context.Background()
	}
	var err error
	if call == "background-preview" {
		manager, ok := PluginOwnedTaskTrees(host)
		if !ok {
			return status.Error(codes.Unavailable, "plugin-owned task trees are unavailable")
		}
		_, err = manager.Preview(use, "root")
	} else if call == "background-usage" {
		history, ok := HostUsageHistory(host)
		if !ok {
			return status.Error(codes.Unavailable, "retained usage history is unavailable")
		}
		_, err = history.ListTargets(use, UsageCollectionTargetQueryV1{WorkspaceID: "workspace-1", Limit: 200})
		if err == nil {
			_, err = history.Report(use, UsageObservationBatchV1{SchemaVersion: UsageObservationSchemaVersionV1})
		}
	} else {
		_, err = host.Tasks().Get(use, "task-1")
	}
	p.results <- probeResult{call: call, err: err}
	return nil
}

func TestHostCallContextClassificationCoversHostService(t *testing.T) {
	methods := map[string]struct{}{}
	for _, method := range pluginv1.Host_ServiceDesc.Methods {
		methods["/"+pluginv1.Host_ServiceDesc.ServiceName+"/"+method.MethodName] = struct{}{}
	}
	for _, stream := range pluginv1.Host_ServiceDesc.Streams {
		methods["/"+pluginv1.Host_ServiceDesc.ServiceName+"/"+stream.StreamName] = struct{}{}
	}
	for method := range methods {
		_, required := hostCallCallerRequired[method]
		_, exempt := hostCallCallerExempt[method]
		if required == exempt {
			t.Errorf("%s must be classified exactly once", method)
		}
	}
	for method := range hostCallCallerRequired {
		require.Contains(t, methods, method, "required %s is not a Host method", method)
	}
	for method := range hostCallCallerExempt {
		require.Contains(t, methods, method, "exempt %s is not a Host method", method)
	}
}

func TestHostCallContextClassifiesCapabilityVersusConversationCalls(t *testing.T) {
	for _, method := range []string{
		pluginv1.Host_PreviewPluginOwnedTaskTree_FullMethodName,
		pluginv1.Host_ListManagedAgentConversationsExact_FullMethodName,
		pluginv1.Host_ReplaceAgentProfileModel_FullMethodName,
		pluginv1.Host_GetState_FullMethodName,
		pluginv1.Host_ListStateKeys_FullMethodName,
		pluginv1.Host_ListSessionUsage_FullMethodName,
		pluginv1.Host_ListUsageCollectionTargetsV1_FullMethodName,
		pluginv1.Host_ReportUsageObservationsV1_FullMethodName,
		pluginv1.Host_BeginUsageOwnershipGenerationV1_FullMethodName,
		pluginv1.Host_StageUsageOwnershipManifestV1_FullMethodName,
		pluginv1.Host_StageUsageOwnershipClaimsV1_FullMethodName,
		pluginv1.Host_SealUsageOwnershipGenerationV1_FullMethodName,
		pluginv1.Host_GetUsageOwnershipGenerationReceiptV1_FullMethodName,
		pluginv1.Host_AbortUsageOwnershipGenerationV1_FullMethodName,
	} {
		require.False(t, hostOperationNeedsCaller(method), "%s keeps native capability authority", method)
	}
	for _, method := range []string{
		pluginv1.Host_ListTasksExact_FullMethodName,
		pluginv1.Host_ListTaskUsageExact_FullMethodName,
		pluginv1.Host_UpdateTaskExact_FullMethodName,
		pluginv1.Host_SendMessage_FullMethodName,
	} {
		require.True(t, hostOperationNeedsCaller(method), "%s carries conversation domain authority", method)
	}
	require.True(t, hostOperationNeedsCaller("/kandev.plugin.v1.Host/UnknownFutureMethod"), "unknown Host methods fail closed")
}

func TestHostCallContextBackgroundKeepsCapabilityAuthority(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	require.NoError(t, runHostCallProbe(t, remote, plugin, "background-preview"))
}

func TestHostCallContextBackgroundUsageCallsKeepCapabilityAuthority(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	require.NoError(t, runHostCallProbe(t, remote, plugin, "background-usage"))
}

func TestHostCallContextBackgroundDomainCallsStayClosed(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	err := runHostCallProbe(t, remote, plugin, "background-task")
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestHostCallContextDroppedHandlerContextStaysClosed(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	err := runHostCallProbe(t, remote, plugin, "dropped-task")
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestHostCallContextHandlerCannotSeeCallReference(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	require.NoError(t, runHostCallProbe(t, remote, plugin, "reference-visibility"))
}

func TestHostCallContextForwardedHandlerContextReachesHost(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, true)
	err := runHostCallProbe(t, remote, plugin, "forward-task")
	require.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestHostCallContextOffKeepsNativeBackground(t *testing.T) {
	remote, plugin := newHostCallProbeHarness(t, false)
	err := runHostCallProbe(t, remote, plugin, "background-task")
	require.Equal(t, codes.Unimplemented, status.Code(err))
}

func newHostCallProbeHarness(t *testing.T, enabled bool) (*RemotePlugin, *hostCallProbe) {
	t.Helper()
	host := &classifiedHost{recordingHost: &recordingHost{taskTrees: recordingTaskTreeManager{}}, enabled: enabled}
	plugin := &hostCallProbe{}
	gp := &GRPCPlugin{Impl: plugin, Host: host, HostDialTimeout: 5 * time.Second}
	client, _ := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		PluginMapKey: gp,
	})
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	remote, ok := raw.(*RemotePlugin)
	require.True(t, ok, "Dispense(%q) should return *RemotePlugin, got %T", PluginMapKey, raw)
	require.Eventually(t, func() bool {
		plugin.mu.Lock()
		defer plugin.mu.Unlock()
		return plugin.host != nil
	}, 5*time.Second, 10*time.Millisecond, "plugin should receive the Host broker client")
	return remote, plugin
}

func runHostCallProbe(t *testing.T, remote *RemotePlugin, plugin *hostCallProbe, call string) error {
	t.Helper()
	plugin.results = make(chan probeResult, 1)
	require.NoError(t, remote.DeliverEvent(context.Background(), &Event{
		EventID: call, EventType: "probe", Payload: map[string]any{"call": call},
	}))
	select {
	case result := <-plugin.results:
		require.Equal(t, call, result.call)
		return result.err
	case <-time.After(5 * time.Second):
		t.Fatal("probe timed out")
		return nil
	}
}

type rawAuthV2Server struct {
	pluginv1.UnimplementedPluginServer
	response *pluginv1.FinishAuthV2Response
	start    *pluginv1.StartAuthV2Response
}

func (s *rawAuthV2Server) StartAuthV2(context.Context, *pluginv1.StartAuthV2Request) (*pluginv1.StartAuthV2Response, error) {
	return s.start, nil
}

func (s *rawAuthV2Server) FinishAuthV2(context.Context, *pluginv1.FinishAuthV2Request) (*pluginv1.FinishAuthV2Response, error) {
	return s.response, nil
}

func TestRemotePluginAuthV2BoundsEncodedResponseBeforeDecode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		size    int
		wantErr codes.Code
	}{
		{name: "exact 128 KiB", size: AuthV2MaxResponseBytes},
		{name: "one byte over 128 KiB", size: AuthV2MaxResponseBytes + 1, wantErr: codes.ResourceExhausted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			startSuccess := &pluginv1.StartAuthV2Success{Attempt: "a9"}
			startResponse := &pluginv1.StartAuthV2Response{Result: &pluginv1.StartAuthV2Response_Success{Success: startSuccess}}
			sizeAuthV2Response(t, startResponse, &startSuccess.AuthorizationUrl, tc.size)
			response := rawFinishResponseWithSize(t, tc.size)
			require.Equal(t, tc.size, proto.Size(response))
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			server := grpc.NewServer()
			pluginv1.RegisterPluginServer(server, &rawAuthV2Server{response: response, start: startResponse})
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(server.Stop)
			conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })
			remote := &RemotePlugin{client: pluginv1.NewPluginClient(conn)}

			start, err := remote.StartAuthV2(t.Context(), &AuthV2StartRequest{Version: 2})
			require.Equal(t, tc.wantErr, status.Code(err))
			if tc.wantErr == codes.OK {
				require.NotNil(t, start.Success)
				require.Equal(t, startSuccess.AuthorizationUrl, start.Success.AuthorizationURL)
			} else {
				require.Nil(t, start)
			}
			got, err := remote.FinishAuthV2(context.Background(), &AuthV2FinishRequest{Version: 2})
			if tc.wantErr != codes.OK {
				require.Equal(t, tc.wantErr, status.Code(err))
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Success)
			require.Equal(t, response.GetSuccess().GetDisplayName(), got.Success.DisplayName)
		})
	}
}

func rawFinishResponseWithSize(t *testing.T, target int) *pluginv1.FinishAuthV2Response {
	t.Helper()
	success := &pluginv1.FinishAuthV2Success{
		Version: 2, Attempt: "a9", Issuer: "https://id.example/oauth2/default",
		Subject: "00u7", Email: "a@example.org", EmailVerified: true, DisplayName: "x",
		Groups: &pluginv1.AuthV2GroupSet{Status: pluginv1.AuthV2GroupSetStatus_AUTH_V2_GROUP_SET_STATUS_COMPLETE},
	}
	response := &pluginv1.FinishAuthV2Response{Result: &pluginv1.FinishAuthV2Response_Success{Success: success}}
	sizeAuthV2Response(t, response, &success.DisplayName, target)
	return response
}

func sizeAuthV2Response(t *testing.T, response proto.Message, field *string, target int) {
	t.Helper()
	*field = strings.Repeat("a", target)
	*field = (*field)[:target-(proto.Size(response)-target)]
	require.Equal(t, target, proto.Size(response))
}
