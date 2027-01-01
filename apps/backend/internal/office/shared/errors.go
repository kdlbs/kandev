package shared

import "errors"

// ErrAgentPermissionsChanged means a permission replacement was based on a
// stale agent snapshot. The caller must reload before retrying the update.
var ErrAgentPermissionsChanged = errors.New("agent permissions changed before update")
