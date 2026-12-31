package models

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const ToolPayloadMaxBytes = 32 * 1024 * 1024
const payloadRetentionKey = "payload_retention"
const payloadMalformed = "malformed"
const payloadKindGeneric = "generic"
const gitHubToolPrefix = "codex_apps/github."

// ToolPayloadRuleSet versions the rules that select removable tool payloads.
type ToolPayloadRuleSet int

const (
	// ToolPayloadRuleSetV1 is the original rule set.
	ToolPayloadRuleSetV1 ToolPayloadRuleSet = 1
	// ToolPayloadRuleSetV2 also accepts structured read-only GitHub tool results.
	ToolPayloadRuleSetV2 ToolPayloadRuleSet = 2
)

// CurrentToolPayloadRuleSet is the rule set used by new approvals.
const CurrentToolPayloadRuleSet = ToolPayloadRuleSetV2

// NormalizeToolPayloadRuleSet maps stored or missing versions to a known set.
func NormalizeToolPayloadRuleSet(version int) ToolPayloadRuleSet {
	if version == int(ToolPayloadRuleSetV2) {
		return ToolPayloadRuleSetV2
	}
	return ToolPayloadRuleSetV1
}

type PayloadReduction struct {
	Metadata     []byte
	RemovedBytes int64
	Reason       string
}

// StoredToolPayload describes compressed output already externalized from the
// message metadata into task_message_payloads.
type StoredToolPayload struct {
	CompressedBytes int64
}

// StoredPayload describes a message's stored output, or returns nil when the
// message has no payload digest.
func StoredPayload(digest string, compressedBytes int64) *StoredToolPayload {
	if digest == "" {
		return nil
	}
	return &StoredToolPayload{CompressedBytes: compressedBytes}
}

type rawPayloadObject = map[string]json.RawMessage

// ToolPayloadRemoved reports a persisted removal tombstone, including future versions.
func ToolPayloadRemoved(metadata map[string]any) bool {
	_, removed := metadata[payloadRetentionKey]
	return removed
}

func ReduceToolPayload(
	messageType string, metadata []byte, removedAt time.Time, ruleSet ToolPayloadRuleSet,
) (PayloadReduction, error) {
	return reduceToolPayload(messageType, metadata, removedAt, ruleSet, nil)
}

// ReduceToolPayloadWithStoredPayload also marks a message whose command output
// already lives in task_message_payloads as removable, using the stored
// compressed size for the estimate.
func ReduceToolPayloadWithStoredPayload(
	messageType string, metadata []byte, removedAt time.Time, ruleSet ToolPayloadRuleSet,
	stored *StoredToolPayload,
) (PayloadReduction, error) {
	return reduceToolPayload(messageType, metadata, removedAt, ruleSet, stored)
}

func reduceToolPayload(
	messageType string, metadata []byte, removedAt time.Time, ruleSet ToolPayloadRuleSet,
	stored *StoredToolPayload,
) (PayloadReduction, error) {
	result := PayloadReduction{Metadata: metadata}
	ruleSet = NormalizeToolPayloadRuleSet(int(ruleSet))
	if len(metadata) > ToolPayloadMaxBytes {
		result.Reason = "oversize"
		return result, nil
	}
	root, ok := payloadObject(metadata)
	if !ok {
		result.Reason = payloadMalformed
		return result, nil
	}
	if marker, exists := root[payloadRetentionKey]; exists {
		return finishExistingRemoval(root, marker, messageType, metadata, ruleSet)
	}
	return reduceToolPayloadBody(root, metadata, messageType, removedAt, ruleSet, stored)
}

func finishExistingRemoval(
	root rawPayloadObject, marker json.RawMessage, messageType string,
	metadata []byte, ruleSet ToolPayloadRuleSet,
) (PayloadReduction, error) {
	repaired, changed, err := repairPartialRemoval(root, marker, messageType, metadata, ruleSet)
	if err != nil {
		return PayloadReduction{Metadata: metadata}, err
	}
	if changed {
		return repaired, nil
	}
	return PayloadReduction{Metadata: metadata, Reason: "already_removed"}, nil
}

