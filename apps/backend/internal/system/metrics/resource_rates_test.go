package metrics

import (
	"testing"
	"time"
)

func TestResourceTreeCounterRates(t *testing.T) {
	old := ResourceTreeCounters{Processes: []ResourceProcessCounters{
		{PID: 5, Birth: 10, CPUSeconds: new(1.0), ReadBytes: new(uint64(200)), WriteBytes: new(uint64(600))},
		{PID: 6, Birth: 9, CPUSeconds: new(1.0)},
	}}
	current := ResourceTreeCounters{Processes: []ResourceProcessCounters{
		{PID: 5, Birth: 10, CPUSeconds: new(2.0), ReadBytes: new(uint64(200)), WriteBytes: new(uint64(500))},
		{PID: 6, Birth: 12, CPUSeconds: new(4.0)},
	}}
	rates := ProcessResourceRates(old, current, 2*time.Second)
	if len(rates) != 2 || rates[0].CPUCores == nil || *rates[0].CPUCores != .5 ||
		rates[0].ReadBytesPerSecond == nil || *rates[0].ReadBytesPerSecond != 0 ||
		rates[0].WriteBytesPerSecond != nil || rates[1].CPUCores != nil {
		t.Fatalf("invalid rates: %#v", rates)
	}
}
