package probe

import (
	"sync"
	"time"
)

type resourceInventory struct {
	processes map[int]processInfo
	children  map[int][]int
}

func indexResourceProcesses(table []processInfo) resourceInventory {
	inventory := resourceInventory{
		processes: make(map[int]processInfo, len(table)),
		children:  make(map[int][]int, len(table)),
	}
	for _, entry := range table {
		inventory.processes[entry.PID] = entry
		inventory.children[entry.PPID] = append(inventory.children[entry.PPID], entry.PID)
	}
	return inventory
}

func (inventory resourceInventory) owned(rootPID int, start int64, verified map[int]int64) map[int]processInfo {
	root, found := inventory.processes[rootPID]
	if !found || root.Zombie || root.StartTimeDatum != start {
		return nil
	}
	owned := make(map[int]processInfo)
	inventory.addTree(owned, rootPID, start)
	for pid, birth := range verified {
		if entry, found := inventory.processes[pid]; found && entry.StartTimeDatum == birth {
			inventory.addTree(owned, pid, start)
		}
	}
	return owned
}

// addTree adds pid and its live descendants that started no earlier than start.
func (inventory resourceInventory) addTree(owned map[int]processInfo, pid int, start int64) {
	pending := []int{pid}
	for len(pending) > 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		entry, found := inventory.processes[next]
		if _, seen := owned[next]; seen || !found || entry.Zombie || entry.StartTimeDatum < start {
			continue
		}
		owned[next] = entry
		pending = append(pending, inventory.children[next]...)
	}
}

// addDetached adopts processes that left the tree before they were first seen.
// The owner marker is accepted only when the start time is unchanged after
// reading it. Unreadable processes are excluded.
func (inventory resourceInventory) addDetached(
	reader providerEnvironmentReader,
	owned map[int]processInfo,
	start int64,
	ownerID string,
	foreign map[int]int64,
	excludedPID int,
) {
	if ownerID == "" {
		return
	}
	for pid, entry := range inventory.processes {
		if _, seen := owned[pid]; seen || pid == excludedPID || entry.Zombie || entry.StartTimeDatum < start {
			continue
		}
		if birth, known := foreign[pid]; known && birth == entry.StartTimeDatum {
			continue
		}
		matches, err := reader.HasProviderWorkloadID(pid, ownerID)
		if err != nil || !matches {
			if foreign != nil {
				foreign[pid] = entry.StartTimeDatum
			}
			continue
		}
		if current, err := reader.StartTimeDatum(pid); err == nil && current == entry.StartTimeDatum {
			inventory.addTree(owned, pid, start)
		}
	}
}

const resourceInventoryMaxAge = 250 * time.Millisecond

// One process-table scan serves every instance in this agentctl process.
var sharedResourceInventory struct {
	sync.Mutex
	sampledAt time.Time
	inventory resourceInventory
}

// resourceProcessInventory returns a scan no older than maxAge.
func resourceProcessInventory(maxAge time.Duration) (resourceInventory, error) {
	sharedResourceInventory.Lock()
	defer sharedResourceInventory.Unlock()
	if time.Since(sharedResourceInventory.sampledAt) < maxAge {
		return sharedResourceInventory.inventory, nil
	}
	reader := platformProcessTableReader()
	if reader == nil {
		return resourceInventory{}, ErrResourceCountersUnavailable
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return resourceInventory{}, err
	}
	sharedResourceInventory.inventory = indexResourceProcesses(table)
	sharedResourceInventory.sampledAt = time.Now()
	return sharedResourceInventory.inventory, nil
}
