// Package launchclass defines stable launch failure classes shared across the
// task service, orchestrator, and lifecycle boundaries.
package launchclass

import "errors"

// ErrProviderMisconfigured marks an agent or executor provider configuration
// that cannot launch. Callers may map it to the stable PROVIDER_MISCONFIGURED
// failure class without importing a runtime package.
var ErrProviderMisconfigured = errors.New("PROVIDER_MISCONFIGURED")
