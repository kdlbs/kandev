package lifecycle

import "testing"

func TestEnvironmentSetupCleanCheckFailsWhenPrepareScriptWarns(t *testing.T) {
	prepare := "echo candidate"
	req := &LaunchRequest{EnvironmentSetup: &EnvironmentSetupLaunch{
		Kind: "candidate", RunChecks: true, PrepareScript: &prepare,
	}}
	steps := []PrepareStep{{
		Name: "Running prepare script", Kind: PrepareStepKindPrepareScript,
		Status: PrepareStepCompleted, Warning: "exit status 7",
	}}
	if err := strictEnvironmentSetupPrepareFailure(req, steps); err == nil {
		t.Fatal("clean check accepted a failed proposed prepare script")
	}
	ordinary := &LaunchRequest{EnvironmentSetup: &EnvironmentSetupLaunch{Kind: "active"}}
	if err := strictEnvironmentSetupPrepareFailure(ordinary, steps); err != nil {
		t.Fatalf("ordinary launch became strict: %v", err)
	}
	withoutProposedScript := &LaunchRequest{EnvironmentSetup: &EnvironmentSetupLaunch{Kind: "verify", RunChecks: true}}
	if err := strictEnvironmentSetupPrepareFailure(withoutProposedScript, steps); err != nil {
		t.Fatalf("check without a proposed prepare script became strict: %v", err)
	}
}

func TestCandidateEnvironmentSetupUsesProposedPrepareScript(t *testing.T) {
	proposed := "echo approved candidate"
	req := &LaunchRequest{
		SetupScript: "echo saved profile",
		EnvironmentSetup: &EnvironmentSetupLaunch{
			Kind: "candidate", RunChecks: true, PrepareScript: &proposed,
		},
	}
	applyEnvironmentSetupPrepareScript(req)
	if req.SetupScript != proposed {
		t.Fatalf("setup script = %q, want candidate text", req.SetupScript)
	}
}

func TestActiveVerifyAndAgentsEnvironmentSetupUseCurrentPrepareScript(t *testing.T) {
	for _, kind := range []string{"active", "verify", "agents"} {
		t.Run(kind, func(t *testing.T) {
			req := &LaunchRequest{
				SetupScript: "echo profile B",
				EnvironmentSetup: &EnvironmentSetupLaunch{
					Kind: kind, RunChecks: kind == "verify",
				},
			}
			applyEnvironmentSetupPrepareScript(req)
			if req.SetupScript != "echo profile B" {
				t.Fatalf("setup script = %q, want current profile text", req.SetupScript)
			}
			steps := []PrepareStep{{
				Kind: PrepareStepKindPrepareScript, Status: PrepareStepFailed, Warning: "exit status 7",
			}}
			if err := strictEnvironmentSetupPrepareFailure(req, steps); err != nil {
				t.Fatalf("current profile prepare failure should remain a warning for %s: %v", kind, err)
			}
		})
	}
}
