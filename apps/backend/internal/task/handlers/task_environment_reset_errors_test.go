package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/task/service"
)

func TestResetEnvironmentErrorResponse(t *testing.T) {
	pushErr := fmt.Errorf("%w: %w", service.ErrBranchPushFailed, errors.New("fatal: 'origin' does not appear to be a git repository /home/me/repo"))
	tests := []struct {
		name      string
		err       error
		status    int
		errorCode string
		message   string
	}{
		{"no environment", service.ErrNoEnvironment, http.StatusNotFound, "", service.ErrNoEnvironment.Error()},
		{"session running", service.ErrSessionRunning, http.StatusConflict, "", service.ErrSessionRunning.Error()},
		{"push failed", pushErr, http.StatusConflict, "branch_push_failed", service.ErrBranchPushFailed.Error()},
		{"anything else", errors.New("teardown failed at /var/lib/kandev"), http.StatusInternalServerError, "", "failed to reset task environment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := resetEnvironmentErrorResponse(tt.err)
			if status != tt.status {
				t.Fatalf("status = %d, want %d", status, tt.status)
			}
			if body["error"] != tt.message {
				t.Fatalf("error = %q, want %q", body["error"], tt.message)
			}
			code, hasCode := body["error_code"]
			if tt.errorCode == "" && hasCode {
				t.Fatalf("unexpected error_code %v", code)
			}
			if tt.errorCode != "" && code != tt.errorCode {
				t.Fatalf("error_code = %v, want %q", code, tt.errorCode)
			}
		})
	}
}
