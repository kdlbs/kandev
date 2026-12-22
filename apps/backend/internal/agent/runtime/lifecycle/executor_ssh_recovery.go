package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/sshlaunch"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *SSHExecutor) RecoverInstancesDetailed(
	ctx context.Context,
	records []*models.ExecutorRunning,
) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var instances []*ExecutorInstance
	outcomes := make(map[string]RecoveryCandidateOutcome)
	for _, record := range records {
		if record == nil || record.Runtime != agentruntime.RuntimeSSH || record.SessionID == "" {
			continue
		}
		instance, outcome := r.recoverSSHRecord(ctx, record)
		if instance != nil {
			delete(outcomes, record.SessionID)
			instances = append(instances, instance)
			continue
		}
		outcomes[record.SessionID] = outcome
	}
	return instances, outcomes, nil
}

func (r *SSHExecutor) recoverSSHRecord(ctx context.Context, record *models.ExecutorRunning) (*ExecutorInstance, RecoveryCandidateOutcome) {
	instance, state, outcome := r.prepareSSHRecovery(ctx, record)
	if instance == nil {
		return nil, outcome
	}
	r.mu.Lock()
	if r.sessions[instance.InstanceID] != nil {
		r.mu.Unlock()
		r.discardRecoveredSSHState(instance.InstanceID, state)
		return nil, RecoveryOutcomeUnknown
	}
	r.sessions[instance.InstanceID] = state
	r.startWatchdogLocked(instance.InstanceID, state)
	r.mu.Unlock()
	return instance, ""
}

