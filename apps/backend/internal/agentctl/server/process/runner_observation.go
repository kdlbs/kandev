package process

const (
	processObservationRetentionLimit = 32
	processObservationOutputLimit    = 64 * 1024
)

// SetInstanceID binds process handles produced by this runner to the agentctl
// instance that owns them. It is set before admission opens.
func (r *ProcessRunner) SetInstanceID(instanceID string) {
	r.mu.Lock()
	r.instanceID = instanceID
	r.mu.Unlock()
}

func processLogRef(id string) string {
	return "process:" + id
}

// Observe returns an active process or a retained terminal result.
func (r *ProcessRunner) Observe(id string, includeOutput bool) (*ProcessInfo, bool) {
	r.mu.RLock()
	proc, active := r.processes[id]
	retained, terminal := r.retained[id]
	r.mu.RUnlock()
	if active {
		info := proc.snapshot(includeOutput)
		return &info, true
	}
	if !terminal {
		return nil, false
	}
	info := copyProcessInfo(retained)
	if !includeOutput {
		info.Output = nil
	}
	return &info, true
}

// ListObservations returns active and retained terminal processes for a
// session so a wait can observe an exit that happened before registration.
func (r *ProcessRunner) ListObservations(sessionID string) []ProcessInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]ProcessInfo, 0, len(r.processes)+len(r.retained))
	for _, proc := range r.processes {
		if sessionID != "" && proc.info.SessionID != sessionID {
			continue
		}
		result = append(result, proc.snapshot(false))
	}
	for _, info := range r.retained {
		if sessionID != "" && info.SessionID != sessionID {
			continue
		}
		copied := copyProcessInfo(info)
		copied.Output = nil
		result = append(result, copied)
	}
	return result
}

// retainLocked records a bounded terminal result. The caller holds r.mu.
func (r *ProcessRunner) retainLocked(info ProcessInfo) {
	if r.retained == nil {
		r.retained = make(map[string]ProcessInfo)
	}
	info.Output = trimProcessOutput(info.Output, processObservationOutputLimit)
	if _, exists := r.retained[info.ID]; exists {
		r.retained[info.ID] = info
		return
	}
	r.retained[info.ID] = info
	r.retainedOrder = append(r.retainedOrder, info.ID)
	for len(r.retainedOrder) > processObservationRetentionLimit {
		oldest := r.retainedOrder[0]
		r.retainedOrder = r.retainedOrder[1:]
		delete(r.retained, oldest)
	}
}

func copyProcessInfo(info ProcessInfo) ProcessInfo {
	copied := info
	if info.ExitCode != nil {
		exitCode := *info.ExitCode
		copied.ExitCode = &exitCode
	}
	if len(info.Output) > 0 {
		copied.Output = append([]ProcessOutputChunk(nil), info.Output...)
	}
	return copied
}

func trimProcessOutput(chunks []ProcessOutputChunk, limit int) []ProcessOutputChunk {
	if limit <= 0 || len(chunks) == 0 {
		return nil
	}
	total := 0
	for _, chunk := range chunks {
		total += len(chunk.Data)
	}
	if total <= limit {
		return append([]ProcessOutputChunk(nil), chunks...)
	}
	start := total - limit
	out := make([]ProcessOutputChunk, 0, len(chunks))
	for _, chunk := range chunks {
		if start >= len(chunk.Data) {
			start -= len(chunk.Data)
			continue
		}
		data := chunk.Data
		if start > 0 {
			data = data[start:]
			start = 0
		}
		out = append(out, ProcessOutputChunk{
			Stream: chunk.Stream, Data: data, Timestamp: chunk.Timestamp,
		})
	}
	return out
}
