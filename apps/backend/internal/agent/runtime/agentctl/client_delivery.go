package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// DeliveryStatus is the authenticated recovery descriptor returned by an
// agentctl owner. It contains bounded identity and retained-work evidence but
// never includes prompt payloads.
type DeliveryStatus = journal.RecoveryDescriptor

// DeliveryHTTPError preserves an HTTP status so recovery can distinguish an
// explicitly unsupported old route from authentication, storage, and
// transport failures.
type DeliveryHTTPError struct {
	StatusCode int
	Body       string
	// Storage carries validated source evidence when the peer supplied it.
	Storage *streams.DeliveryStorageDiagnostic
}

func (e *DeliveryHTTPError) Error() string {
	if e == nil {
		return "durable delivery request failed"
	}
	return fmt.Sprintf("durable delivery request failed with status %d: %s", e.StatusCode, e.Body)
}

// DurableDeliveryInfo is the initialize-time transport capability returned by
// agentctl. A missing value means the peer predates the durable-delivery
// response field and must be treated as a legacy peer.
type DurableDeliveryInfo struct {
	Version         uint32 `json:"version"`
	Durable         bool   `json:"durable"`
	Unresolved      bool   `json:"unresolved,omitempty"`
	Reason          string `json:"reason,omitempty"`
	EventBytes      int64  `json:"event_bytes,omitempty"`
	SubmissionBytes int64  `json:"submission_bytes,omitempty"`
	ReplayBytes     int64  `json:"replay_bytes,omitempty"`
}

func (c *Client) setDurableDelivery(info *DurableDeliveryInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if info == nil {
		c.durableDelivery = nil
		return
	}
	copy := *info
	c.durableDelivery = &copy
}

type deliveryTransportStatus struct {
	capability    journal.StorageCapability
	managerID     string
	streamID      string
	incarnationID string
	generation    uint64
}

func (c *Client) applyDeliveryStatus(request uint64, status *DeliveryStatus, cursorOnly bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("delivery status response superseded")
	}
	previous := c.deliveryTransport
	if request < c.deliveryStatusApplied {
		if previous == nil || previous.managerID != status.ProcessManagerID {
			return errors.New("delivery status response superseded")
		}
		// A newer read finished first. The response stays valid for its caller,
		// but can only fill in full evidence the newer read did not carry.
		if !cursorOnly && request > c.deliveryStatusFull && previous.describes(status) {
			c.deliveryStatusFull = request
			c.deliveryStatus = cloneDeliveryStatus(status)
		}
		return nil
	}
	c.deliveryStatusApplied = request
	c.deliveryTransport = &deliveryTransportStatus{
		capability:    status.StorageCapability,
		managerID:     status.ProcessManagerID,
		streamID:      status.StreamID,
		incarnationID: status.IncarnationID,
		generation:    status.HarnessGeneration,
	}
	if previous != nil && !previous.describes(status) {
		c.deliveryStatus = nil
	}
	if !cursorOnly {
		c.deliveryStatusFull = request
		c.deliveryStatus = cloneDeliveryStatus(status)
	}
	return nil
}

func (t *deliveryTransportStatus) describes(status *DeliveryStatus) bool {
	return t.managerID == status.ProcessManagerID && t.streamID == status.StreamID &&
		t.incarnationID == status.IncarnationID && t.generation == status.HarnessGeneration
}

func cloneDeliveryStatus(status *DeliveryStatus) *DeliveryStatus {
	result := *status
	if status.Stream != nil {
		stream := *status.Stream
		result.Stream = &stream
	}
	if status.AgentProcess != nil {
		identity := *status.AgentProcess
		result.AgentProcess = &identity
	}
	result.Submissions = append([]journal.SubmissionSummary(nil), status.Submissions...)
	result.ScheduledOperations = append([]journal.ScheduledOperationSummary(nil), status.ScheduledOperations...)
	return &result
}

