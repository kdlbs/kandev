package storeconformance

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/remotemachines"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	testconformance "github.com/kandev/kandev/internal/testutil/storeconformance"
)

var remoteMachineNamespace = uuid.MustParse("7d0d3cb5-5a52-4a5f-9a8f-2b8d1f0c6e41")

func remoteMachineSchema(s testconformance.ScenarioContext) error {
	_, err := remotemachines.NewStore(s.DB)
	return err
}

func remoteMachineService(s testconformance.ScenarioContext) (*remotemachines.Service, context.Context, error) {
	store, err := remotemachines.NewStore(s.DB)
	if err != nil {
		return nil, nil, err
	}
	workspaces := func(context.Context, string) (string, error) { return "", nil }
	ctx := authn.WithIdentity(s.Context, authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	return remotemachines.NewService(store, workspaces, nil), ctx, nil
}

// remoteMachineClaim creates a link and a claim whose identifiers and key are
// derived from id, so a repeated create is the same idempotent claim.
func remoteMachineClaim(s testconformance.ScenarioContext, id string, keySalt string) (wire.ClaimResponse, error) {
	svc, ctx, err := remoteMachineService(s)
	if err != nil {
		return wire.ClaimResponse{}, err
	}
	link, err := svc.CreateLink(ctx, remotemachines.CreateLinkRequest{
		RequestID: uuid.NewSHA1(remoteMachineNamespace, []byte(id)).String(), WorkspaceID: "workspace-" + id,
		Label: "link-" + id, ExpiresInSeconds: 3600, Address: "https://kandev.example.com",
	})
	if err != nil {
		return wire.ClaimResponse{}, err
	}
	secret := link.Secret
	if secret == "" {
		return wire.ClaimResponse{}, fmt.Errorf("link secret is only available on first create")
	}
	seed := sha256.Sum256([]byte(id + keySalt))
	public := ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey)
	return svc.Claim(ctx, "192.0.2.1", wire.ClaimRequest{
		Code: link.Link.Code, Secret: secret, ClaimID: uuid.NewSHA1(remoteMachineNamespace, []byte(id+"/claim")).String(),
		PublicKey: wire.EncodePublicKey(public), Hostname: "host-" + id, OS: "linux", Arch: "amd64",
		LocalUser: "user", ProjectDir: "/work", HelperVersion: "conformance",
	})
}

func remoteMachineRead(s testconformance.ScenarioContext, machineID string) (any, error) {
	svc, ctx, err := remoteMachineService(s)
	if err != nil {
		return nil, err
	}
	overview, err := svc.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range overview.Machines {
		if m.ID == machineID {
			return &m, nil
		}
	}
	return nil, remotemachines.ErrNotFound
}

func remoteMachineAction() apiAction {
	action := apiAction{name: "remote_machines"}
	action.create = func(s testconformance.ScenarioContext, id string) (any, error) {
		resp, err := remoteMachineClaim(s, id, "")
		if err != nil {
			return nil, err
		}
		return &resp, nil
	}
	action.key = func(record any, _ string) string { return record.(*wire.ClaimResponse).MachineID }
	action.read = remoteMachineRead
	action.update = func(s testconformance.ScenarioContext, machineID string, _ any) error {
		svc, ctx, err := remoteMachineService(s)
		if err != nil {
			return err
		}
		_, err = svc.Decide(ctx, machineID, remotemachines.ActionApprove)
		return err
	}
	action.assertUpdated = func(_, after any, _ string) error {
		if state := after.(*remotemachines.Machine).State; state != remotemachines.StateDisconnected {
			return fmt.Errorf("approved machine state = %q", state)
		}
		return nil
	}
	action.delete = func(s testconformance.ScenarioContext, machineID string) error {
		svc, ctx, err := remoteMachineService(s)
		if err != nil {
			return err
		}
		if _, err = svc.Decide(ctx, machineID, remotemachines.ActionRevoke); err != nil {
			if _, conflict := remotemachines.IsStateConflict(err); !conflict {
				return err
			}
			if _, err = svc.Decide(ctx, machineID, remotemachines.ActionDeny); err != nil {
				return err
			}
		}
		return svc.Dismiss(ctx, machineID)
	}
	action.conflict = func(s testconformance.ScenarioContext, id string, _ any) error {
		svc, ctx, err := remoteMachineService(s)
		if err != nil {
			return err
		}
		overview, err := svc.List(ctx)
		if err != nil || len(overview.Links) == 0 {
			return fmt.Errorf("conflict setup: %v", err)
		}
		seed := sha256.Sum256([]byte(id + "/other-key"))
		public := ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey)
		_, err = svc.Claim(ctx, "192.0.2.1", wire.ClaimRequest{
			Code: "zzzzzz", ClaimID: uuid.NewSHA1(remoteMachineNamespace, []byte(id+"/claim")).String(),
			PublicKey: wire.EncodePublicKey(public), OS: "linux", Arch: "amd64",
		})
		if !errors.Is(err, remotemachines.ErrClaimRejected) {
			return fmt.Errorf("claim without a valid link = %v, want rejection", err)
		}
		return nil
	}
	return action
}
