package probe

import (
	"fmt"
	"testing"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceTreeOwnership(t *testing.T) {
	table := []processInfo{
		{PID: 20, PPID: 1, StartTimeDatum: 10},
		{PID: 22, PPID: 21, StartTimeDatum: 12},
		{PID: 21, PPID: 20, StartTimeDatum: 11},
		{PID: 23, PPID: 1, StartTimeDatum: 13},
		{PID: 24, PPID: 20, StartTimeDatum: 14, Zombie: true},
	}
	inventory := indexResourceProcesses(table)
	owned := inventory.owned(20, 10, nil)
	if len(owned) != 3 || owned[22].StartTimeDatum != 12 {
		t.Fatalf("unexpected owned processes: %#v", owned)
	}
	if len(inventory.owned(20, 9, nil)) != 0 {
		t.Fatal("accepted a recycled root PID")
	}
}

func TestResourceTreeRetainsVerifiedDescendantAfterReparent(t *testing.T) {
	inventory := indexResourceProcesses([]processInfo{
		{PID: 20, PPID: 1, StartTimeDatum: 10},
		{PID: 21, PPID: 1, StartTimeDatum: 11},
		{PID: 22, PPID: 21, StartTimeDatum: 12},
		{PID: 23, PPID: 1, StartTimeDatum: 15},
	})
	owned := inventory.owned(20, 10, map[int]int64{21: 11, 23: 13})
	if len(owned) != 3 || owned[22].StartTimeDatum != 12 {
		t.Fatalf("unexpected owned processes: %#v", owned)
	}
}

func BenchmarkResourceInventory(b *testing.B) {
	for _, sessions := range []int{1, 50} {
		for _, children := range []int{0, 14} {
			b.Run(fmt.Sprintf("sessions=%d/children=%d", sessions, children), func(b *testing.B) {
				table := make([]processInfo, 750)
				for i := range table {
					root := i / (children + 1) * (children + 1)
					pid := i + 2
					parent := root + 2
					if i == root {
						parent = 1
					}
					table[i] = processInfo{PID: pid, PPID: parent, StartTimeDatum: int64(pid)}
				}
				b.ReportAllocs()
				for b.Loop() {
					inventory := indexResourceProcesses(table)
					for i := range sessions {
						pid := i*(children+1) + 2
						inventory.owned(pid, int64(pid), nil)
					}
				}
			})
		}
	}
}
