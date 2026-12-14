package shell

import (
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"go.uber.org/zap"
)

// Manager manages multiple named shell sessions, one per terminal ID.
type Manager struct {
	workDir   string
	logger    *logger.Logger
	terminals map[string]terminalSession
	mu        sync.RWMutex
	stopping  bool
}

type terminalSession struct {
	*Session
	scope       types.ShellTerminalScope
	commandSent bool
}

var ErrTerminalNotFound = errors.New("terminal not found")

// BeginStop closes terminal admission after any start already holding the
// manager lock has either committed or failed.
func (m *Manager) BeginStop() {
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
}

// NewManager creates a new shell session manager.
func NewManager(workDir string, log *logger.Logger) *Manager {
	return &Manager{
		workDir:   workDir,
		logger:    log.WithFields(zap.String("component", "shell-manager")),
		terminals: make(map[string]terminalSession),
	}
}

// Start runs the initial command only when it creates the shell.
func (m *Manager) Start(cfg Config, req types.ShellTerminalStartRequest) (types.ShellTerminalStartResult, error) {
	var result types.ShellTerminalStartResult
	terminalID := req.TerminalID
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopping {
		return result, fmt.Errorf("shell manager is stopping")
	}

	if s, ok := m.terminals[terminalID]; ok {
		if !s.matchesScope(req.Scope) {
			return result, ErrTerminalNotFound
		}
		// A legacy session can be attributed once the gateway proves ownership.
		if s.scope == (types.ShellTerminalScope{}) {
			s.scope = req.Scope
			m.terminals[terminalID] = s
		}
		result.InitialCommandSent = s.commandSent
		return result, nil
	}
	if req.AttachOnly {
		return result, ErrTerminalNotFound
	}

	if cfg.WorkDir == "" {
		cfg.WorkDir = m.workDir
	}

	s, err := NewSession(cfg, m.logger)
	if err != nil {
		return result, fmt.Errorf("failed to create shell for terminal %s: %w", terminalID, err)
	}

	if req.InitialCommand != "" {
		command := []byte(req.InitialCommand + "\n")
		n, writeErr := s.Write(command)
		if writeErr == nil && n != len(command) {
			writeErr = io.ErrShortWrite
		}
		if writeErr != nil {
			return result, errors.Join(fmt.Errorf("send initial terminal command: %w", writeErr), s.Stop())
		}
		result.InitialCommandSent = true
	}
	m.terminals[terminalID] = terminalSession{Session: s, scope: req.Scope, commandSent: result.InitialCommandSent}
	m.logger.Info("terminal shell started", zap.String("terminal_id", terminalID))
	result.Created = true
	return result, nil
}

func (s terminalSession) matchesScope(scope types.ShellTerminalScope) bool {
	return scope == (types.ShellTerminalScope{}) || s.scope == (types.ShellTerminalScope{}) || scope == s.scope
}

func (m *Manager) States() []types.ShellTerminalState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	states := make([]types.ShellTerminalState, 0, len(m.terminals))
	for id, terminal := range m.terminals {
		states = append(states, types.ShellTerminalState{
			TerminalID: id, Scope: terminal.scope, Running: terminal.Status().Running,
		})
	}
	return states
}

// Get returns the shell session for the given terminal ID.
func (m *Manager) Get(terminalID string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.terminals[terminalID]
	return s.Session, ok
}

// HasRunningTerminals reports whether a terminal still owns a shell.
func (m *Manager) HasRunningTerminals() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, terminal := range m.terminals {
		if terminal.Status().Running {
			return true
		}
	}
	return false
}

// Stop stops and removes the shell session for the given terminal ID.
func (m *Manager) Stop(terminalID string, scope types.ShellTerminalScope) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.terminals[terminalID]
	if !ok {
		return nil
	}
	if !s.matchesScope(scope) {
		return ErrTerminalNotFound
	}

	m.logger.Info("stopping terminal shell", zap.String("terminal_id", terminalID))
	if err := s.Stop(); err != nil {
		return err
	}
	delete(m.terminals, terminalID)
	return nil
}

// Buffer returns the buffered output for the given terminal ID.
func (m *Manager) Buffer(terminalID string) ([]byte, error) {
	m.mu.RLock()
	s, ok := m.terminals[terminalID]
	m.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("terminal %s not found", terminalID)
	}
	return s.GetBufferedOutput(), nil
}

// StopAll stops all terminal shell sessions.
func (m *Manager) StopAll() error {
	m.mu.Lock()
	terminals := make(map[string]*Session, len(m.terminals))
	for id, s := range m.terminals {
		terminals[id] = s.Session
	}
	m.mu.Unlock()

	var errs []error
	for id, s := range terminals {
		m.logger.Info("stopping terminal shell (shutdown)", zap.String("terminal_id", id))
		if err := s.Stop(); err != nil {
			errs = append(errs, fmt.Errorf("stop terminal %s: %w", id, err))
			continue
		}
		m.mu.Lock()
		if m.terminals[id].Session == s {
			delete(m.terminals, id)
		}
		m.mu.Unlock()
	}
	return errors.Join(errs...)
}
