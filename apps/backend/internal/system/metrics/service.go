package metrics

import (
	"context"
	"sync"
	"time"

	ws "github.com/kandev/kandev/pkg/websocket"
)

type Broadcaster func(*ws.Message)

type AgentctlMetricsClient interface {
	SystemMetrics(ctx context.Context, metricIDs []string, diskPath string) (*SourceSnapshot, error)
}

type ExecutionSource struct {
	ID           string
	Label        string
	ExecutorType string
	SessionID    string
	TaskID       string
	Client       AgentctlMetricsClient
}

type ExecutionProvider interface {
	MetricExecutions() []ExecutionSource
}

type executionMetricsKey struct {
	executionID string
	taskID      string
	sessionID   string
}

type executionMetricsCacheEntry struct {
	snapshot ExecutionMetricsSnapshot
	observed time.Time
}

const executionMetricsDiskPath = "/"

type Service struct {
	store     *Store
	collector *Collector
	history   *HistoryRecorder

	publishMu        sync.Mutex
	settingsVersion  uint64
	settingsMu       sync.RWMutex
	settings         GlobalSettings
	mu               sync.Mutex
	interested       map[string]struct{}
	hostActive       map[string]bool
	wake             chan struct{}
	cancel           context.CancelFunc
	runDone          chan struct{}
	broadcaster      Broadcaster
	settingsListener func(GlobalSettings)
	executions       ExecutionProvider
	executionMetrics map[executionMetricsKey]executionMetricsCacheEntry
}

func NewService(store *Store, collector *Collector) *Service {
	settings := DefaultSettings()
	if store != nil {
		if loaded, err := store.GetSettings(context.Background()); err == nil {
			settings = loaded
		}
	}
	return &Service{
		store:            store,
		collector:        collector,
		history:          NewHistoryRecorder(),
		settings:         settings,
		interested:       make(map[string]struct{}),
		hostActive:       make(map[string]bool),
		wake:             make(chan struct{}, 1),
		executionMetrics: make(map[executionMetricsKey]executionMetricsCacheEntry),
	}
}

func (s *Service) SetBroadcaster(b Broadcaster) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broadcaster = b
}

// SetSettingsListener registers a callback for saved sampling settings. The
// callback runs after the in-memory interval has been updated.
func (s *Service) SetSettingsListener(listener func(GlobalSettings)) {
	s.mu.Lock()
	s.settingsListener = listener
	s.mu.Unlock()
}

// BackgroundInterval returns the cached sampling interval without querying the
// settings store. SaveSettings updates it when the interval changes.
func (s *Service) BackgroundInterval() time.Duration {
	settings := s.cachedSettings()
	interval := time.Duration(settings.IntervalSeconds) * time.Second
	if interval <= 0 {
		return time.Duration(DefaultIntervalSeconds) * time.Second
	}
	return interval
}

func (s *Service) cachedSettings() GlobalSettings {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	return s.settings
}

func (s *Service) storeCachedSettings(settings GlobalSettings) {
	s.settingsMu.Lock()
	s.settings = settings
	s.settingsMu.Unlock()
}

func (s *Service) notifySettings(settings GlobalSettings) {
	s.mu.Lock()
	listener := s.settingsListener
	s.mu.Unlock()
	if listener != nil {
		listener(settings)
	}
}

func (s *Service) SetExecutionProvider(provider ExecutionProvider) {
	s.mu.Lock()
	s.executions = provider
	s.mu.Unlock()
	s.clearExecutionMetrics()
}

func (s *Service) GetSettings(ctx context.Context) (GlobalSettings, error) {
	return s.store.GetSettings(ctx)
}

func (s *Service) SaveSettings(ctx context.Context, settings GlobalSettings) (GlobalSettings, error) {
	s.publishMu.Lock()
	saved, err := s.store.SaveSettings(ctx, settings)
	if err != nil {
		s.publishMu.Unlock()
		return saved, err
	}
	s.settingsVersion++
	version := s.settingsVersion
	s.storeCachedSettings(saved)
	s.clearExecutionMetrics()
	s.publishMu.Unlock()
	if !saved.CollectExecution {
		s.publish(ctx, saved, version)
	}
	s.notifySettings(saved)
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return saved, nil
}

