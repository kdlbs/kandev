package automation

import "context"

// VerifyExecutionPrincipalForTask checks the trusted automation run bound to
// taskID for an explicit launch account without resolving credential values or
// recording use. A credential-bearing run requires its fixed creator and
// currently authorized grant; a run without credential choices carries no
// additional secret authority.
func (s *Service) VerifyExecutionPrincipalForTask(ctx context.Context, taskID, userID string) error {
	if taskID == "" || userID == "" {
		return ErrCredentialChoiceUnavailable
	}
	run, err := s.store.RunForTaskID(ctx, taskID)
	if err != nil {
		return err
	}
	if run == nil {
		return ErrCredentialChoiceUnavailable
	}
	if run.CredentialChoicesSnapshot == "" {
		if run.ProtectedCreatorUserID != "" && run.ProtectedCreatorUserID != userID {
			return ErrCredentialChoiceUnavailable
		}
		return nil
	}
	if run.ProtectedCreatorUserID == "" || run.ProtectedCreatorUserID != userID {
		return ErrCredentialChoiceUnavailable
	}
	a, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil {
		return err
	}
	if a == nil || a.CreatedByUserID != run.ProtectedCreatorUserID {
		return ErrCredentialChoiceUnavailable
	}
	usable, err := s.protectedRunChoicesRemainAuthorized(ctx, a, run)
	if err != nil {
		return err
	}
	if !usable {
		return ErrCredentialChoiceUnavailable
	}
	return nil
}
