package models

import "errors"

// ErrProfileCredentialSourcesChanged reports a credential source replaced during a profile update.
var ErrProfileCredentialSourcesChanged = errors.New("profile credential sources changed; reload before saving")
