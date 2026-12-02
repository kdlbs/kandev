package controller

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestValidateTierSelectionAcceptsSupportedModes(t *testing.T) {
	for _, raw := range []string{
		`{"tier":{"mode":"order","on_failure":"same_tier_next"}}`,
		`{"tier":{"mode":"round_robin","on_failure":"next_tier"}}`,
		`{"tier":{"mode":"pace"}}`,
		`{"model":{"cost":"free"}}`,
	} {
		if err := validateTierSelection(json.RawMessage(raw), 0); err != nil {
			t.Fatalf("%s rejected: %v", raw, err)
		}
	}
}

func TestValidateTierSelectionRejectsUnsupportedModes(t *testing.T) {
	for _, raw := range []string{
		`{"tier":{"mode":"cost"}}`,
		`{"tier":{"mode":"random"}}`,
		`{"tier":{"mode":"headroom"}}`,
		`{"tier":{"mode":"order","on_failure":"first_tier"}}`,
		`{"tier":"order"}`,
	} {
		err := validateTierSelection(json.RawMessage(raw), 0)
		if !errors.Is(err, ErrDynamicProfileRule) {
			t.Fatalf("%s err = %v, want a dynamic profile rule error", raw, err)
		}
	}
}
