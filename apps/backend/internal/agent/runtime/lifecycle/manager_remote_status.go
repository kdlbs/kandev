package lifecycle

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const remoteStatusAttemptTimeout = 5 * time.Second

func (m *Manager) remoteStatusLoop(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(m.remoteStatusPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.pollRemoteStatuses(ctx)
		}
	}
}

func (m *Manager) pollRemoteStatuses(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	m.retryPendingRemoteRecoveries(ctx)
	for _, execution := range m.executionStore.List() {
		if ctx.Err() != nil {
			return
		}
		m.pollOneRemoteStatus(ctx, execution)
	}
}

func (m *Manager) pollOneRemoteStatus(ctx context.Context, execution *AgentExecution) {
	if execution == nil || execution.SessionID == "" || m.executorRegistry == nil {
		return
	}
	rt, err := m.executorRegistry.GetBackend(execution.RuntimeName)
	if err != nil {
		return
	}
	provider, ok := rt.(RemoteStatusProvider)
	if !ok {
		return
	}

	instance := m.remoteStatusInstance(ctx, execution)
	observation := m.beginRemoteStatusObservation(execution.SessionID)
	if refresher, refreshable := rt.(RemoteInstanceRefresher); refreshable {
		refreshCtx, cancel := context.WithTimeout(ctx, remoteStatusAttemptTimeout)
		refreshErr := m.refreshTrackedRemoteInstance(refreshCtx, execution, refresher)
		cancel()
		if refreshErr != nil {
			m.storeRemoteStatus(execution.SessionID, observation, &RemoteStatus{
				RuntimeName: execution.RuntimeName, LastCheckedAt: time.Now().UTC(),
				ErrorMessage: refreshErr.Error(),
			})
			m.logger.Warn("remote control refresh failed",
				zap.String("session_id", execution.SessionID),
				zap.String("execution_id", execution.ID),
				zap.Error(refreshErr))
			return
		}
		instance = m.remoteStatusInstance(ctx, execution)
	}
	statusCtx, cancel := context.WithTimeout(ctx, remoteStatusAttemptTimeout)
	status, statusErr := provider.GetRemoteStatus(statusCtx, instance)
	cancel()
	if statusErr != nil {
		m.storeRemoteStatus(execution.SessionID, observation, &RemoteStatus{
			RuntimeName:   execution.RuntimeName,
			LastCheckedAt: time.Now().UTC(),
			ErrorMessage:  statusErr.Error(),
		})
		m.logger.Debug("remote status poll failed",
			zap.String("session_id", execution.SessionID),
			zap.String("execution_id", execution.ID),
			zap.Stringer("runtime", execution.RuntimeName),
			zap.Error(statusErr))
		return
	}

	if status == nil {
		return
	}
	// Providers may reuse a cached status object across concurrent polls. Copy it
	// before filling lifecycle-owned defaults so polling never mutates provider
	// state (or races with another caller holding the same result pointer).
	statusCopy := *status
	status = &statusCopy
	if status.RuntimeName == "" {
		status.RuntimeName = execution.RuntimeName
	}
	if status.LastCheckedAt.IsZero() {
		status.LastCheckedAt = time.Now().UTC()
	}
	m.storeRemoteStatus(execution.SessionID, observation, status)
}

func (m *Manager) remoteStatusInstance(ctx context.Context, execution *AgentExecution) *ExecutorInstance {
	metadata := execution.MetadataSnapshot()
	// Credential lookup uses the runtime identity and the captured metadata.
	record := &models.ExecutorRunning{
		AgentExecutionID: execution.ID,
		TaskID:           execution.TaskID,
		Runtime:          execution.RuntimeName,
		ContainerID:      execution.ContainerID,
		Metadata:         FilterPersistentMetadata(metadata),
	}
	if execution.TaskEnvironmentID != "" {
		if record.Metadata == nil {
			record.Metadata = make(map[string]interface{})
		}
		record.Metadata[MetadataKeyTaskEnvironmentID] = execution.TaskEnvironmentID
	}
	return &ExecutorInstance{
		InstanceID:           execution.ID,
		TaskID:               execution.TaskID,
		SessionID:            execution.SessionID,
		RuntimeName:          execution.RuntimeName,
		ContainerID:          execution.ContainerID,
		ContainerIP:          execution.ContainerIP,
		WorkspacePath:        execution.WorkspacePath,
		StandaloneInstanceID: execution.standaloneInstanceID,
		StandalonePort:       execution.standalonePort,
		Metadata:             metadata,
		AuthToken:            m.revealRuntimeSecret(ctx, record, MetadataKeyAuthTokenSecret),
		BootstrapNonce:       m.revealRuntimeSecret(ctx, record, MetadataKeyBootstrapNonceSecret),
	}
}

