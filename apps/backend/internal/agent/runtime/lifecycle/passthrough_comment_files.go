package lifecycle

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/google/uuid"
	shared "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func (m *Manager) preparePassthroughStartupPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []MessageAttachment,
) (string, error) {
	files := convertAttachments(attachments)
	if len(files) == 0 {
		return prompt, nil
	}
	if v1.HasCommentAttachments(files) {
		if err := v1.ValidateCommentAttachments(prompt, files); err != nil {
			return "", err
		}
	}
	if isSSHPassthrough(execution) {
		return m.prepareRemotePassthroughStartupPrompt(ctx, execution, prompt, files)
	}
	if m.sessionManager == nil || m.sessionManager.attachmentReader == nil {
		for _, file := range files {
			if file.AttachmentID != "" && file.Data == "" {
				return "", errors.New("attachment storage is unavailable")
			}
		}
	}
	materializer := shared.NewAttachmentManager(execution.WorkspacePath, m.logger.Zap())
	materializer.SetSessionID(execution.SessionID)
	created := make([]string, 0, len(files))
	rollback := func() {
		for _, path := range created {
			_ = os.Remove(path)
		}
	}
	saved := make([]shared.SavedAttachment, 0, len(files))
	for i := range files {
		attachment, err := m.materializeLocalPassthroughStartupAttachment(ctx, execution, materializer, &files[i])
		if attachment.AbsPath != "" {
			created = append(created, attachment.AbsPath)
			saved = append(saved, attachment)
		}
		if err != nil {
			rollback()
			return "", err
		}
	}
	return buildPassthroughStartupPrompt(prompt, files, saved, false)
}

func (m *Manager) materializeLocalPassthroughStartupAttachment(
	ctx context.Context,
	execution *AgentExecution,
	materializer *shared.AttachmentManager,
	file *v1.MessageAttachment,
) (shared.SavedAttachment, error) {
	if file.AttachmentID != "" && file.Data == "" {
		return materializeInitialPassthroughCommentFile(
			ctx, execution, m.sessionManager.attachmentReader, materializer, file,
		)
	}
	data, err := base64.StdEncoding.DecodeString(file.Data)
	if err != nil {
		return shared.SavedAttachment{}, fmt.Errorf("decode passthrough attachment %q: %w", file.Name, err)
	}
	if len(data) == 0 {
		return shared.SavedAttachment{}, fmt.Errorf("passthrough attachment %q has no content", file.Name)
	}
	file.SizeBytes = int64(len(data))
	saved, err := materializer.SaveAttachmentStream(*file, bytes.NewReader(data))
	if err != nil {
		return saved, fmt.Errorf("save passthrough attachment %q: %w", file.Name, err)
	}
	file.Name, file.Path = saved.Name, saved.AbsPath
	return saved, nil
}

func (m *Manager) prepareRemotePassthroughStartupPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	files []v1.MessageAttachment,
) (string, error) {
	saved := make([]shared.SavedAttachment, 0, len(files))
	for i := range files {
		attachment, err := m.materializeRemotePassthroughStartupAttachment(ctx, execution, &files[i])
		if err != nil {
			return "", err
		}
		saved = append(saved, attachment)
	}
	return buildPassthroughStartupPrompt(prompt, files, saved, true)
}

func (m *Manager) materializeRemotePassthroughStartupAttachment(
	ctx context.Context,
	execution *AgentExecution,
	file *v1.MessageAttachment,
) (shared.SavedAttachment, error) {
	if file.AttachmentID != "" && file.Data == "" {
		return m.materializeClaimedRemotePassthroughStartupAttachment(ctx, execution, file)
	}
	data, err := base64.StdEncoding.DecodeString(file.Data)
	if err != nil {
		return shared.SavedAttachment{}, fmt.Errorf("decode passthrough attachment %q: %w", file.Name, err)
	}
	if len(data) == 0 {
		return shared.SavedAttachment{}, fmt.Errorf("passthrough attachment %q has no content", file.Name)
	}
	attachmentID := file.AttachmentID
	if attachmentID == "" {
		attachmentID = uuid.NewString()
	}
	return m.materializeRemotePassthroughStartupSource(
		ctx, execution, file, bytes.NewReader(data), nil, attachmentID, file.Name, file.MimeType, int64(len(data)),
	)
}

