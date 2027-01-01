package system

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/system/database"
	"github.com/kandev/kandev/internal/system/maintenance"
)

// TestMaintenanceShrinkSuggestion covers the limits, the long-run gate, the read
// failure, the PostgreSQL case, and clearing after the file shrinks.
func TestMaintenanceShrinkSuggestion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const gib = int64(1) << 30
	clock := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	registry := maintenance.NewRegistry(func() time.Time { return clock })
	cleanup := registry.Register("delivery_cleanup")
	second := registry.Register("second_operation")

	var reads int
	var databaseBytes, reusableBytes int64
	var readErr error
	read := func(context.Context) (int64, int64, error) {
		reads++
		return databaseBytes, reusableBytes, readErr
	}
	router := gin.New()
	router.GET("/api/v1/system/database/maintenance", handleMaintenanceProgress(registry, read))
	shrinkNow := func(t *testing.T) map[string]any {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/system/database/maintenance", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
		}
		var body struct {
			Shrink map[string]any `json:"shrink"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Shrink
	}
	run := func(op *maintenance.Operation, d time.Duration) {
		op.Start(clock)
		clock = clock.Add(d)
		op.Finish()
	}

	// A file above both limits is not read before a long run has finished.
	databaseBytes, reusableBytes = 20*gib, 6*gib
	run(cleanup, 10*time.Second)
	if got := shrinkNow(t); got != nil || reads != 0 {
		t.Fatalf("after a short run: shrink = %v, reads = %d; want none and no read", got, reads)
	}

	// A long run of the second operation enables the suggestion.
	run(second, 31*time.Second)
	got := shrinkNow(t)
	if got == nil || reads != 1 {
		t.Fatalf("after a long run: shrink = %v, reads = %d; want a suggestion from one read", got, reads)
	}
	if got["finished_at"] != clock.UTC().Format(time.RFC3339Nano) ||
		got["reusable_bytes"] != float64(6*gib) || got["database_bytes"] != float64(20*gib) {
		t.Fatalf("shrink = %v, want finished_at %s with 6 GiB unused of 20 GiB", got, clock)
	}

	// Each limit alone is not enough: 1 GiB is the minimum and 25 percent the share.
	for _, tc := range []struct {
		name            string
		database, reuse int64
	}{
		{"under 1 GiB", 2 * gib, gib - 1},
		{"under 25 percent", 20 * gib, 4 * gib},
	} {
		databaseBytes, reusableBytes = tc.database, tc.reuse
		if got := shrinkNow(t); got != nil {
			t.Fatalf("%s: shrink = %v, want none", tc.name, got)
		}
	}

	// A failed read and a PostgreSQL database give no suggestion.
	databaseBytes, reusableBytes = 20*gib, 6*gib
	readErr = errors.New("reader busy")
	if got := shrinkNow(t); got != nil {
		t.Fatalf("read error: shrink = %v, want none", got)
	}
	readErr = database.ErrNotSQLite
	if got := shrinkNow(t); got != nil {
		t.Fatalf("PostgreSQL: shrink = %v, want none", got)
	}
	readErr = nil

	// A later long run of the first operation reports its own finish time.
	run(cleanup, 40*time.Second)
	if got := shrinkNow(t); got == nil || got["finished_at"] != clock.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("after a later long run: shrink = %v, want the newer finish time", got)
	}

	// Once the file is shrunk, the next read clears the suggestion.
	reusableBytes = 10 * 1024 * 1024
	if got := shrinkNow(t); got != nil {
		t.Fatalf("after shrink: shrink = %v, want none", got)
	}
}
