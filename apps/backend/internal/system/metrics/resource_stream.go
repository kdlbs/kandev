package metrics

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// ErrResourceSessionNotRunning means the session has no live execution.
var ErrResourceSessionNotRunning = errors.New("session is not running")

const (
	ResourceReasonNotRunning  = "not_running"
	ResourceReasonUnavailable = "unavailable"

	resourceActiveInterval      = 2 * time.Second
	resourceQuietInterval       = 5 * time.Second
	resourceMinimumInterval     = time.Second
	resourceFirstSampleInterval = time.Second
	resourceReadTimeout         = 5 * time.Second
	resourceReadConcurrency     = 4
	resourceRefreshInterval     = time.Second

	// Usage at or above these keeps a focused session at the active rate.
	resourceActiveCPUCores = 0.1
	resourceActiveIOBytes  = 1 << 20
)

// CollectionPolicy returns the running sessions background collection should
// sample, already filtered by per-user preference and access.
type CollectionPolicy interface {
	BackgroundSessions(ctx context.Context) []string
}

// ResourceReading is one authorized read of a session's live execution.
type ResourceReading struct {
	TaskID      string
	ExecutionID string
	Counters    *ResourceTreeCounters
}

// ResourceReader resolves a session to its live execution and reads it. It must
// never start an executor.
type ResourceReader interface {
	// commands asks for masked process command lines, which only a viewer
	// with the details open needs.
	ReadSessionResources(ctx context.Context, sessionID string, commands bool) (ResourceReading, error)
}

// ResourceDeliverer sends a frame to one connection after rechecking access.
type ResourceDeliverer func(clientID, sessionID string, frame ResourceFrame)

// ResourceDemand is one connection's complete current interest.
type ResourceDemand struct {
	Generation uint64   `json:"generation"`
	SessionIDs []string `json:"session_ids"`
	// DetailSessionIDs is a subset of SessionIDs whose frames include process
	// rows and masked command lines.
	DetailSessionIDs []string `json:"detail_session_ids,omitempty"`
	// Active keeps the fast rate while the user is inspecting.
	Active bool `json:"active"`
}

// ResourceTotals holds nil for any value that is not measured yet.
type ResourceTotals struct {
	CPUCores            *float64 `json:"cpu_cores"`
	MemoryBytes         *uint64  `json:"memory_bytes"`
	ReadBytesPerSecond  *float64 `json:"read_bytes_per_second"`
	WriteBytesPerSecond *float64 `json:"write_bytes_per_second"`
}

// ResourceProcessRow is one process in a detail frame.
type ResourceProcessRow struct {
	PID       int    `json:"pid"`
	ParentPID int    `json:"parent_pid,omitempty"`
	Birth     int64  `json:"birth"`
	Name      string `json:"name"`
	// Command is the command line with likely secrets masked.
	Command string `json:"command,omitempty"`
	// Program is the masked executable file name; Arguments is the masked rest of the command line.
	Program    string  `json:"program,omitempty"`
	Arguments  string  `json:"arguments,omitempty"`
	WorkID     string  `json:"work_id,omitempty"`
	AgeSeconds float64 `json:"age_seconds"`
	Overhead   bool    `json:"overhead"`
	ResourceTotals
}

// ResourceFrame is one session sample sent to a browser connection.
type ResourceFrame struct {
	Generation      uint64    `json:"generation"`
	SessionID       string    `json:"session_id"`
	TaskID          string    `json:"task_id,omitempty"`
	ExecutionID     string    `json:"execution_id,omitempty"`
	ObservedAt      time.Time `json:"observed_at"`
	IntervalSeconds float64   `json:"interval_seconds"`
	Available       bool      `json:"available"`
	Reason          string    `json:"reason,omitempty"`
	Partial         bool      `json:"partial"`
	MemoryBasis     string    `json:"memory_basis,omitempty"`
	CPUCores        *float64  `json:"cpu_capacity_cores,omitempty"`
	MemoryLimit     *uint64   `json:"memory_limit_bytes,omitempty"`
	// Totals cover every owned process. Workload excludes agent overhead.
	Totals    ResourceTotals       `json:"totals"`
	Workload  ResourceTotals       `json:"workload"`
	Processes []ResourceProcessRow `json:"processes,omitempty"`
}

