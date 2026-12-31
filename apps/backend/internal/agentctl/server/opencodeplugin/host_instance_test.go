package opencodeplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type testClockTimer struct {
	clock  *testHostClock
	due    time.Time
	fn     func()
	active bool
}

func (t *testClockTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	wasActive := t.active
	t.active = false
	return wasActive
}

type testHostClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*testClockTimer
}

func newTestHostClock() *testHostClock {
	return &testHostClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
}

func (c *testHostClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testHostClock) AfterFunc(duration time.Duration, fn func()) hostTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &testClockTimer{clock: c, due: c.now.Add(duration), fn: fn, active: true}
	c.timers = append(c.timers, timer)
	return timer
}

func (c *testHostClock) Advance(duration time.Duration) {
	c.mu.Lock()
	target := c.now.Add(duration)
	c.mu.Unlock()
	for {
		c.mu.Lock()
		var next *testClockTimer
		for _, timer := range c.timers {
			if !timer.active || timer.due.After(target) {
				continue
			}
			if next == nil || timer.due.Before(next.due) {
				next = timer
			}
		}
		if next == nil {
			c.now = target
			c.mu.Unlock()
			return
		}
		c.now = next.due
		next.active = false
		fn := next.fn
		c.mu.Unlock()
		fn()
	}
}

func startInstanceTestHost(
	t *testing.T, committer Committer, clock hostClock, options ...func(*Options),
) (*Host, Bootstrap, *observer.ObservedLogs) {
	t.Helper()
	all := append([]func(*Options){func(options *Options) { options.clock = clock }}, options...)
	return startTestHost(t, committer, all...)
}

func postRelease(t *testing.T, host *Host, bootstrap Bootstrap, instanceID string) (int, map[string]any) {
	t.Helper()
	return doJSON(t, host, bootstrap, http.MethodPost, "/v1/release",
		ReleaseRequest{InstanceID: instanceID}, "")
}

func helloForInstance(
	bootstrap Bootstrap, instanceID string, processID int, directory string, behaviors ...BehaviorRef,
) HelloRequest {
	hello := helloBody(bootstrap, behaviors...)
	hello.InstanceID = instanceID
	hello.ProcessID = processID
	hello.Directory = directory
	return hello
}

