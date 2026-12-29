//go:build !linux && !darwin

package probe

// platformResourceReader returns nil where no counter reader exists (Windows).
func platformResourceReader() resourceReader { return nil }
