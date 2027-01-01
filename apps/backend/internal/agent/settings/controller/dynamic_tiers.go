package controller

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
)

// jsonNull is the raw JSON encoding of an explicit null field.
const jsonNull = "null"

type storedTierRow struct {
	raw  map[string]json.RawMessage
	head int
	tier json.RawMessage
}

func tierObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == jsonNull {
		return nil, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, fmt.Errorf("%w: selection must be a JSON object", ErrDynamicProfileRule)
	}
	return object, nil
}

func joinedTier(object map[string]json.RawMessage) bool {
	var joined bool
	_ = json.Unmarshal(object["join_previous"], &joined)
	return joined
}

func storedTierRows(routes []models.DynamicAgentRoute) (map[string][]storedTierRow, error) {
	rows := make(map[string][]storedTierRow, len(routes))
	head := 0
	var tier json.RawMessage
	for _, route := range routes {
		policy, err := decodeDynamicPolicyDocument(route.RulesJSON, route.Position)
		if err != nil {
			return nil, err
		}
		object, err := tierObject(policy.Selection)
		if err != nil {
			return nil, err
		}
		if object == nil || !joinedTier(object) {
			head, tier = route.Position+1, object["tier"]
		}
		rows[route.ExecutionProfileID] = append(rows[route.ExecutionProfileID], storedTierRow{raw: object, head: head, tier: tier})
	}
	return rows, nil
}

// mergeTierObjects merges only explicitly supplied fields. Unknown model and
// usage metadata remains data; editing adjacency does not reset it.
func mergeTierObjects(base, patch map[string]json.RawMessage) map[string]json.RawMessage {
	merged := make(map[string]json.RawMessage, len(base)+len(patch))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range patch {
		left, leftErr := tierObject(merged[key])
		right, rightErr := tierObject(value)
		if leftErr == nil && rightErr == nil && left != nil && right != nil {
			merged[key], _ = json.Marshal(mergeTierObjects(left, right))
		} else {
			merged[key] = value
		}
	}
	return merged
}

func sameTierObject(left, right map[string]json.RawMessage) bool {
	l, _ := json.Marshal(left)
	r, _ := json.Marshal(right)
	var lv, rv any
	_ = json.Unmarshal(l, &lv)
	_ = json.Unmarshal(r, &rv)
	return reflect.DeepEqual(lv, rv)
}

// prepareTierSelections reconciles edited tier metadata against the stored
// compatibility document. Saved tier rules on dormant or unreviewed profiles
// stay opaque and must be explicitly activated before their selection changes;
// legacy profiles without tier metadata may add tiers normally.
func (c *Controller) prepareTierSelections(
	routes []models.DynamicAgentRoute,
	storedActivation string,
	request *dto.DynamicAgentProfileDTO,
) (string, error) {
	if request == nil {
		return models.NormalizeTiersActivation(storedActivation, false), nil
	}
	stored, err := storedTierRows(routes)
	if err != nil {
		return "", err
	}
	storedHasTiers := storedHasOwnedTierFields(stored)
	storedState := models.NormalizeTiersActivation(storedActivation, storedHasTiers)
	activate := request.ActivateTiers != nil && *request.ActivateTiers
	allowTierEdits := activate || storedState == models.TiersActivationActive || storedState == models.TiersActivationLegacy
	if storedHasTiers && !allowTierEdits {
		if err := validateDormantTierMembership(routes, request); err != nil {
			return "", err
		}
	}
	if err := prepareTierCandidates(request, stored, allowTierEdits); err != nil {
		return "", err
	}
	hasTiers, err := requestHasOwnedTierFields(request.Candidates)
	if err != nil {
		return "", err
	}
	return resolveTierActivation(storedState, activate, hasTiers), nil
}

func storedHasOwnedTierFields(stored map[string][]storedTierRow) bool {
	for _, rows := range stored {
		for _, row := range rows {
			if hasOwnedTierFields(row.raw) {
				return true
			}
		}
	}
	return false
}

func prepareTierCandidates(
	request *dto.DynamicAgentProfileDTO,
	stored map[string][]storedTierRow,
	allowTierEdits bool,
) error {
	previousHead := 0
	for index := range request.Candidates {
		candidate := &request.Candidates[index]
		if err := normalizeDynamicCandidatePolicy(candidate); err != nil {
			return err
		}
		id := strings.TrimSpace(candidate.ExecutionProfileID)
		var row storedTierRow
		if matches := stored[id]; len(matches) > 0 {
			row, stored[id] = matches[0], matches[1:]
		}
		nextHead, err := prepareTierCandidate(candidate, row, allowTierEdits, previousHead)
		if err != nil {
			return err
		}
		previousHead = nextHead
	}
	return nil
}

