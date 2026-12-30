package models

import "errors"

const devcontainerConfigKey = "devcontainer"

// DevcontainerConfigKeys are the profile settings that let a task build an
// image from its repository.
var DevcontainerConfigKeys = []string{devcontainerConfigKey, "devcontainer_rebuild"}

// ErrDevcontainerAdminRequired gates the profile option that builds images from
// repositories. A build is no per-user resource, so like the direct build route
// it needs an administrator.
var ErrDevcontainerAdminRequired = errors.New("administrator identity required to build images from repositories")

// CheckDevcontainerLocked refuses to turn the option on or to request another
// build. Keeping or removing what is stored is fine, and so is "false".
func CheckDevcontainerLocked(config, stored map[string]string) error {
	for _, key := range DevcontainerConfigKeys {
		off := config[key] == "" || key == devcontainerConfigKey && config[key] == "false"
		if !off && config[key] != stored[key] {
			return ErrDevcontainerAdminRequired
		}
	}
	return nil
}
