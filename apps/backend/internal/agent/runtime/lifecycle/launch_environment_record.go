package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

// LaunchEnvironmentRecordStore persists one launch record per session.
type LaunchEnvironmentRecordStore interface {
	PutSessionLaunchEnvironment(ctx context.Context, sessionID, executionID string, record []byte) (bool, error)
	GetSessionLaunchEnvironment(ctx context.Context, sessionID string) ([]byte, bool, error)
}

// SetLaunchEnvironmentRecordStore enables per-session launch records.
func (m *Manager) SetLaunchEnvironmentRecordStore(store LaunchEnvironmentRecordStore) {
	m.launchEnvironmentStore = store
}

// launchEnvironmentCapture holds the pre-resolution direct secret revisions
// and transient per-delivery slot evidence for one launch record. Slot
// evidence is never attached to a Definition, serialized or logged.
type launchEnvironmentCapture struct {
	manager         *Manager
	sessionID       string
	executionID     string
	environmentID   string
	launchUserID    string
	automationRunID string
	definitions     []runtimeenv.Definition
	directRevision  runtimeenv.RevisionFunc
	policy          *runtimeenv.ProviderPolicy
	slots           runtimeenv.SlotResolutions
	incomplete      bool
}

// beginLaunchEnvironmentCapture collects the launch inputs and reads direct
// secret revisions before any value is delivered. A failure disables recording
// without failing the launch.
func (m *Manager) beginLaunchEnvironmentCapture(
	ctx context.Context,
	executionID string,
	req *LaunchRequest,
	profileInfo *AgentProfileInfo,
	policy *runtimeenv.ProviderPolicy,
) *launchEnvironmentCapture {
	if m.launchEnvironmentStore == nil || !shouldCaptureLaunchEnvironmentRecord(req) || executionID == "" {
		return nil
	}
	definitions := append([]runtimeenv.Definition(nil), req.EnvironmentDefinitions...)
	if profileInfo != nil {
		appendProfileDefinitions(&definitions, profileInfo.EnvVars, runtimeenv.OriginAgentProfile)
	}
	definitions = runtimeenv.EffectiveIndexedDefinitions(definitions)
	revision, err := m.secretValueRevisions(ctx, definitions)
	if err != nil {
		m.logLaunchEnvironmentRecordFailure(req.SessionID, "fingerprint")
		return nil
	}
	return &launchEnvironmentCapture{
		manager: m, sessionID: req.SessionID, executionID: executionID, environmentID: req.TaskEnvironmentID,
		launchUserID: launchActorUserID(ctx), automationRunID: automationRunIDForLaunch(req),
		definitions: definitions, directRevision: revision, policy: policy,
		slots: runtimeenv.SlotResolutions{},
	}
}

// recordSlot records one effective slot delivery. Incomplete or inconsistent
// evidence disables the whole record so the session stays unverifiable.
func (c *launchEnvironmentCapture) recordSlot(definition runtimeenv.Definition, delivery workspaceSlotDelivery) {
	if c == nil {
		return
	}
	if delivery.workspaceID == "" || delivery.targetID == "" || delivery.revision == "" {
		c.incomplete = true
		return
	}
	key := runtimeenv.SlotResolutionKey{Key: definition.Key, SlotID: definition.WorkspaceSecretSlotID}
	next := runtimeenv.SlotResolution{
		WorkspaceID: delivery.workspaceID, TargetID: delivery.targetID, Revision: delivery.revision,
	}
	if existing, ok := c.slots[key]; ok && existing != next {
		c.incomplete = true
		return
	}
	c.slots[key] = next
}

// finalize builds the record only after successful resolution and discards all
// transient evidence after hashing.
func (c *launchEnvironmentCapture) finalize() *runtimeenv.LaunchRecord {
	if c == nil {
		return nil
	}
	slots := c.slots
	c.slots = nil
	if c.incomplete {
		c.manager.logLaunchEnvironmentRecordFailure(c.sessionID, "fingerprint")
		return nil
	}
	record, err := runtimeenv.NewLaunchRecordWithSlots(c.definitions, c.directRevision, slots, c.policy)
	if err != nil {
		c.manager.logLaunchEnvironmentRecordFailure(c.sessionID, "fingerprint")
		return nil
	}
	record.ExecutionID = c.executionID
	record.EnvironmentID = c.environmentID
	record.LaunchUserID = c.launchUserID
	record.AutomationRunID = c.automationRunID
	return &record
}

func (c *launchEnvironmentCapture) discard() {
	if c != nil {
		c.slots = nil
	}
}

