package sprites

import (
	"errors"
	"fmt"
	"strings"
)

// ErrSpriteNotFound is returned when an upstream Sprites API call indicates the
// sandbox does not exist. The upstream SDK currently returns plain errors with
// a "sprite not found: <name>" message for 404 responses; this sentinel lets
// callers branch on that case without ad-hoc string matching.
var ErrSpriteNotFound = errors.New("sprite not found")

// WrapNotFound wraps err with ErrSpriteNotFound when err looks like an upstream
// "sprite not found" / 404 response. Other errors are returned unchanged. Pass
// the returned error to errors.Is(err, ErrSpriteNotFound) to detect the case.
func WrapNotFound(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrSpriteNotFound) {
		return err
	}
	if !hasExactSpriteNotFoundError(err) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrSpriteNotFound, err)
}

// IsNotFound reports whether err originated from an upstream "not found"
// response, even when WrapNotFound has not been applied. Useful for callers
// that receive a raw upstream error.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrSpriteNotFound) {
		return true
	}
	return hasExactSpriteNotFoundError(err)
}

func looksLikeNotFound(msg string) bool {
	message := strings.ToLower(strings.TrimSpace(msg))
	if message == "sprite not found" {
		return true
	}
	const providerPrefix = "sprite not found:"
	if !strings.HasPrefix(message, providerPrefix) {
		return false
	}
	resourceName := strings.TrimSpace(strings.TrimPrefix(message, providerPrefix))
	return resourceName != "" && len(strings.Fields(resourceName)) == 1
}

func hasExactSpriteNotFoundError(err error) bool {
	for current := err; current != nil; current = errors.Unwrap(current) {
		if looksLikeNotFound(current.Error()) {
			return true
		}
	}
	return false
}
