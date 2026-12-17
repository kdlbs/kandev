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
func (a *Adapter) sessionInfoMeta(sessionID string, meta map[string]any) map[string]any {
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
	if a.dialect.goalBridge != verifiedClaudeSuggestionBridgeName && a.dialect.goalBridge != mockAgentID {
		out["goal"] = raw
		return out
	}
	if a.goalOrder.sessionID != sessionID {
		a.goalOrder = airGoalOrder{sessionID: sessionID}
	}
	if goal, accept := a.goalOrder.normalize(raw); accept {
		out["goal"] = goal
	} else {
		delete(out, "goal")
	}
	return out
}

// airGoalOrder is scoped to the attached Claude stream under a.mu. Once a
// sparse snapshot arrives, both timestamps are local ordering keys. Provider
// timestamps still identify replays, including after an explicit clear.
type airGoalOrder struct {
	sessionID string
	observed  float64
	lastFull  *airGoalTime
}

type airGoalTime struct {
	created, updated, observed float64
}

func (o *airGoalOrder) next() float64 {
	o.observed = max(float64(time.Now().UnixMilli()), o.observed+1)
	return o.observed
}

// normalize returns false for a stale snapshot. A malformed replacement
// explicitly clears the goal, as does a null from the bridge.
func (o *airGoalOrder) normalize(raw any) (any, bool) {
	goal, ok := raw.(map[string]any)
	if !ok {
		return nil, true
	}
	created, valid := goal["createdAt"].(float64)
	if _, present := goal["createdAt"]; present && (!valid || created < 0) {
		return nil, true
	}
	if value, present := goal["updatedAt"]; present {
		updated, ok := value.(float64)
		if !valid || !ok || updated < 0 {
			return nil, true
		}
		return o.full(goal, created, updated)
	}
	if o.observed == 0 && o.lastFull != nil {
		o.observed = o.lastFull.created
	}
	stamp := o.next()
	return map[string]any{
		"objective": goal["objective"], "status": goal["status"],
		"createdAt": stamp, "updatedAt": stamp,
		"controlMethod": goal["controlMethod"],
	}, true
}

func (o *airGoalOrder) full(goal map[string]any, created, updated float64) (any, bool) {
	last := o.lastFull
	if last != nil && (created < last.created || (created == last.created && updated < last.updated)) {
		return nil, false
	}
	if last == nil || created != last.created || updated != last.updated {
		last = &airGoalTime{created: created, updated: updated}
		if o.observed != 0 {
			last.observed = o.next()
		}
		o.lastFull = last
	}
	if last.observed == 0 {
		return goal, true
	}
	out := maps.Clone(goal)
	out["createdAt"], out["updatedAt"] = last.observed, last.observed
	return out, true
}