func prepareTierCandidate(
	candidate *dto.DynamicAgentCandidateDTO,
	row storedTierRow,
	allowTierEdits bool,
	previousHead int,
) (int, error) {
	patch, err := tierObject(candidate.Policies.Selection)
	if err != nil {
		return previousHead, err
	}
	if !allowTierEdits {
		if ownedTierFieldsChanged(row.raw, patch) || (joinedTier(row.raw) && row.head != previousHead) {
			return previousHead, fmt.Errorf("%w: saved tiers require explicit activation before changing selection", ErrDynamicProfileRule)
		}
		candidate.Policies.Selection = mergeOpaqueTierMetadata(row.raw, patch)
		return row.head, nil
	}
	candidate.Policies.Selection = reconcileTierRow(row, patch, previousHead)
	return row.head, nil
}

func requestHasOwnedTierFields(candidates []dto.DynamicAgentCandidateDTO) (bool, error) {
	for _, candidate := range candidates {
		if candidate.Policies == nil {
			continue
		}
		object, err := tierObject(candidate.Policies.Selection)
		if err != nil {
			return false, err
		}
		if hasOwnedTierFields(object) {
			return true, nil
		}
	}
	return false, nil
}

func resolveTierActivation(storedState string, activate, hasTiers bool) string {
	dormantOrUnknown := storedState == models.TiersActivationDormant || storedState == models.TiersActivationUnknown
	if hasTiers {
		if dormantOrUnknown && !activate {
			return storedState
		}
		return models.TiersActivationActive
	}
	if dormantOrUnknown {
		return storedState
	}
	return models.TiersActivationLegacy
}

// validateDormantTierMembership keeps saved tier groups intact until explicit
// activation: rows carrying tier metadata may not be removed, reordered within
// their group, split, joined or have a new candidate inserted inside the group.
// Moving a whole intact group and ordinary field edits remain allowed.
func validateDormantTierMembership(routes []models.DynamicAgentRoute, request *dto.DynamicAgentProfileDTO) error {
	if request == nil {
		return nil
	}
	groups, err := savedTierGroups(routes)
	if err != nil {
		return err
	}
	requestedIndex, requestedIDs := requestedCandidateIndexes(request.Candidates)
	for _, saved := range groups {
		if err := validateDormantTierGroup(saved, requestedIndex, requestedIDs); err != nil {
			return err
		}
	}
	return nil
}

type savedTierGroup struct {
	ids         []string
	hasMetadata bool
}

func savedTierGroups(routes []models.DynamicAgentRoute) ([]savedTierGroup, error) {
	var groups []savedTierGroup
	for _, route := range routes {
		policy, err := decodeDynamicPolicyDocument(route.RulesJSON, route.Position)
		if err != nil {
			return nil, err
		}
		object, err := tierObject(policy.Selection)
		if err != nil {
			return nil, err
		}
		metadata := hasOwnedTierFields(object)
		if object == nil || !joinedTier(object) {
			groups = append(groups, savedTierGroup{ids: []string{strings.TrimSpace(route.ExecutionProfileID)}, hasMetadata: metadata})
			continue
		}
		if len(groups) == 0 {
			return nil, fmt.Errorf("%w: saved tiers require explicit activation before changing selection", ErrDynamicProfileRule)
		}
		groups[len(groups)-1].ids = append(groups[len(groups)-1].ids, strings.TrimSpace(route.ExecutionProfileID))
		groups[len(groups)-1].hasMetadata = groups[len(groups)-1].hasMetadata || metadata
	}
	return groups, nil
}

func requestedCandidateIndexes(candidates []dto.DynamicAgentCandidateDTO) (map[string]int, []string) {
	indexes := make(map[string]int, len(candidates))
	ids := make([]string, len(candidates))
	for i, candidate := range candidates {
		id := strings.TrimSpace(candidate.ExecutionProfileID)
		ids[i] = id
		if _, exists := indexes[id]; !exists {
			indexes[id] = i
		}
	}
	return indexes, ids
}