type resourceLoop struct {
	cancel context.CancelFunc
	wake   chan struct{}
}

// ResourceStream shares one sampling loop per session across its viewers and
// stops it when the last viewer releases.
type ResourceStream struct {
	reader  ResourceReader
	deliver ResourceDeliverer
	reads   chan struct{}

	mu      sync.Mutex
	demands map[string]ResourceDemand
	loops   map[string]*resourceLoop
	closed  bool
	running sync.WaitGroup

	history            *HistoryRecorder
	policy             CollectionPolicy
	backgroundInterval time.Duration
	background         map[string]bool
	refreshWake        chan struct{}
	refreshStop        context.CancelFunc
	refreshDone        chan struct{}

	activeInterval      time.Duration
	quietInterval       time.Duration
	minimumInterval     time.Duration
	firstSampleInterval time.Duration
	refreshInterval     time.Duration
}

func NewResourceStream(reader ResourceReader, deliver ResourceDeliverer) *ResourceStream {
	refreshCtx, refreshCancel := context.WithCancel(context.Background())
	s := &ResourceStream{
		reader:              reader,
		deliver:             deliver,
		reads:               make(chan struct{}, resourceReadConcurrency),
		demands:             make(map[string]ResourceDemand),
		loops:               make(map[string]*resourceLoop),
		history:             NewHistoryRecorder(),
		background:          make(map[string]bool),
		backgroundInterval:  resourceQuietInterval,
		refreshWake:         make(chan struct{}, 1),
		refreshStop:         refreshCancel,
		refreshDone:         make(chan struct{}),
		activeInterval:      resourceActiveInterval,
		quietInterval:       resourceQuietInterval,
		minimumInterval:     resourceMinimumInterval,
		firstSampleInterval: resourceFirstSampleInterval,
		refreshInterval:     resourceRefreshInterval,
	}
	go s.refreshLoop(refreshCtx)
	return s
}

// SetHistoryRecorder shares the recorder fed by host and session readings.
func (s *ResourceStream) SetHistoryRecorder(recorder *HistoryRecorder) {
	if s == nil || recorder == nil {
		return
	}
	s.mu.Lock()
	s.history = recorder
	s.mu.Unlock()
}

// SetCollectionPolicy installs the background set provider and refreshes it.
func (s *ResourceStream) SetCollectionPolicy(policy CollectionPolicy) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.policy = policy
	s.mu.Unlock()
	select {
	case s.refreshWake <- struct{}{}:
	default:
	}
}

// SetBackgroundInterval updates the in-memory sampling frequency and wakes
// running loops so a shorter interval applies without waiting for the old one.
func (s *ResourceStream) SetBackgroundInterval(interval time.Duration) {
	if s == nil {
		return
	}
	if interval <= 0 {
		interval = resourceQuietInterval
	}
	s.mu.Lock()
	changed := s.backgroundInterval != interval
	s.backgroundInterval = interval
	loops := make([]*resourceLoop, 0, len(s.loops))
	if changed {
		for _, loop := range s.loops {
			loops = append(loops, loop)
		}
	}
	s.mu.Unlock()
	for _, loop := range loops {
		select {
		case loop.wake <- struct{}{}:
		default:
		}
	}
}

// RequestBackgroundRefresh wakes the policy refresh loop without blocking the
// caller. Used when a cached policy input changes.
func (s *ResourceStream) RequestBackgroundRefresh() {
	if s == nil {
		return
	}
	select {
	case s.refreshWake <- struct{}{}:
	default:
	}
}