// newLaunchEnvironmentRecord fingerprints the user-manageable definitions as
// the reset-needed check collects them: repository bindings and executor
// profile values from the launch request plus agent profile values, filtered
// by the launch's provider policy. A failure is logged and leaves the launch
// unrecorded.
func (m *Manager) newLaunchEnvironmentRecord(
	ctx context.Context,
	executionID string,
	req *LaunchRequest,
	profileInfo *AgentProfileInfo,
	policy *runtimeenv.ProviderPolicy,
) *runtimeenv.LaunchRecord {
	capture := m.beginLaunchEnvironmentCapture(ctx, executionID, req, profileInfo, policy)
	if capture == nil {
		return nil
	}
	return capture.finalize()
}

// shouldCaptureLaunchEnvironmentRecord reports whether the launch can deliver a
// complete environment. Whether a Kubernetes resume starts replacement compute
// is known only after the executor runs, so it captures a candidate.
func shouldCaptureLaunchEnvironmentRecord(req *LaunchRequest) bool {
	if req == nil || req.SessionID == "" || req.TaskEnvironmentID == "" {
		return false
	}
	return deliversCompleteEnvironment(req) || req.ExecutorType == string(models.ExecutorTypeKubernetes)
}

// deliversCompleteEnvironment reports a fresh launch, or a resume into an
// environment the launch provisions. Any other resume can keep values from an
// earlier launch.
func deliversCompleteEnvironment(req *LaunchRequest) bool {
	if req.TaskEnvironmentProvisioned {
		return true
	}
	return req.ACPSessionID == "" && req.PreviousExecutionID == "" && req.CandidateExecutionID == "" &&
		req.RecoveryAction == "" && (!req.IsPassthrough || !req.ResumePassthrough)
}