// remoteStatusOrder numbers one session's observations. Clearing the session
// discards it, which detaches every observation still in flight.
type remoteStatusOrder struct {
	started, published uint64
}

type remoteStatusObservation struct {
	order    *remoteStatusOrder
	sequence uint64
}

func (m *Manager) beginRemoteStatusObservation(sessionID string) remoteStatusObservation {
	m.remoteStatusMu.Lock()
	defer m.remoteStatusMu.Unlock()
	order := m.remoteStatusOrder[sessionID]
	if order == nil {
		if m.remoteStatusOrder == nil {
			m.remoteStatusOrder = make(map[string]*remoteStatusOrder)
		}
		order = &remoteStatusOrder{}
		m.remoteStatusOrder[sessionID] = order
	}
	order.started++
	return remoteStatusObservation{order: order, sequence: order.started}
}

// storeRemoteStatus publishes an observation unless the session was cleared
// after it started or a later-started one has already been published.
func (m *Manager) storeRemoteStatus(sessionID string, observation remoteStatusObservation, status *RemoteStatus) {
	if sessionID == "" || status == nil {
		return
	}
	// Checked outside the cache lock so an executor lock is never taken inside it.
	if status.connectionCurrent != nil && !status.connectionCurrent() {
		return
	}
	m.remoteStatusMu.Lock()
	defer m.remoteStatusMu.Unlock()
	order := observation.order
	if order != m.remoteStatusOrder[sessionID] || observation.sequence < order.published {
		return
	}
	order.published = observation.sequence
	copyStatus := *status
	copyStatus.connectionCurrent = nil
	m.remoteStatusBySession[sessionID] = &copyStatus
}

func (m *Manager) clearRemoteStatus(sessionID string) {
	if sessionID == "" {
		return
	}
	m.remoteStatusMu.Lock()
	defer m.remoteStatusMu.Unlock()
	delete(m.remoteStatusBySession, sessionID)
	delete(m.remoteStatusOrder, sessionID)
}

// GetRemoteStatusBySession returns the last known remote status for a session, if any.
func (m *Manager) GetRemoteStatusBySession(sessionID string) (*RemoteStatus, bool) {
	m.remoteStatusMu.RLock()
	defer m.remoteStatusMu.RUnlock()
	status, ok := m.remoteStatusBySession[sessionID]
	if !ok || status == nil {
		return nil, false
	}
	copyStatus := *status
	return &copyStatus, true
}

// GetRemoteStatusBySessionID returns remote status and refreshes it opportunistically
// when a currently tracked execution exists for the session.
func (m *Manager) GetRemoteStatusBySessionID(ctx context.Context, sessionID string) (*RemoteStatus, bool) {
	if execution, ok := m.executionStore.GetBySessionID(sessionID); ok && execution != nil {
		if execution.RuntimeName == agentruntime.RuntimeSprites {
			return m.readCurrentSpriteStatus(ctx, m.remoteStatusInstance(ctx, execution))
		}
		m.pollOneRemoteStatus(ctx, execution)
	} else if row, _, err := m.readRetainedInventory(ctx, sessionID); err == nil && row != nil && row.Runtime == agentruntime.RuntimeSprites && row.SessionID == sessionID {
		// A retained Sprite can change state while no local execution is attached.
		return m.readCurrentSpriteStatus(ctx, &ExecutorInstance{
			TaskID: row.TaskID, SessionID: sessionID, RuntimeName: row.Runtime,
			InstanceID: row.AgentExecutionID, ContainerID: row.ContainerID, Metadata: row.Metadata,
		})
	}
	return m.GetRemoteStatusBySession(sessionID)
}

