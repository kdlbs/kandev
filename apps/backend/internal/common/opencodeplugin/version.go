// Package opencodeplugin owns compatibility values shared by the backend
// lifecycle and the agentctl-side OpenCode plugin host.
package opencodeplugin

import "github.com/Masterminds/semver/v3"

// MinimumRuntimeVersion is the lowest stable OpenCode v2 version that can host
// the integration plugin. The startup handshake still decides whether one
// launch actually activates a behavior.
const MinimumRuntimeVersion = "2.2.0"

// MinimumContextWindowVersion is the lowest stable OpenCode v2 version that
// publishes the per-step events used for live context measurements.
const MinimumContextWindowVersion = "2.5.1"

// Runtime eligibility reasons are fixed diagnostic values. They never contain
// version evidence unless that evidence parsed as a stable SemVer.
const (
	ReasonRuntimeEvidenceMissing   = "runtime_evidence_missing"
	ReasonRuntimeFamilyIneligible  = "runtime_family_ineligible"
	ReasonRuntimeSourceIneligible  = "runtime_source_ineligible"
	ReasonRuntimeVersionMissing    = "runtime_version_missing"
	ReasonRuntimeVersionIneligible = "runtime_version_ineligible"
)

var (
	minimumRuntimeVersion              = semver.MustParse(MinimumRuntimeVersion)
	minimumContextWindowRuntimeVersion = semver.MustParse(MinimumContextWindowVersion)
)

// ParseRuntimeVersion accepts only strict, prerelease-free SemVer values.
func ParseRuntimeVersion(value string) (*semver.Version, error) {
	parsed, err := semver.StrictNewVersion(value)
	if err != nil {
		return nil, err
	}
	if parsed.Prerelease() != "" {
		return nil, semver.ErrInvalidSemVer
	}
	return parsed, nil
}

// SupportsRuntimeVersion reports whether a stable version is at or above the
// minimum. Runtime selection still owns family and source eligibility.
func SupportsRuntimeVersion(value string) bool {
	parsed, err := ParseRuntimeVersion(value)
	if err != nil || parsed.Major() != 2 {
		return false
	}
	return !parsed.LessThan(minimumRuntimeVersion)
}

// SupportsContextWindowVersion reports whether a stable OpenCode v2 runtime
// publishes the context-window step events. Runtime selection still owns
// family and source eligibility.
func SupportsContextWindowVersion(value string) bool {
	parsed, err := ParseRuntimeVersion(value)
	if err != nil || parsed.Major() != 2 {
		return false
	}
	return !parsed.LessThan(minimumContextWindowRuntimeVersion)
}