func reduceToolPayloadBody(
	root rawPayloadObject, metadata []byte, messageType string, removedAt time.Time,
	ruleSet ToolPayloadRuleSet, stored *StoredToolPayload,
) (PayloadReduction, error) {
	result := PayloadReduction{Metadata: metadata}
	kind, norm, body, reason := extractPayloadBody(root, messageType)
	if reason != "" {
		result.Reason = reason
		return result, nil
	}
	githubRead := false
	if kind == payloadKindGeneric {
		var reducible bool
		reducible, githubRead = reducibleGeneric(body, root["result"], ruleSet)
		if !reducible {
			result.Reason = "unsupported"
			return result, nil
		}
	}
	paths, ok, err := removePayloadFields(kind, body, githubRead)
	if err != nil {
		return result, err
	}
	if !ok {
		result.Reason = payloadMalformed
		return result, nil
	}
	if _, exists := root["result"]; exists {
		delete(root, "result")
		paths = append(paths, "result")
	}
	storedBytes, storedOutput := incrementalShellPayloadBytes(root, body, kind)
	if storedOutput {
		delete(root, ShellOutputStorageKey)
		paths = append(paths, ShellOutputStorageKey)
	}
	storedPayloadRef := stored != nil
	if stored != nil {
		if stored.CompressedBytes > 0 {
			storedBytes += stored.CompressedBytes
		}
		storedOutput = true
	}
	if len(paths) == 0 && !storedPayloadRef {
		result.Reason = "no_payload"
		return result, nil
	}
	if err := updateReducedPayload(root, norm, body, kind); err != nil {
		return result, err
	}
	return encodePayloadRemoval(root, paths, metadata, removedAt, storedBytes, storedOutput, githubRead, storedPayloadRef)
}

func repairPartialRemoval(
	root rawPayloadObject, markerRaw json.RawMessage, messageType string, metadata []byte, ruleSet ToolPayloadRuleSet,
) (PayloadReduction, bool, error) {
	marker, ok := parseRetentionMarker(markerRaw)
	if !ok {
		return PayloadReduction{}, false, nil
	}
	kind, norm, body, githubRead, ok := retainedPayloadBody(root, messageType, ruleSet)
	if !ok {
		return PayloadReduction{}, false, nil
	}
	paths, ok, err := removePayloadFields(kind, body, githubRead)
	if err != nil || !ok || len(paths) == 0 {
		return PayloadReduction{}, false, err
	}
	if err := updateReducedPayload(root, norm, body, kind); err != nil {
		return PayloadReduction{}, false, err
	}
	if err := appendRemovedFields(marker, paths); err != nil {
		return PayloadReduction{}, false, err
	}
	encodedMarker, err := json.Marshal(marker)
	if err != nil {
		return PayloadReduction{}, false, err
	}
	root[payloadRetentionKey] = encodedMarker
	encoded, err := json.Marshal(root)
	if err != nil {
		return PayloadReduction{}, false, err
	}
	if !preservesToolPayloadAccountingEvidence(metadata, encoded, githubRead) {
		return PayloadReduction{Metadata: metadata, Reason: PayloadReasonProtectedUsage}, true, nil
	}
	return PayloadReduction{
		Metadata:     encoded,
		RemovedBytes: max(0, int64(len(metadata)-len(encoded))),
	}, true, nil
}

func parseRetentionMarker(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var marker map[string]json.RawMessage
	if err := json.Unmarshal(raw, &marker); err != nil || marker == nil {
		return nil, false
	}
	var version int
	if err := json.Unmarshal(marker["version"], &version); err != nil || version != 1 {
		return nil, false
	}
	return marker, true
}

