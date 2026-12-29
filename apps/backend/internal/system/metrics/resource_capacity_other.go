//go:build !darwin

package metrics

// installedMemoryBytes is only needed where memoryCapacity is unavailable.
func installedMemoryBytes() uint64 { return 0 }