func (m *Manager) materializeClaimedRemotePassthroughStartupAttachment(
	ctx context.Context,
	execution *AgentExecution,
	file *v1.MessageAttachment,
) (shared.SavedAttachment, error) {
	reader, name, mimeType, sizeBytes, err := m.openRemotePassthroughStartupAttachment(ctx, execution, file)
	if err != nil {
		return shared.SavedAttachment{}, err
	}
	return m.materializeRemotePassthroughStartupSource(
		ctx, execution, file, reader, reader, file.AttachmentID, name, mimeType, sizeBytes,
	)
}

func (m *Manager) materializeRemotePassthroughStartupSource(
	ctx context.Context,
	execution *AgentExecution,
	file *v1.MessageAttachment,
	source io.Reader,
	closer io.ReadCloser,
	attachmentID, name, mimeType string,
	sizeBytes int64,
) (shared.SavedAttachment, error) {
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		_ = closeClaimedPassthroughReader(closer)
		return shared.SavedAttachment{}, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	materialized, materializeErr := client.MaterializeAttachment(
		ctx, execution.SessionID, attachmentID, name, mimeType, sizeBytes, source,
	)
	releaseClient()
	closeErr := closeClaimedPassthroughReader(closer)
	if err := errors.Join(materializeErr, closeErr); err != nil {
		return shared.SavedAttachment{}, fmt.Errorf("materialize remote passthrough attachment: %w", err)
	}
	if materialized == nil || strings.TrimSpace(materialized.Path) == "" {
		return shared.SavedAttachment{}, errors.New("remote passthrough attachment has no execution path")
	}
	file.Name, file.MimeType, file.SizeBytes, file.Path = materialized.Name, mimeType, sizeBytes, materialized.Path
	return shared.SavedAttachment{Name: materialized.Name, RelPath: materialized.Path, AbsPath: materialized.Path}, nil
}

func (m *Manager) openRemotePassthroughStartupAttachment(
	ctx context.Context,
	execution *AgentExecution,
	file *v1.MessageAttachment,
) (io.ReadCloser, string, string, int64, error) {
	if m.sessionManager == nil || m.sessionManager.attachmentReader == nil {
		return nil, "", "", 0, errors.New("attachment storage is unavailable")
	}
	reader, name, mimeType, sizeBytes, err := m.sessionManager.attachmentReader.OpenClaimed(
		ctx, file.AttachmentID, execution.TaskID, execution.SessionID,
	)
	if err != nil {
		return nil, "", "", 0, fmt.Errorf("open claimed passthrough attachment: %w", err)
	}
	return reader, name, mimeType, sizeBytes, nil
}

func closeClaimedPassthroughReader(reader io.ReadCloser) error {
	if reader == nil {
		return nil
	}
	return reader.Close()
}

func buildPassthroughStartupPrompt(
	prompt string,
	files []v1.MessageAttachment,
	saved []shared.SavedAttachment,
	remote bool,
) (string, error) {
	rendered, ordinary, err := v1.RenderCommentFiles(prompt, files)
	if err != nil {
		return "", err
	}
	if len(ordinary) == 0 {
		return rendered, nil
	}
	byPath := make(map[string]shared.SavedAttachment, len(saved))
	for _, attachment := range saved {
		byPath[attachment.AbsPath] = attachment
	}
	ordinarySaved := make([]shared.SavedAttachment, 0, len(ordinary))
	for _, file := range ordinary {
		attachment, ok := byPath[file.Path]
		if !ok {
			return "", errors.New("passthrough attachment was not materialized")
		}
		if remote {
			attachment.RelPath = file.Path
		}
		ordinarySaved = append(ordinarySaved, attachment)
	}
	attachmentPrompt := strings.TrimSpace(shared.BuildAttachmentPrompt(ordinarySaved, true))
	if strings.TrimSpace(rendered) == "" {
		return attachmentPrompt, nil
	}
	return rendered + "\n\n" + attachmentPrompt, nil
}