func (r *SSHExecutor) prepareSSHRecovery(
	ctx context.Context,
	record *models.ExecutorRunning,
) (*ExecutorInstance, *sshSessionState, RecoveryCandidateOutcome) {
	identity, ok := sshRecoveryIdentity(record)
	if !ok {
		return nil, nil, RecoveryOutcomeUnknown
	}

	recoveryCtx, cancel := context.WithTimeout(ctx, sshAgentctlHealthTimeout)
	defer cancel()
	target, client, _, err := r.dialSession(recoveryCtx, record.SessionID, cloneSSHMetadata(record.Metadata), false)
	if err != nil {
		r.logger.Debug("ssh recovery cannot connect to saved target", zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, nil, RecoveryOutcomeUnknown
	}

	var forwarder *SSHPortForwarder
	var runtimeTunnel *sshRuntimeAPITunnel
	transferred := false
	defer func() {
		if transferred {
			return
		}
		if forwarder != nil {
			_ = forwarder.Close()
		}
		_ = runtimeTunnel.Close()
		_ = r.closeSSHClient(client)
	}()

	platform := sshPlatformFromMetadata(record.Metadata, identity.taskDir, identity.sessionDir)
	if err := verifySSHJournalBinding(recoveryCtx, client, record.Metadata, identity.taskDir, platform); err != nil {
		r.logger.Debug("ssh recovery rejected retained journal storage",
			zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, nil, RecoveryOutcomeUnknown
	}

	if identity.launchReceipt != nil {
		// The legacy verifier checks the command and pidfile only. A recycled
		// PID with the same task command and a recreated pidfile must not be
		// adopted, so re-prove the live birth identity and generation first.
		result := r.reconcileRecordedController(recoveryCtx, client, sshReconcileVerifyRequest(*identity.launchReceipt))
		if err := result.Validate(); err != nil {
			r.logger.Debug("ssh recovery rejected controller launch proof",
				zap.String("session_id", record.SessionID), zap.Error(err))
			return nil, nil, RecoveryOutcomeUnknown
		}
		switch result.Outcome {
		case sshlaunch.OutcomeVerified:
		case sshlaunch.OutcomeAbsent:
			// The recorded controller and its session children are gone; a
			// resumable session may start a fresh controller. The legacy PID
			// check below cannot prove that children are gone, so it keeps the
			// weaker no-match outcome.
			return nil, nil, RecoveryOutcomeRecordedResourceAbsent
		default:
			r.logger.Debug("ssh recovery could not verify controller launch proof",
				zap.String("session_id", record.SessionID), zap.String("reason", string(result.Reason)))
			return nil, nil, RecoveryOutcomeUnknown
		}
	}
	instanceInfo, controlPort, outcome := r.inspectSSHRecoveryInstance(recoveryCtx, client, record, identity)
	if outcome != "" {
		return nil, nil, outcome
	}

	req := sshRecoveryRequest(record, identity)
	runtimeTunnel, _, err = openSSHRuntimeAPITunnelForRequest(client, req)
	if err != nil {
		r.logger.Debug("ssh recovery cannot attach saved runtime API tunnel", zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, nil, RecoveryOutcomeUnknown
	}
	forwarder, err = StartPortForward(client, identity.port, r.logger)
	if err != nil {
		r.logger.Debug("ssh recovery cannot open local agentctl forward", zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, nil, RecoveryOutcomeUnknown
	}
	if err := recoveryCtx.Err(); err != nil {
		return nil, nil, RecoveryOutcomeUnknown
	}

	instance, state := r.preparedSSHRecoveryState(record, identity, target, client, forwarder, runtimeTunnel, req, instanceInfo, controlPort)
	transferred = true
	return instance, state, ""
}

func (r *SSHExecutor) inspectSSHRecoveryInstance(
	ctx context.Context,
	client *ssh.Client,
	record *models.ExecutorRunning,
	identity sshRecoveryProcessIdentity,
) (*agentctl.InstanceInfo, int, RecoveryCandidateOutcome) {
	verify := r.verifyRemoteIdentity
	if verify == nil {
		verify = verifyRemoteAgentctlIdentity
	}
	ours, err := verify(ctx, client, identity.pid, identity.sessionDir, identity.taskDir)
	if err != nil {
		r.logger.Debug("ssh recovery cannot prove saved process identity", zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, 0, RecoveryOutcomeUnknown
	}
	if !ours {
		return nil, 0, RecoveryOutcomeNoMatchingInstance
	}
	instanceInfo, controlPort, err := r.readSSHRecoveryInstanceInfo(ctx, client, record, identity)
	if err != nil {
		r.logger.Debug("ssh recovery cannot read exact live instance metadata", zap.String("session_id", record.SessionID), zap.Error(err))
		return nil, 0, RecoveryOutcomeUnknown
	}
	return instanceInfo, controlPort, ""
}

type sshRecoveryProcessIdentity struct {
	pid           int
	port          int
	controlPort   int
	sessionDir    string
	taskDir       string
	nativeID      string
	backendID     string
	authToken     string
	launchReceipt *sshlaunch.Receipt
}

func sshRecoveryIdentity(record *models.ExecutorRunning) (sshRecoveryProcessIdentity, bool) {
	if !hasCanonicalSSHRecoveryRecordIdentity(record) {
		return sshRecoveryProcessIdentity{}, false
	}
	identity := sshRecoveryProcessIdentity{
		backendID: strings.TrimSpace(record.AgentExecutionID),
		authToken: strings.TrimSpace(record.TransientAuthToken),
		taskDir:   strings.TrimSpace(getMetadataString(record.Metadata, MetadataKeySSHRemoteTaskDir)),
		nativeID:  strings.TrimSpace(getMetadataString(record.Metadata, MetadataKeySSHAgentctlInstanceID)),
	}
	controlPort, ok := sshRecoveryControlPort(record.Metadata)
	if !ok {
		return sshRecoveryProcessIdentity{}, false
	}
	identity.controlPort = controlPort
	metadataPID, sessionDir, port, ok := sshRecoveryAgentctlTarget(record)
	if !ok {
		return sshRecoveryProcessIdentity{}, false
	}
	identity.pid = metadataPID
	identity.port = port
	identity.sessionDir = sessionDir
	if !hasCompleteSSHRecoveryCredentials(identity) {
		return sshRecoveryProcessIdentity{}, false
	}
	// Recovery may only reattach to a record whose own launch proof still
	// describes it. A present but foreign or malformed receipt fails closed;
	// a legacy record without one keeps the existing guarded path.
	receipt, ok := sshLaunchReceiptForRecord(record.Metadata, record.TaskID, record.SessionID)
	if !ok {
		return sshRecoveryProcessIdentity{}, false
	}
	if receipt != nil && receipt.Process.PID != identity.pid {
		// Durable proof names a different process than the record. Recovery
		// must not adopt either one on this contradiction.
		return sshRecoveryProcessIdentity{}, false
	}
	identity.launchReceipt = receipt
	return identity, true
}

func hasCanonicalSSHRecoveryRecordIdentity(record *models.ExecutorRunning) bool {
	if record == nil {
		return false
	}
	return strings.TrimSpace(record.SessionID) != "" && record.SessionID == strings.TrimSpace(record.SessionID) &&
		strings.TrimSpace(record.TaskID) != "" && record.TaskID == strings.TrimSpace(record.TaskID) &&
		record.AgentExecutionID == strings.TrimSpace(record.AgentExecutionID)
}

func sshRecoveryControlPort(metadata map[string]interface{}) (int, bool) {
	rawPort := strings.TrimSpace(getMetadataString(metadata, MetadataKeySSHRemoteControlPort))
	if rawPort == "" {
		return 0, true
	}
	port, err := strconv.Atoi(rawPort)
	return port, err == nil && port >= 1 && port <= 65535
}

func sshRecoveryAgentctlTarget(record *models.ExecutorRunning) (int, string, int, bool) {
	metadataPID, sessionDir, ok := persistedSSHAgentctlTarget(record.Metadata)
	port, err := strconv.Atoi(strings.TrimSpace(getMetadataString(record.Metadata, MetadataKeySSHRemoteAgentctlPort)))
	if !ok || err != nil || port < 1 || port > 65535 || record.PID != metadataPID {
		return 0, "", 0, false
	}
	return metadataPID, sessionDir, port, true
}

func hasCompleteSSHRecoveryCredentials(identity sshRecoveryProcessIdentity) bool {
	return identity.backendID != "" && identity.nativeID != "" && identity.authToken != "" && identity.taskDir != ""
}

func parseSSHControlPortMetadata(metadata map[string]interface{}) int {
	port, ok := sshRecoveryControlPort(metadata)
	if !ok {
		return 0
	}
	return port
}

func (r *SSHExecutor) readSSHRecoveryInstanceInfo(
	ctx context.Context,
	client *ssh.Client,
	record *models.ExecutorRunning,
	identity sshRecoveryProcessIdentity,
) (*agentctl.InstanceInfo, int, error) {
	controlPort := identity.controlPort
	if controlPort == 0 {
		discoveredPort, err := r.readSSHRecoveryControlPortFromLog(ctx, client, identity.sessionDir)
		if err != nil {
			return nil, 0, err
		}
		controlPort = discoveredPort
	}
	forwarder, err := StartPortForward(client, controlPort, r.logger)
	if err != nil {
		return nil, 0, fmt.Errorf("forward exact agentctl control listener: %w", err)
	}
	defer func() { _ = forwarder.Close() }()
	control := agentctl.NewControlClient(sshAgentctlLoopbackHost, forwarder.LocalPort(), r.logger,
		agentctl.WithControlAuthToken(identity.authToken))
	defer control.Close()
	info, err := control.GetInstance(ctx, identity.nativeID)
	if err != nil {
		return nil, 0, fmt.Errorf("read exact agentctl instance: %w", err)
	}
	platform := sshPlatformFromMetadata(record.Metadata, identity.taskDir, identity.sessionDir)
	if info == nil || info.ID != identity.nativeID || info.SessionID != record.SessionID ||
		info.TaskID != record.TaskID || info.Port != identity.port || !sshRemotePathsEqual(info.WorkspacePath, identity.taskDir, platform) {
		return nil, 0, errors.New("live agentctl metadata does not match the persisted SSH instance")
	}
	return info, controlPort, nil
}

func (r *SSHExecutor) readSSHRecoveryControlPortFromLog(ctx context.Context, client *ssh.Client, sessionDir string) (int, error) {
	sessionDir = strings.TrimSpace(sessionDir)
	if sessionDir == "" {
		return 0, errors.New("persisted agentctl session directory is unavailable")
	}
	if isWindowsRemotePath(sessionDir) {
		return readWindowsSSHRecoveryControlPortFromLog(ctx, client, sessionDir)
	}
	logPath := shellQuote(sessionDir + "/agentctl.log")
	command := "head -c 32768 " + logPath + " 2>/dev/null; printf '\\n'; tail -c 32768 " + logPath + " 2>/dev/null"
	output, _, err := runSSHCommand(ctx, client, command)
	if err != nil {
		return 0, fmt.Errorf("read exact agentctl session log: %w", err)
	}
	controlPort, err := latestSSHAgentctlControlPort(output)
	if err != nil {
		return 0, err
	}
	return controlPort, nil
}

func latestSSHAgentctlControlPort(output string) (int, error) {
	const message = "HTTP server bound successfully"
	lines := strings.Split(output, "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := lines[index]
		if !strings.Contains(line, message) {
			continue
		}
		address, err := sshAgentctlBoundAddress(line)
		if err != nil {
			return 0, err
		}
		host, portValue, err := net.SplitHostPort(address)
		if err != nil {
			return 0, errors.New("latest agentctl control listener has an invalid address")
		}
		parsedHost := net.ParseIP(strings.Trim(host, "[]"))
		if !strings.EqualFold(host, "localhost") && (parsedHost == nil || !parsedHost.IsLoopback()) {
			return 0, errors.New("agentctl control listener is not bound to loopback")
		}
		port, err := strconv.Atoi(portValue)
		if err != nil || port < 1 || port > 65535 {
			return 0, errors.New("latest agentctl control listener has an invalid port")
		}
		return port, nil
	}
	return 0, errors.New("agentctl session log does not contain a valid control listener")
}

func sshAgentctlBoundAddress(line string) (string, error) {
	var fields struct {
		Message string `json:"msg"`
		Address string `json:"address"`
	}
	if err := json.Unmarshal([]byte(line), &fields); err == nil && fields.Message == "HTTP server bound successfully" {
		if fields.Address == "" {
			return "", errors.New("agentctl control listener log entry has no address")
		}
		return fields.Address, nil
	}
	if position := strings.Index(line, "address="); position >= 0 {
		value := strings.TrimSpace(line[position+len("address="):])
		if fields := strings.Fields(value); len(fields) > 0 {
			value = strings.Trim(fields[0], `"',;`)
		}
		if value != "" {
			return value, nil
		}
	}
	return "", errors.New("agentctl control listener log entry has no parseable address")
}

func sshRecoveryRequest(record *models.ExecutorRunning, identity sshRecoveryProcessIdentity) *ExecutorCreateRequest {
	return &ExecutorCreateRequest{
		InstanceID:            identity.backendID,
		TaskID:                record.TaskID,
		SessionID:             record.SessionID,
		TaskEnvironmentID:     getMetadataString(record.Metadata, MetadataKeyTaskEnvironmentID),
		DurableJournalOwnerID: getMetadataString(record.Metadata, MetadataKeyDurableJournalOwnerID),
		AuthToken:             identity.authToken,
		Metadata:              cloneSSHMetadata(record.Metadata),
		Env:                   make(map[string]string),
	}
}

func (r *SSHExecutor) preparedSSHRecoveryState(
	record *models.ExecutorRunning,
	identity sshRecoveryProcessIdentity,
	target *SSHTarget,
	client *ssh.Client,
	forwarder *SSHPortForwarder,
	runtimeTunnel *sshRuntimeAPITunnel,
	req *ExecutorCreateRequest,
	instanceInfo *agentctl.InstanceInfo,
	controlPort int,
) (*ExecutorInstance, *sshSessionState) {
	metadata := cloneSSHMetadata(req.Metadata)
	copySSHJournalMetadata(metadata, req.Metadata)
	platform := sshPlatformFromMetadata(metadata, identity.taskDir, identity.sessionDir)
	metadata[MetadataKeySSHLocalForwardPort] = strconv.Itoa(forwarder.LocalPort())
	metadata[MetadataKeySSHRemoteControlPort] = strconv.Itoa(controlPort)
	if platform.isKnown() {
		metadata[MetadataKeySSHRemotePlatform] = platform.String()
	}
	metadata[MetadataKeyReuseExistingProcess] = true
	metadata[MetadataKeyIsRemote] = true
	state := &sshSessionState{
		target:    target,
		client:    client,
		forwarder: forwarder,
		agentctlClient: agentctl.NewClient(sshAgentctlLoopbackHost, forwarder.LocalPort(), r.logger,
			agentctl.WithExecutionID(instanceInfo.ID),
			agentctl.WithSessionID(record.SessionID),
			agentctl.WithAuthToken(identity.authToken),
			agentctl.WithBuiltinMCPScopedRoutes(instanceInfo.ScopedMCPRoutes)),
		pid:              identity.pid,
		remoteDir:        identity.sessionDir,
		remoteTaskDir:    identity.taskDir,
		authToken:        identity.authToken,
		reusingProcess:   true,
		launchReceipt:    identity.launchReceipt,
		metadata:         metadata,
		prepareEnv:       make(map[string]string),
		platform:         platform,
		runtimeAPITunnel: runtimeTunnel,
		port:             identity.port,
		controlPort:      controlPort,
		workdirRoot:      r.workdirRoot(metadata),
	}

	instance := &ExecutorInstance{
		InstanceID:           identity.backendID,
		TaskID:               record.TaskID,
		SessionID:            record.SessionID,
		RuntimeName:          r.Name(),
		Client:               state.agentctlClient,
		AuthToken:            identity.authToken,
		WorkspacePath:        identity.taskDir,
		Env:                  cloneStringMap(instanceInfo.Env),
		WorkspaceSourceRoots: append([]string(nil), instanceInfo.WorkspaceSourceRoots...),
		Metadata:             metadata,
	}
	instance.DiscardRecovery = func() {
		r.discardRecoveredSSHState(identity.backendID, state)
	}
	return instance, state
}

func (r *SSHExecutor) discardRecoveredSSHState(instanceID string, state *sshSessionState) {
	r.mu.Lock()
	if r.sessions[instanceID] == state {
		delete(r.sessions, instanceID)
	}
	r.mu.Unlock()

	r.stopWatchdogAndWait(state)
	_ = r.closeForwarderOnce(state)
	_ = state.runtimeAPITunnel.Close()
	_ = r.closeClientOnce(state)
	r.awaitProbeExit(state)
}
