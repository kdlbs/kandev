package metrics

import (
	"math"
	"sort"
	"sync"
	"time"
)

const (
	// History slots cover the last 15 minutes at 5 s resolution.
	HistorySlotCount       = 180
	HistorySlotSeconds     = 5
	HistorySourceLimit     = 100
	HistoryRetention       = 15 * time.Minute
	HistoryIntervalSeconds = HistorySlotSeconds
	historySlotBytes       = 20 // uint32 slot plus four float32 values
)

// HistorySample is one numeric reading retained for a source.
type HistorySample struct {
	Time   int64    `json:"time"`
	CPU    *float32 `json:"cpu,omitempty"`
	Memory *float32 `json:"memory,omitempty"`
	Read   *float32 `json:"read,omitempty"`
	Write  *float32 `json:"write,omitempty"`
}

// ResourceHistory is the retained window sent once when interest is added.
// IntervalSeconds is the widest expected spacing between its samples.
type ResourceHistory struct {
	SessionID       string          `json:"session_id,omitempty"`
	ExecutionID     string          `json:"execution_id,omitempty"`
	IntervalSeconds float64         `json:"interval_seconds"`
	Samples         []HistorySample `json:"samples"`
}

type historySlot struct {
	Slot   uint32
	CPU    float32
	Memory float32
	Read   float32
	Write  float32
}

type historyKey struct {
	sessionID   string
	executionID string
}

type historySource struct {
	sessionID       string
	executionID     string
	intervalSeconds float64 // slowest sampling interval in the window
	intervalSlot    uint32  // slot that last used intervalSeconds
	ring            [HistorySlotCount]historySlot
	lastUsed        uint64
}

// HistoryRecorder keeps a bounded in-memory ring for the host and sessions.
type HistoryRecorder struct {
	mu      sync.Mutex
	host    *historySource
	sources map[historyKey]*historySource
	latest  map[string]historyKey
	order   uint64
	now     func() time.Time
}

func NewHistoryRecorder() *HistoryRecorder {
	return &HistoryRecorder{
		sources: make(map[historyKey]*historySource),
		latest:  make(map[string]historyKey),
		now:     time.Now,
	}
}

// RecordHost retains one host sample and its actual sampling interval. Nil
// marks an unmeasured channel.
func (r *HistoryRecorder) RecordHost(at time.Time, cpu, memory, read, write *float64, intervalSeconds float64) {
	if r == nil {
		return
	}
	at = r.sampleTime(at)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.host == nil {
		r.host = &historySource{}
	}
	r.order++
	r.host.lastUsed = r.order
	recordHistoryInterval(r.host, at, intervalSeconds)
	recordHistorySlot(r.host, at, cpu, memory, read, write)
	r.pruneLocked(r.sampleTime(time.Time{}))
}

// RecordSession retains totals for one session execution and its actual
// sampling interval.
func (r *HistoryRecorder) RecordSession(sessionID, executionID string, at time.Time, totals ResourceTotals, intervalSeconds float64) {
	if r == nil || sessionID == "" {
		return
	}
	at = r.sampleTime(at)
	r.mu.Lock()
	defer r.mu.Unlock()
	key := historyKey{sessionID: sessionID, executionID: executionID}
	source := r.sources[key]
	if source == nil {
		source = &historySource{sessionID: sessionID, executionID: executionID}
		r.sources[key] = source
	}
	r.order++
	source.lastUsed = r.order
	recordHistoryInterval(source, at, intervalSeconds)
	r.latest[sessionID] = key
	recordHistorySlot(source, at, totals.CPUCores, float64Pointer(totals.MemoryBytes), totals.ReadBytesPerSecond, totals.WriteBytesPerSecond)
	r.pruneLocked(r.sampleTime(time.Time{}))
	r.evictLeastRecentlyUsedLocked()
}

