---
id: "07-review-edge-cases"
title: "Recovery and tenant provisioning review fixes"
status: done
wave: 7
depends_on: ["06-review-remediation"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 07: Recovery and tenant provisioning review fixes

## Outcome and baseline

Address the second review of PR #5781 at `561ee9c1171b1bb596782554d2b30ddfc8a9c03b`. Greptile completed with 5/5 confidence; CodeRabbit identified two valid boundary gaps and two documentation defects. The user's planned-fix-and-ship authorization remains applicable. Preserve current contracts and implicit-org behavior; no new schema, credential mechanism, deployment or broader tenant isolation.

## Plan and evidence

1. Extend the existing native Kubernetes recovery fixture with a dynamic logical profile and concrete persisted candidate. Resolve the logical profile normally; only `ErrVirtualProfile` permits resolving its persisted concrete candidate. Missing/unresolvable candidates fail closed. Retain a fixed-profile control whose unrelated execution ID must not change provider exclusions.
2. Serialize first-admin provisioning with deletion in the owning organization service using the existing cancellable mutex primitive. Check the org row after admission and hold ownership through account creation or complete deletion. This closes the native single-service overlap without a transaction spanning independent schema owners. Exercise both operation orders with real org/account storage and channel barriers under `testing/synctest`; verify deletion removes the admitted account or queued provisioning sees the missing org.
3. Put the affected race command in a fenced shell block with ordinary regex alternatives. Identify and rerun the six focused frontend suites with an exact command; update task 06's reproducibility record.
4. Run the focused recovery/provisioning regressions before and after repair, then affected backend race checks, changed-Go lint, spec validation and normal commit hooks. No frontend production or UI changes require repeating browser sweeps or screenshots. Preserve prior full-suite gaps. Push additive commits, disposition both inline threads and inspect fresh review evidence.

## Results

Both production defects reproduced before their fixes: dynamic recovery returned `unknown` instead of the expected no-matching-instance result, and both provisioning/deletion orderings overlapped. Existing missing/invalid-candidate and fixed-profile controls passed. After repair, all focused cases passed. A test-only nested setup block exceeded lint limits; extracting its fixture configuration preserved the behavior and its recovery race rerun passed.

The organization service is the native provisioning/deletion owner. A single cancellable mutex is sufficient for those infrequent control-plane operations; a keyed registry or transaction crossing independent schema owners would add machinery without a present consumer. This closes the supported single-service overlap, without claiming cross-process tenancy coordination. The existing tenant-secret storage fence and account-before-secret cleanup order remain intact.

From `apps/backend`, with physical `TMPDIR=/private/tmp` and `GOMAXPROCS=4`:

```sh
go test -trimpath -p 2 ./internal/org ./internal/agent/runtime/lifecycle -run 'TestFirstAdminProvisioningSerializedWithDeletion|TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment' -count=1
go test -trimpath -race -p 2 -tags fts5 ./internal/org ./internal/backendapp ./internal/agent/runtime/lifecycle -run 'TestFirstAdminProvisioningSerializedWithDeletion|OrganizationDeletionUsesWorkspaceLifecycle|OrgSecretKubernetesRecovery|OrgReview' -count=1
go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment$' -count=1
```

The first command failed causally before repair, then passed (org 0.618s / lifecycle 1.443s). The integrated race command passed (org 1.679s / backendapp 3.379s / lifecycle 3.182s). The final recovery-only race run passed after the fixture extraction. It verifies dynamic Antigravity provider exclusions, unrelated delivered env, missing/unresolvable candidates, fixed-profile resolution, exposure attribution and independent cleanup.

The six explicit frontend files in [task 06](task-06-review-remediation.md#reproducible-focused-commands) passed all 47 tests. The older unnamed 42-test aggregate remains historical rather than reconstructed. The backend selection is now a fenced copyable command with unescaped regex alternatives. Spec catalog/all-spec lint and diff whitespace checks passed; final changed-Go lint passed with zero issues; normal pre-commit and commit-message hooks passed without bypass. Prior conformance, SQLguard, browser and screenshot evidence remains valid because those owners/surfaces did not change. Prior full-suite gaps remain explicit. New-head hosted reviews remain external follow-through after delivery.

| Finding | Disposition |
| --- | --- |
| Dynamic recovery, comment 4840986295 | Actionable; native concrete-candidate resolution only after logical `ErrVirtualProfile`, with fail-closed and fixed-profile controls |
| First-admin provisioning, comment 4840986307 | Actionable; owning-service serialization, org lookup inside admission, real account persistence and both operation orders |
| Grouped exact Vitest selection | Actionable; six explicit suites rerun, 47 tests passed; no reconstructed historical receipt |
| Grouped escaped regex pipes | Actionable; command moved out of Markdown table into a fenced shell block |