// EvictSession removes retained history for a deleted session.
func (s *ResourceStream) EvictSession(sessionID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	history := s.history
	s.mu.Unlock()
	history.EvictSession(sessionID)
}

// History returns the shared history recorder.
func (s *ResourceStream) History() *HistoryRecorder {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.history
}

// HostHistory returns the retained host history for subscribe replies.
func (s *ResourceStream) HostHistory() ResourceHistory {
	return s.History().HostHistory()
}

// SessionHistories returns retained session windows for replace replies.
func (s *ResourceStream) SessionHistories(sessionIDs []string) []ResourceHistory {
	return s.History().SessionHistories(sessionIDs)
}

// SessionHistory returns the retained window for one session.
func (s *ResourceStream) SessionHistory(sessionID string) (ResourceHistory, bool) {
	return s.History().SessionHistory(sessionID)
}

func (s *ResourceStream) refreshLoop(ctx context.Context) {
	defer close(s.refreshDone)
	s.refreshBackground(ctx)
	for {
		s.mu.Lock()
		interval := s.refreshInterval
		s.mu.Unlock()
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			s.refreshBackground(ctx)
		case <-s.refreshWake:
			timer.Stop()
			s.refreshBackground(ctx)
		}
	}
}

// RefreshBackground reconciles the collected set with the current policy.
func (s *ResourceStream) RefreshBackground(ctx context.Context) {
	s.refreshBackground(ctx)
}

func (s *ResourceStream) refreshBackground(ctx context.Context) {
	s.mu.Lock()
	policy := s.policy
	closed := s.closed
	s.mu.Unlock()
	if policy == nil || closed {
		return
	}
	sessions := policy.BackgroundSessions(ctx)
	next := make(map[string]bool, len(sessions))
	for _, sessionID := range sessions {
		if sessionID != "" {
			next[sessionID] = true
		}
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.background = next
	s.reconcileLocked()
	s.mu.Unlock()
}

// Replace sets a connection's interest and samples the named sessions promptly.
func (s *ResourceStream) Replace(clientID string, demand ResourceDemand) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if current, ok := s.demands[clientID]; ok && demand.Generation < current.Generation {
		return
	}
	s.demands[clientID] = demand
	s.reconcileLocked()
	for _, sessionID := range demand.SessionIDs {
		if loop := s.loops[sessionID]; loop != nil {
			select {
			case loop.wake <- struct{}{}:
			default:
			}
		}
	}
}

// Release drops everything a connection asked for.
func (s *ResourceStream) Release(clientID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.demands, clientID)
	s.reconcileLocked()
}

// Close stops every loop and waits for reads in flight. No loop starts after it.
func (s *ResourceStream) Close() {
	if s.refreshStop != nil {
		s.refreshStop()
		<-s.refreshDone
	}
	s.mu.Lock()
	s.closed = true
	clear(s.demands)
	clear(s.background)
	s.reconcileLocked()
	s.mu.Unlock()
	s.running.Wait()
}

func (s *ResourceStream) reconcileLocked() {
	wanted := make(map[string]bool)
	for _, demand := range s.demands {
		for _, sessionID := range demand.SessionIDs {
			wanted[sessionID] = true
		}
	}
	for sessionID := range s.background {
		wanted[sessionID] = true
	}
	for sessionID, loop := range s.loops {
		if !wanted[sessionID] {
			loop.cancel()
			delete(s.loops, sessionID)
		}
	}
	for sessionID := range wanted {
		if s.loops[sessionID] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		loop := &resourceLoop{cancel: cancel, wake: make(chan struct{}, 1)}
		s.loops[sessionID] = loop
		s.running.Go(func() { s.run(ctx, sessionID, loop.wake) })
	}
}

type resourceBaseline struct {
	executionID string
	counters    ResourceTreeCounters
}

