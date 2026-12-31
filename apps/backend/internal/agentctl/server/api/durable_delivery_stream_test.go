package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestReplayStampsDeliveryAge(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	backendNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	agentNow := backendNow.Add(10 * time.Minute)
	previousNow := agentStreamReplayNow
	agentStreamReplayNow = func() time.Time { return agentNow }
	t.Cleanup(func() { agentStreamReplayNow = previousNow })

	ages := []time.Duration{3 * time.Hour, time.Second, 0}
	for index, age := range ages {
		payload, err := json.Marshal(adapter.AgentEvent{
			Type: adapter.EventTypeMessageChunk,
			Text: fmt.Sprintf("event-%d", index+1),
		})
		require.NoError(t, err)
		_, err = deliveryJournal.Append(ctx, journal.Event{
			SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
			StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: payload,
			CreatedAt: agentNow.Add(-age),
		})
		require.NoError(t, err)
	}

	var replay []adapter.AgentEvent
	_, err := server.replayAgentStream(ctx, 0, func(notification adapter.AgentEvent) error {
		replay = append(replay, notification)
		return nil
	})
	require.NoError(t, err)
	require.Len(t, replay, len(ages))
	require.Equal(t, (3 * time.Hour).Milliseconds(), replay[0].DeliveryAgeMS)
	require.Equal(t, int64(1000), replay[1].DeliveryAgeMS)
	require.Zero(t, replay[2].DeliveryAgeMS, "age zero is omitted from the wire payload")

	oldWire, err := json.Marshal(replay[0])
	require.NoError(t, err)
	require.Contains(t, string(oldWire), `"delivery_age_ms":10800000`)
	noAgeWire, err := json.Marshal(replay[2])
	require.NoError(t, err)
	require.NotContains(t, string(noAgeWire), "delivery_age_ms")
}

func TestLoadAgentStreamReplayAddsTransportCursor(t *testing.T) {
	log := newTestLogger()
	cfg := &config.InstanceConfig{
		Port:               0,
		WorkDir:            t.TempDir(),
		SessionID:          "session-1",
		InstanceID:         "instance-1",
		DurableJournalPath: filepath.Join(t.TempDir(), "delivery.bbolt"),
	}
	procMgr := process.NewManager(cfg, log)
	deliveryJournal, err := procMgr.DeliveryJournal()
	if err != nil {
		t.Fatalf("open delivery journal: %v", err)
	}
	t.Cleanup(func() { _ = deliveryJournal.Close() })

	payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "replayed"})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	if _, err := deliveryJournal.Append(context.Background(), journal.Event{
		SessionID:         "session-1",
		IncarnationID:     "session-1",
		HarnessGeneration: 1,
		StreamID:          "session-1",
		Type:              adapter.EventTypeMessageChunk,
		Payload:           payload,
	}); err != nil {
		t.Fatalf("append event: %v", err)
	}

	var replay []adapter.AgentEvent
	_, err = NewServer(cfg, procMgr, nil, nil, log).replayAgentStream(context.Background(), 0, func(notification adapter.AgentEvent) error {
		replay = append(replay, notification)
		return nil
	})
	if err != nil {
		t.Fatalf("load replay: %v", err)
	}
	if len(replay) != 1 {
		t.Fatalf("replay length = %d, want 1", len(replay))
	}
	if replay[0].DeliveryStreamID != "session-1" || replay[0].DeliverySequence != 1 {
		t.Fatalf("replay cursor = %q/%d", replay[0].DeliveryStreamID, replay[0].DeliverySequence)
	}
}

func TestAgentStreamReplayMultiplePages(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	const eventCount = 2501
	for i := 0; i < eventCount; i++ {
		payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "replayed"})
		if err != nil {
			t.Fatalf("marshal event %d: %v", i+1, err)
		}
		if _, err := deliveryJournal.Append(ctx, journal.Event{
			SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
			StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: payload,
		}); err != nil {
			t.Fatalf("append event %d: %v", i+1, err)
		}
	}

	sequences := make([]uint64, 0, eventCount)
	after, err := server.replayAgentStream(ctx, 0, func(notification adapter.AgentEvent) error {
		sequences = append(sequences, notification.DeliverySequence)
		return nil
	})
	if err != nil {
		t.Fatalf("replay multiple pages: %v", err)
	}
	if after != eventCount || len(sequences) != eventCount {
		t.Fatalf("replay cursor/count = %d/%d, want %d/%d", after, len(sequences), eventCount, eventCount)
	}
	for i, sequence := range sequences {
		if sequence != uint64(i+1) {
			t.Fatalf("sequence at index %d = %d, want %d", i, sequence, i+1)
		}
	}
}