func (s *Service) currentVersion() uint64 {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	return s.settingsVersion
}

func (s *Service) MetricsSubscribe(clientID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.interested[clientID] = struct{}{}
}

// MetricsSetActive raises the host rate while a viewer hovers, focuses or
// opens the machine readings.
func (s *Service) MetricsSetActive(clientID string, active bool) {
	s.mu.Lock()
	if active {
		s.hostActive[clientID] = true
	} else {
		delete(s.hostActive, clientID)
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) MetricsUnsubscribe(clientID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.interested, clientID)
	delete(s.hostActive, clientID)
}

func (s *Service) hostInterval(base time.Duration) time.Duration {
	s.mu.Lock()
	active := len(s.hostActive) > 0
	s.mu.Unlock()
	if active && resourceActiveInterval < base {
		return resourceActiveInterval
	}
	return base
}

// StartBackground runs host collection at the configured frequency whether or
// not any browser is connected.
func (s *Service) StartBackground(ctx context.Context) {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return
	}
	s.collector.Reset()
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.cancel = cancel
	s.runDone = done
	s.mu.Unlock()
	go s.run(runCtx, done)
}

// StopBackground cancels the host collection loop and waits for it to return.
func (s *Service) StopBackground() {
	s.mu.Lock()
	cancel, done := s.cancel, s.runDone
	s.cancel = nil
	s.runDone = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		if done != nil {
			<-done
		}
	}
}

func (s *Service) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		version := s.currentVersion()
		settings := s.cachedSettings()
		s.publish(ctx, settings, version)
		interval := time.Duration(settings.IntervalSeconds) * time.Second
		if interval <= 0 {
			interval = time.Duration(DefaultIntervalSeconds) * time.Second
		}
		timer := time.NewTimer(s.hostInterval(interval))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-s.wake:
			timer.Stop()
		}
	}
}

func (s *Service) publish(ctx context.Context, settings GlobalSettings, version uint64) {
	s.mu.Lock()
	broadcaster := s.broadcaster
	hasInterest := len(s.interested) > 0
	s.mu.Unlock()
	snapshot := s.collector.SampleWithTimestamp(ctx, settings)
	s.recordHostHistory(snapshot)
	if broadcaster == nil || !hasInterest {
		return
	}
	var cache map[executionMetricsKey]executionMetricsCacheEntry
	if settings.CollectExecution {
		sources, samples := s.collectExecutions(ctx, settings)
		snapshot.Sources = append(snapshot.Sources, sources...)
		snapshot.Timestamp = time.Now().UTC()
		cache = samples
	}

	// Serialize delivery with settings changes, without holding a lock during remote reads.
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	if version != s.settingsVersion {
		return
	}
	s.mu.Lock()
	s.executionMetrics = cache
	s.mu.Unlock()
	msg, err := ws.NewNotification(ws.ActionSystemMetricsUpdated, snapshot)
	if err != nil {
		return
	}
	broadcaster(msg)
}

func (s *Service) recordHostHistory(snapshot Snapshot) {
	for _, source := range snapshot.Sources {
		if source.Kind != SourceKindBackend {
			continue
		}
		observed := source.ObservedAt
		if observed.IsZero() {
			observed = snapshot.Timestamp
		}
		if observed.IsZero() {
			observed = time.Now().UTC()
		}
		var cpu, memory *float64
		for _, metric := range source.Metrics {
			if !metric.Available || metric.Value == nil {
				continue
			}
			switch metric.ID {
			case MetricCPUPercent:
				cpu = metric.Value
			case MetricMemoryPercent:
				memory = metric.Value
			}
		}
		s.history.RecordHost(observed, cpu, memory, nil, nil, float64(snapshot.IntervalSeconds))
		break
	}
}

// HistoryRecorder returns the shared in-memory history recorder.
func (s *Service) HistoryRecorder() *HistoryRecorder {
	return s.history
}

// HostHistory returns retained host readings for subscribe replies.
func (s *Service) HostHistory() ResourceHistory {
	return s.history.HostHistory()
}

