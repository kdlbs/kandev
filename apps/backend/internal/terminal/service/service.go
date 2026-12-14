// Package service orchestrates persisted user-terminal metadata with the
// agentctl PTY backend.
//
// Scope: only ordinary user terminals are managed here. The hardcoded
// `bottom-panel` terminal (cmd+J) and script terminals (id prefix `script-`)
// are explicitly out of scope — guards reject them, and the WS layer passes
// those calls through to the original (agentctl-direct) code path unchanged.
package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/terminal/models"
	"github.com/kdlbs/kandev/apps/backend/internal/terminal/repository"
)

// BottomPanelID is the fixed terminal id used by the cmd+J panel. Never
// renamed, never persisted in the user_terminals table.
const BottomPanelID = "bottom-panel"

// PTYStatus values mirror the wire DTO. "running" if the PTY is alive on
// the agentctl side; "stopped" otherwise.
const (
	PTYStatusRunning = "running"
	PTYStatusStopped = "stopped"
)

// Kind discriminator for list items. Only "ordinary" is owned by this
// service; the WS layer adds "fixed" (bottom-panel) and "script" items
// alongside what this service returns.
const (
	KindOrdinary = "ordinary"
)

const (
	cursorMCPAuthenticationPendingTTL  = 5 * time.Minute
	maxCursorMCPAuthenticationAttempts = 512
)

type cursorMCPAuthenticationAttempt struct {
	createdAt time.Time
	started   bool
}

// ErrNotManaged is returned by rename/park/resume/destroy when the caller
// hands in a non-ordinary terminal id (bottom-panel or script-*). The WS
// layer should never call those methods for those ids; this error catches
// misuse loudly.
var ErrNotManaged = errors.New("terminal id is not managed by the terminal service")

// ErrTaskMismatch is returned by mutating ops when the supplied task_id
// does not own the supplied terminal_id. Defends against cross-task
// rename/park/destroy by raw terminal id.
var ErrTaskMismatch = errors.New("terminal does not belong to the supplied task")

// PTYBackend is the slice of agentctl's interactive runner that the service
// needs. Register pre-creates the agentctl-side entry so the next WS stream
// connection can lazily start the PTY; Stop tears down the PTY; IsAlive is
// a cheap probe.
type PTYBackend interface {
	Register(scopeID, terminalID string)
	Stop(ctx context.Context, scopeID, terminalID string) error
	StopScope(ctx context.Context, scopeID string) (int, error)
	IsAlive(scopeID, terminalID string) bool
}

// taskEnvironmentReader is the minimal surface the terminal service needs
// from the task layer to discover environments for cleanup.
type taskEnvironmentReader interface {
	GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*taskmodels.TaskEnvironment, error)
}

// Service is the single entry point for all user-terminal RPCs.
type Service struct {
	repo        *repository.Repository
	pty         PTYBackend
	taskEnvRepo taskEnvironmentReader
	log         *logger.Logger
	authMu      sync.Mutex
	authPending map[string]cursorMCPAuthenticationAttempt
	shellLocks  [64]sync.Mutex
	remote      *remoteShells
}

// New constructs a Service.
func New(repo *repository.Repository, pty PTYBackend, log *logger.Logger) *Service {
	return &Service{repo: repo, pty: pty, log: log}
}

// SetTaskEnvironmentReader wires the task-environment repository. Called by
// cmd/kandev/gateway.go after all repos are initialized.
func (s *Service) SetTaskEnvironmentReader(r taskEnvironmentReader) {
	s.taskEnvRepo = r
}

// IsManaged reports whether the terminal id corresponds to an ordinary
// user terminal (i.e. one this service is responsible for).
func IsManaged(id string) bool {
	if id == BottomPanelID {
		return false
	}
	if strings.HasPrefix(id, "script-") {
		return false
	}
	return true
}

// ListItem is the wire shape returned to the frontend.
type ListItem struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	EnvironmentID  string  `json:"-"`
	Seq            int     `json:"seq"`
	DisplayName    string  `json:"display_name"`
	CustomName     *string `json:"custom_name"`
	State          string  `json:"state"`
	PTYStatus      string  `json:"pty_status"`
	InitialCommand string  `json:"-"`
}

