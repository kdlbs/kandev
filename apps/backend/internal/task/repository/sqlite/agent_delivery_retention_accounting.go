package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// usageEventIDNamespace matches the orchestrator's deterministic native usage
// identity derivation. Retention only verifies a proof; it never creates one.
var usageEventIDNamespace = uuid.MustParse("2f6a6f8c-6c1b-4b8a-9e3e-7a6d2c5b9f10")

type accountingEnvelope struct {
	sessionID          string
	taskID             string
	turnID             string
	model              string
	explicitUsageEvent string
	hasUsage           bool
	hasObservation     bool
	usage              accountingUsage
	observation        accountingObservation
}

type accountingUsage struct {
	inputTokens         int64
	outputTokens        int64
	outputPresent       bool
	cachedReadTokens    int64
	cachedWriteTokens   int64
	thoughtTokens       int64
	totalTokens         int64
	reportedCost        int64
	reportedCostPresent bool
	estimated           bool
	priceSuppressed     bool
}

type accountingObservation struct {
	schemaVersion      int64
	source             string
	providerThreadID   string
	providerTurnID     string
	providerResponseID string
	scope              string
	completeness       string
	model              string
	reasoningOutput    *int64
	reportedCacheWrite *int64
	reportedTotal      *int64
	priceSuppressed    bool
}

type accountingQueryer interface {
	sqlx.QueryerContext
	Rebind(string) string
}

const usageObservationKey = "usage_observation"

// descriptiveDeliveryFields lists root fields, by event type, that describe
// model catalogs, configuration choices, or MCP diagnostics. Their keys can
// look like accounting evidence but never record usage.
var descriptiveDeliveryFields = map[string][]string{
	streams.EventTypeSessionModels: {
		"session_models", "current_model_id", "config_options",
		"config_baseline_candidate", "original_config_candidate",
	},
	streams.EventTypeMCPAttachment: {"mcp_attachment", "mcp_attachment_attempt"},
}

