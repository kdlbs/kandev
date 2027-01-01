//go:build !linux && !darwin && !windows

package probe

// platformResourceReader returns nil where no counter reader exists.
func platformResourceReader() resourceReader { return nil }
