package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	ws "github.com/kandev/kandev/pkg/websocket"
)

var errGatedWrite = errors.New("gated write failed")

// Test-only access to the bounded recorder.
func resetDeliveryTimingForTest() {
	deliveryTiming.reset()
}

func setDeliveryTimingEnabledForTest(enabled bool) {
	deliveryTiming.enabled.Store(enabled)
	resetDeliveryTimingForTest()
}

func snapshotDeliveryTimingForTest() []deliveryTimingSample {
	return deliveryTiming.snapshot()
}

type deliveryTestConnection struct {
	browser *gorillaws.Conn
	client  *Client
	hub     *Hub
	stopped <-chan struct{}
}

type writeGate struct {
	enabled atomic.Bool
	fail    atomic.Bool
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

type gatedConn struct {
	net.Conn
	gate *writeGate
}

func (c gatedConn) Write(p []byte) (int, error) {
	if c.gate != nil && c.gate.enabled.Load() {
		c.gate.once.Do(func() { close(c.gate.entered) })
		<-c.gate.release
		if c.gate.fail.Load() {
			return 0, errGatedWrite
		}
	}
	return c.Conn.Write(p)
}

type gatedListener struct {
	net.Listener
	gate *writeGate
}

func (l gatedListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return gatedConn{Conn: conn, gate: l.gate}, nil
}

func newDeliveryTestConnection(
	t *testing.T,
	dispatcher *ws.Dispatcher,
	gate *writeGate,
) *deliveryTestConnection {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	hub := NewHub(dispatcher, log)
	hubCtx, cancelHub := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		hub.Run(hubCtx)
	}()
	t.Cleanup(func() {
		cancelHub()
		<-hubDone
	})

	ready := make(chan *Client, 1)
	pumpsDone := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upgradeErr := testWSUpgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			return
		}
		client := NewClient("delivery-client", authn.Identity{}, conn, hub, log)
		hub.Register(client)
		ready <- client
		writeDone := make(chan struct{})
		go func() {
			defer close(writeDone)
			client.WritePump()
		}()
		client.ReadPump(r.Context())
		<-writeDone
		close(pumpsDone)
	}))
	if gate != nil {
		server.Listener = gatedListener{Listener: server.Listener, gate: gate}
	}
	server.Start()
	t.Cleanup(server.Close)

	browser, _, err := gorillaws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })
	t.Cleanup(func() {
		_ = browser.Close()
		joinWithin(t, pumpsDone, "delivery test pumps")
	})

	select {
	case client := <-ready:
		waitForClientCount(t, hub, client.ID)
		return &deliveryTestConnection{browser: browser, client: client, hub: hub, stopped: pumpsDone}
	case <-time.After(wsTestTimeout):
		t.Fatal("gateway never registered the client")
		return nil
	}
}

func deliverySamples(stage deliveryStage, action string) []deliveryTimingSample {
	var matched []deliveryTimingSample
	for _, sample := range snapshotDeliveryTimingForTest() {
		if sample.Stage != stage {
			continue
		}
		if action != "" && sample.Action != action {
			continue
		}
		matched = append(matched, sample)
	}
	return matched
}

func TestTaskDeliveryTimingDisabledHasNoSamples(t *testing.T) {
	setDeliveryTimingEnabledForTest(false)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	cc := newConnectedClient(t)
	cc.request(t, "req-disabled", ws.ActionTaskSubscribe, SubscribeRequest{TaskID: "task-disabled"})

	if samples := snapshotDeliveryTimingForTest(); len(samples) != 0 {
		t.Fatalf("disabled diagnostics retained %d samples", len(samples))
	}
}

func TestTaskDeliveryTimingAttributesDelayedHandler(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	entered := make(chan struct{})
	release := make(chan struct{})
	dispatcher := ws.NewDispatcher()
	dispatcher.RegisterFunc("test.delayed", func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		close(entered)
		<-release
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{"ok": true})
	})
	cc := newDeliveryTestConnection(t, dispatcher, nil)

	go func() {
		_ = cc.browser.WriteMessage(gorillaws.TextMessage, mustJSON(t, ws.Message{
			ID: "req-delayed", Type: ws.MessageTypeRequest, Action: "test.delayed",
			Payload: json.RawMessage(`{}`),
		}))
	}()
	select {
	case <-entered:
	case <-time.After(wsTestTimeout):
		t.Fatal("handler did not start")
	}

	// Receipt is observable while the handler is still running.
	if received := deliverySamples(deliveryStageRequest, "test.delayed"); len(received) != 1 {
		t.Fatalf("request receipt samples = %d, want 1", len(received))
	}
	if returned := deliverySamples(deliveryStageHandler, "test.delayed"); len(returned) != 0 {
		t.Fatalf("handler return recorded before release: %+v", returned)
	}

	close(release)
	cc.readMessage(t)
	waitForDeliverySample(t, deliveryStageHandler, "test.delayed")
	received := lastDeliverySample(t, deliveryStageRequest, "test.delayed")
	returned := lastDeliverySample(t, deliveryStageHandler, "test.delayed")
	if returned.At < received.At {
		t.Fatalf("handler return preceded request receipt: %v < %v", returned.At, received.At)
	}
}