func TestAgentStreamReplayLiveHandoff(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	const retainedEvents = 2501
	for i := 0; i < retainedEvents; i++ {
		payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "replayed"})
		if err != nil {
			t.Fatalf("marshal event %d: %v", i+1, err)
		}
		if _, err := deliveryJournal.Append(ctx, journal.Event{
			SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
			StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: payload,
		}); err != nil {
			t.Fatalf("append event %d: %v", i+1, err)
		}
	}

	seen := make([]uint64, 0, retainedEvents+1)
	after, err := server.replayAgentStream(ctx, 0, func(notification adapter.AgentEvent) error {
		seen = append(seen, notification.DeliverySequence)
		if notification.DeliverySequence == retainedEvents {
			payload, marshalErr := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "committed during final page"})
			if marshalErr != nil {
				return marshalErr
			}
			if _, appendErr := deliveryJournal.Append(ctx, journal.Event{
				SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
				StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: payload,
			}); appendErr != nil {
				return appendErr
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("replay live handoff: %v", err)
	}
	if after != retainedEvents+1 || len(seen) != retainedEvents+1 {
		t.Fatalf("handoff cursor/count = %d/%d, want %d/%d", after, len(seen), retainedEvents+1, retainedEvents+1)
	}
	for i, sequence := range seen {
		if sequence != uint64(i+1) {
			t.Fatalf("handoff sequence at index %d = %d, want %d", i, sequence, i+1)
		}
	}
}

func TestAgentStreamWriterRepairsOutOfOrderDurableEvents(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()

	updates := make([]adapter.AgentEvent, 0, 3)
	for _, text := range []string{"first", "second", "third"} {
		payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: text})
		if err != nil {
			t.Fatalf("marshal %q: %v", text, err)
		}
		committed, err := deliveryJournal.Append(ctx, journal.Event{
			SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
			StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: payload,
		})
		if err != nil {
			t.Fatalf("append %q: %v", text, err)
		}
		updates = append(updates, adapter.AgentEvent{
			Type: adapter.EventTypeMessageChunk, Text: text,
			DeliveryStreamID: committed.StreamID, DeliverySequence: committed.Sequence,
		})
	}

	updatesCh := make(chan adapter.AgentEvent, len(updates))
	updatesCh <- updates[0]
	updatesCh <- updates[2]
	updatesCh <- updates[1]

	var got []uint64
	writeMessage := func(data []byte) error {
		var event adapter.AgentEvent
		if err := json.Unmarshal(data, &event); err != nil {
			return err
		}
		got = append(got, event.DeliverySequence)
		if len(got) == len(updates) {
			close(updatesCh)
		}
		return nil
	}
	server.runAgentStreamWriterLoop(ctx, nil, "stream-1", 0, "session-1", updatesCh, nil, writeMessage)

	if want := []uint64{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("published durable sequence order = %v, want %v", got, want)
	}
}