func activateInstance(t *testing.T, host *Host, bootstrap Bootstrap, instanceID string) map[string]any {
	t.Helper()
	status, response := doJSON(t, host, bootstrap, http.MethodPost,
		"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+instanceID, nil, "")
	if status != http.StatusOK {
		t.Fatalf("activate %s status = %d, want 200 (%#v)", instanceID, status, response)
	}
	if !host.Ready() {
		t.Fatalf("host did not become ready after activating %s", instanceID)
	}
	return response
}

func eventBodyForInstance(
	bootstrap Bootstrap, instanceID string, events ...ObservationEnvelope,
) EventRequest {
	body := eventBody(bootstrap, events...)
	body.InstanceID = instanceID
	return body
}

func configForInstance(
	t *testing.T, host *Host, bootstrap Bootstrap, instanceID string, revision uint64,
) (int, map[string]any) {
	t.Helper()
	path := fmt.Sprintf("/v1/config?lease=%s&revision=%d&instanceId=%s",
		bootstrap.LeaseID, revision, instanceID)
	return doJSON(t, host, bootstrap, http.MethodGet, path, nil, "")
}

func responseError(response map[string]any) string {
	value, _ := response["error"].(string)
	return value
}

func shellClaimsFromConfig(t *testing.T, config map[string]any) []any {
	t.Helper()
	behaviors, ok := config["behaviors"].(map[string]any)
	if !ok {
		t.Fatalf("config behaviors = %#v", config["behaviors"])
	}
	shell, ok := behaviors[BehaviorShellOutcomes].(map[string]any)
	if !ok {
		t.Fatalf("shell behavior missing from config: %#v", behaviors)
	}
	data, ok := shell["data"].(map[string]any)
	if !ok {
		t.Fatalf("shell data = %#v", shell["data"])
	}
	claims, ok := data["claims"].([]any)
	if !ok {
		t.Fatalf("shell claims = %#v", data["claims"])
	}
	return claims
}

func acceptedEventCount(response map[string]any) int {
	accepted, _ := response["accepted"].([]any)
	return len(accepted)
}

func logsWithMessage(logs *observer.ObservedLogs, message string) []observer.LoggedEntry {
	var matched []observer.LoggedEntry
	for _, entry := range logs.All() {
		if entry.Message == message {
			matched = append(matched, entry)
		}
	}
	return matched
}

func requireInstanceLogFields(t *testing.T, entry observer.LoggedEntry, leaseID string) {
	t.Helper()
	fields := entry.ContextMap()
	if fields["lease_id"] != leaseID {
		t.Fatalf("log %q lease_id = %#v, want %q", entry.Message, fields["lease_id"], leaseID)
	}
	if reason, _ := fields["reason"].(string); reason == "" {
		t.Fatalf("log %q reason is missing: %#v", entry.Message, fields)
	}
	if _, ok := fields["without_contact"]; !ok {
		t.Fatalf("log %q has no time without contact: %#v", entry.Message, fields)
	}
}

func requireNoPrivatePluginLogValues(
	t *testing.T, logs *observer.ObservedLogs, bootstrap Bootstrap,
) {
	t.Helper()
	for _, entry := range logs.All() {
		text := entry.Message + fmt.Sprint(entry.ContextMap())
		for _, secret := range []string{bootstrap.Credential, testDirectory, "run tests", "echo secret"} {
			if strings.Contains(text, secret) {
				t.Fatalf("plugin host log %q leaked %q", entry.Message, secret)
			}
		}
	}
}

func TestHostAcceptsReloadedInstance(t *testing.T) {
	for _, release := range []bool{true, false} {
		name := "without_release"
		if release {
			name = "after_release"
		}
		t.Run(name, func(t *testing.T) {
			committer := &fakeCommitter{}
			clock := newTestHostClock()
			host, bootstrap, _ := startInstanceTestHost(t, committer, clock)
			helloHost(t, host, bootstrap)
			activateHost(t, host, bootstrap)
			claim := testClaim()
			if !setShellClaims(host, []Claim{claim}) {
				t.Fatal("shell claim was not stored")
			}
			if release {
				status, response := postRelease(t, host, bootstrap, testInstanceID)
				if status != http.StatusOK {
					t.Fatalf("release status = %d, want 200 (%#v)", status, response)
				}
			} else {
				clock.Advance(InstanceStaleTimeout)
			}

			reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
			status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
			if status != http.StatusOK {
				t.Fatalf("reloaded hello status = %d, want 200 (%#v)", status, response)
			}
			activateInstance(t, host, bootstrap, "instance-2")
			status, config := configForInstance(t, host, bootstrap, "instance-2", 0)
			if status != http.StatusOK {
				t.Fatalf("reloaded config status = %d, want 200 (%#v)", status, config)
			}
			if claims := shellClaimsFromConfig(t, config); len(claims) != 1 {
				t.Fatalf("reloaded shell claims = %#v, want one claim", claims)
			}
			outcome := testEvent(claim, "exited", intPtr(0))
			status, eventResponse := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
				eventBodyForInstance(bootstrap, "instance-2", outcome), "")
			if status != http.StatusOK || acceptedEventCount(eventResponse) != 1 {
				t.Fatalf("reloaded outcome status=%d response=%#v", status, eventResponse)
			}
			if committer.count() != 1 {
				t.Fatalf("reloaded outcome commits = %d, want 1", committer.count())
			}
		})
	}
}

