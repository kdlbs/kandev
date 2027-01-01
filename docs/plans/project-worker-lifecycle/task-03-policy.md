---
id: "03-policy"
specification_version: 1
title: "Verify coordinator delegation policy"
status: in_progress
wave: 3
depends_on: ["02-reports"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.3
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
---

# Task 03: Verify coordinator delegation policy

## Summary

Project settings covers launch, resume, switch, unsupported. Verify each case independently.

## In scope

Use --available-tools with verified scoped names, --disable-builtin-mcps
and --deny-tool shell write. Reject profile CLIFlags and persisted grants.
Set AutoApprovePermissionsOverride=false, deny unrecognized requests and
require verified effective tools before prompt and after reconnect. Keep
enforced unavailable if ACP ignores the filters. Replace the idle process
on mode changes and restrict evidence to notes and reports.

## Out of scope

Changes to ordinary task lifecycle or Office policy.

## Acceptance

- AC-PROJECTS-WORKERS-001.3 requires the following outcome. Only worker executes, coordinator can delegate, unsupported start and resume preserve draft and submit nothing.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-PROJECTS-WORKERS-001.3

```text
UI-03 Project settings
Desktop  [Settings | Delegation [Advisory / Enforced]]
Phone    [Back | Project settings] fixed
         [Delegation | Unavailable reason] scroll
         [Save] fixed
Busy: finish turn first. Unsupported: retain draft.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/projects/workers.go",
    "apps/backend/internal/mcp/server/project_tools.go",
    "apps/web/e2e/tests/projects/agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/agent-projects-fixture.ts",
    "apps/backend/internal/agent/agents/copilot_acp.go",
    "apps/backend/internal/agentctl/server/process/manager_permission_policy.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/projects/launch_policy_test.go",
    "apps/backend/internal/projects/context_store.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/projects/model.go",
    "apps/backend/internal/projects/policy_test.go",
    "apps/web/components/agent-projects/agent-project-form-fields.tsx",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts",
    "apps/web/lib/api/domains/agent-projects-api.ts",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts",
    "apps/web/src/locales/en/projects.json",
    "apps/web/src/locales/fr/projects.json",
    "apps/web/src/locales/ja/projects.json",
    "apps/web/src/locales/ko/projects.json",
    "apps/web/src/locales/pseudo/projects.json",
    "apps/web/src/locales/pt-pt/projects.json",
    "apps/web/src/locales/zh-cn/projects.json",
    "apps/web/src/locales/zh-hk/projects.json",
    "apps/web/src/locales/zh-tw/projects.json"
  ],
  "scenarios": [
    {
      "id": "policy-launch",
      "ac": [
        "AC-PROJECTS-WORKERS-001.3"
      ],
      "owner": "03-policy",
      "setup": "qualified host ACP",
      "action": "attempt native command, read notes and delegate",
      "expected": "no native execution, scoped calls succeed, worker can execute",
      "check": "TestProjectPolicyLaunch and Playwright policy-launch",
      "surfaces": [
        "desktop/policy-launch",
        "phone/policy-launch"
      ]
    },
    {
      "id": "policy-resume",
      "ac": [
        "AC-PROJECTS-WORKERS-001.3"
      ],
      "owner": "03-policy",
      "setup": "saved enforced session",
      "action": "change binary or inject --allow-all-tools and resume",
      "expected": "no provider prompt or downgrade",
      "check": "TestProjectPolicyResume and Playwright policy-resume",
      "surfaces": [
        "desktop/policy-resume",
        "phone/policy-resume"
      ]
    },
    {
      "id": "policy-switch",
      "ac": [
        "AC-PROJECTS-WORKERS-001.3"
      ],
      "owner": "03-policy",
      "setup": "busy advisory coordinator",
      "action": "change mode while busy then when idle",
      "expected": "busy refused and fresh session after idle switch",
      "check": "TestProjectPolicySwitch and Playwright policy-switch",
      "surfaces": [
        "desktop/policy-switch",
        "phone/policy-switch"
      ]
    },
    {
      "id": "policy-unsupported",
      "ac": [
        "AC-PROJECTS-WORKERS-001.3"
      ],
      "owner": "03-policy",
      "setup": "unverified ACP route",
      "action": "select enforced on create",
      "expected": "reason visible and draft preserved",
      "check": "TestProjectPolicyUnsupported and Playwright policy-unsupported",
      "surfaces": [
        "desktop/policy-unsupported",
        "phone/policy-unsupported"
      ]
    }
  ]
}
```

## Verification

- AC-PROJECTS-WORKERS-001.3 `policy-launch` with qualified host ACP. Attempt native command, read notes and delegate. Expect no native execution, scoped calls succeed, worker can execute. Verify via TestProjectPolicyLaunch and Playwright policy-launch.
- AC-PROJECTS-WORKERS-001.3 `policy-resume` with saved enforced session. Change binary or inject --allow-all-tools and resume. Expect no provider prompt or downgrade. Verify via TestProjectPolicyResume and Playwright policy-resume.
- AC-PROJECTS-WORKERS-001.3 `policy-switch` with busy advisory coordinator. Change mode while busy then when idle. Expect busy refused and fresh session after idle switch. Verify via TestProjectPolicySwitch and Playwright policy-switch.
- AC-PROJECTS-WORKERS-001.3 `policy-unsupported` with unverified ACP route. Select enforced on create. Expect reason visible and draft preserved. Verify via TestProjectPolicyUnsupported and Playwright policy-unsupported.

Capture before/after screenshots at 1440px and 390px for each rendered case. Record IDs, state transitions and redacted logs. Check the failure in Risks.

Live qualification on an isolated authenticated host with the managed binary
at COPILOT_BIN follows these checks. Record version, digest and effective ACP
catalog before sending any project input. Use a disposable checkout. Launch
through Kandev and ask both coordinator and worker to create a marker via
shell. Only the worker marker may exist. Verify note save and worker follow-up.
Restart and resume, repeat with a fresh marker, then inject --allow-all-tools
and assert zero submitted prompts. Retain redacted launch and permission logs.
If the catalog cannot be verified leave enforced disabled and report the gap.

```bash
"$COPILOT_BIN" --version && sha256sum "$COPILOT_BIN"
"$COPILOT_BIN" --help && "$COPILOT_BIN" help permissions
(cd apps/backend && go test -tags fts5 -count=1 ./internal/projects ./internal/agent/agents ./internal/agentctl/server/process ./internal/orchestrator/executor)
(cd apps/web && pnpm test lib/state/slices/agent-projects && pnpm lint && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/projects/)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/projects/)
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/projects/workers.go`
- `apps/backend/internal/mcp/server/project_tools.go`
- `apps/web/e2e/tests/projects/agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/agent-projects-fixture.ts`
- `apps/backend/internal/agent/agents/copilot_acp.go`
- `apps/backend/internal/agentctl/server/process/manager_permission_policy.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/projects/launch_policy_test.go`
- `apps/backend/internal/projects/context_store.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/projects/model.go`
- `apps/backend/internal/projects/policy_test.go`
- `apps/web/components/agent-projects/agent-project-form-fields.tsx`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts`
- `apps/web/lib/api/domains/agent-projects-api.ts`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts`
- `apps/web/src/locales/en/projects.json`
- `apps/web/src/locales/fr/projects.json`
- `apps/web/src/locales/ja/projects.json`
- `apps/web/src/locales/ko/projects.json`
- `apps/web/src/locales/pseudo/projects.json`
- `apps/web/src/locales/pt-pt/projects.json`
- `apps/web/src/locales/zh-cn/projects.json`
- `apps/web/src/locales/zh-hk/projects.json`
- `apps/web/src/locales/zh-tw/projects.json`

## Dependencies

02-reports

## Risks

A provider can expose native execution after reconnect. Record effective tool lists and attempted calls.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md).
Use the PR fixture and current task queue tests.

## Results

Implemented advisory mode, eligibility checks and guarded launch and
resume. Policy tests use controlled routes. This environment has no
qualified live Copilot ACP route, so enforced mode stays unavailable.
Live capability and reconnect evidence remains outstanding.
