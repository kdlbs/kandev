//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteContinuitySpritesLiveConfigSeparatesFixturesAndCredentials(t *testing.T) {
	const primary = "fm2_primary_fixture"
	const listOnly = "fm2_list_fixture"
	t.Setenv(remoteContinuitySpritesV1TokenEnv, "fm2_v1_fixture")
	t.Setenv(remoteContinuitySpritesListOnlyTokenEnv, listOnly)
	controller := remoteContinuityController{Harness: &remoteContinuityHarnessConfig{SpritesToken: primary}}
	for _, entry := range controller.buildEnvironment() {
		if strings.HasPrefix(entry, remoteContinuitySpritesV1TokenEnv+"=") || strings.HasPrefix(entry, remoteContinuitySpritesListOnlyTokenEnv+"=") {
			t.Fatal("fixture credential reached the backend child")
		}
	}
	spec := remoteContinuityProviderSpec{Sprites: true, RequireSpritesListOnlyToken: true, RequireSpritesV1Fixture: true}
	cfg, err := parseRemoteContinuitySpritesLiveConfig(spec, primary, listOnly, "1", "kandev-sprites1-fixture", "owned-v1-fixture", "execution-1", "task-1", "session-1")
	if err != nil {
		t.Fatalf("parse live Sprite config: %v", err)
	}
	if cfg.PrimaryToken != primary || cfg.ListOnlyToken != listOnly || cfg.V1Fixture.Name != "kandev-sprites1-fixture" ||
		cfg.V1Fixture.ExecutionID != "execution-1" || cfg.V1Fixture.TaskID != "task-1" || cfg.V1Fixture.SessionID != "session-1" {
		t.Fatalf("parsed live Sprite config did not retain the designated test inputs")
	}

	cases := []struct {
		name, primary, listOnly, disposable, v1Name, marker, want string
	}{
		{"same token", primary, primary, "1", "kandev-v1", "marker", "separate"},
		{"missing list-only token", primary, "", "1", "kandev-v1", "marker", "list-only"},
		{"missing retained fixture", primary, listOnly, "1", "", "marker", "fixture name"},
		{"missing owner marker", primary, listOnly, "1", "kandev-v1", "", "owner marker"},
		{"wrong resource prefix", primary, listOnly, "1", "unowned-v1", "marker", "fixture name"},
		{"non-disposable organization", primary, listOnly, "0", "kandev-v1", "marker", "disposable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseRemoteContinuitySpritesLiveConfig(spec, tc.primary, tc.listOnly, tc.disposable, tc.v1Name, tc.marker, "execution-1", "task-1", "session-1")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("config error = %v, want a safe diagnostic containing %q", err, tc.want)
			}
			for _, secret := range []string{primary, listOnly} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("config error exposed a credential: %v", err)
				}
			}
		})
	}
	_, err = parseRemoteContinuitySpritesLiveConfig(spec, primary, listOnly, "1", "kandev-v1", "marker", "", "task-1", "session-1")
	if err == nil || !strings.Contains(err.Error(), remoteContinuitySpritesV1ExecutionIDEnv) || strings.Contains(err.Error(), primary) {
		t.Fatalf("missing retained fixture execution identity error = %v", err)
	}
}

func TestRemoteContinuitySpritesLiveConfigRequiresOnlyExecutionCredentialForSprite2Scenarios(t *testing.T) {
	spec := remoteContinuityProviderSpec{Sprites: true}
	cfg, err := parseRemoteContinuitySpritesLiveConfig(spec, "fm2_primary_fixture", "not-a-scoped-token", "1", "unowned-v1", "", "", "", "")
	if err != nil {
		t.Fatalf("parse Sprite 2 scenario config without unrelated fixtures: %v", err)
	}
	if cfg.PrimaryToken != "fm2_primary_fixture" || cfg.ListOnlyToken != "" || cfg.V1Fixture != (remoteContinuityRetainedSpriteFixture{}) {
		t.Fatalf("Sprite 2 scenario config unexpectedly includes optional transport fixtures")
	}

	for _, tc := range []struct {
		name, primary, disposable, want string
	}{
		{"missing primary token", "", "1", "SPRITES_API_TOKEN"},
		{"wrong credential scope", "personal-token", "1", "fm2_"},
		{"missing disposable organization", "fm2_primary_fixture", "0", "disposable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseRemoteContinuitySpritesLiveConfig(spec, tc.primary, "", tc.disposable, "", "", "", "", "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("base Sprite credential gate error = %v, want %q", err, tc.want)
			}
		})
	}

	explicitResume := remoteContinuityProviderSpec{Sprites: true, RequireSpritesListOnlyToken: true, RequireSpritesV1Fixture: true}
	_, err = parseRemoteContinuitySpritesLiveConfig(explicitResume, "fm2_primary_fixture", "", "1", "", "", "", "", "")
	if err == nil || !strings.Contains(err.Error(), remoteContinuitySpritesListOnlyTokenEnv) {
		t.Fatalf("ExplicitResume must require its list-only fixture before provider setup: %v", err)
	}
}