// MarkCursorMCPAuthenticationAttemptPending records the short period between
// creating a login terminal and its first shell start. This lets concurrent
// authenticate requests share one terminal without reusing completed logins.
func (s *Service) MarkCursorMCPAuthenticationAttemptPending(terminalID string) {
	if !IsManaged(terminalID) {
		return
	}
	now := time.Now()
	s.authMu.Lock()
	defer s.authMu.Unlock()
	s.pruneCursorMCPAuthenticationAttemptsLocked(now)
	if len(s.authPending) >= maxCursorMCPAuthenticationAttempts {
		var oldestID string
		var oldest time.Time
		for id, attempt := range s.authPending {
			if oldestID == "" || attempt.createdAt.Before(oldest) {
				oldestID, oldest = id, attempt.createdAt
			}
		}
		delete(s.authPending, oldestID)
	}
	if s.authPending == nil {
		s.authPending = make(map[string]cursorMCPAuthenticationAttempt)
	}
	s.authPending[terminalID] = cursorMCPAuthenticationAttempt{createdAt: now}
}

// MarkCursorMCPAuthenticationAttemptStarted records that the terminal's
// persisted login command has been handed to its shell. Process liveness then
// determines whether a later authenticate request should reuse the terminal.
func (s *Service) MarkCursorMCPAuthenticationAttemptStarted(terminalID string) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	attempt, ok := s.authPending[terminalID]
	if ok {
		attempt.started = true
		s.authPending[terminalID] = attempt
	}
}

// MarkCursorMCPAuthenticationAttemptFailed clears only the short pending
// marker. A later explicit Authenticate can create a new one-shot terminal;
// automatic reconnects still cannot replay its consumed command.
func (s *Service) MarkCursorMCPAuthenticationAttemptFailed(terminalID string) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	delete(s.authPending, terminalID)
}

// CursorMCPAuthenticationAttemptPending reports whether a matching terminal
// has not yet started its command. Completed/started attempts are reusable
// only while their PTY is live.
func (s *Service) CursorMCPAuthenticationAttemptPending(terminalID string) bool {
	now := time.Now()
	s.authMu.Lock()
	defer s.authMu.Unlock()
	s.pruneCursorMCPAuthenticationAttemptsLocked(now)
	attempt, ok := s.authPending[terminalID]
	return ok && !attempt.started
}

func (s *Service) pruneCursorMCPAuthenticationAttemptsLocked(now time.Time) {
	for id, attempt := range s.authPending {
		if now.Sub(attempt.createdAt) >= cursorMCPAuthenticationPendingTTL {
			delete(s.authPending, id)
		}
	}
}

// TerminalListInitialCommand returns a command safe for terminal-list APIs.
// Native MCP login commands are recovered from storage by the server-side
// WebSocket path and are never reflected to clients.
func TerminalListInitialCommand(terminalID, command string) string {
	if strings.HasPrefix(terminalID, "shell-") {
		return ""
	}
	return command
}

// Create inserts a new ordinary user terminal for taskID. Generates the
// stable id (also used as the agentctl PTY id) and pre-registers it on the
// PTY backend so the lazy-start path on first WS stream connect finds the
// entry.
func (s *Service) Create(ctx context.Context, taskID, envID, initialCommand string) (*models.Terminal, error) {
	return s.create(ctx, taskID, envID, initialCommand, false)
}

// CreateWithOneShotInitialCommand persists a command that can be handed to a
// shell only once. Native login terminals use this so reconnecting a closed
// sign-in process cannot launch another login automatically.
func (s *Service) CreateWithOneShotInitialCommand(ctx context.Context, taskID, envID, initialCommand string) (*models.Terminal, error) {
	return s.create(ctx, taskID, envID, initialCommand, true)
}

// CreateWithWorkingDir creates an ordinary terminal whose first shell starts
// in workingDir. The terminal handler re-validates containment against the
// live workspace before starting the PTY.
func (s *Service) CreateWithWorkingDir(ctx context.Context, taskID, envID, initialCommand, workingDir string) (*models.Terminal, error) {
	id := "shell-" + uuid.New().String()
	term, err := s.repo.CreateWithWorkingDir(ctx, taskID, envID, id, initialCommand, workingDir, false)
	if err != nil {
		return nil, err
	}
	if s.pty != nil {
		s.pty.Register(envID, id)
	}
	return term, nil
}

func (s *Service) create(ctx context.Context, taskID, envID, initialCommand string, once bool) (*models.Terminal, error) {
	id := "shell-" + uuid.New().String()
	term, err := s.repo.CreateWithInitialCommandOnce(ctx, taskID, envID, id, initialCommand, once)
	if err != nil {
		return nil, err
	}
	if s.pty != nil {
		s.pty.Register(envID, id)
	}
	return term, nil
}

