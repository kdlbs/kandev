package acp

import (
	"maps"
	"time"
)

// Air v1 reports goals without any optional client capabilities. The declaration
// belongs to the initialize result, separate from the agent capabilities.
func (d acpDialect) supportsAirGoals(name string, meta map[string]any) bool {
	if d.goalBridge == "" || name != d.goalBridge {
		return false
	}
	_, air := airMetadata(meta)
	goal, _ := nestedMap(air, "goal")
	if goal["version"] != float64(1) || goal["controlMethod"] != "_session/goal" {
		return false
	}
	actions, ok := goal["actions"].([]any)
	if !ok {
		return false
	}
	for _, v := range actions {
		if _, ok := v.(string); !ok {
			return false
		}
	}
	return true
}

func airMetadata(meta map[string]any) (jb, air map[string]any) {
	jb, _ = nestedMap(meta, "jetbrains")
	air, _ = nestedMap(jb, "air")
	if air["version"] != float64(1) {
		return nil, nil
	}
	return jb, air
}

// sessionInfoMeta consumes the negotiated key once. A missing key preserves
// the legacy flat metadata, while an explicit null overrides a flat snapshot.
func (a *Adapter) sessionInfoMeta(meta map[string]any) map[string]any {
	jb, air := airMetadata(meta)
	raw, exists := air["goal"]
	if !exists {
		return meta
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.airGoals {
		return meta
	}

	out := maps.Clone(meta)
	jb, air = maps.Clone(jb), maps.Clone(air)
	delete(air, "goal")
	jb["air"] = air
	out["jetbrains"] = jb
	out["goal"] = a.normalizedAirGoal(raw)
	return out
}

// normalizedAirGoal runs under a.mu in notification order. Claude emits both
// optimistic and enriched snapshots without an update time. Give them one
// monotonic ordering domain, including rollbacks after a rejected command.
func (a *Adapter) normalizedAirGoal(raw any) any {
	goal, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	_, hasCreated := goal["createdAt"]
	_, hasUpdated := goal["updatedAt"]
	if hasCreated && hasUpdated {
		return goal
	}
	if hasUpdated || (a.dialect.goalBridge != verifiedClaudeSuggestionBridgeName && a.dialect.goalBridge != mockAgentID) {
		return nil
	}
	if created, ok := goal["createdAt"].(float64); hasCreated && (!ok || created < 0) {
		return nil
	}
	a.lastGoalObservation = max(time.Now().UnixMilli(), a.lastGoalObservation+1)
	stamp := float64(a.lastGoalObservation)
	return map[string]any{
		"objective": goal["objective"], "status": goal["status"],
		"createdAt": stamp, "updatedAt": stamp,
		"controlMethod": goal["controlMethod"],
	}
}