func TestRemoteContinuitySpritesListOnlyProbeUsesOnlyRestrictedCredential(t *testing.T) {
	const restricted = "fm2_list_only_secret"
	var listedToken, execToken string
	var execCalls atomic.Int32
	err := runRemoteContinuityListOnlyProbe(t.Context(), restricted, "kandev-v2-fixture",
		func(_ context.Context, token, name string) error {
			listedToken = token
			if name != "kandev-v2-fixture" {
				return fmt.Errorf("unexpected fixture name")
			}
			return nil
		},
		func(_ context.Context, token, name string) error {
			execCalls.Add(1)
			execToken = token
			if name != "kandev-v2-fixture" {
				return fmt.Errorf("unexpected fixture name")
			}
			return errors.New("sprite command transport failed with HTTP 403")
		})
	if err != nil {
		t.Fatalf("list-only denial probe: %v", err)
	}
	if listedToken != restricted || execToken != restricted || execCalls.Load() != 1 {
		t.Fatalf("restricted probe used an unexpected credential or request count")
	}

	t.Run("list failure prevents exec", func(t *testing.T) {
		called := false
		err := runRemoteContinuityListOnlyProbe(t.Context(), restricted, "kandev-v2-fixture",
			func(context.Context, string, string) error { return errors.New("list failed with token " + restricted) },
			func(context.Context, string, string) error { called = true; return nil })
		if err == nil || strings.Contains(err.Error(), restricted) || called {
			t.Fatalf("list failure was not sanitized or exec ran: err=%v exec_called=%t", err, called)
		}
	})

	t.Run("unexpected exec success is a failure", func(t *testing.T) {
		err := runRemoteContinuityListOnlyProbe(t.Context(), restricted, "kandev-v2-fixture",
			func(context.Context, string, string) error { return nil },
			func(context.Context, string, string) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "unexpectedly allowed") || strings.Contains(err.Error(), restricted) {
			t.Fatalf("unexpected exec success diagnostic = %v", err)
		}
	})

	t.Run("non-permission failure is not accepted as denial", func(t *testing.T) {
		err := runRemoteContinuityListOnlyProbe(t.Context(), restricted, "kandev-v2-fixture",
			func(context.Context, string, string) error { return nil },
			func(context.Context, string, string) error {
				return errors.New("sprite command transport failed with HTTP 500")
			})
		if err == nil || !strings.Contains(err.Error(), "HTTP 500") || strings.Contains(err.Error(), restricted) {
			t.Fatalf("provider failure diagnostic = %v", err)
		}
	})
}

