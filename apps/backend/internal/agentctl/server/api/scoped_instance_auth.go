package api

import "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/instanceauth"

// scopedInstanceCredentialSource shares the control credential's rotation and
// invalidation generation while accepting only the instance-bound derivation.
type scopedInstanceCredentialSource struct {
	*credentialState
	instanceID string
}

func (s scopedInstanceCredentialSource) AcceptsFull(token string) bool {
	accepted, _ := s.AcceptsFullWithInvalidation(token)
	return accepted
}

func (s scopedInstanceCredentialSource) AcceptsFullWithInvalidation(token string) (bool, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.latest == "" || !tokenEqual(token, instanceauth.Derive(s.latest, s.instanceID)) {
		return false, nil
	}
	return true, s.invalidated
}