func TestDurableWriterFinalWake(t *testing.T) {
	server, procMgr, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	seedPayload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "seed"})
	if err != nil {
		t.Fatalf("marshal seed: %v", err)
	}
	if _, err := deliveryJournal.Append(ctx, journal.Event{
		SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
		StreamID: "session-1", Type: adapter.EventTypeMessageChunk, Payload: seedPayload,
	}); err != nil {
		t.Fatalf("append seed: %v", err)
	}
	after, err := server.replayAgentStream(ctx, 0, func(adapter.AgentEvent) error { return nil })
	if err != nil || after != 1 {
		t.Fatalf("drain seed = cursor %d, error %v; want cursor 1", after, err)
	}

	// Commit after the drain has reported its cursor but before the writer
	// begins waiting. No later event will arrive to reveal a missing tail.
	procMgr.SendErrorEvent("quiet terminal", 7)

	wakeups := procMgr.DeliveryWakeups()
	if cap(wakeups) != 1 {
		t.Fatalf("wake capacity = %d, want bounded capacity 1", cap(wakeups))
	}
	writerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	got := make(chan adapter.AgentEvent, 1)
	done := make(chan struct{})
	writer := durableAgentStreamWriter{
		server: server, streamID: "stream-1", deliveryStreamID: "session-1", wakeups: wakeups,
		writeMessage: func(data []byte) error {
			var event adapter.AgentEvent
			if err := json.Unmarshal(data, &event); err != nil {
				return err
			}
			got <- event
			return nil
		},
	}
	go func() {
		writer.run(writerCtx, after, false)
		close(done)
	}()

	select {
	case event := <-got:
		if event.DeliverySequence != 2 || event.Type != adapter.EventTypeError || event.Error != "quiet terminal" {
			t.Fatalf("quiet terminal = %+v, want sequence 2 error", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("quiet final journal event was not delivered from the wake")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("durable stream writer did not stop")
	}
}

func TestDurableDetachReattachDuringCommit(t *testing.T) {
	const eventCount = 32
	server, procMgr, deliveryJournal := newDurableDeliveryTestServerWithLimit(t, 2)
	wakeups := procMgr.DeliveryWakeups()
	ctx := context.Background()

	firstCtx, cancelFirst := context.WithCancel(ctx)
	firstReached := make(chan struct{})
	firstDone := make(chan struct{})
	var firstEvents []uint64
	firstWriter := durableAgentStreamWriter{
		server: server, streamID: "stream-1", deliveryStreamID: "session-1", wakeups: wakeups,
		writeMessage: func(data []byte) error {
			var event adapter.AgentEvent
			if err := json.Unmarshal(data, &event); err != nil {
				return err
			}
			firstEvents = append(firstEvents, event.DeliverySequence)
			if event.DeliverySequence == eventCount/2 {
				close(firstReached)
			}
			return nil
		},
	}
	go func() {
		firstWriter.run(firstCtx, 0, true)
		close(firstDone)
	}()

	continueProducer := make(chan struct{})
	producerDone := make(chan struct{})
	go func() {
		defer close(producerDone)
		for i := 1; i <= eventCount; i++ {
			procMgr.SendErrorEvent(fmt.Sprintf("event-%d", i), uint64(i))
			if i == eventCount/2 {
				<-continueProducer
			}
		}
	}()

	select {
	case <-firstReached:
	case <-time.After(5 * time.Second):
		cancelFirst()
		t.Fatal("live writer did not receive the first committed prefix")
	}
	cancelFirst()
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("detached writer did not stop")
	}
	if len(procMgr.GetUpdates()) != 0 {
		t.Fatalf("durable payloads accumulated in notification queue: %d", len(procMgr.GetUpdates()))
	}
	if err := deliveryJournal.Acknowledge(ctx, "session-1", eventCount/2); err != nil {
		t.Fatalf("acknowledge delivered prefix: %v", err)
	}
	close(continueProducer)
	select {
	case <-producerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("detached producer stalled while the stream was disconnected")
	}

	secondCtx, cancelSecond := context.WithCancel(ctx)
	defer cancelSecond()
	var secondEvents []uint64
	secondDone := make(chan struct{})
	secondWriter := durableAgentStreamWriter{
		server: server, streamID: "stream-1", deliveryStreamID: "session-1", wakeups: wakeups,
		writeMessage: func(data []byte) error {
			var event adapter.AgentEvent
			if err := json.Unmarshal(data, &event); err != nil {
				return err
			}
			secondEvents = append(secondEvents, event.DeliverySequence)
			if event.DeliverySequence == eventCount {
				cancelSecond()
			}
			return nil
		},
	}
	go func() {
		secondWriter.run(secondCtx, eventCount/2, true)
		close(secondDone)
	}()
	select {
	case <-secondDone:
	case <-time.After(5 * time.Second):
		t.Fatal("reattached writer did not deliver the retained tail")
	}

	allEvents := append(append([]uint64(nil), firstEvents...), secondEvents...)
	if len(allEvents) != eventCount {
		t.Fatalf("delivered event count = %d, want %d (first %v, second %v)", len(allEvents), eventCount, firstEvents, secondEvents)
	}
	for i, sequence := range allEvents {
		if sequence != uint64(i+1) {
			t.Fatalf("sequence at index %d = %d, want %d", i, sequence, i+1)
		}
	}
	if cap(wakeups) != 1 || cap(procMgr.GetUpdates()) != 2 {
		t.Fatalf("queue capacities = wake %d, updates %d; want 1 and 2", cap(wakeups), cap(procMgr.GetUpdates()))
	}
}