// DurableDeliveryCapability returns the initialize-time capability and whether
// the peer sent the field. The presence bit preserves compatibility with older
// agentctl peers that have no durable-delivery protocol at all.
func (c *Client) DurableDeliveryCapability() (journal.StorageCapability, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.durableDelivery == nil && c.deliveryTransport == nil {
		return journal.StorageCapability{}, false
	}
	if c.durableDelivery == nil {
		return c.deliveryTransport.capability, true
	}
	return journal.StorageCapability{
		Version:         c.durableDelivery.Version,
		Durable:         c.durableDelivery.Durable,
		Unresolved:      c.durableDelivery.Unresolved,
		Reason:          c.durableDelivery.Reason,
		EventBytes:      c.durableDelivery.EventBytes,
		SubmissionBytes: c.durableDelivery.SubmissionBytes,
		ReplayBytes:     c.durableDelivery.ReplayBytes,
	}, true
}

// DeliveryReplayPageLimit bounds one HTTP replay page. A peer that does not
// advertise a replay byte budget predates byte-bounded pages, so only one
// event per page can be read safely. It returns limit unchanged for a peer
// with the byte-budget metadata.
func (c *Client) DeliveryReplayPageLimit(limit int) int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.durableDelivery != nil && c.durableDelivery.ReplayBytes > 0 {
		return limit
	}
	if c.deliveryTransport != nil && c.deliveryTransport.capability.ReplayBytes > 0 {
		return limit
	}
	return 1
}

// DeliveryRecoveryDescriptor returns the last authenticated recovery
// descriptor discovered for this client.
func (c *Client) DeliveryRecoveryDescriptor() (*DeliveryStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.deliveryStatus == nil {
		return nil, false
	}
	return cloneDeliveryStatus(c.deliveryStatus), true
}

// ProcessManagerID returns the producer lifetime reported by the most recent
// authenticated delivery descriptor. It is distinct from process_generation,
// which restarts when agentctl creates a new process manager.
func (c *Client) ProcessManagerID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.deliveryTransport == nil {
		return ""
	}
	return c.deliveryTransport.managerID
}

func (c *Client) setLastDeliverySubmissionID(id string) {
	c.mu.Lock()
	c.lastDeliverySubmissionID = id
	c.mu.Unlock()
}

// LastDeliverySubmissionID returns the most recent accepted prompt identity.
// The value is advisory and must be reconciled through GetDeliverySubmission
// before any retry decision.
func (c *Client) LastDeliverySubmissionID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastDeliverySubmissionID
}

// GetDeliveryStatus returns the retained-storage capability advertised by the
// agentctl instance. A legacy instance is a successful response with Durable
// false, not a storage error.
func (c *Client) GetDeliveryStatus(ctx context.Context, streamID string) (*DeliveryStatus, error) {
	return c.getDeliveryStatus(ctx, streamID, false)
}

// GetDeliveryCursorStatus requests cursor and submission metadata only. Older
// peers can return full status, which this method does not cache as evidence.
func (c *Client) GetDeliveryCursorStatus(ctx context.Context, streamID string) (*DeliveryStatus, error) {
	return c.getDeliveryStatus(ctx, streamID, true)
}

