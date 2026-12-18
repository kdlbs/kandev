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

	mu               sync.Mutex
	interested       map[string]struct{}
	cancel           context.CancelFunc
	runDone          chan struct{}
	broadcaster      Broadcaster
	executions       ExecutionProvider
	executionMetrics map[executionMetricsKey]executionMetricsCacheEntry
}

func NewService(store *Store, collector *Collector) *Service {
	return &Service{
		store:            store,
		collector:        collector,
		interested:       make(map[string]struct{}),
		executionMetrics: make(map[executionMetricsKey]executionMetricsCacheEntry),
	}
}

func (s *Service) SetBroadcaster(b Broadcaster) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broadcaster = b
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
	saved, err := s.store.SaveSettings(ctx, settings)
	if err == nil {
		s.clearExecutionMetrics()
		if !saved.CollectExecution {
			s.publish(ctx, saved)
		}
	}
	return saved, err
}

func (s *Service) MetricsSubscribe(clientID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.interested[clientID]; ok {
		return
	}
	s.interested[clientID] = struct{}{}
	if len(s.interested) == 1 {
		s.startLocked()
	}
}

func (s *Service) MetricsUnsubscribe(clientID string) {
	s.mu.Lock()
	delete(s.interested, clientID)
	var done chan struct{}
	if len(s.interested) == 0 && s.cancel != nil {
		s.cancel()
		done = s.runDone
	}
	s.mu.Unlock()
	if done != nil {
		go s.finishStop(done)
	}
}

func (s *Service) finishStop(done chan struct{}) {
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runDone == done {
		s.cancel = nil
		s.runDone = nil
		if len(s.interested) > 0 {
			s.startLocked()
		}
	}
}

func (s *Service) startLocked() {
	if s.cancel != nil {
		return
	}
	s.collector.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel = cancel
	s.runDone = done
	go s.run(ctx, done)
}

func (s *Service) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		settings, err := s.store.GetSettings(ctx)
		if err == nil {
			s.publish(ctx, settings)
		}
		interval := time.Duration(DefaultIntervalSeconds) * time.Second
		if err == nil {
			interval = time.Duration(settings.IntervalSeconds) * time.Second
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Service) publish(ctx context.Context, settings GlobalSettings) {
	s.mu.Lock()
	broadcaster := s.broadcaster
	hasInterest := len(s.interested) > 0
	s.mu.Unlock()
	if broadcaster == nil || !hasInterest {
		return
	}
	snapshot := s.collector.SampleWithTimestamp(ctx, settings)
	if settings.CollectExecution {
		snapshot.Sources = append(snapshot.Sources, s.collectExecutions(ctx, settings)...)
		snapshot.Timestamp = time.Now().UTC()
	} else {
		s.clearExecutionMetrics()
	}
	msg, err := ws.NewNotification(ws.ActionSystemMetricsUpdated, snapshot)
	if err != nil {
		return
	}
	broadcaster(msg)
}

func (s *Service) collectExecutions(ctx context.Context, settings GlobalSettings) []SourceSnapshot {
	s.mu.Lock()
	provider := s.executions
	s.mu.Unlock()
	if provider == nil {
		return nil
	}
	executions := provider.MetricExecutions()
	sources := make([]SourceSnapshot, 0, len(executions))
	current := make(map[executionMetricsKey]struct{}, len(executions))
	for _, execution := range executions {
		key := executionMetricsKey{executionID: execution.ID, taskID: execution.TaskID, sessionID: execution.SessionID}
		current[key] = struct{}{}
		if execution.Client == nil {
			s.deleteExecutionMetrics(key)
			continue
		}
		source, err := execution.Client.SystemMetrics(ctx, settings.Metrics, executionMetricsDiskPath)
		if err != nil {
			unavailable := unavailableExecutionSource(execution.ID, execution.Label, "execution", err.Error())
			unavailable.ExecutorType = execution.ExecutorType
			unavailable.SessionID = execution.SessionID
			unavailable.TaskID = execution.TaskID
			s.deleteExecutionMetrics(key)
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
		s.mu.Lock()
		s.executionMetrics[key] = executionMetricsCacheEntry{snapshot: cached, observed: observed}
		s.mu.Unlock()
		broadcastSource := cloneSourceSnapshot(*source)
		broadcastSource.Machine = nil
		sources = append(sources, broadcastSource)
	}
	s.mu.Lock()
	for key := range s.executionMetrics {
		if _, ok := current[key]; !ok {
			delete(s.executionMetrics, key)
		}
	}
	s.mu.Unlock()
	return sources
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

func (s *Service) deleteExecutionMetrics(key executionMetricsKey) {
	s.mu.Lock()
	delete(s.executionMetrics, key)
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