// HostHistory returns the retained host window.
func (r *HistoryRecorder) HostHistory() ResourceHistory {
	if r == nil {
		return ResourceHistory{IntervalSeconds: HistoryIntervalSeconds, Samples: []HistorySample{}}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(r.sampleTime(time.Time{}))
	if r.host == nil {
		return ResourceHistory{IntervalSeconds: HistoryIntervalSeconds, Samples: []HistorySample{}}
	}
	return historyFromSource(r.host, r.sampleTime(time.Time{}))
}

// SessionHistory returns the newest retained window for one session.
func (r *HistoryRecorder) SessionHistory(sessionID string) (ResourceHistory, bool) {
	if r == nil || sessionID == "" {
		return ResourceHistory{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(r.sampleTime(time.Time{}))
	key, ok := r.latest[sessionID]
	if !ok {
		return ResourceHistory{}, false
	}
	source := r.sources[key]
	if source == nil {
		return ResourceHistory{}, false
	}
	history := historyFromSource(source, r.sampleTime(time.Time{}))
	if len(history.Samples) == 0 {
		return ResourceHistory{}, false
	}
	return history, true
}

// SessionHistories returns retained windows for the named sessions in order.
func (r *HistoryRecorder) SessionHistories(sessionIDs []string) []ResourceHistory {
	if r == nil {
		return nil
	}
	out := make([]ResourceHistory, 0, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		if history, ok := r.SessionHistory(sessionID); ok {
			out = append(out, history)
		}
	}
	return out
}

// EvictSession drops every retained window for a deleted session.
func (r *HistoryRecorder) EvictSession(sessionID string) {
	if r == nil || sessionID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for key := range r.sources {
		if key.sessionID == sessionID {
			delete(r.sources, key)
		}
	}
	delete(r.latest, sessionID)
}

// Prune drops expired readings using the recorder clock.
func (r *HistoryRecorder) Prune() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(r.sampleTime(time.Time{}))
}

// SampleBytes reports the sample array storage in use.
func (r *HistoryRecorder) SampleBytes() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	count := len(r.sources)
	if r.host != nil {
		count++
	}
	return count * HistorySlotCount * historySlotBytes
}

// MaxHistorySampleBytes is the configured upper bound for sample storage.
func MaxHistorySampleBytes() int {
	return (HistorySourceLimit + 1) * HistorySlotCount * historySlotBytes
}

func (r *HistoryRecorder) sampleTime(at time.Time) time.Time {
	if !at.IsZero() {
		return at
	}
	if r.now == nil {
		return time.Now()
	}
	return r.now()
}

// recordHistoryInterval keeps the slowest interval still covered by the window,
// so readers do not mistake samples taken before a speed-up for gaps.
func recordHistoryInterval(source *historySource, at time.Time, intervalSeconds float64) {
	if intervalSeconds <= 0 || math.IsNaN(intervalSeconds) || math.IsInf(intervalSeconds, 0) {
		return
	}
	slot := historySlotFor(at)
	expired := slot >= source.intervalSlot+HistorySlotCount
	if intervalSeconds >= source.intervalSeconds || expired {
		source.intervalSeconds = intervalSeconds
		source.intervalSlot = slot
	}
}

func recordHistorySlot(source *historySource, at time.Time, cpu, memory, read, write *float64) {
	slot := historySlotFor(at)
	if slot == 0 {
		return
	}
	cpuValue := toHistoryFloat(cpu)
	memoryValue := toHistoryFloat(memory)
	readValue := toHistoryFloat(read)
	writeValue := toHistoryFloat(write)
	if math.IsNaN(float64(cpuValue)) && math.IsNaN(float64(memoryValue)) &&
		math.IsNaN(float64(readValue)) && math.IsNaN(float64(writeValue)) {
		return
	}
	target := &source.ring[slot%HistorySlotCount]
	if target.Slot != slot {
		*target = historySlot{Slot: slot, CPU: float32(math.NaN()), Memory: float32(math.NaN()), Read: float32(math.NaN()), Write: float32(math.NaN())}
	}
	keepHighest(&target.CPU, cpuValue)
	keepHighest(&target.Memory, memoryValue)
	keepHighest(&target.Read, readValue)
	keepHighest(&target.Write, writeValue)
}

func keepHighest(current *float32, value float32) {
	if math.IsNaN(float64(value)) {
		return
	}
	if math.IsNaN(float64(*current)) || value > *current {
		*current = value
	}
}

func historySlotFor(at time.Time) uint32 {
	seconds := at.Unix()
	if seconds < HistorySlotSeconds {
		return 0
	}
	return uint32(seconds / HistorySlotSeconds)
}

func toHistoryFloat(value *float64) float32 {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
		return float32(math.NaN())
	}
	return float32(*value)
}

