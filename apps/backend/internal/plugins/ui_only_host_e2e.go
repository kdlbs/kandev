//go:build e2e_ui_only

package plugins

import "os"

func configureUIOnlyE2E(s *Service) {
	if os.Getenv("KANDEV_E2E_MOCK") == "true" {
		const fixtureVersion = "9.0.0"
		s.uiOnly.floor = fixtureVersion
		s.uiOnly.testHostVersion = fixtureVersion
	}
}
