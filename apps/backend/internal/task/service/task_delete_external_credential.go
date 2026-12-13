package service

import (
	"context"
	"errors"
	"strings"
)

// ErrTaskDeleteConfirmationCredential indicates that an external preview has
// no credential identity to bind.
var ErrTaskDeleteConfirmationCredential = errors.New("task delete preview requires an external credential")

// ErrTaskDeleteExternalAdmissionRequired identifies an external delete that
// omitted per-target grant admission.
var ErrTaskDeleteExternalAdmissionRequired = errors.New("external task delete requires target admission")

// TaskDeleteTargetAuthorizer applies external reach and grant checks to every
// task that participates in a delete preview or commit.
type TaskDeleteTargetAuthorizer func(context.Context, string) error

// TaskDeletePreflightForExternalCredential binds the native task delete
// confirmation to the credential that requested it.
func (s *Service) TaskDeletePreflightForExternalCredential(
	ctx context.Context,
	taskIDs []string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
) (TaskDeletePreflightResult, error) {
	credentialID = strings.TrimSpace(credentialID)
	if credentialID == "" {
		return TaskDeletePreflightResult{}, ErrTaskDeleteConfirmationCredential
	}
	if authorizeTarget == nil {
		return TaskDeletePreflightResult{}, ErrTaskDeleteExternalAdmissionRequired
	}
	return s.taskDeletePreflightWithCredential(ctx, taskIDs, cascade, options, credentialID, authorizeTarget)
}

// WithTaskDeleteConfirmationForExternalCredential consumes a native task
// delete confirmation only for the credential that requested its preview.
func (s *Service) WithTaskDeleteConfirmationForExternalCredential(
	ctx context.Context,
	confirmationID string,
	rootID string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
	deleteFn func() error,
) error {
	credentialID = strings.TrimSpace(credentialID)
	if credentialID == "" {
		return ErrTaskDeleteConfirmationCredential
	}
	if authorizeTarget == nil {
		return ErrTaskDeleteExternalAdmissionRequired
	}
	return s.withTaskDeleteConfirmationOptions(ctx, confirmationID, rootID, cascade, options, credentialID, authorizeTarget, deleteFn)
}
