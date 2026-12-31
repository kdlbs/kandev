package metrics

import (
	"math"
	"time"
)

type ProcessResourceRate struct {
	Process             ResourceProcessCounters
	CPUCores            *float64
	ReadBytesPerSecond  *float64
	WriteBytesPerSecond *float64
}

type resourceProcessIdentity struct {
	pid   int
	birth int64
}

// ProcessResourceRates compares counters from the same authorized execution.
// The caller supplies the interval between the two reads. Without a positive
// interval there are no rates.
func ProcessResourceRates(previous, current ResourceTreeCounters, elapsed time.Duration) []ProcessResourceRate {
	baseline := make(map[resourceProcessIdentity]ResourceProcessCounters, len(previous.Processes))
	if elapsed > 0 {
		for _, process := range previous.Processes {
			baseline[resourceProcessIdentity{process.PID, process.Birth}] = process
		}
	}
	rates := make([]ProcessResourceRate, 0, len(current.Processes))
	for _, process := range current.Processes {
		rate := ProcessResourceRate{Process: process}
		if old, ok := baseline[resourceProcessIdentity{process.PID, process.Birth}]; ok {
			seconds := elapsed.Seconds()
			rate.CPUCores = counterRate(old.CPUSeconds, process.CPUSeconds, seconds)
			rate.ReadBytesPerSecond = counterRate(old.ReadBytes, process.ReadBytes, seconds)
			rate.WriteBytesPerSecond = counterRate(old.WriteBytes, process.WriteBytes, seconds)
		}
		rates = append(rates, rate)
	}
	return rates
}

func counterRate[T float64 | uint64](previous, current *T, seconds float64) *float64 {
	if previous == nil || current == nil || *current < *previous {
		return nil
	}
	value := float64(*current-*previous) / seconds
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}
