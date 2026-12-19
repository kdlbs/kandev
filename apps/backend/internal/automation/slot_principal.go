package automation

import "context"

// VerifyExecutionPrincipal checks the exact automation run bound to an
// execution against its task and launch account without resolving credential
// values or recording use. A credential-bearing run requires its fixed creator
// and currently authorized grant; a run without credential choices carries no
// additional secret authority. Missing, mismatched or changed authority is
// unknown.
func (s *Service) VerifyExecutionPrincipal(ctx context.Context, taskID, runID, userID string) error {
	if taskID == "" || runID == "" || userID == "" {
		return ErrCredentialChoiceUnavailable
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run == nil || run.TaskID != taskID {
		return ErrCredentialChoiceUnavailable
	}
	choices, err := decodeRunCredentialChoiceSnapshot(run.AutomationID, run.CredentialChoicesSnapshot)
	if err != nil {
		return ErrCredentialChoiceUnavailable
	}
	if len(choices) == 0 {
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