func TestInstanceTeardownDoesNotCrashSiblingStream(t *testing.T) {
	serverA, processA, journalA := newDurableDeliveryTestServer(t)
	serverB, processB, journalB := newDurableDeliveryTestServer(t)
	httpA := httptest.NewServer(serverA.Router())
	defer httpA.Close()
	httpB := httptest.NewServer(serverB.Router())
	defer httpB.Close()

	appendStreamTestEvent(t, processA, journalA, "instance A ready")
	appendStreamTestEvent(t, processB, journalB, "instance B ready")
	connA := dialTestWS(t, httpA)
	defer func() { _ = connA.Close() }()
	connB := dialTestWS(t, httpB)
	defer func() { _ = connB.Close() }()
	if event := readStreamTestEvent(t, connA); event.Text != "instance A ready" {
		t.Fatalf("instance A event = %q, want initial event", event.Text)
	}
	if event := readStreamTestEvent(t, connB); event.Text != "instance B ready" {
		t.Fatalf("instance B event = %q, want initial event", event.Text)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := processA.StopForTeardown(ctx); err != nil {
		t.Fatalf("stop instance A: %v", err)
	}
	_ = connA.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := connA.ReadMessage(); err == nil {
		t.Fatal("instance A stream remained open after teardown")
	} else {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			t.Fatalf("instance A stream did not close during teardown: %v", err)
		}
	}

	processB.SendErrorEvent("instance B still running", 1)
	if event := readStreamTestEvent(t, connB); event.Error != "instance B still running" {
		t.Fatalf("instance B event after sibling teardown = %q", event.Error)
	}
}

func appendStreamTestEvent(t *testing.T, processManager *process.Manager, deliveryJournal *journal.Journal, text string) {
	t.Helper()
	payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	sessionID, incarnationID, generation := processManager.DeliverySubmissionIdentity()
	streamID := processManager.DeliveryStreamID()
	if _, err := deliveryJournal.Append(context.Background(), journal.Event{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: generation,
		StreamID: streamID, Type: adapter.EventTypeMessageChunk, Payload: payload,
	}); err != nil {
		t.Fatal(err)
	}
}

func readStreamTestEvent(t *testing.T, conn *websocket.Conn) adapter.AgentEvent {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read agent stream event: %v", err)
	}
	var event adapter.AgentEvent
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatalf("decode agent stream event: %v", err)
	}
	return event
}

func newDurableDeliveryTestServer(t *testing.T) (*Server, *process.Manager, *journal.Journal) {
	return newDurableDeliveryTestServerWithLimit(t, 0)
}

func newDurableDeliveryTestServerWithLimit(t *testing.T, detachedEventLimit int) (*Server, *process.Manager, *journal.Journal) {
	t.Helper()
	log := newTestLogger()
	cfg := &config.InstanceConfig{
		Port:               0,
		WorkDir:            t.TempDir(),
		SessionID:          "session-1",
		InstanceID:         "instance-1",
		DurableJournalPath: filepath.Join(t.TempDir(), "delivery.bbolt"),
		DetachedEventLimit: detachedEventLimit,
	}
	procMgr := process.NewManager(cfg, log)
	deliveryJournal, err := procMgr.DeliveryJournal()
	if err != nil {
		t.Fatalf("open delivery journal: %v", err)
	}
	t.Cleanup(func() { _ = procMgr.StopForTeardown(context.Background()) })
	return NewServer(cfg, procMgr, nil, nil, log), procMgr, deliveryJournal
}