func TestHostRejectsForeignInstance(t *testing.T) {
	t.Run("active", func(t *testing.T) {
		committer := &fakeCommitter{}
		host, bootstrap, _ := startInstanceTestHost(t, committer, newTestHostClock())
		helloHost(t, host, bootstrap)
		activateHost(t, host, bootstrap)
		for _, foreign := range []HelloRequest{
			helloForInstance(bootstrap, "foreign-process", testProcessID+1, testDirectory),
			helloForInstance(bootstrap, "foreign-directory", testProcessID, "/workspace/other"),
		} {
			status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", foreign, "")
			if status != http.StatusConflict || responseError(response) != "already_active" {
				t.Fatalf("foreign hello status=%d response=%#v, want already_active", status, response)
			}
		}
		claim := testClaim()
		setShellClaims(host, []Claim{claim})
		status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
			eventBody(bootstrap, testEvent(claim, "exited", intPtr(0))), "")
		if status != http.StatusOK || acceptedEventCount(response) != 1 || committer.count() != 1 {
			t.Fatalf("active instance stopped working: status=%d response=%#v", status, response)
		}
	})

	t.Run("released", func(t *testing.T) {
		committer := &fakeCommitter{}
		host, bootstrap, _ := startInstanceTestHost(t, committer, newTestHostClock())
		helloHost(t, host, bootstrap)
		activateHost(t, host, bootstrap)
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		for _, foreign := range []HelloRequest{
			helloForInstance(bootstrap, "foreign-process", testProcessID+1, testDirectory),
			helloForInstance(bootstrap, "foreign-directory", testProcessID, "/workspace/other"),
		} {
			status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", foreign, "")
			if status != http.StatusConflict || responseError(response) != "instance_mismatch" {
				t.Fatalf("foreign hello status=%d response=%#v, want instance_mismatch", status, response)
			}
		}
		reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
		status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
		if status != http.StatusOK {
			t.Fatalf("matching hello status=%d response=%#v, want 200", status, response)
		}
		activateInstance(t, host, bootstrap, "instance-2")
		oldEvent := testEvent(testClaim(), "exited", intPtr(0))
		status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
			eventBodyForInstance(bootstrap, testInstanceID, oldEvent), "")
		if status != http.StatusConflict || responseError(response) != "instance_superseded" {
			t.Fatalf("replaced event status=%d response=%#v, want instance_superseded", status, response)
		}
		status, response = doJSON(t, host, bootstrap, http.MethodPost,
			"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+testInstanceID, nil, "")
		if status != http.StatusConflict || responseError(response) != "instance_superseded" {
			t.Fatalf("replaced activate status=%d response=%#v, want instance_superseded", status, response)
		}
		status, response = configForInstance(t, host, bootstrap, testInstanceID, 0)
		if status != http.StatusConflict || responseError(response) != "instance_superseded" {
			t.Fatalf("replaced config status=%d response=%#v, want instance_superseded", status, response)
		}
		claim := testClaim()
		setShellClaims(host, []Claim{claim})
		status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
			eventBodyForInstance(bootstrap, "instance-2", testEvent(claim, "exited", intPtr(0))), "")
		if status != http.StatusOK || acceptedEventCount(response) != 1 || committer.count() != 1 {
			t.Fatalf("replacement stopped working: status=%d response=%#v", status, response)
		}
	})

	t.Run("stale", func(t *testing.T) {
		committer := &fakeCommitter{}
		clock := newTestHostClock()
		host, bootstrap, _ := startInstanceTestHost(t, committer, clock)
		helloHost(t, host, bootstrap)
		activateHost(t, host, bootstrap)
		clock.Advance(InstanceStaleTimeout)
		for _, foreign := range []HelloRequest{
			helloForInstance(bootstrap, "foreign-process", testProcessID+1, testDirectory),
			helloForInstance(bootstrap, "foreign-directory", testProcessID, "/workspace/other"),
		} {
			status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", foreign, "")
			if status != http.StatusConflict || responseError(response) != "instance_mismatch" {
				t.Fatalf("foreign hello status=%d response=%#v, want instance_mismatch", status, response)
			}
		}
		reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
		status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
		if status != http.StatusOK {
			t.Fatalf("matching hello after stale status=%d response=%#v, want 200", status, response)
		}
	})
}