func TestTaskDeliveryTimingAttributesBlockedWrite(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	gate := &writeGate{entered: make(chan struct{}), release: make(chan struct{})}
	cc := newDeliveryTestConnection(t, nil, gate)
	gate.enabled.Store(true)

	if !cc.client.sendNotification([]byte("first"), "test.first") {
		t.Fatal("first frame was not admitted")
	}
	select {
	case <-gate.entered:
	case <-time.After(wsTestTimeout):
		t.Fatal("socket write did not block")
	}
	if !cc.client.sendNotification([]byte("second"), "test.second") {
		t.Fatal("second frame was not admitted")
	}
	if dequeued := deliverySamples(deliveryStageDequeue, "test.second"); len(dequeued) != 0 {
		t.Fatalf("second frame dequeued while first write blocked: %+v", dequeued)
	}
	close(gate.release)
	cc.readMessage(t)
	waitForDeliverySample(t, deliveryStageWrite, "test.second")

	writeFirst := lastDeliverySample(t, deliveryStageWrite, "test.first")
	dequeueSecond := lastDeliverySample(t, deliveryStageDequeue, "test.second")
	if dequeueSecond.At < writeFirst.At {
		t.Fatalf("second dequeue preceded blocked first write: %v < %v", dequeueSecond.At, writeFirst.At)
	}
	if writeFirst.Outcome != "ok" || writeFirst.Bytes != len("first") {
		t.Fatalf("write attribution = %+v", writeFirst)
	}
}

func TestTaskDeliveryTimingCountsRejectedAdmission(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	client := newTestClient("delivery-rejected")
	client.send = make(chan outboundNotification, 1)
	client.send <- outboundNotification{data: []byte("occupied")}

	if client.sendNotification([]byte("rejected"), "session.state_updated") {
		t.Fatal("full semantic queue admitted a frame")
	}
	waitForDeliverySample(t, deliveryStageEnqueue, "session.state_updated")
	sample := lastDeliverySample(t, deliveryStageEnqueue, "session.state_updated")
	if sample.Outcome != "rejected:send_buffer_full" {
		t.Fatalf("admission outcome = %q, want rejected:send_buffer_full", sample.Outcome)
	}
}

func TestTaskDeliveryTimingRecordsPongAndCloseOutcome(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	cc := newConnectedClient(t)
	deadline := time.Now().Add(wsTestTimeout)
	if err := cc.browser.WriteControl(gorillaws.PongMessage, []byte("probe"), deadline); err != nil {
		t.Fatalf("write pong: %v", err)
	}
	waitForDeliverySample(t, deliveryStagePong, "")
	if err := cc.browser.WriteControl(
		gorillaws.CloseMessage,
		gorillaws.FormatCloseMessage(gorillaws.CloseNormalClosure, "done"),
		deadline,
	); err != nil {
		t.Fatalf("write close: %v", err)
	}
	joinWithin(t, cc.stopped, "client pumps")
	waitForDeliverySample(t, deliveryStageClose, "")
	if !hasDeliveryOutcome(deliveryStageClose, "normal") {
		t.Fatalf("close samples = %+v, want a normal read-close outcome", deliverySamples(deliveryStageClose, ""))
	}
}

func TestTaskDeliveryTimingHealthyRequestStages(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	dispatcher := ws.NewDispatcher()
	dispatcher.RegisterFunc("test.echo", func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{"echo": true})
	})
	cc := newDeliveryTestConnection(t, dispatcher, nil)
	response := cc.roundTrip(t, mustJSON(t, ws.Message{
		ID: "req-echo", Type: ws.MessageTypeRequest, Action: "test.echo",
		Payload: json.RawMessage(`{}`),
	}))
	if response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v", response)
	}
	for _, stage := range []deliveryStage{
		deliveryStageRequest,
		deliveryStageHandler,
		deliveryStageEnqueue,
		deliveryStageDequeue,
		deliveryStageWrite,
	} {
		waitForDeliverySample(t, stage, "test.echo")
	}
}

