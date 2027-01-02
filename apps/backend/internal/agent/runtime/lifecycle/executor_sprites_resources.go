package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
)

const (
	spriteMaxCPUs           = 16
	spriteMaxRAMGb          = 32
	spriteMaxDiskGb         = 1024
	spriteMinIdleTimeoutMs  = 10_000
	spriteMaxIdleTimeoutMs  = 86_400_000
	spriteAutoIdleKeepAwake = "false"
)

// spriteResourceConfig reads the profile's Sprite resources, which apply only
// when the profile selects Sprites 2. The second result is false when there is
// nothing to send, which leaves the provider defaults.
func spriteResourceConfig(metadata map[string]interface{}) (spritesv2.SpriteConfigParams, bool, error) {
	var params spritesv2.SpriteConfigParams
	switch version := strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesVersion)); version {
	case "", "1":
		return params, false, nil
	case "2":
	default:
		return params, false, fmt.Errorf("%s must be 1 or 2: %q", MetadataKeySpritesVersion, version)
	}
	settings := []struct {
		key   string
		apply func(raw string) error
	}{
		{MetadataKeySpritesMaxCPUs, func(raw string) (err error) {
			params.MaxCPUs, err = parseSpriteInteger(MetadataKeySpritesMaxCPUs, raw, 1, spriteMaxCPUs)
			return err
		}},
		{MetadataKeySpritesMaxRAMGb, func(raw string) (err error) {
			params.MaxRAMGb, err = parseSpriteGigabytes(MetadataKeySpritesMaxRAMGb, raw, spriteMaxRAMGb)
			return err
		}},
		{MetadataKeySpritesMaxDiskGb, func(raw string) (err error) {
			params.MaxDiskGb, err = parseSpriteGigabytes(MetadataKeySpritesMaxDiskGb, raw, spriteMaxDiskGb)
			return err
		}},
		{MetadataKeySpritesAutoIdle, func(raw string) (err error) {
			params.AutoIdle, err = parseSpriteAutoIdle(raw)
			return err
		}},
		{MetadataKeySpritesIdleTimeoutMs, func(raw string) (err error) {
			params.IdleTimeoutMs, err = parseSpriteInteger(
				MetadataKeySpritesIdleTimeoutMs, raw, spriteMinIdleTimeoutMs, spriteMaxIdleTimeoutMs)
			return err
		}},
	}
	configured := false
	for _, setting := range settings {
		raw := strings.TrimSpace(getMetadataString(metadata, setting.key))
		if raw == "" {
			continue
		}
		if err := setting.apply(raw); err != nil {
			return spritesv2.SpriteConfigParams{}, false, err
		}
		configured = true
	}
	return params, configured, nil
}

func parseSpriteInteger(key, raw string, minimum, maximum int64) (spritesv2.Opt[int64], error) {
	number, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || number < minimum || number > maximum {
		return spritesv2.Opt[int64]{}, fmt.Errorf("%s must be a whole number from %d to %d: %q", key, minimum, maximum, raw)
	}
	return spritesv2.Some(number), nil
}

func parseSpriteGigabytes(key, raw string, maximum float64) (spritesv2.Opt[float64], error) {
	size, err := strconv.ParseFloat(raw, 64)
	// The negated range also rejects NaN.
	if err != nil || !(size > 0 && size <= maximum) {
		return spritesv2.Opt[float64]{}, fmt.Errorf("%s must be more than 0 and at most %g GB: %q", key, maximum, raw)
	}
	return spritesv2.Some(size), nil
}

func parseSpriteAutoIdle(raw string) (spritesv2.AutoIdle, error) {
	switch mode := spritesv2.AutoIdleMode(raw); mode {
	case spritesv2.AutoIdleModeSuspend, spritesv2.AutoIdleModeWarm:
		return spritesv2.AutoIdle{AutoIdleMode: &mode}, nil
	case spriteAutoIdleKeepAwake:
		keepAwake := false
		return spritesv2.AutoIdle{Bool: &keepAwake}, nil
	default:
		return spritesv2.AutoIdle{}, fmt.Errorf("%s must be %q, %q or %q: %q", MetadataKeySpritesAutoIdle,
			spritesv2.AutoIdleModeSuspend, spritesv2.AutoIdleModeWarm, spriteAutoIdleKeepAwake, raw)
	}
}

func (r *SpritesExecutor) createSpriteWithResources(
	ctx context.Context,
	client *sprites.Client,
	token, name string,
	config spritesv2.SpriteConfigParams,
) (*sprites.Sprite, error) {
	// A repeated create would conflict with the name the first attempt reserved.
	_, err := r.newSpritesV2Client(token).Sprites.Create(ctx,
		spritesv2.SpriteCreateParams{Name: name, Config: config}, spritesv2.WithMaxRetries(0))
	if err != nil {
		var apiErr *spritesv2.Error
		if errors.As(err, &apiErr) && (apiErr.StatusCode == 400 || apiErr.StatusCode == 422) {
			return nil, &definiteSpriteCreateRefusalError{cause: fmt.Errorf(
				"the provider rejected the Sprite resources in this profile (HTTP %d); change them or set them to the Sprites default",
				apiErr.StatusCode)}
		}
		return nil, err
	}
	return client.Sprite(name), nil
}

// spriteResourceWarning explains that configured resources have no effect on a
// sandbox whose backend cannot apply them. It is empty when they were applied.
func spriteResourceWarning(backend spriteBackend, metadata map[string]interface{}) string {
	_, configured, err := spriteResourceConfig(metadata)
	if err != nil || !configured || backend == spriteBackendV2 {
		return ""
	}
	return "The size and idle settings in this profile were not applied, because Sprites.dev created a Sprites 1 sandbox."
}

const spriteResourceWarningDetail = "Sprites.dev chooses the version from the organization that owns the API token. " +
	"Check that the token belongs to the organization where Sprites 2 is turned on, or choose Sprites 1 in the profile."
