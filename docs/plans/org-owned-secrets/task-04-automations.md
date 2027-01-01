---
id: "04-automations"
title: "Automation authority and compatibility"
status: done
wave: 4
depends_on: ["03-runtime-admission"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
  - REQ-WORKSPACES-ORG-SECRETS-005
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-003.2
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-003.4
  - AC-WORKSPACES-ORG-SECRETS-003.5
  - AC-WORKSPACES-ORG-SECRETS-004.1
  - AC-WORKSPACES-ORG-SECRETS-004.2
  - AC-WORKSPACES-ORG-SECRETS-004.3
  - AC-WORKSPACES-ORG-SECRETS-004.4
  - AC-WORKSPACES-ORG-SECRETS-005.1
  - AC-WORKSPACES-ORG-SECRETS-005.2
  - AC-WORKSPACES-ORG-SECRETS-005.3
  - AC-WORKSPACES-ORG-SECRETS-005.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 04: Automation authority and compatibility

## Summary and scope

Integrate org policy with current saved-creator preflight, actual-target selection, eligibility projection, failed-run behavior, and supported personal choices. Preserve existing grants/protected transcripts. Reuse normal-target/new-target selection helpers and retained built-in binding metadata from #5773; do not rebuild credential selection traversal.

Source-ID changes already invalidate choices. Prove the ordinary choice writer persists SourceSecretID and that runtime rejects a changed profile source; then permit explicit creator repair for existing environment fields. Same-ID rotation remains valid. Overridden org defaults are not delivered/audited if absent from effective inputs; existing delivered history still restricts retained environments. Org refs require no grant, and old workspace grants cannot override central denial.

Exclude new personal choice kinds, provider API-key overrides, new automation modes/triggers, step-3 slots, and changes to scheduling cadence or transcript authority.

## Acceptance

1. Enabled-save/enablement validates org metadata as current fixed creator without reveal/use rows; launch/retry/recovery rechecks actual effective inputs and records the existing one-failed-run outcome on denial.
2. Continued normal tasks ignore unused current-template refs and validate actual retained task/session refs; new tasks use current creation selections despite stale continuation pointers.
3. Native persisted personal choices are invalidated by changed source ID, repairable by their creator, unaffected by same-ID rotation, and confined to existing env fields. Failed-run UI safely distinguishes no-session rejection from active restricted execution after reload.

## ASCII UI preview

Reuse [UI-03](plan.md#ascii-ui-preview) in the existing automation Tools/input and run detail surfaces, same desktop/phone order with wrapped copy. No new panel or override kind.

```text
Tools
Codex / TOKEN: saved personal choice needs repair.
[Repair choice] [Remove choice]
Run failed: Portal MCP / Authorization unavailable.
```

A new credential error opens the existing attention section once even if another Tools problem existed; manual collapse remains respected during later edits. A run rejected before session creation has no misleading active-run transcript/stop notice. A live revoked run retains independent stop controls.

## Likely files and dependencies

`apps/backend/internal/automation/{credential_choices,workspace_credential_grants,credentials}.go`, lifecycle automation credential bindings/environment/MCP validation, backendapp validator/binding reader, orchestrator launch/continuation handling; existing automation editor hooks/credential status and run conversation UI/locales. Task 03 provides runtime authority/ledger; preserve actual-input helper ownership and durable run flow.

## Verification

Propose `TestOrgSecretAutomationActualTarget` and `TestOrgSecretAutomationPersonalChoiceRepair`, extending existing persisted automation/Shared/MCP and initial-delivery suites. Use ordinary profile/automation/choice service writes, then read stored SourceSecretID and run normal validation/launch; hand-building a final binding struct is insufficient evidence for writer correctness.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/automation ./internal/backendapp -run 'OrgSecret|AutomationCredential|AutomationMCP|SharedSecret' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'OrgSecret|AutomationCredential|AutomationMCP|SharedMCPAutomation' -count=1 -timeout=10m)
(cd apps/web && pnpm exec vitest run components/automations)
(cd apps/web && pnpm run lint && pnpm run typecheck && pnpm run i18n:check)
git diff --check
```

Use allowed controls: inaccessible template-only B must not block reused A; inaccessible retained A must block; new tasks must use B. Include manual/scheduled occurrence semantics and existing unsupported-mode rejection. Browser runtime journeys and reload/attention regressions share task 05's planned files; avoid duplicate suites here.

## Results

Preserved existing automation mode, creator, actual-target and protected-run owners. `TestOrgSecretAutomationNativePersonalChoiceRepair` uses the ordinary automation writer and real profile store, observes persisted `SourceSecretID`, changes the direct default to an inaccessible org ID, proves invalidation, explicitly repairs through the native writer, rotates the same source ID and launches successfully through Manager with a mock agentctl. The actual executor request contains distinguishable personal agent and executor replacements and no org use. The final regression reads the persisted ExecutorRunning source pointer and resolves the real personal-only run adapter; recovery uses task-owned automation metadata because worker persistence filters those IDs. Focused checks passed (1.744s) and integrated race checks passed. Full automation race suite passed again (21.098s). Existing orchestrator automation regressions passed under race (3.385s). Frontend automation components passed 38 suites / 291 tests. No live automation or schedule was enabled. Kubernetes recovery's effective-choice regression is tracked in task 03.

### Required-command evidence at the initial Ship checkpoint

- `pnpm install --frozen-lockfile` (from `apps/`): passed before frontend checks.
- First filtered Go aggregate: exact invocation receipt was not retained. Full automation and backendapp race packages passed; native automation writer/launch regressions passed.
- Second filtered Go aggregate: exact invocation receipt was not retained. Focused lifecycle automation and orchestrator regressions passed, including the recorded 3.385s orchestrator check. Full lifecycle remains non-green as documented in task 05.
- `pnpm exec vitest run components/automations`: passed, 38 suites / 291 tests.
- `pnpm run lint`, `pnpm run typecheck`, `pnpm run i18n:check`: passed.
- `git diff --check`: passed. Task 06 records the review remediation and invalidated checks.