func TestRemoteContinuityGoBuildObservationSamplesAndCleansUp(t *testing.T) {
	started := make(chan struct{})
	buildStarted := make(chan struct{})
	sampled := make(chan struct{}, 4)
	release := make(chan struct{})
	var samples, statuses, cleanups atomic.Int32
	type observation struct {
		result remoteContinuityGoBuildReport
		err    error
	}
	done := make(chan observation, 1)
	go func() {
		result, err := observeRemoteContinuityGoBuild(t.Context(), time.Millisecond, buildStarted,
			func(ctx context.Context) error {
				close(buildStarted)
				close(started)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
			func(context.Context) (remoteContinuityBuildSample, error) {
				n := samples.Add(1)
				sampled <- struct{}{}
				return remoteContinuityBuildSample{
					MemoryCurrentBytes: uint64(n * 10), MemoryPeakBytes: uint64(n * 20), OOMKillCount: 2,
					MemoryPSISomeAvg10: float64(n), MemoryPSISampled: n > 1,
					ControllerRSSBytes: uint64(n * 30), ControllerHWMBytes: uint64(n * 40),
				}, nil
			},
			func(context.Context) error { statuses.Add(1); return nil },
			func(context.Context) error { cleanups.Add(1); return nil })
		done <- observation{result: result, err: err}
	}()
	<-started
	for i := 0; i < 3; i++ {
		<-sampled
	}
	close(release)
	observed := <-done
	result, err := observed.result, observed.err
	if err != nil {
		t.Fatalf("measured build: %v", err)
	}
	lastSample := uint64(samples.Load())
	if result.SampleCount < 3 || result.StatusProbeCount < 2 || result.MemoryCurrentPeakBytes != lastSample*10 ||
		result.MemoryPeakBytes != lastSample*20 || result.MemoryPSISampleCount != result.SampleCount-1 || result.MemoryPSISomeAvg10Max != float64(lastSample) ||
		result.ControllerRSSPeakBytes != lastSample*30 || result.ControllerHighWaterBytes != lastSample*40 || result.OOMKillDelta != 0 {
		t.Fatalf("build observation missed host measurements, samples, status probes, high water, or OOM delta: %+v", result)
	}
	if cleanups.Load() != 1 {
		t.Fatalf("fixture cleanup count = %d, want one", cleanups.Load())
	}
}

func TestRemoteContinuityGoBuildReadbackAndControllerMemory(t *testing.T) {
	complete, err := parseRemoteContinuityBuildSample([]byte(`{"memory_current_bytes":10,"memory_peak_bytes":20,"oom_kill_count":0,"memory_psi_some_avg10_percent":0.5,"memory_psi_sampled":true}`))
	if err != nil || !complete.MemoryPSISampled || complete.MemoryPSISomeAvg10 != 0.5 {
		t.Fatalf("complete Sprite cgroup/PSI sample = %+v, %v", complete, err)
	}
	unknownPSI, err := parseRemoteContinuityBuildSample([]byte(`{"memory_current_bytes":10,"memory_peak_bytes":20,"oom_kill_count":0,"memory_psi_some_avg10_percent":null,"memory_psi_sampled":false}`))
	if err != nil || unknownPSI.MemoryPSISampled {
		t.Fatalf("valid cgroup sample without readable PSI = %+v, %v", unknownPSI, err)
	}
	if _, err := parseRemoteContinuityBuildSample([]byte(`{"memory_current_bytes":10,"memory_peak_bytes":20,"memory_psi_sampled":false}`)); err == nil {
		t.Fatal("cgroup sample without an OOM counter passed")
	}
	if _, err := parseRemoteContinuityBuildSample([]byte(`{"memory_current_bytes":10,"oom_kill_count":0,"memory_psi_sampled":false}`)); err == nil {
		t.Fatal("incomplete cgroup memory sample passed without a peak value")
	}
	if err := verifyRemoteContinuityCompilerReadback([]byte("compile\t4GiB\t2\t50\n")); err != nil {
		t.Fatalf("valid compiler environment readback: %v", err)
	}
	if err := verifyRemoteContinuityCompilerReadback([]byte("compile\t4GiB\t2\t25\n")); err == nil {
		t.Fatal("mismatched compiler environment readback passed")
	}
	rss, hwm, err := readRemoteContinuityControllerMemory(os.Getpid())
	if err != nil {
		t.Fatalf("read current Go test controller memory: %v", err)
	}
	if rss == 0 || hwm < rss {
		t.Fatalf("controller RSS/HWM = %d/%d, want positive RSS and HWM >= RSS", rss, hwm)
	}
}

func TestRemoteContinuityGoBuildObservationRejectsIncompleteHostSamples(t *testing.T) {
	buildStarted := make(chan struct{})
	sampled := make(chan struct{}, 1)
	var cleanups atomic.Int32
	_, err := observeRemoteContinuityGoBuild(t.Context(), time.Millisecond, buildStarted,
		func(context.Context) error {
			close(buildStarted)
			<-sampled
			return nil
		},
		func(context.Context) (remoteContinuityBuildSample, error) {
			sampled <- struct{}{}
			return remoteContinuityBuildSample{
				MemoryCurrentBytes: 10, MemoryPeakBytes: 20,
				ControllerRSSBytes: 30, ControllerHWMBytes: 20,
			}, nil
		},
		func(context.Context) error { return nil },
		func(context.Context) error { cleanups.Add(1); return nil })
	if err == nil || !strings.Contains(err.Error(), "controller RSS/HWM") {
		t.Fatalf("incomplete host sample error = %v, want controller RSS/HWM failure", err)
	}
	if cleanups.Load() != 1 {
		t.Fatalf("incomplete host sample cleanup count = %d, want one", cleanups.Load())
	}
}

func TestRemoteContinuityGoBuildObservationPreservesFailuresAndCleansUp(t *testing.T) {
	buildFailure := errors.New("make failed")
	metricFailure := errors.New("memory sample unavailable")
	cleanupFailure := errors.New("fixture cleanup failed")
	buildStarted := make(chan struct{})
	var cleanups atomic.Int32
	_, err := observeRemoteContinuityGoBuild(t.Context(), time.Millisecond, buildStarted,
		func(ctx context.Context) error {
			close(buildStarted)
			<-ctx.Done()
			return buildFailure
		},
		func(context.Context) (remoteContinuityBuildSample, error) {
			return remoteContinuityBuildSample{}, metricFailure
		},
		func(context.Context) error { return nil },
		func(context.Context) error { cleanups.Add(1); return cleanupFailure })
	if !errors.Is(err, buildFailure) || !errors.Is(err, metricFailure) || !errors.Is(err, cleanupFailure) {
		t.Fatalf("measured build error = %v, want all build, measurement, and cleanup failures", err)
	}
	if cleanups.Load() != 1 {
		t.Fatalf("failed fixture cleanup count = %d, want one", cleanups.Load())
	}
}

func TestRemoteContinuitySpritesCleanupNeverOwnsRetainedFixture(t *testing.T) {
	retained := remoteContinuityRetainedSpriteFixture{Name: "kandev-retained-v1", OwnerMarker: "fixture-owner"}
	if remoteContinuityMayDeleteSprite(retained.Name, retained, nil) {
		t.Fatal("retained Sprite 1 fixture was admitted to destructive cleanup")
	}
	owned := []remoteContinuityOwnedSprite{{Name: "kandev-new-v2", OwnerMarker: "run-owner"}}
	if !remoteContinuityMayDeleteSprite(owned[0].Name, retained, owned) {
		t.Fatal("new owner-verified Sprite 2 fixture was excluded from cleanup")
	}
	if remoteContinuityMayDeleteSprite("kandev-other", retained, owned) {
		t.Fatal("cleanup admitted a Sprite without an exact owner entry")
	}
}

func TestRemoteContinuityWSClientKeepsDuplicateResumeResponsesCorrelated(t *testing.T) {
	gate := make(chan struct{})
	firstResponse := make(chan struct{})
	var holdOnce, ownerOnce sync.Once
	var resumeRequests, ownerStarts atomic.Int32
	server := newRemoteContinuityTestWS(t, func(request remoteContinuityWSRequestFrame) ([]byte, bool) {
		if request.Action != "session.recover" {
			return []byte(fmt.Sprintf(`{"id":%q,"type":"error","payload":{"message":"unexpected action"}}`, request.ID)), true
		}
		resumeRequests.Add(1)
		ownerOnce.Do(func() { ownerStarts.Add(1) })
		response := []byte(fmt.Sprintf(`{"id":%q,"type":"response","payload":{"request_id":%q,"success":true,"session_id":"session-owner"}}`, request.ID, request.ID))
		if request.PayloadMarker == "late" {
			holdOnce.Do(func() { close(firstResponse) })
			<-gate
			return response, true
		}
		return response, true
	})
	defer server.Close()
	controller := &remoteContinuityController{BaseURL: "http://unused", WSURL: server.URL}
	first, err := controller.openWSRequest(t.Context(), "session.recover", map[string]any{"marker": "late"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	second, err := controller.openWSRequest(t.Context(), "session.recover", map[string]any{"marker": "current"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	select {
	case <-firstResponse:
	case <-time.After(time.Second):
		t.Fatal("late response was not held by the test server")
	}
	secondPayload, err := second.ReadResponse(t.Context())
	if err != nil {
		t.Fatalf("current Resume response: %v", err)
	}
	assertRemoteContinuityResumePayload(t, secondPayload, second.ID)
	close(gate)
	firstPayload, err := first.ReadResponse(t.Context())
	if err != nil {
		t.Fatalf("late Resume response: %v", err)
	}
	assertRemoteContinuityResumePayload(t, firstPayload, first.ID)
	if resumeRequests.Load() != 2 || ownerStarts.Load() != 1 {
		t.Fatalf("duplicate Resume requests=%d owner starts=%d; want two requests and one owner", resumeRequests.Load(), ownerStarts.Load())
	}
}

func assertRemoteContinuityResumePayload(t *testing.T, data []byte, requestID string) {
	t.Helper()
	var response struct {
		RequestID string `json:"request_id"`
		Success   bool   `json:"success"`
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("decode Resume response: %v", err)
	}
	if response.RequestID != requestID || !response.Success || response.SessionID != "session-owner" {
		t.Fatalf("Resume response = %+v, want request %s on the single owner session", response, requestID)
	}
}