func TestHostReleaseKeepsSessionUsable(t *testing.T) {
	committer := &fakeCommitter{}
	clock := newTestHostClock()
	host, bootstrap, logs := startInstanceTestHost(t, committer, clock)
	hello := helloBody(bootstrap,
		BehaviorRef{ID: BehaviorShellOutcomes, Version: ShellOutcomesVersion, CommandWait: true},
		BehaviorRef{ID: BehaviorScheduledTurns, Version: ScheduledTurnsVersion},
		BehaviorRef{ID: BehaviorAutomaticControl, Version: 1},
	)
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", hello, "")
	if status != http.StatusOK {
		t.Fatalf("hello status=%d response=%#v", status, response)
	}
	activateHost(t, host, bootstrap)

	claim := testClaim()
	claim.WaitVersion = 1
	if !setShellClaims(host, []Claim{claim}) {
		t.Fatal("shell claim was not stored")
	}
	bindingRaw, err := MarshalScheduledConfig(ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !host.SetBehaviorConfig(BehaviorScheduledTurns, bindingRaw) {
		t.Fatal("scheduled binding config was not stored")
	}
	if !host.SetBehaviorConfig(BehaviorAutomaticControl,
		json.RawMessage(`{"nativeSessionId":"session-1","nativeGeneration":2,"revision":1,"mode":"paused"}`)) {
		t.Fatal("automatic control config was not stored")
	}

	start := scheduledStart("reload-start", 1)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, start), "")
	if status != http.StatusOK || acceptedEventCount(response) != 1 {
		t.Fatalf("scheduled start status=%d response=%#v", status, response)
	}
	live := testEvent(claim, "running", nil)
	live.EventID = "reload-live-1"
	live.Sequence = 2
	live.Payload = []byte(`{"kind":"shell.live","shellId":"shell-1","wait":"live","startedAt":1}`)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, live), "")
	if status != http.StatusOK || acceptedEventCount(response) != 1 {
		t.Fatalf("live wait status=%d response=%#v", status, response)
	}
	if committer.count() != 2 {
		t.Fatalf("pre-release commits = %d, want 2", committer.count())
	}

	configWait := make(chan error, 1)
	waiting := newSignalingContext()
	go func() {
		configWait <- host.WaitConfigApplied(waiting, host.ConfigRevision())
	}()
	<-waiting.entered

	releasedAt := time.Now()
	status, response = postRelease(t, host, bootstrap, testInstanceID)
	if status != http.StatusOK {
		t.Fatalf("release status=%d response=%#v, want 200", status, response)
	}
	if host.Ready() {
		t.Fatal("host stayed ready after release")
	}
	select {
	case err := <-configWait:
		if err == nil {
			t.Fatal("WaitConfigApplied succeeded during the reload gap")
		}
		if elapsed := time.Since(releasedAt); elapsed > time.Second {
			t.Fatalf("WaitConfigApplied blocked for %s after release", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitConfigApplied blocked after release")
	}

	committer.mu.Lock()
	admissions := append([]Admission(nil), committer.admissions...)
	committer.mu.Unlock()
	if len(admissions) != 3 {
		t.Fatalf("release commits = %d, want 3", len(admissions))
	}
	lost := admissions[2]
	if lost.EventID != "reload-live-1:lost" ||
		lost.Observation.CommandWait != streams.CommandWaitLost ||
		lost.Observation.State != streams.RunStateUnknown {
		t.Fatalf("lost command admission = %#v", lost)
	}
	status, response = postRelease(t, host, bootstrap, testInstanceID)
	if status != http.StatusConflict || committer.count() != 3 {
		t.Fatalf("duplicate release status=%d response=%#v count=%d", status, response, committer.count())
	}

	releaseLogs := logsWithMessage(logs, "opencode plugin instance released")
	if len(releaseLogs) != 1 {
		t.Fatalf("release log entries = %d, want 1", len(releaseLogs))
	}
	requireInstanceLogFields(t, releaseLogs[0], bootstrap.LeaseID)

	status, response = configForInstance(t, host, bootstrap, testInstanceID, 0)
	if status != http.StatusConflict || responseError(response) != "instance_superseded" {
		t.Fatalf("gap config status=%d response=%#v, want instance_superseded", status, response)
	}
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, start), "")
	if status != http.StatusConflict || responseError(response) != "instance_superseded" {
		t.Fatalf("gap event status=%d response=%#v, want instance_superseded", status, response)
	}

	reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory,
		BehaviorRef{ID: BehaviorShellOutcomes, Version: ShellOutcomesVersion, CommandWait: true},
		BehaviorRef{ID: BehaviorScheduledTurns, Version: ScheduledTurnsVersion},
		BehaviorRef{ID: BehaviorAutomaticControl, Version: 1},
	)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
	if status != http.StatusOK || response["lastSequence"] != float64(2) {
		t.Fatalf("reloaded hello status=%d response=%#v, want lastSequence 2", status, response)
	}
	activateInstance(t, host, bootstrap, "instance-2")
	status, config := configForInstance(t, host, bootstrap, "instance-2", 0)
	if status != http.StatusOK {
		t.Fatalf("reloaded config status=%d response=%#v", status, config)
	}
	if claims := shellClaimsFromConfig(t, config); len(claims) != 1 {
		t.Fatalf("reloaded claims = %#v, want one claim", claims)
	}
	behaviors := config["behaviors"].(map[string]any)
	scheduled := behaviors[BehaviorScheduledTurns].(map[string]any)["data"].(map[string]any)
	if scheduled["nativeSessionId"] != "session-1" {
		t.Fatalf("reloaded scheduled binding = %#v", scheduled)
	}
	control := behaviors[BehaviorAutomaticControl].(map[string]any)["data"].(map[string]any)
	if control["mode"] != "paused" {
		t.Fatalf("reloaded wakeup pause = %#v", control)
	}

	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBodyForInstance(bootstrap, "instance-2", start), "")
	if status != http.StatusOK || acceptedEventCount(response) != 1 || committer.count() != 3 {
		t.Fatalf("surviving receipt status=%d response=%#v count=%d", status, response, committer.count())
	}
	next := scheduledEnvelope("reload-delta", scheduledTextDelta, map[string]any{
		"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
		"ordinal": 0, "offset": 0, "delta": "after reload",
	}, 3)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBodyForInstance(bootstrap, "instance-2", next), "")
	if status != http.StatusOK || acceptedEventCount(response) != 1 || committer.count() != 4 {
		t.Fatalf("reloaded scheduled observation status=%d response=%#v count=%d",
			status, response, committer.count())
	}
	requireNoPrivatePluginLogValues(t, logs, bootstrap)
}