// List returns ordinary terminals for the task, with PTY liveness merged in.
// includeParked controls whether parked rows appear. Frontend filters them
// out of the main strip but uses includeParked=true for the "Parked
// terminals" submenu.
func (s *Service) List(ctx context.Context, taskID string, includeParked bool) ([]ListItem, error) {
	items, _, err := s.ListInEnvironment(ctx, taskID, "", includeParked)
	return items, err
}

// ListInEnvironment includes the scoped remote status for unmanaged shells.
// Both parts of a qualified list share one status request per remote client.
func (s *Service) ListInEnvironment(ctx context.Context, taskID, environmentID string, includeParked bool) ([]ListItem, map[string]bool, error) {
	var rows []*models.Terminal
	if taskID != "" {
		var err error
		rows, err = s.repo.ListByTask(ctx, taskID, includeParked)
		if err != nil {
			return nil, nil, err
		}
	}
	scopes := make(map[types.ShellTerminalScope]struct{})
	envScope := types.ShellTerminalScope{EnvironmentID: environmentID}
	if environmentID != "" {
		scopes[envScope] = struct{}{}
	}
	for _, row := range rows {
		if environmentID == "" || row.EnvironmentID == environmentID {
			scopes[terminalScope(row)] = struct{}{}
		}
	}
	remote := s.remote.snapshot(ctx, scopes)
	items := make([]ListItem, 0, len(rows))
	for _, r := range rows {
		if environmentID != "" && r.EnvironmentID != environmentID {
			continue
		}
		ptyStatus := PTYStatusStopped
		if s.shellRunning(r, remote) {
			ptyStatus = PTYStatusRunning
		}
		items = append(items, ListItem{
			ID:             r.ID,
			Kind:           KindOrdinary,
			EnvironmentID:  r.EnvironmentID,
			Seq:            r.Seq,
			DisplayName:    r.DisplayName(),
			CustomName:     r.CustomName,
			State:          string(r.State),
			PTYStatus:      ptyStatus,
			InitialCommand: r.InitialCommand,
		})
	}
	return items, remote[envScope], nil
}

func terminalScope(row *models.Terminal) types.ShellTerminalScope {
	return types.ShellTerminalScope{TaskID: row.TaskID, EnvironmentID: row.EnvironmentID}
}

func (s *Service) shellRunning(row *models.Terminal, remote remoteShellSnapshot) bool {
	if statuses, ok := remote[terminalScope(row)]; ok {
		return statuses[row.ID]
	}
	return s.pty != nil && s.pty.IsAlive(row.EnvironmentID, row.ID)
}

// requireOwnership loads the terminal and verifies it belongs to taskID.
// Returns ErrTaskMismatch on a cross-task attempt and ErrNotManaged when
// the id falls outside the managed-id set.
//
// taskID is required; the previous "empty taskID skips" carve-out was
// dropped because the WS handlers pass user-controlled task_id directly
// to this helper, making the bypass an unauthenticated escape hatch.
// Internal task-scoped cleanup paths (CleanupTask) walk the repo
// directly and never call this method.
func (s *Service) requireOwnership(ctx context.Context, taskID, id string) (*models.Terminal, error) {
	if !IsManaged(id) {
		return nil, ErrNotManaged
	}
	if taskID == "" {
		return nil, ErrTaskMismatch
	}
	term, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if term.TaskID != taskID {
		return nil, ErrTaskMismatch
	}
	return term, nil
}

// Rename sets or clears the custom_name on an ordinary terminal. Pass nil
// to clear (revert to the derived "Terminal N" label). taskID is checked
// against the terminal's task_id; cross-task rename returns ErrTaskMismatch.
func (s *Service) Rename(ctx context.Context, taskID, id string, name *string) error {
	if _, err := s.requireOwnership(ctx, taskID, id); err != nil {
		return err
	}
	return s.repo.Rename(ctx, id, name)
}

// Park hides a terminal tab; the PTY is intentionally left running.
func (s *Service) Park(ctx context.Context, taskID, id string) error {
	if _, err := s.requireOwnership(ctx, taskID, id); err != nil {
		return err
	}
	return s.repo.SetState(ctx, id, models.StateParked)
}

// Resume returns a parked terminal to the visible state. PTY status is
// returned by a subsequent List call.
func (s *Service) Resume(ctx context.Context, taskID, id string) error {
	if _, err := s.requireOwnership(ctx, taskID, id); err != nil {
		return err
	}
	return s.repo.SetState(ctx, id, models.StateOpen)
}

