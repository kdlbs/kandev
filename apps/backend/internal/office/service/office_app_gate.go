package service

import (
	"context"

	"github.com/kandev/kandev/internal/office/shared"
)

// SetOfficeAppGate wires the per-workspace Office switch read by the periodic
// sweeps that start new agent work.
func (s *Service) SetOfficeAppGate(g shared.OfficeAppGate) { s.officeGate = g }

// officeOffWorkspaces lists the workspaces a sweep must skip. Each sweep reads
// it once. On error the sweep must start nothing.
func (s *Service) officeOffWorkspaces(ctx context.Context) ([]string, error) {
	if s.officeGate == nil {
		return nil, nil
	}
	return s.officeGate.OfficeOffWorkspaceIDs(ctx)
}