// withoutDescriptiveFields returns the payload that accounting detection should
// inspect. A payload that cannot be rewritten is returned unchanged.
func withoutDescriptiveFields(eventType string, payload []byte) []byte {
	fields, ok := descriptiveDeliveryFields[eventType]
	if !ok {
		return payload
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(payload, &root); err != nil || root == nil {
		return payload
	}
	for _, field := range fields {
		delete(root, field)
	}
	remaining, err := json.Marshal(root)
	if err != nil {
		return payload
	}
	return remaining
}

func (r *Repository) agentDeliveryPayloadAccountingProven(
	ctx context.Context,
	q accountingQueryer,
	eventType, sessionID string,
	payload []byte,
) (bool, error) {
	if len(payload) == 0 {
		return eventType != usageObservationKey, nil
	}
	payload = withoutDescriptiveFields(eventType, payload)
	accountingBearing := eventType == usageObservationKey || models.HasAccountingEvidence(payload)
	if !accountingBearing {
		return true, nil
	}
	envelope, ok := parseAccountingEnvelope(payload, sessionID)
	if !ok {
		return false, nil
	}
	proven, err := r.matchUsageAdmission(ctx, q, envelope)
	if err != nil {
		return false, err
	}
	return proven, nil
}

func (r *Repository) agentDeliveryPromptAccountingProven(
	ctx context.Context,
	tx *sqlx.Tx,
	candidate agentDeliveryPromptRetentionCandidate,
) (bool, error) {
	var payload string
	err := tx.GetContext(ctx, &payload, tx.Rebind(`
		SELECT payload FROM agent_delivery_submissions
		WHERE id = ? AND payload_pruned_at IS NULL
		  AND COALESCE(LENGTH(payload), 0) = ?`),
		candidate.submissionID, candidate.payloadLength)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !models.HasAccountingEvidence([]byte(payload)) {
		return true, nil
	}
	envelope, ok := parseAccountingEnvelope([]byte(payload), candidate.sessionID)
	if !ok {
		return false, nil
	}
	return r.matchUsageAdmission(ctx, tx, envelope)
}

func (r *Repository) filterAgentDeliveryPromptAccountingProof(
	ctx context.Context,
	tx *sqlx.Tx,
	candidates []agentDeliveryPromptRetentionCandidate,
	byteLimit, usedBytes int64,
) ([]agentDeliveryPromptRetentionCandidate, int64, error) {
	kept := make([]agentDeliveryPromptRetentionCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !candidate.canPrune || candidate.payloadLength <= 0 ||
			(candidate.payloadBytes != 0 && candidate.payloadBytes != candidate.payloadLength) ||
			candidate.payloadLength > byteLimit-usedBytes {
			continue
		}
		// The payload read itself consumes the bounded preview budget even when
		// the accounting proof later rejects the candidate.
		usedBytes += candidate.payloadLength
		proven, err := r.agentDeliveryPromptAccountingProven(ctx, tx, candidate)
		if err != nil {
			return nil, usedBytes, err
		}
		if proven {
			kept = append(kept, candidate)
		}
	}
	return kept, usedBytes, nil
}

func parseAccountingEnvelope(payload []byte, fallbackSessionID string) (accountingEnvelope, bool) {
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil || root == nil {
		return accountingEnvelope{}, false
	}
	if !accountingEnvelopeShapeValid(root) {
		return accountingEnvelope{}, false
	}
	envelope := accountingEnvelope{
		sessionID:          firstString(root, "session_id"),
		taskID:             firstString(root, "task_id"),
		turnID:             firstString(root, "turn_id"),
		model:              firstString(root, "model"),
		explicitUsageEvent: firstString(root, "usage_event_id"),
	}
	if envelope.sessionID == "" {
		envelope.sessionID = fallbackSessionID
	}
	if usage, ok := root["usage"].(map[string]any); ok {
		envelope.hasUsage = true
		envelope.usage = accountingUsage{
			inputTokens:         intField(usage, "input_tokens"),
			outputTokens:        intField(usage, "output_tokens"),
			outputPresent:       boolField(usage, "output_tokens_present"),
			cachedReadTokens:    intField(usage, "cached_read_tokens"),
			cachedWriteTokens:   intField(usage, "cached_write_tokens"),
			thoughtTokens:       intField(usage, "thought_tokens"),
			totalTokens:         intField(usage, "total_tokens"),
			reportedCost:        intField(usage, "provider_reported_cost_subcents"),
			reportedCostPresent: boolField(usage, "provider_reported_cost_present"),
			estimated:           boolField(usage, "estimated"),
			priceSuppressed:     boolField(usage, "price_suppressed"),
		}
	}
	if observation, ok := root[usageObservationKey].(map[string]any); ok {
		envelope.hasObservation = true
		envelope.observation = accountingObservation{
			schemaVersion:      intField(observation, "schema_version"),
			source:             stringField(observation, "source"),
			providerThreadID:   stringField(observation, "provider_thread_id"),
			providerTurnID:     stringField(observation, "provider_turn_id"),
			providerResponseID: stringField(observation, "provider_response_id"),
			scope:              stringField(observation, "scope"),
			completeness:       stringField(observation, "completeness"),
			model:              stringField(observation, "model"),
			reasoningOutput:    optionalIntField(observation, "reasoning_output_tokens"),
			reportedCacheWrite: optionalIntField(observation, "reported_cache_write_tokens"),
			reportedTotal:      optionalIntField(observation, "reported_total_tokens"),
			priceSuppressed:    boolField(observation, "price_suppressed"),
		}
	}
	if !envelope.hasUsage {
		return accountingEnvelope{}, false
	}
	if envelope.hasObservation {
		if envelope.observation.model != "" {
			envelope.model = envelope.observation.model
		}
		if envelope.observation.priceSuppressed {
			envelope.usage.priceSuppressed = true
		}
	}
	return envelope, true
}

var accountingUsageFields = map[string]struct{}{
	"input_tokens": {}, "output_tokens": {}, "output_tokens_present": {},
	"cached_read_tokens": {}, "cached_write_tokens": {}, "thought_tokens": {},
	"total_tokens": {}, "provider_reported_cost_subcents": {},
	"provider_reported_cost_present": {}, "estimated": {}, "price_suppressed": {},
}

var accountingObservationFields = map[string]struct{}{
	"schema_version": {}, "source": {}, "provider_thread_id": {},
	"provider_turn_id": {}, "provider_response_id": {}, "scope": {},
	"completeness": {}, "model": {}, "reasoning_output_tokens": {},
	"reported_cache_write_tokens": {}, "reported_total_tokens": {},
	"price_suppressed": {},
}

// accountingEnvelopeShapeValid rejects payloads whose accounting evidence is
// not fully covered by the root usage/observation proof shape. Unknown nested
// fields stay protected instead of being deleted on an incomplete proof.
func accountingEnvelopeShapeValid(root map[string]any) bool {
	for key, value := range root {
		switch key {
		case "usage":
			if !accountingObjectShapeValid(value, accountingUsageFields) {
				return false
			}
		case usageObservationKey:
			if !accountingObjectShapeValid(value, accountingObservationFields) {
				return false
			}
		case "model", "usage_event_id":
			if accountingValueHasNestedEvidence(value) {
				return false
			}
		default:
			if models.IsAccountingEvidenceKey(key) || accountingValueHasNestedEvidence(value) {
				return false
			}
		}
	}
	return true
}

func accountingObjectShapeValid(value any, allowed map[string]struct{}) bool {
	object, ok := value.(map[string]any)
	if !ok {
		return false
	}
	for key, child := range object {
		if models.IsAccountingEvidenceKey(key) {
			if _, ok := allowed[key]; !ok {
				return false
			}
		}
		if accountingValueHasNestedEvidence(child) {
			return false
		}
	}
	return true
}

func accountingValueHasNestedEvidence(value any) bool {
	switch value.(type) {
	case map[string]any, []any:
		encoded, err := json.Marshal(value)
		return err != nil || models.HasAccountingEvidence(encoded)
	default:
		return false
	}
}

func (r *Repository) matchUsageAdmission(ctx context.Context, q accountingQueryer, envelope accountingEnvelope) (bool, error) {
	if envelope.sessionID == "" || envelope.turnID == "" {
		return false, nil
	}
	if envelope.hasObservation {
		if envelope.observation.providerThreadID == "" || envelope.observation.providerTurnID == "" ||
			envelope.observation.source == "" || envelope.observation.completeness == "" {
			return false, nil
		}
	}
	query := q.Rebind(`
		SELECT usage_event_id, task_id, session_id, turn_id, model,
		       provider_thread_id, provider_turn_id, provider_response_id,
		       native_scope, measurement_source, usage_completeness, usage_schema_version,
		       tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
		       tokens_total, reasoning_output_tokens, reported_cache_write_tokens, reported_total_tokens,
		       cost_subcents, cost_source, estimated
		FROM task_usage_events
		WHERE session_id = ? AND turn_id = ?
		LIMIT 50`)
	rows, err := q.QueryxContext(ctx, query, envelope.sessionID, envelope.turnID)
	if err != nil {
		if isMissingUsageTable(err) {
			return false, nil
		}
		return false, fmt.Errorf("verify delivery accounting proof: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		matches, scanErr := scanUsageProofRow(rows, envelope)
		if scanErr != nil {
			return false, scanErr
		}
		if matches {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}

type usageProofRow struct {
	usageEventID          string
	taskID                string
	sessionID             sql.NullString
	turnID                sql.NullString
	model                 string
	providerThreadID      string
	providerTurnID        string
	providerResponseID    string
	nativeScope           string
	measurementSource     string
	usageCompleteness     string
	usageSchemaVersion    int64
	tokensIn              int64
	tokensCachedRead      sql.NullInt64
	tokensCachedWrite     sql.NullInt64
	tokensOut             sql.NullInt64
	tokensThought         sql.NullInt64
	tokensTotal           int64
	reasoningOutputTokens sql.NullInt64
	reportedCacheWrite    sql.NullInt64
	reportedTotal         sql.NullInt64
	costSubcents          int64
	costSource            string
	estimated             int64
}

func scanUsageProofRow(rows *sqlx.Rows, envelope accountingEnvelope) (bool, error) {
	var row usageProofRow
	if err := rows.Scan(
		&row.usageEventID, &row.taskID, &row.sessionID, &row.turnID, &row.model,
		&row.providerThreadID, &row.providerTurnID, &row.providerResponseID,
		&row.nativeScope, &row.measurementSource, &row.usageCompleteness, &row.usageSchemaVersion,
		&row.tokensIn, &row.tokensCachedRead, &row.tokensCachedWrite, &row.tokensOut, &row.tokensThought,
		&row.tokensTotal, &row.reasoningOutputTokens, &row.reportedCacheWrite, &row.reportedTotal,
		&row.costSubcents, &row.costSource, &row.estimated,
	); err != nil {
		return false, err
	}
	return usageProofMatches(row, envelope), nil
}

func usageProofMatches(row usageProofRow, envelope accountingEnvelope) bool {
	if row.sessionID.String != envelope.sessionID || row.turnID.String != envelope.turnID {
		return false
	}
	if envelope.taskID != "" && row.taskID != envelope.taskID {
		return false
	}
	if envelope.model != "" && row.model != envelope.model {
		return false
	}
	if envelope.explicitUsageEvent != "" && row.usageEventID != envelope.explicitUsageEvent {
		return false
	}
	if envelope.hasObservation && !observationProofMatches(row, envelope) {
		return false
	}
	if !usageProofValuesMatch(row, envelope.usage) {
		return false
	}
	return true
}

func observationProofMatches(row usageProofRow, envelope accountingEnvelope) bool {
	obs := envelope.observation
	if obs.providerThreadID != row.providerThreadID || obs.providerTurnID != row.providerTurnID ||
		obs.providerResponseID != row.providerResponseID || obs.scope != row.nativeScope ||
		obs.source != row.measurementSource || obs.completeness != row.usageCompleteness ||
		obs.schemaVersion != row.usageSchemaVersion {
		return false
	}
	identity := obs.providerResponseID
	if identity == "" {
		identity = obs.source
	}
	name := fmt.Sprintf("native\x00%s\x00%s\x00%s\x00%s", envelope.sessionID, obs.providerThreadID, obs.providerTurnID, identity)
	if row.usageEventID != uuid.NewSHA1(usageEventIDNamespace, []byte(name)).String() {
		return false
	}
	if !optionalIntEqual(row.reasoningOutputTokens, obs.reasoningOutput) ||
		!optionalIntEqual(row.reportedCacheWrite, obs.reportedCacheWrite) ||
		!optionalIntEqual(row.reportedTotal, obs.reportedTotal) {
		return false
	}
	return true
}

func usageProofValuesMatch(row usageProofRow, usage accountingUsage) bool {
	if !usageTokenProofMatches(row, usage) || !usageReportedCostMatches(row, usage) {
		return false
	}
	if !usagePricingMatches(row, usage) {
		return false
	}
	return (row.estimated != 0) == usage.estimated
}

func usageTokenProofMatches(row usageProofRow, usage accountingUsage) bool {
	output := int64(0)
	if usage.outputPresent {
		output = usage.outputTokens
		if !row.tokensOut.Valid || row.tokensOut.Int64 != output {
			return false
		}
	} else if row.tokensOut.Valid {
		return false
	}
	if row.tokensIn != usage.inputTokens ||
		!optionalIntEquals(row.tokensCachedRead, usage.cachedReadTokens) ||
		!optionalIntEquals(row.tokensCachedWrite, usage.cachedWriteTokens) ||
		!optionalIntEquals(row.tokensThought, usage.thoughtTokens) {
		return false
	}
	expectedTotal := usage.inputTokens + usage.cachedReadTokens + usage.cachedWriteTokens + output + usage.thoughtTokens
	return row.tokensTotal == expectedTotal
}

func usageReportedCostMatches(row usageProofRow, usage accountingUsage) bool {
	if !usage.reportedCostPresent {
		return true
	}
	return row.costSubcents == usage.reportedCost && row.costSource == usageCostSourceProviderReported
}

func usagePricingMatches(row usageProofRow, usage accountingUsage) bool {
	return !usage.priceSuppressed || row.costSource == "unpriced"
}

func optionalIntEquals(value sql.NullInt64, expected int64) bool {
	return value.Valid && value.Int64 == expected
}

func optionalIntEqual(value sql.NullInt64, expected *int64) bool {
	if expected == nil {
		return !value.Valid
	}
	return value.Valid && value.Int64 == *expected
}

func isMissingUsageTable(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "no such table") || strings.Contains(message, "does not exist")
}

func firstString(root map[string]any, key string) string {
	if value := stringField(root, key); value != "" {
		return value
	}
	return ""
}

func stringField(root map[string]any, key string) string {
	value, ok := root[key].(string)
	if !ok {
		return ""
	}
	return value
}

func intField(root map[string]any, key string) int64 {
	value, ok := root[key]
	if !ok {
		return 0
	}
	switch typed := value.(type) {
	case json.Number:
		parsed, err := strconv.ParseInt(typed.String(), 10, 64)
		if err == nil {
			return parsed
		}
	case float64:
		return int64(typed)
	case int64:
		return typed
	}
	return 0
}

func optionalIntField(root map[string]any, key string) *int64 {
	value, ok := root[key]
	if !ok || value == nil {
		return nil
	}
	parsed := intField(root, key)
	return &parsed
}

func boolField(root map[string]any, key string) bool {
	value, ok := root[key].(bool)
	return ok && value
}