func (r *HistoryRecorder) pruneLocked(now time.Time) {
	cutoff := historySlotFor(now)
	for key, source := range r.sources {
		pruneHistorySource(source, cutoff)
		if historySourceEmpty(source) {
			delete(r.sources, key)
			if latest, ok := r.latest[key.sessionID]; ok && latest == key {
				delete(r.latest, key.sessionID)
			}
		}
	}
	if r.host != nil {
		pruneHistorySource(r.host, cutoff)
	}
}

func pruneHistorySource(source *historySource, cutoff uint32) {
	if cutoff <= HistorySlotCount {
		return
	}
	oldest := cutoff - HistorySlotCount
	for index := range source.ring {
		slot := &source.ring[index]
		if slot.Slot != 0 && slot.Slot <= oldest {
			slot.Slot = 0
		}
	}
}

func historySourceEmpty(source *historySource) bool {
	for index := range source.ring {
		if source.ring[index].Slot != 0 {
			return false
		}
	}
	return true
}

func (r *HistoryRecorder) evictLeastRecentlyUsedLocked() {
	for len(r.sources) > HistorySourceLimit {
		var oldestKey historyKey
		var oldestOrder uint64
		found := false
		for key, source := range r.sources {
			if !found || source.lastUsed < oldestOrder {
				oldestKey = key
				oldestOrder = source.lastUsed
				found = true
			}
		}
		if !found {
			return
		}
		delete(r.sources, oldestKey)
		if latest, ok := r.latest[oldestKey.sessionID]; ok && latest == oldestKey {
			delete(r.latest, oldestKey.sessionID)
		}
	}
}

func historyFromSource(source *historySource, now time.Time) ResourceHistory {
	cutoff := historySlotFor(now)
	oldest := uint32(0)
	if cutoff > HistorySlotCount {
		oldest = cutoff - HistorySlotCount
	}
	slots := make([]historySlot, 0, HistorySlotCount)
	for index := range source.ring {
		slot := source.ring[index]
		if slot.Slot == 0 || slot.Slot <= oldest {
			continue
		}
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].Slot < slots[j].Slot })
	samples := make([]HistorySample, 0, len(slots))
	for _, slot := range slots {
		samples = append(samples, HistorySample{
			Time:   int64(slot.Slot) * HistorySlotSeconds * 1000,
			CPU:    historyFloatPointer(slot.CPU),
			Memory: historyFloatPointer(slot.Memory),
			Read:   historyFloatPointer(slot.Read),
			Write:  historyFloatPointer(slot.Write),
		})
	}
	// Retained samples are never closer together than one slot.
	interval := math.Max(source.intervalSeconds, HistorySlotSeconds)
	return ResourceHistory{
		SessionID:       source.sessionID,
		ExecutionID:     source.executionID,
		IntervalSeconds: interval,
		Samples:         samples,
	}
}

func historyFloatPointer(value float32) *float32 {
	if math.IsNaN(float64(value)) {
		return nil
	}
	copy := value
	return &copy
}

func float64Pointer(value *uint64) *float64 {
	if value == nil {
		return nil
	}
	converted := float64(*value)
	return &converted
}