func extractPayloadBody(
	root rawPayloadObject, messageType string,
) (string, rawPayloadObject, rawPayloadObject, string) {
	norm, ok := payloadObject(root["normalized"])
	if !ok {
		return "", nil, nil, payloadMalformed
	}
	var kind string
	_ = json.Unmarshal(norm["kind"], &kind)
	if !supportedPayload(kind, messageType, norm) {
		return "", nil, nil, "unsupported"
	}
	body, ok := payloadObject(norm[kind])
	if !ok {
		return "", nil, nil, payloadMalformed
	}
	return kind, norm, body, ""
}

func retainedPayloadBody(
	root rawPayloadObject, messageType string, ruleSet ToolPayloadRuleSet,
) (string, rawPayloadObject, rawPayloadObject, bool, bool) {
	kind, norm, body, reason := extractPayloadBody(root, messageType)
	if reason != "" {
		return "", nil, nil, false, false
	}
	githubRead := false
	if kind == payloadKindGeneric {
		var reducible bool
		reducible, githubRead = reducibleGeneric(body, root["result"], ruleSet)
		if !reducible {
			return "", nil, nil, false, false
		}
	}
	return kind, norm, body, githubRead, true
}

func appendRemovedFields(marker map[string]json.RawMessage, paths []string) error {
	var removedFields []string
	if raw, exists := marker["removed_fields"]; exists {
		_ = json.Unmarshal(raw, &removedFields)
	}
	seen := make(map[string]bool, len(removedFields))
	for _, path := range removedFields {
		seen[path] = true
	}
	for _, path := range paths {
		if !seen[path] {
			removedFields = append(removedFields, path)
			seen[path] = true
		}
	}
	encodedFields, err := json.Marshal(removedFields)
	if err != nil {
		return err
	}
	marker["removed_fields"] = encodedFields
	return nil
}

func supportedPayload(kind, messageType string, norm rawPayloadObject) bool {
	expected := map[string]string{"shell_exec": "tool_execute", "read_file": "tool_read", "modify_file": "tool_edit", "code_search": "tool_search", payloadKindGeneric: "tool_call", "http_request": "tool_call"}
	return expected[kind] != "" && expected[kind] == messageType && !protectedPayload(norm)
}

func updateReducedPayload(root, norm, body rawPayloadObject, kind string) error {
	encodedBody, err := json.Marshal(body)
	if err != nil {
		return err
	}
	norm[kind] = encodedBody
	encodedNorm, err := json.Marshal(norm)
	if err != nil {
		return err
	}
	root["normalized"] = encodedNorm
	return nil
}

func encodePayloadRemoval(
	root rawPayloadObject, paths []string, metadata []byte, removedAt time.Time,
	storedBytes int64, storedOutput, githubRead, storedPayloadRef bool,
) (PayloadReduction, error) {
	removalBytes := func(encoded []byte) int64 {
		if storedPayloadRef {
			return max(0, storedBytes)
		}
		metadataDelta := int64(len(metadata) - len(encoded))
		return max(0, metadataDelta+storedBytes)
	}
	marker := map[string]any{"version": 1, "removed_at": removedAt.UTC().Format(time.RFC3339Nano), "removed_fields": paths}
	// Fixed-width numeric notation keeps the receipt size independent of the
	// byte count's decimal width, including power-of-ten boundaries.
	marker["removed_bytes"] = json.Number(strconv.FormatFloat(0, 'e', 8, 64))
	markerJSON, err := json.Marshal(marker)
	if err != nil {
		return PayloadReduction{Metadata: metadata}, err
	}
	root[payloadRetentionKey] = markerJSON
	encoded, err := json.Marshal(root)
	if err != nil {
		return PayloadReduction{Metadata: metadata}, err
	}
	delta := removalBytes(encoded)
	if delta <= 0 && !storedOutput {
		return PayloadReduction{Metadata: metadata, Reason: "no_payload"}, nil
	}
	marker["removed_bytes"] = json.Number(strconv.FormatFloat(float64(delta), 'e', 8, 64))
	markerJSON, err = json.Marshal(marker)
	if err != nil {
		return PayloadReduction{Metadata: metadata}, err
	}
	root[payloadRetentionKey] = markerJSON
	encoded, err = json.Marshal(root)
	if err != nil {
		return PayloadReduction{Metadata: metadata}, err
	}
	delta = removalBytes(encoded)
	if delta <= 0 && !storedOutput {
		return PayloadReduction{Metadata: metadata, Reason: "no_payload"}, nil
	}
	if !preservesToolPayloadAccountingEvidence(metadata, encoded, githubRead) {
		return PayloadReduction{Metadata: metadata, Reason: PayloadReasonProtectedUsage}, nil
	}
	return PayloadReduction{Metadata: encoded, RemovedBytes: max(0, delta)}, nil
}