func TestHostLogsInstanceLossOnce(t *testing.T) {
	committer := &fakeCommitter{}
	clock := newTestHostClock()
	host, bootstrap, logs := startInstanceTestHost(t, committer, clock)
	helloHost(t, host, bootstrap)
	activateHost(t, host, bootstrap)

	clock.Advance(InstanceStaleTimeout)
	warnings := logsWithMessage(logs, "opencode plugin instance lost")
	if len(warnings) != 1 {
		t.Fatalf("instance loss log entries = %d, want 1", len(warnings))
	}
	requireInstanceLogFields(t, warnings[0], bootstrap.LeaseID)
	clock.Advance(InstanceStaleTimeout)
	if got := len(logsWithMessage(logs, "opencode plugin instance lost")); got != 1 {
		t.Fatalf("instance loss log entries after second timeout = %d, want 1", got)
	}

	reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
	if status != http.StatusOK {
		t.Fatalf("reconnect hello status=%d response=%#v, want 200", status, response)
	}
	if got := len(logsWithMessage(logs, "opencode plugin instance replaced")); got != 0 {
		t.Fatalf("replacement logs before activation = %d, want 0", got)
	}
	activateInstance(t, host, bootstrap, "instance-2")
	replacements := logsWithMessage(logs, "opencode plugin instance replaced")
	if len(replacements) != 1 {
		t.Fatalf("replacement log entries = %d, want 1", len(replacements))
	}
	requireInstanceLogFields(t, replacements[0], bootstrap.LeaseID)
	requireNoPrivatePluginLogValues(t, logs, bootstrap)
}

