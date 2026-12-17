package models

// DeferredEntryClaim is what a deferred-start claim removed from a task, kept
// so a failed launch can put it back.
type DeferredEntryClaim struct {
	// LaunchKeys are the deferred_launch launch-intent keys; ceiling keys stay.
	LaunchKeys map[string]interface{}
	// Marker is the workflow move marker the claim removed, or nil.
	Marker interface{}
	// TransitionID is the task's latest step transition at the claim.
	TransitionID int64
}