func (s *ResourceStream) run(ctx context.Context, sessionID string, wake <-chan struct{}) {
	var baseline *resourceBaseline
	for {
		started := time.Now()
		hadBaseline := baseline != nil
		frame, next := s.sample(ctx, sessionID, baseline)
		baseline = next
		if ctx.Err() != nil {
			return
		}
		interval := s.sessionInterval(sessionID)
		frame.IntervalSeconds = interval.Seconds()
		s.recordHistory(frame)
		s.publish(ctx, frame)
		wait := interval
		if s.needsBaselineSample(frame, hadBaseline, baseline) && s.firstSampleInterval < wait {
			wait = s.firstSampleInterval
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-wake:
			timer.Stop()
			// A shorter window would make the rates noise.
			if remaining := s.minimumInterval - time.Since(started); remaining > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(remaining):
				}
			}
		}
	}
}

func (s *ResourceStream) needsBaselineSample(
	frame ResourceFrame,
	hadBaseline bool,
	baseline *resourceBaseline,
) bool {
	if hadBaseline || baseline == nil || !frame.Available || frame.Totals.CPUCores != nil {
		return false
	}
	if s.firstSampleInterval <= 0 {
		return resourceFirstSampleInterval < s.sessionInterval(frame.SessionID)
	}
	return true
}

func (s *ResourceStream) recordHistory(frame ResourceFrame) {
	if !frame.Available || frame.ExecutionID == "" {
		return
	}
	s.mu.Lock()
	history := s.history
	s.mu.Unlock()
	history.RecordSession(frame.SessionID, frame.ExecutionID, frame.ObservedAt, frame.Totals, frame.IntervalSeconds)
}

func (s *ResourceStream) sessionInterval(sessionID string) time.Duration {
	s.mu.Lock()
	background := s.backgroundInterval
	if background <= 0 {
		background = s.quietInterval
	}
	inspecting := false
	for _, demand := range s.demands {
		if slices.Contains(demand.DetailSessionIDs, sessionID) ||
			(demand.Active && slices.Contains(demand.SessionIDs, sessionID)) {
			inspecting = true
			break
		}
	}
	active := s.activeInterval
	s.mu.Unlock()
	if inspecting && active < background {
		return active
	}
	return background
}

func (s *ResourceStream) sample(
	ctx context.Context,
	sessionID string,
	baseline *resourceBaseline,
) (ResourceFrame, *resourceBaseline) {
	frame := ResourceFrame{SessionID: sessionID}
	select {
	case s.reads <- struct{}{}:
	case <-ctx.Done():
		return frame, nil
	}
	readCtx, cancel := context.WithTimeout(ctx, resourceReadTimeout)
	reading, err := s.reader.ReadSessionResources(readCtx, sessionID, s.wantsDetail(sessionID))
	cancel()
	<-s.reads

	frame.ObservedAt = time.Now().UTC()
	if err != nil || reading.Counters == nil {
		frame.Reason = ResourceReasonUnavailable
		if errors.Is(err, ErrResourceSessionNotRunning) {
			frame.Reason = ResourceReasonNotRunning
		}
		return frame, nil
	}
	counters := *reading.Counters
	frame.TaskID, frame.ExecutionID = reading.TaskID, reading.ExecutionID
	frame.Available = true
	frame.Partial = counters.Partial
	frame.MemoryBasis = counters.MemoryBasis
	frame.CPUCores, frame.MemoryLimit = counters.CPUCores, counters.MemoryLimitBytes

	var previous ResourceTreeCounters
	var elapsed time.Duration
	if baseline != nil && baseline.executionID == reading.ExecutionID {
		// The counters' own clock, so a slow connection does not distort rates.
		previous, elapsed = baseline.counters, counters.ObservedAt.Sub(baseline.counters.ObservedAt)
	}
	hasWorkload := false
	for _, rate := range ProcessResourceRates(previous, counters, elapsed) {
		row := resourceRow(rate)
		frame.Totals.add(row.ResourceTotals)
		if !row.Overhead {
			hasWorkload = true
			frame.Workload.add(row.ResourceTotals)
		}
		frame.Processes = append(frame.Processes, row)
	}
	// A measured tree with no workload has zero workload, not an unknown one.
	if !hasWorkload {
		frame.Workload.zeroFrom(frame.Totals)
	}
	return frame, &resourceBaseline{executionID: reading.ExecutionID, counters: counters}
}