func TestHostReplacesAbandonedHandshake(t *testing.T) {
	t.Run("new host", func(t *testing.T) {
		host, bootstrap, logs := startInstanceTestHost(t, &fakeCommitter{}, newTestHostClock())
		first := helloForInstance(bootstrap, "instance-1", testProcessID, testDirectory)
		status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", first, "")
		if status != http.StatusOK {
			t.Fatalf("first hello status=%d response=%#v", status, response)
		}
		second := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
		status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", second, "")
		if status != http.StatusOK {
			t.Fatalf("replacement hello status=%d response=%#v, want 200", status, response)
		}
		status, response = doJSON(t, host, bootstrap, http.MethodPost,
			"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId=instance-1", nil, "")
		if status != http.StatusConflict || responseError(response) != "instance_superseded" {
			t.Fatalf("superseded activate status=%d response=%#v", status, response)
		}
		activateInstance(t, host, bootstrap, "instance-2")
		if got := len(logsWithMessage(logs, "opencode plugin instance replaced")); got != 0 {
			t.Fatalf("first activation logged %d replacements", got)
		}
	})

	t.Run("released host", func(t *testing.T) {
		host, bootstrap, logs := startInstanceTestHost(t, &fakeCommitter{}, newTestHostClock())
		helloHost(t, host, bootstrap)
		activateHost(t, host, bootstrap)
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		first := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory)
		status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", first, "")
		if status != http.StatusOK {
			t.Fatalf("abandoned hello status=%d response=%#v", status, response)
		}
		for _, foreign := range []HelloRequest{
			helloForInstance(bootstrap, "foreign-process", testProcessID+1, testDirectory),
			helloForInstance(bootstrap, "foreign-directory", testProcessID, "/workspace/other"),
		} {
			status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", foreign, "")
			if status != http.StatusConflict || responseError(response) != "instance_mismatch" {
				t.Fatalf("foreign hello status=%d response=%#v, want instance_mismatch", status, response)
			}
		}
		second := helloForInstance(bootstrap, "instance-3", testProcessID, testDirectory)
		status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", second, "")
		if status != http.StatusOK {
			t.Fatalf("matching replacement hello status=%d response=%#v", status, response)
		}
		if got := len(logsWithMessage(logs, "opencode plugin instance replaced")); got != 0 {
			t.Fatalf("replacement logged %d times before activation", got)
		}
		status, response = doJSON(t, host, bootstrap, http.MethodPost,
			"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId=instance-2", nil, "")
		if status != http.StatusConflict || responseError(response) != "instance_superseded" {
			t.Fatalf("superseded activate status=%d response=%#v", status, response)
		}
		activateInstance(t, host, bootstrap, "instance-3")
		if got := len(logsWithMessage(logs, "opencode plugin instance replaced")); got != 1 {
			t.Fatalf("replacement logs after activation = %d, want 1", got)
		}
	})
}