func (m *Manager) preparePassthroughCommentPrompt(ctx context.Context, execution *AgentExecution, prompt string) (string, error) {
	files := convertAttachments(getAttachmentsFromMetadata(execution))
	if !v1.HasCommentAttachments(files) {
		return prompt, nil
	}
	if err := v1.ValidateCommentAttachments(prompt, files); err != nil {
		return "", err
	}
	if isSSHPassthrough(execution) {
		return m.prepareRemotePassthroughCommentPrompt(ctx, execution, prompt, files)
	}
	if m.sessionManager == nil || m.sessionManager.attachmentReader == nil {
		return "", errors.New("attachment storage is unavailable")
	}
	materializer := shared.NewAttachmentManager(execution.WorkspacePath, m.logger.Zap())
	materializer.SetSessionID(execution.SessionID)
	paths := make([]string, 0, len(files))
	for i, file := range files {
		if file.CommentID == "" {
			continue
		}
		saved, err := materializeInitialPassthroughCommentFile(
			ctx, execution, m.sessionManager.attachmentReader, materializer, &files[i],
		)
		if saved.AbsPath != "" {
			paths = append(paths, saved.AbsPath)
		}
		if err != nil {
			for _, path := range paths {
				_ = os.Remove(path)
			}
			return "", err
		}
	}
	rendered, _, err := v1.RenderCommentFiles(prompt, files)
	return rendered, err
}

func materializeInitialPassthroughCommentFile(
	ctx context.Context,
	execution *AgentExecution,
	source AttachmentReader,
	materializer *shared.AttachmentManager,
	file *v1.MessageAttachment,
) (shared.SavedAttachment, error) {
	reader, name, mimeType, size, err := source.OpenClaimed(ctx, file.AttachmentID, execution.TaskID, execution.SessionID)
	if err != nil {
		return shared.SavedAttachment{}, fmt.Errorf("open claimed comment file: %w", err)
	}
	file.Name, file.MimeType, file.SizeBytes = name, mimeType, size
	saved, saveErr := materializer.SaveAttachmentStream(*file, reader)
	closeErr := reader.Close()
	file.Path = saved.AbsPath
	return saved, errors.Join(saveErr, closeErr)
}

// PrepareRemotePassthroughCommentPrompt uses the active SSH execution's file
// endpoint. The caller uses its local workspace writer only when handled is false.
func (m *Manager) PrepareRemotePassthroughCommentPrompt(
	ctx context.Context, sessionID, prompt string, files []v1.MessageAttachment,
) (rendered string, handled bool, err error) {
	execution, ok := m.GetExecutionBySessionID(sessionID)
	if !ok || execution == nil || !isSSHPassthrough(execution) {
		return "", false, nil
	}
	rendered, err = m.prepareRemotePassthroughCommentPrompt(ctx, execution, prompt, files)
	if err == nil {
		err = m.verifyAnswerAttachmentExecutionCurrent(execution.ID, execution.TaskID, sessionID)
	}
	return rendered, true, err
}

func (m *Manager) prepareRemotePassthroughCommentPrompt(
	ctx context.Context, execution *AgentExecution, prompt string, files []v1.MessageAttachment,
) (string, error) {
	if err := v1.ValidateCommentAttachments(prompt, files); err != nil {
		return "", err
	}
	if m.sessionManager == nil {
		return "", errors.New("attachment storage is unavailable")
	}
	materialized, err := m.sessionManager.materializeAttachmentsForSession(ctx, execution, execution.SessionID, files)
	if err != nil {
		return "", err
	}
	rendered, ordinary, err := v1.RenderCommentFiles(prompt, materialized)
	if err != nil {
		return "", err
	}
	if len(ordinary) == 0 {
		return rendered, nil
	}
	saved := make([]shared.SavedAttachment, 0, len(ordinary))
	for _, file := range ordinary {
		if file.Path == "" {
			return "", errors.New("an SSH terminal attachment has no execution path")
		}
		saved = append(saved, shared.SavedAttachment{Name: file.Name, RelPath: file.Path})
	}
	return rendered + "\n\n" + strings.TrimSpace(shared.BuildAttachmentPrompt(saved, true)), nil
}