func (c *Client) getDeliveryStatus(ctx context.Context, streamID string, cursorOnly bool) (*DeliveryStatus, error) {
	path := "/api/v1/agent/delivery"
	query := url.Values{}
	if streamID != "" {
		query.Set("stream_id", streamID)
	}
	if cursorOnly {
		query.Set("view", "cursor")
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	c.mu.Lock()
	c.deliveryStatusRequest++
	request := c.deliveryStatusRequest
	c.mu.Unlock()
	var result *DeliveryStatus
	if err := c.doDeliveryRequest(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("empty durable delivery status")
	}
	if err := c.applyDeliveryStatus(request, result, cursorOnly); err != nil {
		return nil, err
	}
	return result, nil
}

// ListSuccessorDeliveryStreams returns retained streams from later harness
// generations owned by the same session lifetime.
func (c *Client) ListSuccessorDeliveryStreams(ctx context.Context) ([]journal.Stream, error) {
	var result []journal.Stream
	if err := c.doDeliveryRequest(ctx, http.MethodGet, "/api/v1/agent/delivery/successors", nil, &result); err != nil {
		var response *DeliveryHTTPError
		if errors.As(err, &response) && response.StatusCode == http.StatusNotFound {
			return []journal.Stream{}, nil
		}
		return nil, err
	}
	return result, nil
}

// AbandonSuccessorDeliveryStream removes one exact stream snapshot returned by
// ListSuccessorDeliveryStreams.
func (c *Client) AbandonSuccessorDeliveryStream(ctx context.Context, stream journal.Stream) error {
	return c.doDeliveryRequest(ctx, http.MethodPost, "/api/v1/agent/delivery/stream/abandon", stream, nil)
}

// AbandonFailedBootstrapDeliveryStream removes this owner's stream after its
// agent process has stopped and lifecycle SQL checks proved no successor row
// or cursor was committed.
func (c *Client) AbandonFailedBootstrapDeliveryStream(ctx context.Context, streamID string, generation uint64) error {
	request := struct {
		StreamID          string `json:"stream_id"`
		HarnessGeneration uint64 `json:"harness_generation"`
	}{StreamID: streamID, HarnessGeneration: generation}
	return c.doDeliveryRequest(ctx, http.MethodPost, "/api/v1/agent/delivery/stream/abandon-bootstrap", request, nil)
}

// SubmitDelivery records and accepts one immutable submission. The caller
// must reconcile an accepted or dispatching record before retrying it.
func (c *Client) SubmitDelivery(ctx context.Context, submission journal.Submission) (*journal.Submission, error) {
	var result journal.Submission
	if err := c.doDeliveryRequest(ctx, http.MethodPost, "/api/v1/agent/submissions", submission, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetDeliverySubmission returns the durable state of one submission.
func (c *Client) GetDeliverySubmission(ctx context.Context, id string) (*journal.Submission, error) {
	var result journal.Submission
	path := "/api/v1/agent/submissions/" + url.PathEscape(id)
	if err := c.doDeliveryRequest(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListDeliverySubmissions returns the submissions retained for one session.
// Recovery uses the retained records to verify explicit acknowledgements.
func (c *Client) ListDeliverySubmissions(ctx context.Context, sessionID string) ([]journal.Submission, error) {
	var result []journal.Submission
	path := "/api/v1/agent/submissions?" + url.Values{"session_id": []string{sessionID}}.Encode()
	if err := c.doDeliveryRequest(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// RetireDeliverySubmission seals an uncertain submission after an explicit
// recovery has restored native continuity or committed a newer generation.
func (c *Client) RetireDeliverySubmission(ctx context.Context, id string) error {
	path := "/api/v1/agent/submissions/" + url.PathEscape(id) + "/retire"
	return c.doDeliveryRequest(ctx, http.MethodPost, path, nil, nil)
}

// RetireMissingUnknownDeliverySubmission records retirement evidence for an
// interrupted SQL prompt whose peer journal record is absent.
func (c *Client) RetireMissingUnknownDeliverySubmission(ctx context.Context, submission journal.Submission) error {
	path := "/api/v1/agent/submissions/" + url.PathEscape(submission.ID) + "/retire"
	request := struct {
		SessionID         string `json:"session_id"`
		IncarnationID     string `json:"incarnation_id"`
		HarnessGeneration uint64 `json:"harness_generation"`
		StreamID          string `json:"stream_id"`
		Hash              string `json:"hash"`
	}{
		SessionID:         submission.SessionID,
		IncarnationID:     submission.IncarnationID,
		HarnessGeneration: submission.HarnessGeneration,
		StreamID:          submission.StreamID,
		Hash:              submission.Hash,
	}
	return c.doDeliveryRequest(ctx, http.MethodPost, path, request, nil)
}

// CancelDeliverySubmission settles a prompt after an explicit user cancel.
// The agentctl peer keeps the terminal record so reconnects cannot resend it.
func (c *Client) CancelDeliverySubmission(ctx context.Context, id string) error {
	path := "/api/v1/agent/submissions/" + url.PathEscape(id) + "/cancel"
	return c.doDeliveryRequest(ctx, http.MethodPost, path, nil, nil)
}

// ReplayDelivery reads events after a committed cursor. Cursor expiration is
// returned as an error so the caller can perform the explicit recovery path.
func (c *Client) ReplayDelivery(ctx context.Context, streamID string, after uint64, limit int) ([]journal.Event, journal.Stream, error) {
	query := url.Values{
		"stream_id": []string{streamID},
		"after":     []string{strconv.FormatUint(after, 10)},
	}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	var result struct {
		Events     []journal.Event `json:"events"`
		Stream     journal.Stream  `json:"stream"`
		ServerTime time.Time       `json:"server_time"`
	}
	responseLimit := journal.DefaultMaxReplayBytes + journal.DefaultMaxEventBytes
	if err := c.doDeliveryRequestLimited(ctx, http.MethodGet, "/api/v1/agent/delivery/stream?"+query.Encode(), nil, &result, responseLimit); err != nil {
		return nil, journal.Stream{}, err
	}
	setLocalCreatedAt(result.Events, result.ServerTime, time.Now().UTC())
	return result.Events, result.Stream, nil
}

// setLocalCreatedAt moves event times from the peer clock to the local clock
// by their age at the peer.
func setLocalCreatedAt(events []journal.Event, serverTime, receivedAt time.Time) {
	if serverTime.IsZero() {
		return
	}
	for i := range events {
		if age := serverTime.Sub(events[i].CreatedAt); !events[i].CreatedAt.IsZero() && age >= 0 {
			events[i].LocalCreatedAt = receivedAt.Add(-age)
		}
	}
}

// ErrDeliveryReplayResponseTooLarge reports an oversized replay response from
// a peer that did not honour the replay byte budget. The caller must treat it
// as a bounded transport failure rather than decoding or retrying blindly.
var ErrDeliveryReplayResponseTooLarge = errors.New("durable delivery replay response exceeds the supported read budget")

// AcknowledgeDelivery commits the highest event safely received by the
// backend. It does not imply that the canonical projection has completed.
func (c *Client) AcknowledgeDelivery(ctx context.Context, streamID string, sequence uint64) error {
	return c.doDeliveryRequest(ctx, http.MethodPost, "/api/v1/agent/delivery/stream/ack", struct {
		StreamID string `json:"stream_id"`
		Sequence uint64 `json:"sequence"`
	}{StreamID: streamID, Sequence: sequence}, nil)
}

func (c *Client) doDeliveryRequest(ctx context.Context, method, path string, input, output any) error {
	return c.doDeliveryRequestLimited(ctx, method, path, input, output, 0)
}

// doDeliveryRequestLimited bounds the response read when limit is positive.
// A nil limit preserves the unbounded durable-delivery request behavior used
// by status and acknowledgement calls.
func (c *Client) doDeliveryRequestLimited(
	ctx context.Context,
	method, path string,
	input, output any,
	limit int64,
) error {
	var body *bytes.Reader
	if input == nil {
		body = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("marshal durable delivery request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set(journal.DeliveryProtocolHeader, "2")
	req.Header.Set(journal.RichOutputProjectionHeader, journal.RichOutputProjectionVersion)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	responseBody, err := readLimitedResponseBody(resp, limit)
	if err != nil {
		return fmt.Errorf("read durable delivery response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		httpErr := &DeliveryHTTPError{StatusCode: resp.StatusCode, Body: truncateBody(responseBody)}
		httpErr.Storage = deliveryResponseStorage(responseBody)
		return httpErr
	}
	if output == nil || len(responseBody) == 0 {
		return nil
	}
	if err := json.Unmarshal(responseBody, output); err != nil {
		return fmt.Errorf("parse durable delivery response: %w", err)
	}
	return nil
}

func readLimitedResponseBody(resp *http.Response, limit int64) ([]byte, error) {
	if limit <= 0 {
		return readResponseBody(resp)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, ErrDeliveryReplayResponseTooLarge
	}
	return body, nil
}

// RetireInterruptedDeliverySubmission binds retirement to the observed predecessor stream.
func (c *Client) RetireInterruptedDeliverySubmission(ctx context.Context, id, streamID string, generation uint64) error {
	path := "/api/v1/agent/submissions/" + url.PathEscape(id) + "/retire"
	return c.doDeliveryRequest(ctx, http.MethodPost, path, struct {
		StreamID   string `json:"stream_id"`
		Generation uint64 `json:"harness_generation"`
	}{StreamID: streamID, Generation: generation}, nil)
}

// deliveryResponseStorage accepts only the closed storage diagnostic from an
// authenticated error body. Other fields and malformed values stay absent.
func deliveryResponseStorage(body []byte) *streams.DeliveryStorageDiagnostic {
	var response struct {
		Storage *streams.DeliveryStorageDiagnostic `json:"storage"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Storage == nil {
		return nil
	}
	return response.Storage.Normalize()
}