func waitForControlWaiter(t *testing.T, host *Host) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		host.fence.Lock()
		waiting := host.controlWaiter != nil
		host.fence.Unlock()
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("control request did not start waiting")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitForControlBinding(t *testing.T, host *Host) AutomaticControlBinding {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		host.fence.Lock()
		config, ok := host.behaviorConfigs[BehaviorAutomaticControl]
		var binding AutomaticControlBinding
		if ok {
			binding, ok = config.state.(AutomaticControlBinding)
		}
		host.fence.Unlock()
		if ok {
			return binding
		}
		if time.Now().After(deadline) {
			t.Fatal("control binding was not stored")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func startControlReloadHost(
	t *testing.T,
) (*Host, Bootstrap, *observer.ObservedLogs) {
	t.Helper()
	host, bootstrap, logs := startInstanceTestHost(t, &fakeCommitter{}, newTestHostClock())
	helloHost(t, host, bootstrap, BehaviorRef{ID: BehaviorAutomaticControl, Version: 1})
	activateHost(t, host, bootstrap)
	return host, bootstrap, logs
}

func beginControlRequest(t *testing.T, host *Host, mode string) (chan error, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	done := make(chan error, 1)
	go func() {
		_, err := host.Control(ctx, AutomaticControlBinding{
			NativeSessionID: "session-1", NativeGeneration: 2, Mode: mode,
		})
		done <- err
	}()
	waitForControlWaiter(t, host)
	return done, cancel
}

func answerControlRequest(
	t *testing.T, host *Host, bootstrap Bootstrap, kind, result string,
) {
	t.Helper()
	binding := waitForControlBinding(t, host)
	payload, err := json.Marshal(AutomaticControlPayload{
		Kind: kind, Result: result, Revision: binding.Revision, Ordinal: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := ObservationEnvelope{
		EventID:          "control-" + binding.Mode + "-" + kind,
		BehaviorID:       BehaviorAutomaticControl,
		BehaviorVersion:  1,
		Sequence:         1,
		NativeSessionID:  "session-1",
		NativeGeneration: 2,
		Payload:          payload,
	}
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, event), "")
	if status != http.StatusOK || acceptedEventCount(response) != 1 {
		t.Fatalf("control reply status=%d response=%#v", status, response)
	}
}

func awaitControlRequest(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("control request error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("completed control request did not return")
	}
}

func reloadControlConfig(
	t *testing.T, host *Host, bootstrap Bootstrap,
) (map[string]any, bool) {
	t.Helper()
	reloaded := helloForInstance(bootstrap, "instance-2", testProcessID, testDirectory,
		BehaviorRef{ID: BehaviorAutomaticControl, Version: 1})
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", reloaded, "")
	if status != http.StatusOK {
		t.Fatalf("reloaded hello status=%d response=%#v", status, response)
	}
	activateInstance(t, host, bootstrap, "instance-2")
	status, config := configForInstance(t, host, bootstrap, "instance-2", 0)
	if status != http.StatusOK {
		t.Fatalf("reloaded config status=%d response=%#v", status, config)
	}
	behaviors := config["behaviors"].(map[string]any)
	control := behaviors[BehaviorAutomaticControl].(map[string]any)
	data, ok := control["data"].(map[string]any)
	return data, ok
}

func TestHostDoesNotReplayControlRequest(t *testing.T) {
	t.Run("pending interrupt fails without timeout", func(t *testing.T) {
		host, bootstrap, _ := startControlReloadHost(t)
		done, cancel := beginControlRequest(t, host, "interrupt")
		defer cancel()
		started := time.Now()
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("pending control request succeeded during release")
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("pending control request failed after %s", elapsed)
			}
		case <-time.After(1500 * time.Millisecond):
			cancel()
			<-done
			t.Fatal("pending control request waited for its own timeout")
		}
		if data, ok := reloadControlConfig(t, host, bootstrap); ok {
			t.Fatalf("replacement received stale control data: %#v", data)
		}
	})

	t.Run("completed interrupt is not replayed", func(t *testing.T) {
		host, bootstrap, _ := startControlReloadHost(t)
		done, cancel := beginControlRequest(t, host, "interrupt")
		defer cancel()
		answerControlRequest(t, host, bootstrap, "control.interrupt", "interrupted")
		awaitControlRequest(t, done)
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		raw := json.RawMessage(`{"nativeSessionId":"session-1","nativeGeneration":2,"revision":999,"mode":"interrupt"}`)
		if !host.SetBehaviorConfig(BehaviorAutomaticControl, raw) {
			t.Fatal("late interrupt binding was not stored")
		}
		if data, ok := reloadControlConfig(t, host, bootstrap); ok {
			t.Fatalf("replacement received stale interrupt: %#v", data)
		}
	})

	t.Run("inspect is not replayed", func(t *testing.T) {
		host, bootstrap, _ := startControlReloadHost(t)
		done, cancel := beginControlRequest(t, host, streams.WakeupInspect)
		defer cancel()
		answerControlRequest(t, host, bootstrap, "control.status", "available")
		awaitControlRequest(t, done)
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		if data, ok := reloadControlConfig(t, host, bootstrap); ok {
			t.Fatalf("replacement received stale inspect: %#v", data)
		}
	})

	t.Run("wakeup pause remains", func(t *testing.T) {
		host, bootstrap, _ := startControlReloadHost(t)
		done, cancel := beginControlRequest(t, host, streams.WakeupPaused)
		defer cancel()
		answerControlRequest(t, host, bootstrap, "control.applied", streams.WakeupPaused)
		awaitControlRequest(t, done)
		status, _ := postRelease(t, host, bootstrap, testInstanceID)
		if status != http.StatusOK {
			t.Fatalf("release status = %d, want 200", status)
		}
		data, ok := reloadControlConfig(t, host, bootstrap)
		if !ok || data["mode"] != streams.WakeupPaused {
			t.Fatalf("replacement control data = %#v, want %q", data, streams.WakeupPaused)
		}
	})
}

// signalingContext reports when a caller starts to select on it, which
// WaitConfigApplied does after it captured its waiter.
type signalingContext struct {
	context.Context
	once    *sync.Once
	entered chan struct{}
}

func newSignalingContext() signalingContext {
	return signalingContext{Context: context.Background(), once: &sync.Once{}, entered: make(chan struct{})}
}

func (c signalingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Done()
}