func validateDormantTierGroup(saved savedTierGroup, requestedIndex map[string]int, requestedIDs []string) error {
	if !saved.hasMetadata || len(saved.ids) == 0 {
		return nil
	}
	positions := make([]int, 0, len(saved.ids))
	for _, id := range saved.ids {
		index, ok := requestedIndex[id]
		if !ok {
			return fmt.Errorf("%w: saved tiers require explicit activation before changing selection", ErrDynamicProfileRule)
		}
		positions = append(positions, index)
	}
	for i := 1; i < len(positions); i++ {
		if positions[i] != positions[i-1]+1 {
			return fmt.Errorf("%w: saved tiers require explicit activation before changing selection", ErrDynamicProfileRule)
		}
	}
	for i := range positions {
		if requestedIDs[positions[i]] != saved.ids[i] {
			return fmt.Errorf("%w: saved tiers require explicit activation before changing selection", ErrDynamicProfileRule)
		}
	}
	return nil
}

func reconcileTierRow(row storedTierRow, patch map[string]json.RawMessage, previousHead int) json.RawMessage {
	if !hasOwnedTierFields(row.raw) && !hasOwnedTierFields(patch) {
		return mergeOpaqueTierMetadata(row.raw, patch)
	}
	if patch == nil {
		joined := row.head != 0 && row.head == previousHead
		return mergeTierRow(row, patch, &joined)
	}
	return mergeTierRow(row, patch, nil)
}

func mergeTierRow(row storedTierRow, patch map[string]json.RawMessage, joinOverride *bool) json.RawMessage {
	merged := mergeTierObjects(row.raw, patch)
	if len(merged) == 0 {
		return nil
	}
	if joinOverride != nil {
		merged["join_previous"], _ = json.Marshal(*joinOverride)
	}
	_, explicit := patch["tier"]
	if !explicit || joinOverride != nil {
		if joinedTier(merged) {
			delete(merged, "tier")
		} else {
			merged["tier"] = row.tier
			if len(merged["tier"]) == 0 {
				merged["tier"] = json.RawMessage(`{"mode":"order","on_failure":"same_tier_next"}`)
			}
		}
	}
	encoded, _ := json.Marshal(merged)
	return encoded
}

func validateTierSelection(raw json.RawMessage, position int) error {
	object, err := tierObject(raw)
	if err != nil || object == nil {
		return err
	}
	if value, present := object["join_previous"]; present {
		var joined bool
		if err := json.Unmarshal(value, &joined); err != nil {
			return fmt.Errorf("%w: join_previous must be boolean", ErrDynamicProfileRule)
		}
	}
	if joinedTier(object) && position == 0 {
		return fmt.Errorf("%w: first candidate cannot join", ErrDynamicProfileRule)
	}
	if joinedTier(object) && len(object["tier"]) > 0 && string(object["tier"]) != jsonNull {
		return fmt.Errorf("%w: only tier heads own a tier policy", ErrDynamicProfileRule)
	}
	return validateTierPolicy(object["tier"])
}

// validateTierPolicy rejects a tier mode or failure direction the routing
// engine cannot execute, so a saved profile cannot fail at selection time.
func validateTierPolicy(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == jsonNull {
		return nil
	}
	var tier struct {
		Mode      *string `json:"mode"`
		OnFailure *string `json:"on_failure"`
	}
	if err := json.Unmarshal(raw, &tier); err != nil {
		return fmt.Errorf("%w: tier must be a JSON object", ErrDynamicProfileRule)
	}
	if tier.Mode != nil {
		switch *tier.Mode {
		case "", "order", "round_robin", "pace":
		default:
			return fmt.Errorf("%w: unsupported tier mode %q", ErrDynamicProfileRule, *tier.Mode)
		}
	}
	if tier.OnFailure != nil {
		switch *tier.OnFailure {
		case "", "same_tier_next", "next_tier":
		default:
			return fmt.Errorf("%w: unsupported tier failure direction %q", ErrDynamicProfileRule, *tier.OnFailure)
		}
	}
	return nil
}

// The tier toggle owns adjacency and tier policy only. Other selection owners
// can continue editing their opaque model/usage data while this feature is off.
func hasOwnedTierFields(object map[string]json.RawMessage) bool {
	_, joined := object["join_previous"]
	_, tier := object["tier"]
	return joined || tier
}

func ownedTierFields(object map[string]json.RawMessage) map[string]json.RawMessage {
	owned := map[string]json.RawMessage{}
	for _, key := range []string{"join_previous", "tier"} {
		if value, present := object[key]; present {
			owned[key] = value
		}
	}
	return owned
}

func ownedTierFieldsChanged(base, patch map[string]json.RawMessage) bool {
	before := ownedTierFields(base)
	return !sameTierObject(before, mergeTierObjects(before, ownedTierFields(patch)))
}

func mergeOpaqueTierMetadata(base, patch map[string]json.RawMessage) json.RawMessage {
	merged := mergeTierObjects(base, patch)
	if len(merged) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(merged)
	return encoded
}
