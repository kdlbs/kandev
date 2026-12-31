package main

import (
	"errors"
	"path/filepath"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestConfiguredOnceFailureFailsFirstPromptOnly(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "utility-fail-once")
	t.Setenv(utilityFailureMarkerEnv, marker)
	a := &mockAgent{}
	if _, err, handled := a.handleConfiguredOnceFailure(); !handled || err == nil {
		t.Fatalf("first failure = handled:%v err:%v, want handled provider error", handled, err)
	} else {
		var requestErr *acp.RequestError
		if !errors.As(err, &requestErr) || requestErr.Message != "provider temporarily unavailable" {
			t.Fatalf("first failure error = %#v, want provider temporarily unavailable", err)
		}
	}
	if _, err, handled := a.handleConfiguredOnceFailure(); handled || err != nil {
		t.Fatalf("second failure = handled:%v err:%v, want success fallthrough", handled, err)
	}
}