// readCurrentSpriteStatus returns this request's observation even when another caller polls concurrently.
func (m *Manager) readCurrentSpriteStatus(ctx context.Context, instance *ExecutorInstance) (*RemoteStatus, bool) {
	if m.executorRegistry == nil {
		return nil, false
	}
	rt, err := m.executorRegistry.GetBackend(agentruntime.RuntimeSprites)
	if err != nil {
		return nil, false
	}
	provider, ok := rt.(RemoteStatusProvider)
	if !ok {
		return nil, false
	}
	pollCtx, cancel := context.WithTimeout(ctx, remoteStatusAttemptTimeout)
	defer cancel()
	observation := m.beginRemoteStatusObservation(instance.SessionID)
	status, err := provider.GetRemoteStatus(pollCtx, instance)
	if err != nil {
		status = &RemoteStatus{RuntimeName: agentruntime.RuntimeSprites, LastCheckedAt: time.Now().UTC(), ErrorMessage: err.Error()}
	}
	if status == nil {
		return nil, false
	}
	copyStatus := *status
	if copyStatus.RuntimeName == "" {
		copyStatus.RuntimeName = instance.RuntimeName
	}
	if copyStatus.LastCheckedAt.IsZero() {
		copyStatus.LastCheckedAt = time.Now().UTC()
	}
	m.storeRemoteStatus(instance.SessionID, observation, &copyStatus)
	return &copyStatus, true
}

// RemoteStatusPollRecord contains the minimal information needed to poll remote status
// for a session that is not currently tracked in the in-memory execution store.
type RemoteStatusPollRecord struct {
	TaskID           string
	SessionID        string
	Runtime          agentruntime.Runtime
	AgentExecutionID string
	ContainerID      string
	Metadata         map[string]interface{}
}

// PollRemoteStatusForRecords performs a one-time remote status poll for executor records
// that are not in the in-memory execution store. Used during startup to populate the
// remote status cache before any sessions are lazily resumed.
func (m *Manager) PollRemoteStatusForRecords(ctx context.Context, records []RemoteStatusPollRecord) {
	if m.executorRegistry == nil {
		return
	}
	for _, rec := range records {
		if rec.SessionID == "" || rec.Runtime == "" {
			continue
		}
		rt, err := m.executorRegistry.GetBackend(rec.Runtime)
		if err != nil {
			continue
		}
		provider, ok := rt.(RemoteStatusProvider)
		if !ok {
			continue
		}

		instance := &ExecutorInstance{
			InstanceID:  rec.AgentExecutionID,
			TaskID:      rec.TaskID,
			SessionID:   rec.SessionID,
			RuntimeName: rec.Runtime,
			ContainerID: rec.ContainerID,
			Metadata:    rec.Metadata,
		}
		statusCtx, cancel := context.WithTimeout(ctx, remoteStatusAttemptTimeout)
		observation := m.beginRemoteStatusObservation(rec.SessionID)
		status, statusErr := provider.GetRemoteStatus(statusCtx, instance)
		cancel()
		if statusErr != nil {
			m.storeRemoteStatus(rec.SessionID, observation, &RemoteStatus{
				RuntimeName:   rec.Runtime,
				LastCheckedAt: time.Now().UTC(),
				ErrorMessage:  statusErr.Error(),
			})
			m.logger.Debug("startup remote status poll failed",
				zap.String("session_id", rec.SessionID),
				zap.Stringer("runtime", rec.Runtime),
				zap.Error(statusErr))
			continue
		}
		if status == nil {
			continue
		}
		if status.RuntimeName == "" {
			status.RuntimeName = rec.Runtime
		}
		if status.LastCheckedAt.IsZero() {
			status.LastCheckedAt = time.Now().UTC()
		}
		m.storeRemoteStatus(rec.SessionID, observation, status)
		m.logger.Debug("startup remote status polled",
			zap.String("session_id", rec.SessionID),
			zap.Stringer("runtime", rec.Runtime),
			zap.String("state", status.State))
	}
}
