package metrics

import "runtime"

// Capacity reports the effective CPU cores (quota-capped) and memory limit of
// the environment this collector runs in.
func (c *Collector) Capacity() (cores *float64, memoryBytes *uint64) {
	logical := runtime.NumCPU()
	var quota *float64
	if facts := c.MachineFacts(); facts != nil && facts.LogicalCPUCount > 0 {
		logical, quota = facts.LogicalCPUCount, facts.CPUQuotaEquivalents
	}
	value := float64(logical)
	if quota != nil && *quota > 0 && *quota < value {
		value = *quota
	}
	cores = &value
	if source, ok := any(c).(interface {
		memoryCapacity() (used, total uint64, err error)
	}); ok {
		if _, total, err := source.memoryCapacity(); err == nil && total > 0 {
			memoryBytes = &total
		}
	}
	if memoryBytes == nil {
		if total := installedMemoryBytes(); total > 0 {
			memoryBytes = &total
		}
	}
	return cores, memoryBytes
}
