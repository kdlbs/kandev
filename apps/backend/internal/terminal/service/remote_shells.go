package service

import (
	"context"
	"errors"
	"hash/fnv"
	"sync"
	"time"

	runtimeapi "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/terminal/models"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

type remoteShellLookup func(context.Context, types.ShellTerminalScope) (string, func() (*runtimeapi.AgentCtlClient, func()))

type remoteShells struct {
	lookup remoteShellLookup
}

func (s *Service) SetRemoteShellResolver(lookup remoteShellLookup) {
	s.remote = &remoteShells{lookup: lookup}
}

// LockShell orders remote start and removal for the same shell.
func (s *Service) LockShell(environmentID, terminalID string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(environmentID + "\x00" + terminalID))
	lock := &s.shellLocks[int(h.Sum32()%uint32(len(s.shellLocks)))]
	lock.Lock()
	return lock.Unlock
}

func (r *remoteShells) stop(ctx context.Context, scope types.ShellTerminalScope, id string) (bool, error) {
	if r == nil {
		return false, nil
	}
	_, acquire := r.lookup(ctx, scope)
	if acquire == nil {
		return false, nil
	}
	client, release := acquire()
	defer release()
	if client == nil {
		return true, errors.New("remote terminal owner unavailable")
	}
	return true, client.StopScopedShellTerminal(ctx, id, scope)
}

func (s *Service) StopRemoteShell(ctx context.Context, taskID, environmentID, id string) (bool, error) {
	return s.remote.stop(ctx, types.ShellTerminalScope{TaskID: taskID, EnvironmentID: environmentID}, id)
}

func (s *Service) stopOwnedRemoteShells(ctx context.Context, rows []*models.Terminal) {
	if s.remote == nil {
		return
	}
	for _, row := range rows {
		unlock := s.LockShell(row.EnvironmentID, row.ID)
		_, err := s.remote.stop(ctx, terminalScope(row), row.ID)
		unlock()
		if err != nil {
			s.logWarn("remote terminal stop on task cleanup", zap.String("terminal_id", row.ID), zap.Error(err))
		}
	}
}

type remoteShellSnapshot map[types.ShellTerminalScope]map[string]bool

type shellStatusTarget struct {
	scopes  []types.ShellTerminalScope
	acquire func() (*runtimeapi.AgentCtlClient, func())
}

func (r *remoteShells) snapshot(ctx context.Context, scopes map[types.ShellTerminalScope]struct{}) remoteShellSnapshot {
	if r == nil || len(scopes) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	targets := make(map[string]*shellStatusTarget)
	for scope := range scopes {
		if ctx.Err() != nil {
			break
		}
		executionID, acquire := r.lookup(ctx, scope)
		if acquire == nil {
			continue
		}
		target, ok := targets[executionID]
		if !ok {
			target = &shellStatusTarget{acquire: acquire}
			targets[executionID] = target
		}
		target.scopes = append(target.scopes, scope)
	}
	return loadShellSnapshots(ctx, targets)
}

func loadShellSnapshots(ctx context.Context, targets map[string]*shellStatusTarget) remoteShellSnapshot {
	result := make(remoteShellSnapshot)
	var mu sync.Mutex
	var group errgroup.Group
	group.SetLimit(4)
	for _, target := range targets {
		group.Go(func() error {
			client, release := target.acquire()
			var states []types.ShellTerminalState
			if client != nil {
				states, _ = client.ListShellTerminals(ctx)
			}
			release()
			mu.Lock()
			defer mu.Unlock()
			for _, scope := range target.scopes {
				ids := make(map[string]bool)
				for _, state := range states {
					if state.Scope == scope {
						ids[state.TerminalID] = state.Running
					}
				}
				result[scope] = ids
			}
			return nil
		})
	}
	_ = group.Wait()
	return result
}