func TestTaskDeliveryTimingRecordsWriteError(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	gate := &writeGate{entered: make(chan struct{}), release: make(chan struct{})}
	cc := newDeliveryTestConnection(t, nil, gate)
	gate.enabled.Store(true)
	if !cc.client.sendNotification([]byte("fails"), "test.failing-write") {
		t.Fatal("frame was not admitted")
	}
	select {
	case <-gate.entered:
	case <-time.After(wsTestTimeout):
		t.Fatal("socket write did not block")
	}
	gate.fail.Store(true)
	close(gate.release)
	waitForDeliverySample(t, deliveryStageWrite, "test.failing-write")
	if sample := lastDeliverySample(t, deliveryStageWrite, "test.failing-write"); sample.Outcome != "error" {
		t.Fatalf("write outcome = %q, want error", sample.Outcome)
	}
	joinWithin(t, cc.stopped, "client pumps after write error")
}

func TestTaskDeliveryTimingRecordsReplaceableLane(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	client := newTestClient("delivery-replaceable")
	first := []byte(`{"type":"notification","action":"session.message.updated","payload":{"session_id":"s","message_id":"m","content":"old"}}`)
	latest := []byte(`{"type":"notification","action":"session.message.updated","payload":{"session_id":"s","message_id":"m","content":"new"}}`)
	if !client.sendBytes(first) || !client.sendBytes(latest) {
		t.Fatal("replaceable frames were not admitted")
	}
	var outcomes []string
	for _, sample := range deliverySamples(deliveryStageEnqueue, "session.message.updated") {
		if sample.Lane != deliveryLaneReplaceable {
			t.Fatalf("lane = %q, want replaceable", sample.Lane)
		}
		outcomes = append(outcomes, sample.Outcome)
	}
	if len(outcomes) != 2 || outcomes[0] != "queued" || outcomes[1] != "replacement" {
		t.Fatalf("replaceable admission outcomes = %v", outcomes)
	}
}

func waitForDeliverySample(t *testing.T, stage deliveryStage, action string) {
	t.Helper()
	waitForDeliverySampleCount(t, stage, action, 1)
}

func waitForDeliverySampleCount(t *testing.T, stage deliveryStage, action string, want int) {
	t.Helper()
	deadline := time.Now().Add(wsTestTimeout)
	for time.Now().Before(deadline) {
		if len(deliverySamples(stage, action)) >= want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("got %d %s samples for action %q, want %d",
		len(deliverySamples(stage, action)), stage, action, want)
}

func hasDeliveryOutcome(stage deliveryStage, outcome string) bool {
	for _, sample := range snapshotDeliveryTimingForTest() {
		if sample.Stage == stage && sample.Outcome == outcome {
			return true
		}
	}
	return false
}

func lastDeliverySample(t *testing.T, stage deliveryStage, action string) deliveryTimingSample {
	t.Helper()
	samples := deliverySamples(stage, action)
	if len(samples) == 0 {
		t.Fatalf("no %s sample for action %q", stage, action)
	}
	return samples[len(samples)-1]
}

func (cc *deliveryTestConnection) readMessage(t *testing.T) []byte {
	t.Helper()
	if err := cc.browser.SetReadDeadline(time.Now().Add(wsTestTimeout)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	_, data, err := cc.browser.ReadMessage()
	if err != nil {
		t.Fatalf("browser read: %v", err)
	}
	return data
}

func (cc *deliveryTestConnection) roundTrip(t *testing.T, raw []byte) ws.Message {
	t.Helper()
	if err := cc.browser.WriteMessage(gorillaws.TextMessage, raw); err != nil {
		t.Fatalf("browser write: %v", err)
	}
	data := cc.readMessage(t)
	var msg ws.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("decode gateway frame %s: %v", data, err)
	}
	return msg
}

func TestTaskDeliveryTimingJoinsResponseToRequest(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	enteredA := make(chan struct{})
	releaseA := make(chan struct{})
	dispatcher := ws.NewDispatcher()
	dispatcher.RegisterFunc("test.same", func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		if msg.ID == "req-a" {
			close(enteredA)
			<-releaseA
		}
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{"ok": true})
	})
	cc := newDeliveryTestConnection(t, dispatcher, nil)
	writeDoneA := make(chan struct{})
	go func() {
		defer close(writeDoneA)
		_ = cc.browser.WriteMessage(gorillaws.TextMessage, mustJSON(t, ws.Message{
			ID: "req-a", Type: ws.MessageTypeRequest, Action: "test.same", Payload: json.RawMessage(`{}`),
		}))
	}()
	select {
	case <-enteredA:
	case <-time.After(wsTestTimeout):
		t.Fatal("first handler did not start")
	}
	<-writeDoneA
	if err := cc.browser.WriteMessage(gorillaws.TextMessage, mustJSON(t, ws.Message{
		ID: "req-b", Type: ws.MessageTypeRequest, Action: "test.same", Payload: json.RawMessage(`{}`),
	})); err != nil {
		t.Fatalf("write second request: %v", err)
	}
	cc.readMessage(t) // B completes first.
	close(releaseA)
	cc.readMessage(t) // A completes second.
	waitForDeliverySampleCount(t, deliveryStageWrite, "test.same", 2)
	// The writer can finish before the sender records the enqueue after the channel send.
	waitForDeliverySampleCount(t, deliveryStageEnqueue, "test.same", 2)

	requests := deliverySamples(deliveryStageRequest, "test.same")
	responses := deliverySamples(deliveryStageEnqueue, "test.same")
	if len(requests) != 2 || len(responses) != 2 {
		t.Fatalf("request samples = %d, response samples = %d", len(requests), len(responses))
	}
	byKey := make(map[uint32]uint64, len(requests))
	for _, sample := range requests {
		byKey[sample.RequestKey] = sample.TraceID
	}
	for _, sample := range responses {
		if sample.RequestKey == 0 {
			t.Fatalf("response sample missing request key: %+v", sample)
		}
		if byKey[sample.RequestKey] != sample.TraceID {
			t.Fatalf("response trace %d does not join request trace %d for key %d",
				sample.TraceID, byKey[sample.RequestKey], sample.RequestKey)
		}
	}
	if requestKey("req-a") == requestKey("req-b") {
		t.Fatal("distinct requests collided")
	}
	bWrite := lastDeliverySampleForKey(deliveryStageWrite, requestKey("req-b"))
	aWrite := lastDeliverySampleForKey(deliveryStageWrite, requestKey("req-a"))
	if bWrite.At >= aWrite.At {
		t.Fatalf("reverse completion order not observable: b=%v a=%v", bWrite.At, aWrite.At)
	}
}