func (s *Service) collectExecutions(ctx context.Context, settings GlobalSettings) ([]SourceSnapshot, map[executionMetricsKey]executionMetricsCacheEntry) {
	s.mu.Lock()
	provider := s.executions
	s.mu.Unlock()
	if provider == nil {
		return nil, nil
	}
	executions := provider.MetricExecutions()
	sources := make([]SourceSnapshot, 0, len(executions))
	cache := make(map[executionMetricsKey]executionMetricsCacheEntry, len(executions))
	for _, execution := range executions {
		key := executionMetricsKey{executionID: execution.ID, taskID: execution.TaskID, sessionID: execution.SessionID}
		if execution.Client == nil {
			continue
		}
		source, err := execution.Client.SystemMetrics(ctx, settings.Metrics, executionMetricsDiskPath)
		if err != nil {
			unavailable := unavailableExecutionSource(execution.ID, execution.Label, "execution", err.Error())
			unavailable.ExecutorType = execution.ExecutorType
			unavailable.SessionID = execution.SessionID
			unavailable.TaskID = execution.TaskID
			sources = append(sources, unavailable)
			continue
		}
		source.ID = execution.ID
		source.Label = execution.Label
		source.Kind = "execution"
		source.ExecutorType = execution.ExecutorType
		source.SessionID = execution.SessionID
		source.TaskID = execution.TaskID
		observed := time.Now().UTC()
		source.ObservedAt = observed
		cached := ExecutionMetricsSnapshot{
			TaskID:          execution.TaskID,
			SessionID:       execution.SessionID,
			ExecutionID:     execution.ID,
			Timestamp:       observed,
			IntervalSeconds: settings.IntervalSeconds,
			Source:          cloneSourceSnapshot(*source),
		}
		cache[key] = executionMetricsCacheEntry{snapshot: cached, observed: observed}
		broadcastSource := cloneSourceSnapshot(*source)
		broadcastSource.Machine = nil
		sources = append(sources, broadcastSource)
	}
	return sources, cache
}

// GetExecutionMetrics returns only a fresh sample for the exact active source
// identity. Callers must independently verify task/session ownership.
func (s *Service) GetExecutionMetrics(
	ctx context.Context,
	taskID, sessionID, executionID string,
) (*ExecutionMetricsSnapshot, bool) {
	if taskID == "" || sessionID == "" || executionID == "" {
		return nil, false
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil || !settings.CollectExecution {
		return nil, false
	}
	key := executionMetricsKey{executionID: executionID, taskID: taskID, sessionID: sessionID}
	s.mu.Lock()
	entry, ok := s.executionMetrics[key]
	if ok && (entry.observed.After(time.Now().Add(time.Second)) || time.Since(entry.observed) > 2*time.Duration(settings.IntervalSeconds)*time.Second) {
		delete(s.executionMetrics, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return nil, false
	}
	snapshot := entry.snapshot
	snapshot.Source = cloneSourceSnapshot(snapshot.Source)
	return &snapshot, true
}

func (s *Service) clearExecutionMetrics() {
	s.mu.Lock()
	s.executionMetrics = make(map[executionMetricsKey]executionMetricsCacheEntry)
	s.mu.Unlock()
}

func cloneSourceSnapshot(source SourceSnapshot) SourceSnapshot {
	copy := source
	copy.Metrics = append([]MetricSample(nil), source.Metrics...)
	for index := range copy.Metrics {
		if source.Metrics[index].Value != nil {
			value := *source.Metrics[index].Value
			copy.Metrics[index].Value = &value
		}
		if source.Metrics[index].TotalBytes != nil {
			value := *source.Metrics[index].TotalBytes
			copy.Metrics[index].TotalBytes = &value
		}
		if source.Metrics[index].UsedBytes != nil {
			value := *source.Metrics[index].UsedBytes
			copy.Metrics[index].UsedBytes = &value
		}
	}
	if source.Machine != nil {
		machine := *source.Machine
		if source.Machine.CPUQuotaEquivalents != nil {
			quota := *source.Machine.CPUQuotaEquivalents
			machine.CPUQuotaEquivalents = &quota
		}
		copy.Machine = &machine
	}
	return copy
}