func (s *ResourceStream) wantsDetail(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, demand := range s.demands {
		if slices.Contains(demand.DetailSessionIDs, sessionID) {
			return true
		}
	}
	return false
}

// publish sends the frame to each interested connection.
func (s *ResourceStream) publish(ctx context.Context, frame ResourceFrame) {
	type target struct {
		clientID string
		demand   ResourceDemand
	}
	s.mu.Lock()
	var targets []target
	for clientID, demand := range s.demands {
		for _, sessionID := range demand.SessionIDs {
			if sessionID == frame.SessionID {
				targets = append(targets, target{clientID, demand})
			}
		}
	}
	s.mu.Unlock()

	processes := frame.Processes
	for _, target := range targets {
		if ctx.Err() != nil {
			break
		}
		out := frame
		out.Generation = target.demand.Generation
		out.Processes = nil
		if slices.Contains(target.demand.DetailSessionIDs, frame.SessionID) {
			out.Processes = processes
		}
		s.deliver(target.clientID, frame.SessionID, out)
	}
}

func resourceRow(rate ProcessResourceRate) ResourceProcessRow {
	p := rate.Process
	return ResourceProcessRow{
		PID: p.PID, ParentPID: p.ParentPID, Birth: p.Birth, Name: p.Name, Command: p.Command, Program: p.Program, Arguments: p.Arguments, WorkID: p.WorkID,
		AgeSeconds: p.AgeSeconds, Overhead: p.Overhead,
		ResourceTotals: ResourceTotals{
			CPUCores: rate.CPUCores, MemoryBytes: p.ResidentBytes,
			ReadBytesPerSecond: rate.ReadBytesPerSecond, WriteBytesPerSecond: rate.WriteBytesPerSecond,
		},
	}
}

func (t *ResourceTotals) add(row ResourceTotals) {
	t.CPUCores = addMeasured(t.CPUCores, row.CPUCores)
	t.MemoryBytes = addMeasured(t.MemoryBytes, row.MemoryBytes)
	t.ReadBytesPerSecond = addMeasured(t.ReadBytesPerSecond, row.ReadBytesPerSecond)
	t.WriteBytesPerSecond = addMeasured(t.WriteBytesPerSecond, row.WriteBytesPerSecond)
}

func (t *ResourceTotals) zeroFrom(measured ResourceTotals) {
	if t.CPUCores == nil && measured.CPUCores != nil {
		t.CPUCores = new(float64(0))
	}
	if t.MemoryBytes == nil && measured.MemoryBytes != nil {
		t.MemoryBytes = new(uint64(0))
	}
	if t.ReadBytesPerSecond == nil && measured.ReadBytesPerSecond != nil {
		t.ReadBytesPerSecond = new(float64(0))
	}
	if t.WriteBytesPerSecond == nil && measured.WriteBytesPerSecond != nil {
		t.WriteBytesPerSecond = new(float64(0))
	}
}

// busy reports work that changes quickly enough to need the fast rate. Held
// memory does not: an idle dev server would otherwise never slow down.
func (t ResourceTotals) busy() bool {
	io := 0.0
	if t.ReadBytesPerSecond != nil {
		io += *t.ReadBytesPerSecond
	}
	if t.WriteBytesPerSecond != nil {
		io += *t.WriteBytesPerSecond
	}
	return io >= resourceActiveIOBytes ||
		(t.CPUCores != nil && *t.CPUCores >= resourceActiveCPUCores)
}

func addMeasured[T float64 | uint64](sum, value *T) *T {
	if value == nil {
		return sum
	}
	total := *value
	if sum != nil {
		total += *sum
	}
	return &total
}