func payloadObject(raw []byte) (rawPayloadObject, bool) {
	var obj rawPayloadObject
	err := json.Unmarshal(raw, &obj)
	return obj, err == nil && obj != nil
}
func protectedPayload(norm rawPayloadObject) bool {
	for _, key := range []string{"background_work", "monitor", "create_task", "subagent_task", "show_plan", "manage_todos"} {
		if _, ok := norm[key]; ok {
			return true
		}
	}
	return false
}
func reducibleGeneric(
	body rawPayloadObject, result json.RawMessage, ruleSet ToolPayloadRuleSet,
) (bool, bool) {
	var name string
	if json.Unmarshal(body["name"], &name) != nil || name == "" {
		return false, false
	}
	// MCP control tools and provider plan/task tools have durable result contracts.
	lower := strings.ToLower(name)
	for _, word := range []string{"kandev", "plan", "todo", "task", "agent", "attachment", "resource", "canvas", "question", "permission"} {
		if strings.Contains(lower, word) {
			return false, false
		}
	}
	githubRead := isGitHubReadTool(name, ruleSet)
	if !payloadResultAllowed(body["output"], githubRead) || !payloadResultAllowed(result, githubRead) {
		return false, false
	}
	return true, githubRead
}

func isGitHubReadTool(name string, ruleSet ToolPayloadRuleSet) bool {
	if ruleSet != ToolPayloadRuleSetV2 || !strings.HasPrefix(name, gitHubToolPrefix) {
		return false
	}
	return gitHubReadAction(strings.TrimPrefix(name, gitHubToolPrefix))
}

func gitHubReadAction(action string) bool {
	if !isToolActionIdentifier(action) {
		return false
	}
	for _, prefix := range []string{"get_", "list_", "search_"} {
		if strings.HasPrefix(action, prefix) {
			return true
		}
	}
	return action == "fetch" || strings.HasPrefix(action, "fetch_")
}

func isToolActionIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

func payloadResultAllowed(raw json.RawMessage, structured bool) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return true
	}
	var value string
	if json.Unmarshal(raw, &value) == nil {
		if structured {
			return true
		}
		// Providers can wrap structured MCP envelopes in result text.
		var decoded any
		if json.Unmarshal([]byte(value), &decoded) == nil {
			switch decoded.(type) {
			case map[string]any, []any:
				return false
			}
		}
		return true
	}
	if !structured {
		return false
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil {
		return false
	}
	switch decoded.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}
func removePayloadFields(kind string, body rawPayloadObject, githubRead bool) ([]string, bool, error) {
	prefix := "normalized." + kind + "."
	switch kind {
	case payloadKindGeneric:
		if githubRead {
			return removeStructuredGenericPayload(body, prefix)
		}
		paths, ok := removePayloadKeys(body, prefix, "input", "output")
		return paths, ok, nil
	case "http_request":
		paths, ok := removePayloadKeys(body, prefix, "response")
		return paths, ok, nil
	case "modify_file":
		return removeMutationPayloads(body, prefix)
	default:
		return removeOutputPayloads(kind, body, prefix)
	}
}