// Destroy stops the PTY before deleting the row. A failed request to a
// live remote owner leaves the row available for a retry.
func (s *Service) Destroy(ctx context.Context, taskID, id string) error {
	return s.destroy(ctx, taskID, "", id)
}

func (s *Service) DestroyInEnvironment(ctx context.Context, taskID, environmentID, id string) error {
	return s.destroy(ctx, taskID, environmentID, id)
}

func (s *Service) destroy(ctx context.Context, taskID, environmentID, id string) error {
	term, err := s.requireOwnership(ctx, taskID, id)
	if err != nil {
		// Already-deleted rows are not a destroy failure — the caller
		// got what they asked for. Cross-task and not-managed errors
		// still surface.
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}
	if environmentID != "" && term.EnvironmentID != environmentID {
		return ErrTaskMismatch
	}
	unlock := s.LockShell(term.EnvironmentID, id)
	defer unlock()
	if _, err := s.remote.stop(ctx, terminalScope(term), id); err != nil {
		return err
	}
	if s.pty != nil {
		if stopErr := s.pty.Stop(ctx, term.EnvironmentID, id); stopErr != nil {
			s.logWarn("pty stop on destroy (best-effort)",
				zap.String("terminal_id", id),
				zap.String("environment_id", term.EnvironmentID),
				zap.Error(stopErr))
		}
	}
	return s.repo.Delete(ctx, id)
}

// CleanupTask is called by the task.deleted/archived event subscriber. It
// stops every PTY registered under the task's terminal environments, including
// unmanaged bottom-panel/script shells, then deletes ordinary terminal rows.
// Stop failures are logged but don't block deletion — the DB row is the source
// of truth for "the user expects this terminal gone".
func (s *Service) CleanupTask(ctx context.Context, taskID string) (int, error) {
	rows, err := s.repo.ListByTask(ctx, taskID, true)
	if err != nil {
		return 0, err
	}
	envIDs := uniqueTerminalEnvironmentIDs(rows)

	// Also discover the environment from the task layer so shells that were
	// registered for a bottom-panel or script terminal — but never had an
	// ordinary terminal row — are still torn down.
	envIDs = s.appendTaskEnvID(ctx, taskID, envIDs)

	s.stopOwnedRemoteShells(ctx, rows)
	removedPTYEntries := 0
	if s.pty != nil {
		for _, envID := range envIDs {
			removed, stopErr := s.pty.StopScope(ctx, envID)
			removedPTYEntries += removed
			if stopErr != nil {
				s.logWarn("pty scope stop on cleanup (best-effort)",
					zap.String("task_id", taskID),
					zap.String("environment_id", envID),
					zap.Error(stopErr))
			}
		}
	}
	deleted, err := s.repo.DeleteByTask(ctx, taskID)
	if err == nil {
		s.logInfo("terminal cleanup completed",
			zap.String("task_id", taskID),
			zap.Int("terminal_rows", len(rows)),
			zap.Int("environment_scopes", len(envIDs)),
			zap.Int("pty_entries_removed", removedPTYEntries),
			zap.Int("deleted_rows", deleted))
	}
	return deleted, err
}

func (s *Service) appendTaskEnvID(ctx context.Context, taskID string, envIDs []string) []string {
	if s.taskEnvRepo == nil {
		return envIDs
	}
	env, err := s.taskEnvRepo.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		s.logWarn("failed to look up task environment for cleanup",
			zap.String("task_id", taskID),
			zap.Error(err))
		return envIDs
	}
	if env == nil || env.ID == "" {
		return envIDs
	}
	for _, id := range envIDs {
		if id == env.ID {
			return envIDs
		}
	}
	return append(envIDs, env.ID)
}

func uniqueTerminalEnvironmentIDs(rows []*models.Terminal) []string {
	seen := make(map[string]struct{}, len(rows))
	envIDs := []string{}
	for _, row := range rows {
		if row == nil || row.EnvironmentID == "" {
			continue
		}
		if _, ok := seen[row.EnvironmentID]; ok {
			continue
		}
		seen[row.EnvironmentID] = struct{}{}
		envIDs = append(envIDs, row.EnvironmentID)
	}
	return envIDs
}

// logWarn is a nil-safe wrapper around s.log.Warn; service unit tests
// construct the service with a nil logger.
func (s *Service) logWarn(msg string, fields ...zap.Field) {
	if s.log == nil {
		return
	}
	s.log.Warn(msg, fields...)
}

func (s *Service) logInfo(msg string, fields ...zap.Field) {
	if s.log == nil {
		return
	}
	s.log.Info(msg, fields...)
}