// secretValueRevisions reads the value revision of every referenced secret
// without decrypting it. Without a revision reader, secret identities are
// fingerprinted without value revisions.
func (m *Manager) secretValueRevisions(ctx context.Context, definitions []runtimeenv.Definition) (runtimeenv.RevisionFunc, error) {
	reader, ok := m.secretStore.(secrets.ValueRevisionReader)
	if !ok {
		return nil, nil
	}
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, definition := range definitions {
		if definition.WorkspaceSecretSlotID != "" || definition.SecretID == "" || !runtimeenv.UserManageableOrigin(definition.Origin) {
			continue
		}
		if _, dup := seen[definition.SecretID]; !dup {
			seen[definition.SecretID] = struct{}{}
			ids = append(ids, definition.SecretID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	revisions, err := reader.ValueRevisions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read secret value revisions: %w", err)
	}
	return func(definition runtimeenv.Definition) string { return revisions[definition.SecretID] }, nil
}

// persistLaunchEnvironmentRecord stores a registered launch's record. A
// failed write is logged; the launch proceeds and the session keeps its
// previous record.
func (m *Manager) persistLaunchEnvironmentRecord(
	ctx context.Context,
	execution *AgentExecution,
	record *runtimeenv.LaunchRecord,
) {
	if execution == nil || record == nil || execution.SessionID == "" || execution.ID == "" ||
		execution.TaskEnvironmentID == "" || record.ExecutionID != execution.ID ||
		record.EnvironmentID != execution.TaskEnvironmentID {
		return
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		m.logLaunchEnvironmentRecordFailure(execution.SessionID, "encode")
		return
	}
	_, err = m.launchEnvironmentStore.PutSessionLaunchEnvironment(ctx, execution.SessionID, execution.ID, encoded)
	if err != nil {
		m.logLaunchEnvironmentRecordFailure(execution.SessionID, "write")
	}
}

// recordLaunchEnvironment stores what the registered launch received: its own
// record when it delivered a complete environment, otherwise the baseline of
// the execution it resumes.
func (m *Manager) recordLaunchEnvironment(ctx context.Context, execution *AgentExecution, req *LaunchRequest) {
	complete := deliversCompleteEnvironment(req) || execution.provisionedEnvironment
	if complete && req.launchEnvironmentRecord != nil {
		m.persistLaunchEnvironmentRecord(ctx, execution, req.launchEnvironmentRecord)
		return
	}
	if req.PreviousExecutionID != "" {
		m.persistResumedLaunchEnvironmentRecord(ctx, execution, req.PreviousExecutionID)
	}
}

// persistResumedLaunchEnvironmentRecord carries the predecessor's baseline to
// the execution that won a warm resume without recapturing it. A reattached
// process keeps the environment it was given. A replacement process receives
// current values merged over a possibly reused environment, so keys removed
// since the earlier launch can remain: its carried baseline reports
// differences but never verifies a match.
func (m *Manager) persistResumedLaunchEnvironmentRecord(
	ctx context.Context,
	execution *AgentExecution,
	previousExecutionID string,
) {
	if execution == nil {
		return
	}
	reattached := execution.startupDispositionSnapshot() == AgentStartupReattachedExisting
	m.carryLaunchEnvironmentRecord(ctx, execution, previousExecutionID, !reattached)
}

// carryLaunchEnvironmentRecordToWorkspace keeps the session's baseline when a
// workspace-only execution replaces the registered execution. A later agent
// start on that execution is a new process, so the baseline cannot verify a
// match.
func (m *Manager) carryLaunchEnvironmentRecordToWorkspace(
	ctx context.Context,
	execution *AgentExecution,
	previousExecutionID string,
) {
	m.carryLaunchEnvironmentRecord(ctx, execution, previousExecutionID, true)
}

// carryLaunchEnvironmentRecord moves the record of previousExecutionID in the
// same environment to execution. A record from another execution or
// environment is never transferred.
func (m *Manager) carryLaunchEnvironmentRecord(
	ctx context.Context,
	execution *AgentExecution,
	previousExecutionID string,
	differencesOnly bool,
) {
	if execution == nil || execution.SessionID == "" || execution.ID == "" ||
		execution.TaskEnvironmentID == "" || previousExecutionID == "" ||
		previousExecutionID == execution.ID || m.launchEnvironmentStore == nil {
		return
	}
	record, err := m.readLaunchEnvironmentRecord(ctx, execution.SessionID)
	if err != nil {
		m.logLaunchEnvironmentRecordFailure(execution.SessionID, "read")
		return
	}
	if record == nil || record.ExecutionID != previousExecutionID ||
		record.EnvironmentID != execution.TaskEnvironmentID {
		return
	}
	carried := *record
	carried.ExecutionID = execution.ID
	if differencesOnly {
		carried = carried.AsDifferencesOnly()
	}
	m.persistLaunchEnvironmentRecord(ctx, execution, &carried)
}

func (m *Manager) logLaunchEnvironmentRecordFailure(sessionID, operation string) {
	if m.logger == nil {
		return
	}
	m.logger.Warn("launch environment record operation failed",
		zap.String("session_id", sessionID), zap.String("operation", operation))
}

// readLaunchEnvironmentRecord returns the session's record, or nil when the
// session has none or it uses another format version.
func (m *Manager) readLaunchEnvironmentRecord(ctx context.Context, sessionID string) (*runtimeenv.LaunchRecord, error) {
	if m.launchEnvironmentStore == nil {
		return nil, nil
	}
	encoded, ok, err := m.launchEnvironmentStore.GetSessionLaunchEnvironment(ctx, sessionID)
	if err != nil || !ok {
		return nil, err
	}
	var record runtimeenv.LaunchRecord
	if err := json.Unmarshal(encoded, &record); err != nil || !record.Valid() {
		return nil, nil
	}
	return &record, nil
}

// launchProviderPolicy describes the provider-credential filter that
// strictEnvironmentDefinitions applies to this launch, in the same order of
// precedence. The proxy policy also covers the keys proxyProfileInfo strips
// from the agent profile.
func launchProviderPolicy(req *LaunchRequest, agentConfig agents.Agent) *runtimeenv.ProviderPolicy {
	switch {
	case req.LLMProxy != nil:
		return &runtimeenv.ProviderPolicy{
			Mode: runtimeenv.ProviderPolicyProxy,
			Keys: mergeEnvironmentKeys(proxyLaunchStripKeys(req, agentConfig), llmProxyStripKeys(agentConfig, nil)),
		}
	case req.AgentAuthMode == authmode.Executor:
		return &runtimeenv.ProviderPolicy{
			Mode:     runtimeenv.ProviderPolicyExecutorOwned,
			Keys:     remoteauth.ProviderEnvKeys(agentConfig),
			Prefixes: providerEnvKeyPrefixesForAgent(agentConfig, authmode.Executor),
		}
	case req.AgentAuthMode == authmode.Managed && models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)):
		return &runtimeenv.ProviderPolicy{
			Mode: runtimeenv.ProviderPolicyAgentLiteralsFirst,
			Keys: remoteauth.ProviderEnvKeys(agentConfig),
		}
	default:
		return nil
	}
}
