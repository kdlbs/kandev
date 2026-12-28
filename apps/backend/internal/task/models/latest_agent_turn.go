package models

// LatestAgentTurn returns the last turn that is not lifecycle-only, or nil.
// Turns must be ordered from oldest to newest.
func LatestAgentTurn(turns []*Turn) *Turn {
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i] != nil && !isLifecycleOnlyFlag(turns[i].Metadata[TurnMetaKeyLifecycleOnly]) {
			return turns[i]
		}
	}
	return nil
}

// isLifecycleOnlyFlag accepts the same stored values as the repository's
// lifecycle-only predicate.
func isLifecycleOnlyFlag(value interface{}) bool {
	switch flag := value.(type) {
	case bool:
		return flag
	case string:
		return flag == "true" || flag == "1"
	case float64:
		return flag == 1
	case int:
		return flag == 1
	default:
		return false
	}
}