func removeStructuredGenericPayload(body rawPayloadObject, prefix string) ([]string, bool, error) {
	var paths []string
	if _, exists := body["input"]; exists {
		delete(body, "input")
		paths = append(paths, prefix+"input")
	}
	raw, exists := body["output"]
	if !exists {
		return paths, true, nil
	}
	if !payloadResultAllowed(raw, true) {
		return nil, false, nil
	}
	delete(body, "output")
	paths = append(paths, prefix+"output")
	return paths, true, nil
}

func removePayloadKeys(obj rawPayloadObject, prefix string, keys ...string) ([]string, bool) {
	var paths []string
	for _, key := range keys {
		raw, exists := obj[key]
		if !exists {
			continue
		}
		if key != "input" {
			var target any = new(string)
			if key == "files" {
				target = new([]string)
			}
			if json.Unmarshal(raw, target) != nil {
				return nil, false
			}
		}
		delete(obj, key)
		paths = append(paths, prefix+key)
	}
	return paths, true
}

func removeMutationPayloads(body rawPayloadObject, prefix string) ([]string, bool, error) {
	raw, exists := body["mutations"]
	if !exists {
		return nil, true, nil
	}
	var mutations []rawPayloadObject
	if json.Unmarshal(raw, &mutations) != nil {
		return nil, false, nil
	}
	var paths []string
	for _, mutation := range mutations {
		if mutation == nil {
			return nil, false, nil
		}
		removed, ok := removePayloadKeys(mutation, prefix+"mutations.*.", "content", "old_content", "new_content", "diff")
		if !ok {
			return nil, false, nil
		}
		paths = append(paths, removed...)
		countPaths, ok := removeMutationTotals(mutation, prefix+"mutations.*.")
		if !ok {
			return nil, false, nil
		}
		paths = append(paths, countPaths...)
	}
	encoded, err := json.Marshal(mutations)
	if err != nil {
		return nil, false, err
	}
	body["mutations"] = encoded
	return paths, true, nil
}

func removeMutationTotals(mutation rawPayloadObject, prefix string) ([]string, bool) {
	var paths []string
	for _, key := range []string{"line_count", "additions", "deletions"} {
		raw, exists := mutation[key]
		if !exists {
			continue
		}
		var number float64
		if json.Unmarshal(raw, &number) != nil {
			return nil, false
		}
		delete(mutation, key)
		paths = append(paths, prefix+key)
	}
	return paths, true
}

func removeOutputPayloads(kind string, body rawPayloadObject, prefix string) ([]string, bool, error) {
	raw, exists := body["output"]
	if !exists || string(raw) == "null" {
		return nil, true, nil
	}
	output, ok := payloadObject(raw)
	if !ok {
		return nil, false, nil
	}
	fields := map[string][]string{"shell_exec": {"stdout", "stderr"}, "read_file": {"content"}, "code_search": {"files"}}
	paths, ok := removePayloadKeys(output, prefix+"output.", fields[kind]...)
	if !ok {
		return nil, false, nil
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		return nil, false, err
	}
	body["output"] = encoded
	return paths, true, nil
}

func incrementalShellPayloadBytes(root, body rawPayloadObject, kind string) (int64, bool) {
	if kind != "shell_exec" {
		return 0, false
	}
	var version int
	if json.Unmarshal(root[ShellOutputStorageKey], &version) != nil || version != 1 {
		return 0, false
	}
	output, ok := payloadObject(body["output"])
	if !ok {
		return 0, false
	}
	var stdout, stderr int64
	if json.Unmarshal(output["stdout_bytes"], &stdout) != nil || json.Unmarshal(output["stderr_bytes"], &stderr) != nil {
		return 0, false
	}
	if stdout < 0 || stderr < 0 || stdout > 256*1024 || stderr > 256*1024 {
		return 0, false
	}
	return stdout + stderr, true
}
