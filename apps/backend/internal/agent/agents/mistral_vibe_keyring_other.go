//go:build !windows

package agents

import "context"

func mistralVibeWindowsLookup(context.Context, string, string) (string, error) {
	return "", errMistralVibeKeyringUnsupported
}
