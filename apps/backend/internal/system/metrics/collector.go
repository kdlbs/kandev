package metrics

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
)

type Collector struct {
	procRoot     string
	sysRoot      string
	cgroupRoot   string
	prevCPU      *cpuTimes
	lastCPUAt    time.Time
	now          func() time.Time
	pressure     memoryPressureState
	mu           sync.Mutex
	machineOnce  sync.Once
	machineFacts *MachineFacts
}

func NewCollector() *Collector {
	return &Collector{
		procRoot:   "/proc",
		sysRoot:    "/sys",
		cgroupRoot: "/sys/fs/cgroup",
		now:        time.Now,
	}
}

func (c *Collector) Sample(ctx context.Context, metricIDs []string, diskPath string) SourceSnapshot {
	source, _ := c.sample(ctx, metricIDs, diskPath)
	return source
}

func (c *Collector) sample(ctx context.Context, metricIDs []string, diskPath string) (SourceSnapshot, time.Time) {
	if err := ctx.Err(); err != nil {
		observed := c.currentTime()
		return canceledBackendSnapshot(metricIDs, err, observed), observed
	}
	for !c.mu.TryLock() {
		select {
		case <-ctx.Done():
			observed := c.currentTime()
			return canceledBackendSnapshot(metricIDs, ctx.Err(), observed), observed
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer c.mu.Unlock()
	sampledAt := c.currentTime()
	if diskPath == "" {
		diskPath = "/"
	}
	samples := make([]MetricSample, 0, len(metricIDs))
	for _, id := range metricIDs {
		if err := ctx.Err(); err != nil {
			samples = append(samples, sample(id, metricLabel(id), metricUnit(id), 0, err))
			continue
		}
		samples = append(samples, c.sampleMetric(ctx, id, diskPath))
	}
	return SourceSnapshot{
		ID:             "kandev-backend",
		Label:          "Kandev backend",
		Kind:           SourceKindBackend,
		ObservedAt:     sampledAt.UTC(),
		Metrics:        samples,
		MemoryPressure: c.sampleMemoryPressure(sampledAt),
	}, sampledAt
}

func (c *Collector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prevCPU = nil
	c.lastCPUAt = time.Time{}
	c.pressure = memoryPressureState{}
}

func (c *Collector) sampleMetric(ctx context.Context, id string, diskPath string) MetricSample {
	switch id {
	case MetricCPUPercent:
		value, err := c.cpuPercent()
		return sample(id, "CPU", "%", value, err)
	case MetricMemoryPercent:
		if source, ok := any(c).(interface {
			memoryCapacity() (used, total uint64, err error)
		}); ok {
			used, total, err := source.memoryCapacity()
			if err == nil {
				return capacityMetric(id, "Memory", total, used)
			}
		}
		value, err := c.memoryPercent()
		return sample(id, "Memory", "%", value, err)
	case MetricDiskPercent:
		capacity, err := DiskUsage(ctx, diskPath)
		if err != nil {
			return sample(id, "Disk", "%", 0, err)
		}
		return capacityMetric(id, "Disk", capacity.TotalBytes, capacity.UsedBytes)
	case MetricCPUTemp:
		value, err := c.cpuTempValue()
		return sample(id, "CPU temp", "C", value, err)
	case MetricIOLoad:
		value, err := c.ioLoadValue()
		return sample(id, "Load avg", "", value, err)
	default:
		return MetricSample{ID: id, Label: id, Available: false, Error: "unknown metric"}
	}
}

func canceledBackendSnapshot(metricIDs []string, err error, observed time.Time) SourceSnapshot {
	samples := make([]MetricSample, 0, len(metricIDs))
	for _, id := range metricIDs {
		samples = append(samples, sample(id, metricLabel(id), metricUnit(id), 0, err))
	}
	return SourceSnapshot{
		ID:         "kandev-backend",
		Label:      "Kandev backend",
		Kind:       SourceKindBackend,
		ObservedAt: observed.UTC(),
		Metrics:    samples,
	}
}

func metricLabel(id string) string {
	switch id {
	case MetricCPUPercent:
		return "CPU"
	case MetricMemoryPercent:
		return "Memory"
	case MetricDiskPercent:
		return "Disk"
	case MetricCPUTemp:
		return "CPU temp"
	case MetricIOLoad:
		return "Load avg"
	default:
		return id
	}
}

func metricUnit(id string) string {
	switch id {
	case MetricCPUPercent, MetricMemoryPercent, MetricDiskPercent:
		return "%"
	case MetricCPUTemp:
		return "C"
	default:
		return ""
	}
}

func sample(id, label, unit string, value float64, err error) MetricSample {
	if err != nil {
		return MetricSample{ID: id, Label: label, Unit: unit, Available: false, Error: err.Error()}
	}
	rounded := math.Round(value*10) / 10
	return MetricSample{ID: id, Label: label, Unit: unit, Value: &rounded, Available: true}
}

type cpuTimes struct {
	total uint64
	idle  uint64
}

func (c *Collector) cpuPercent() (float64, error) {
	current, err := readCPUTimes(c)
	if err != nil {
		return 0, err
	}
	now := c.currentTime()
	if c.prevCPU != nil && !c.lastCPUAt.IsZero() && now.Sub(c.lastCPUAt) > 2*time.Duration(MaxIntervalSeconds)*time.Second {
		c.prevCPU = nil
	}
	if c.prevCPU == nil {
		c.prevCPU = &current
		c.lastCPUAt = now
		return 0, nil
	}
	value := calculateCPUPercent(*c.prevCPU, current)
	c.prevCPU = &current
	c.lastCPUAt = now
	return value, nil
}

func calculateCPUPercent(prev, current cpuTimes) float64 {
	totalDelta := current.total - prev.total
	if totalDelta == 0 {
		return 0
	}
	idleDelta := current.idle - prev.idle
	return (1 - float64(idleDelta)/float64(totalDelta)) * 100
}

func (c *Collector) SampleWithTimestamp(ctx context.Context, settings GlobalSettings) Snapshot {
	source, now := c.sample(ctx, settings.Metrics, settings.BackendDiskPath)
	return Snapshot{
		Timestamp:        now.UTC(),
		IntervalSeconds:  settings.IntervalSeconds,
		CollectExecution: settings.CollectExecution,
		Sources:          []SourceSnapshot{source},
	}
}

func capacityMetric(id, label string, total, used uint64) MetricSample {
	if total == 0 {
		return MetricSample{ID: id, Label: label, Unit: "%", Available: false, Error: "capacity is unavailable"}
	}
	if used > total {
		used = total
	}
	value := float64(used) / float64(total) * 100
	metric := sample(id, label, "%", value, nil)
	metric.TotalBytes = uint64Pointer(total)
	metric.UsedBytes = uint64Pointer(used)
	return metric
}

func uint64Pointer(value uint64) *uint64 { return &value }

func (c *Collector) currentTime() time.Time {
	if c.now == nil {
		return time.Now()
	}
	return c.now()
}

const (
	memoryPressureStartRatio = 0.90
	memoryPressureClearRatio = 0.80
	memoryPressureStartPSI   = 5.0
	memoryPressureClearPSI   = 1.0
	memoryPressureSamples    = 3
	memoryPressureStaleAfter = 2 * MaxIntervalSeconds * time.Second
)

type memoryPressureReading struct {
	bootID        string
	currentBytes  *uint64
	limitBytes    *uint64
	highBytes     *uint64
	psiSomeAvg10  *float64
	reclaimEvents *uint64
	oomKillCount  *uint64
}

type memoryPressureState struct {
	bootID            string
	lastSampleAt      time.Time
	lastReclaimEvents *uint64
	lastOOMKillCount  *uint64
	constrainedCount  int
	healthyCount      int
	sustained         bool
}

func (c *Collector) sampleMemoryPressure(now time.Time) *MemoryPressureEvidence {
	reading := readMemoryPressure(c)
	state := &c.pressure
	if pressureStateNeedsReset(state, reading.bootID, now) {
		*state = memoryPressureState{bootID: reading.bootID}
	}

	reclaimDelta, reclaimReset := counterDelta(state.lastReclaimEvents, reading.reclaimEvents, reading.bootID != "")
	oomKillDelta, oomReset := counterDelta(state.lastOOMKillCount, reading.oomKillCount, reading.bootID != "")
	if reclaimReset || oomReset {
		resetPressureTrend(state)
		reclaimDelta = nil
		oomKillDelta = nil
	}

	limit := effectiveMemoryLimit(reading.limitBytes, reading.highBytes)
	evidence := memoryPressureEvidence(now, reading, limit, reclaimDelta, oomKillDelta)
	if evidence.AssessmentAvailable {
		updatePressureTrend(state, reading, limit, reclaimDelta)
	} else {
		state.constrainedCount = 0
		state.healthyCount = 0
	}

	evidence.Sustained = state.sustained
	state.bootID = reading.bootID
	state.lastSampleAt = now
	state.lastReclaimEvents = cloneUint64(reading.reclaimEvents)
	state.lastOOMKillCount = cloneUint64(reading.oomKillCount)
	return evidence
}

func pressureStateNeedsReset(state *memoryPressureState, bootID string, now time.Time) bool {
	stale := !state.lastSampleAt.IsZero() &&
		(now.Before(state.lastSampleAt) || now.Sub(state.lastSampleAt) > memoryPressureStaleAfter)
	bootChanged := state.bootID != "" && bootID != state.bootID
	return stale || bootChanged || bootID == ""
}

func resetPressureTrend(state *memoryPressureState) {
	state.constrainedCount = 0
	state.healthyCount = 0
	state.sustained = false
}

func memoryPressureEvidence(
	now time.Time,
	reading memoryPressureReading,
	limit, reclaimDelta, oomKillDelta *uint64,
) *MemoryPressureEvidence {
	return &MemoryPressureEvidence{
		ObservedAt: now.UTC(),
		AssessmentAvailable: reading.currentBytes != nil && limit != nil &&
			(reading.psiSomeAvg10 != nil || reclaimDelta != nil),
		MemoryCurrentBytes:  reading.currentBytes,
		MemoryLimitBytes:    reading.limitBytes,
		MemoryHighBytes:     reading.highBytes,
		PSISomeAvg10Percent: reading.psiSomeAvg10,
		ReclaimEventsDelta:  reclaimDelta,
		OOMKillDelta:        oomKillDelta,
	}
}

func updatePressureTrend(
	state *memoryPressureState,
	reading memoryPressureReading,
	limit, reclaimDelta *uint64,
) {
	used := float64(*reading.currentBytes) / float64(*limit)
	if used >= memoryPressureStartRatio && pressureCorroborated(reading.psiSomeAvg10, reclaimDelta) {
		state.constrainedCount++
		state.healthyCount = 0
		if state.constrainedCount >= memoryPressureSamples {
			state.sustained = true
		}
		return
	}
	if used < memoryPressureClearRatio && pressureSignalsHealthy(reading.psiSomeAvg10, reclaimDelta) {
		state.healthyCount++
		state.constrainedCount = 0
		if state.healthyCount >= memoryPressureSamples {
			state.sustained = false
		}
		return
	}
	state.constrainedCount = 0
	state.healthyCount = 0
}

func pressureCorroborated(psiSomeAvg10 *float64, reclaimDelta *uint64) bool {
	return (psiSomeAvg10 != nil && *psiSomeAvg10 >= memoryPressureStartPSI) ||
		(reclaimDelta != nil && *reclaimDelta > 0)
}

func pressureSignalsHealthy(psiSomeAvg10 *float64, reclaimDelta *uint64) bool {
	psiHealthy := psiSomeAvg10 == nil || *psiSomeAvg10 < memoryPressureClearPSI
	reclaimHealthy := reclaimDelta == nil || *reclaimDelta == 0
	return psiHealthy && reclaimHealthy
}

func effectiveMemoryLimit(limit, high *uint64) *uint64 {
	switch {
	case limit == nil && high == nil:
		return nil
	case limit == nil:
		return cloneUint64(high)
	case high == nil || *limit <= *high:
		return cloneUint64(limit)
	default:
		return cloneUint64(high)
	}
}

func counterDelta(previous, current *uint64, sameBoot bool) (*uint64, bool) {
	if !sameBoot || previous == nil || current == nil {
		return nil, false
	}
	if *current < *previous {
		return nil, true
	}
	delta := *current - *previous
	return &delta, false
}

func cloneUint64(value *uint64) *uint64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func unavailableExecutionSource(id, label, kind, errText string) SourceSnapshot {
	return SourceSnapshot{
		ID:      id,
		Label:   label,
		Kind:    kind,
		Metrics: []MetricSample{{ID: "error", Label: "Metrics", Available: false, Error: fmt.Sprintf("execution metrics unavailable: %s", errText)}},
	}
}
