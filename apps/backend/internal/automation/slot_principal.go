package automation

import "context"

// VerifyExecutionPrincipal checks the exact automation run bound to an
// execution against its task and launch account without resolving credential
// values or recording use. A credential-bearing run requires its fixed creator
// and currently authorized grant; a run without credential choices carries no
// additional secret authority. Missing, mismatched or changed authority is
// unknown.
func (s *Service) VerifyExecutionPrincipal(ctx context.Context, taskID, runID, userID string) error {
	run, err := s.executionPrincipalRun(ctx, taskID, runID, userID)
	if err != nil {
		return err
	}
	choices, err := decodeRunCredentialChoiceSnapshot(run.AutomationID, run.CredentialChoicesSnapshot)
	if err != nil {
		return ErrCredentialChoiceUnavailable
	}
	if len(choices) == 0 {
		return verifyUnprotectedExecutionPrincipal(run, userID)
	}
	if err := verifyProtectedExecutionPrincipalCreator(run, userID); err != nil {
		return err
	}
	return s.verifyExecutionPrincipalGrant(ctx, run)
}

func (s *Service) executionPrincipalRun(
	ctx context.Context,
	taskID, runID, userID string,
) (*AutomationRun, error) {
	if taskID == "" || runID == "" || userID == "" {
		return nil, ErrCredentialChoiceUnavailable
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run == nil || run.TaskID != taskID {
		return nil, ErrCredentialChoiceUnavailable
	}
	return run, nil
}

func verifyUnprotectedExecutionPrincipal(run *AutomationRun, userID string) error {
	if run.ProtectedCreatorUserID != "" && run.ProtectedCreatorUserID != userID {
		return ErrCredentialChoiceUnavailable
	}
	return nil
}

func verifyProtectedExecutionPrincipalCreator(run *AutomationRun, userID string) error {
	if run.ProtectedCreatorUserID == "" || run.ProtectedCreatorUserID != userID {
		return ErrCredentialChoiceUnavailable
	}
	return nil
}

func (s *Service) verifyExecutionPrincipalGrant(ctx context.Context, run *AutomationRun) error {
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