func TestDeliveryAPIRejectsForeignStreamIdentity(t *testing.T) {
	server, _, _ := newDurableDeliveryTestServer(t)

	for _, tc := range []struct {
		name   string
		method string
		target string
		body   string
	}{
		{name: "status", method: http.MethodGet, target: "/api/v1/agent/delivery?stream_id=foreign-stream"},
		{name: "replay", method: http.MethodGet, target: "/api/v1/agent/delivery/stream?stream_id=foreign-stream"},
		{name: "acknowledgement", method: http.MethodPost, target: "/api/v1/agent/delivery/stream/ack", body: `{"stream_id":"foreign-stream","sequence":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, bytes.NewBufferString(tc.body))
			req.Header.Set(journal.DeliveryProtocolHeader, "2")
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()

			server.Router().ServeHTTP(resp, req)

			if resp.Code != http.StatusConflict {
				t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusConflict, resp.Body.String())
			}
			var payload map[string]string
			if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if payload["code"] != "OWNER_MISMATCH" {
				t.Fatalf("error code = %q, want OWNER_MISMATCH", payload["code"])
			}
		})
	}
}

func TestDeliveryAPIStatusReturnsBoundedRecoveryDescriptor(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	payload, err := json.Marshal(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "private event"})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	if _, err := deliveryJournal.Append(ctx, journal.Event{
		SessionID:         "session-1",
		IncarnationID:     "session-1",
		HarnessGeneration: 1,
		StreamID:          "session-1",
		Type:              adapter.EventTypeMessageChunk,
		Payload:           payload,
	}); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if _, err := deliveryJournal.PutSubmission(ctx, journal.Submission{
		ID:                "submission-status",
		SessionID:         "session-1",
		IncarnationID:     "session-1",
		HarnessGeneration: 1,
		Hash:              "hash-status",
		Payload:           []byte("private prompt"),
		State:             journal.SubmissionAccepted,
	}); err != nil {
		t.Fatalf("store submission: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/delivery", nil)

	req.Header.Set(journal.DeliveryProtocolHeader, "2")
	resp := httptest.NewRecorder()
	server.Router().ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusOK, resp.Body.String())
	}
	var descriptor journal.RecoveryDescriptor
	if err := json.Unmarshal(resp.Body.Bytes(), &descriptor); err != nil {
		t.Fatalf("decode descriptor: %v", err)
	}
	if !descriptor.Durable || descriptor.Version != journal.CurrentVersion {
		t.Fatalf("storage capability = %+v, want durable version %d", descriptor.StorageCapability, journal.CurrentVersion)
	}
	if descriptor.SessionID != "session-1" || descriptor.IncarnationID != "session-1" || descriptor.HarnessGeneration != 1 {
		t.Fatalf("owner identity = %q/%q/%d", descriptor.SessionID, descriptor.IncarnationID, descriptor.HarnessGeneration)
	}
	if descriptor.Stream == nil || descriptor.Stream.HighWater != 1 || descriptor.Stream.FirstRetained != 1 {
		t.Fatalf("stream descriptor = %+v, want high-water 1 and first-retained 1", descriptor.Stream)
	}
	if !descriptor.Unresolved || descriptor.SubmissionCount != 1 || len(descriptor.Submissions) != 1 {
		t.Fatalf("retained work = unresolved:%t count:%d summaries:%d", descriptor.Unresolved, descriptor.SubmissionCount, len(descriptor.Submissions))
	}
	if descriptor.Submissions[0].ID != "submission-status" || descriptor.Submissions[0].Hash != "hash-status" {
		t.Fatalf("submission summary = %+v", descriptor.Submissions[0])
	}
	if bytes.Contains(resp.Body.Bytes(), []byte("private")) {
		t.Fatal("recovery descriptor leaked retained payload")
	}
}

func TestDeliveryAPIRejectsForeignSubmissionIdentity(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)

	requestBody := `{"id":"submission-1","session_id":"other-session","incarnation_id":"other-incarnation","harness_generation":1,"hash":"hash-1","payload":"cHJvbXB0"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/submissions", bytes.NewBufferString(requestBody))
	req.Header.Set(journal.DeliveryProtocolHeader, "2")
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	server.Router().ServeHTTP(resp, req)

	if resp.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusConflict, resp.Body.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["code"] != "OWNER_MISMATCH" {
		t.Fatalf("error code = %q, want OWNER_MISMATCH", payload["code"])
	}
	if _, err := deliveryJournal.GetSubmission(context.Background(), "submission-1"); err == nil {
		t.Fatal("foreign submission was admitted")
	}
}

func TestDeliveryAPIRejectsForeignStoredSubmission(t *testing.T) {
	server, _, deliveryJournal := newDurableDeliveryTestServer(t)
	if _, err := deliveryJournal.PutSubmission(context.Background(), journal.Submission{
		ID:                "foreign-submission",
		SessionID:         "other-session",
		IncarnationID:     "other-incarnation",
		HarnessGeneration: 1,
		Hash:              "hash-1",
		Payload:           []byte("prompt"),
	}); err != nil {
		t.Fatalf("store foreign submission: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/submissions/foreign-submission", nil)

	req.Header.Set(journal.DeliveryProtocolHeader, "2")
	resp := httptest.NewRecorder()
	server.Router().ServeHTTP(resp, req)

	if resp.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusConflict, resp.Body.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["code"] != "OWNER_MISMATCH" {
		t.Fatalf("error code = %q, want OWNER_MISMATCH", payload["code"])
	}
}

func TestDeliveryAPICancelsCurrentSubmission(t *testing.T) {
	server, procMgr, deliveryJournal := newDurableDeliveryTestServer(t)
	ctx := context.Background()
	if _, err := procMgr.AdmitDeliverySubmission(ctx, journal.Submission{
		ID: "submission-cancel-api", SessionID: "session-1", IncarnationID: "session-1",
		HarnessGeneration: 1, Hash: "hash-cancel-api", Payload: []byte("prompt"),
	}); err != nil {
		t.Fatalf("store submission: %v", err)
	}
	for _, state := range []journal.SubmissionState{
		journal.SubmissionAccepted, journal.SubmissionDispatching, journal.SubmissionInterruptedUnknown,
	} {
		if _, err := deliveryJournal.TransitionSubmission(ctx, "submission-cancel-api", state, time.Time{}); err != nil {
			t.Fatalf("transition to %s: %v", state, err)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/submissions/submission-cancel-api/cancel", nil)

	req.Header.Set(journal.DeliveryProtocolHeader, "2")
	resp := httptest.NewRecorder()
	server.Router().ServeHTTP(resp, req)

	if resp.Code != http.StatusNoContent {
		t.Fatalf("cancel status = %d, want %d: %s", resp.Code, http.StatusNoContent, resp.Body.String())
	}
	submission, err := deliveryJournal.GetSubmission(ctx, "submission-cancel-api")
	if err != nil {
		t.Fatal(err)
	}
	if submission.State != journal.SubmissionCancelled {
		t.Fatalf("cancelled state = %q, want %q", submission.State, journal.SubmissionCancelled)
	}
	events, _, err := deliveryJournal.Replay(ctx, procMgr.DeliveryStreamID(), 0, 10)
	if err != nil || len(events) != 1 || !events[0].Terminal || events[0].SubmissionID != submission.ID {
		t.Fatalf("cancel terminal = %+v, %v; want exact retained outcome", events, err)
	}
}

func TestCompletionGuidanceSettledReplay(t *testing.T) {
	s, m, j := newDurableDeliveryTestServer(t)
	ctx := t.Context()
	msg := &ws.Message{ID: "first"}
	req := PromptRequest{Text: "Review\n\nhello", WorkflowPrefix: "Review\n\n", PromptGeneration: 1}
	id, resp := s.admitDurablePrompt(ctx, msg, req)
	require.Nil(t, resp)
	for _, state := range []journal.SubmissionState{journal.SubmissionAccepted, journal.SubmissionDispatching, journal.SubmissionCompleted} {
		_, err := j.TransitionSubmission(ctx, id, state, time.Time{})
		require.NoError(t, err)
	}
	req.WorkflowPrefix = "Analysis\n\n"
	req.Text = req.WorkflowPrefix + "hello"
	req.PromptGeneration = 2
	_, resp = s.admitDurablePrompt(ctx, msg, req)
	require.NotNil(t, resp)
	require.Contains(t, string(resp.Payload), id)
	req.Text += " changed"
	_, resp = s.admitDurablePrompt(ctx, msg, req)
	require.NotNil(t, resp)
	require.NotContains(t, string(resp.Payload), id)
	m.TrackDeliverySubmission("next", 3)
	gen, sub, err := m.RichOutputBinding()
	require.NoError(t, err)
	require.Equal(t, uint64(3), gen)
	require.Equal(t, "next", sub)
}