func lastDeliverySampleForKey(stage deliveryStage, key uint32) deliveryTimingSample {
	var result deliveryTimingSample
	for _, sample := range deliverySamples(stage, "test.same") {
		if sample.RequestKey == key {
			result = sample
		}
	}
	return result
}

func TestClassifyReadClose(t *testing.T) {
	timeout := &testTimeoutError{}
	if got := classifyReadClose(timeout); got != "timeout" {
		t.Fatalf("timeout classified as %q", got)
	}
	if got := classifyReadClose(&gorillaws.CloseError{Code: gorillaws.CloseAbnormalClosure}); got != "abnormal" {
		t.Fatalf("abnormal close classified as %q", got)
	}
	if got := classifyReadClose(&gorillaws.CloseError{Code: gorillaws.CloseNormalClosure}); got != "normal" {
		t.Fatalf("normal close classified as %q", got)
	}
}

type testTimeoutError struct{}

func (*testTimeoutError) Error() string   { return "i/o timeout" }
func (*testTimeoutError) Timeout() bool   { return true }
func (*testTimeoutError) Temporary() bool { return true }

func TestTaskDeliveryTimingWithheldPongTimesOut(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	cc := newConnectedClient(t)
	// Registration precedes ReadPump's initial deadline. A reply proves the
	// pump has installed it before we shorten the underlying socket deadline.
	ack := cc.request(t, "ready", ws.ActionTaskSubscribe, SubscribeRequest{TaskID: "task-1"})
	if ack.Type != ws.MessageTypeResponse {
		t.Fatalf("read pump readiness response = %+v", ack)
	}
	if err := cc.client.conn.NetConn().SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	joinWithin(t, cc.stopped, "client pumps after withheld pong")
	waitForDeliverySample(t, deliveryStageClose, "")
	if !hasDeliveryOutcome(deliveryStageClose, "timeout") {
		t.Fatalf("withheld pong close = %+v, want timeout", deliverySamples(deliveryStageClose, ""))
	}
}

func TestTaskDeliveryTimingResetDuringRecording(t *testing.T) {
	setDeliveryTimingEnabledForTest(true)
	t.Cleanup(func() { setDeliveryTimingEnabledForTest(false) })

	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for iteration := 0; iteration < 200; iteration++ {
				deliveryTiming.record(deliveryTimingSample{Stage: deliveryStageWrite, Lane: deliveryLaneControl})
			}
		}()
	}
	for iteration := 0; iteration < 50; iteration++ {
		deliveryTiming.reset()
	}
	wg.Wait()
	if samples := snapshotDeliveryTimingForTest(); len(samples) > deliveryTimingCapacity {
		t.Fatalf("ring retained %d samples", len(samples))
	}
}
