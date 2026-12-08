---
id: "05-acceptance-docs"
title: "Journeys, docs, and handoff evidence"
status: done
wave: 5
depends_on: ["01-ownership-policy", "02-management-bindings", "03-runtime-admission", "04-automations"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
  - REQ-WORKSPACES-ORG-SECRETS-005
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.1
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-002.1
  - AC-WORKSPACES-ORG-SECRETS-002.2
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-002.4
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
  - AC-WORKSPACES-ORG-SECRETS-006.1
  - AC-WORKSPACES-ORG-SECRETS-006.2
  - AC-WORKSPACES-ORG-SECRETS-006.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 05: Journeys, docs, and handoff evidence

## Summary and scope

Extend the task-02 desktop/phone cases into integrated org-secret journeys, complete public docs/API-contract notes and existing spec cross-links, and replace the PR draft's planned Validation with actual evidence. Keep the agreed policy table and edge-case decisions concise and explicit in the description. Use the existing documentation coverage and browser procedures; no extra review framework.

Use isolated databases, synthetic credential values, and mock/loopback providers. Leave schedules/triggers disabled except native fixture-controlled occurrences. Cover administrator creation -> non-admin manager binding -> collaborator repo-free task -> actual receiver/use row -> rotation/revocation -> safe denied UI after reload. Include guest versus broad-org policy, selected-workspace guest admission, foreign tenant, long names/320px, keyboard/focus, and loaded-content accessibility.

Update `docs/public/team-access.md`, `automation-and-mcp.md`, `agents-and-profiles.md`, `executors.md`, and `organizations.md` only where the implementation changes or contradicts them. Describe migration, direct-default override repair, deletion restrictions, taskless behavior, use-implies-read, retained history, import/export, and downgrade limits. Extend existing related design/spec pointers without rewriting unrelated drafts. Current organizations docs overstate secret migration; correct that for the implemented org-owned path without claiming full tenancy isolation.

Exclude deployment, publishing a PR, external provider credentials, screenshots requiring live secrets, broad docs reorganization, and claiming upstream issue closure while step 3 remains.

## Acceptance

1. Desktop `org-secrets.spec.ts` and phone `mobile-org-secrets.spec.ts` prove saved management/binding and runtime denial/recovery histories through ordinary interfaces, with reload and correct attribution; existing personal/Shared journeys remain intact.
2. UI-01/02/03 match structural previews, including desktop alignment and 320px phone containment/44px controls, safe private-state redaction, accessible interaction, causal waits, and realistic accepted/deferred status copy.
3. Required checks run on the stable integrated tree; the plan/work-order results and future PR body distinguish local/hosted/source/deployment/live evidence and retain actual blockers. Public contracts and screenshots match implemented behavior.

## ASCII UI preview

Use the full [combined preview](plan.md#ascii-ui-preview) and task-02/task-04 excerpts; test these structures rather than screenshot-only similarity.

```text
Desktop: Input [Authorization] Secret [portal-development v] [Remove]
                                       Org / Selected workspaces
Phone:   Input
         [Authorization             ]
         Secret
         [portal-development       v]
         Org / Selected workspaces
```

Verify read-only org values versus permitted binding actions, missing refs, initial failure, and live revoked states as separate cases. Arm response waits before clicking, use accessible groups, and assert persisted failure after reload; do not hide defects with retries or sleeps. Restore intended fixture settings between cases.

## Verification

Run from repository root. The two org-secret files are proposed additions; reuse their fixtures for all journeys. The canonical runner builds fresh unless `--no-build` is explicitly selected after unchanged artifacts; do not reuse stale assets.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run e2e:run --host --project auth -- tests/auth/org-secrets.spec.ts --retries=0)
(cd apps/web && pnpm run e2e:run --host --project mobile-chrome -- tests/auth/mobile-org-secrets.spec.ts --retries=0)
(cd apps/web && pnpm run lint && pnpm run typecheck && pnpm run i18n:check)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
make test-e2e
git diff --check
```

Run affected full-package race checks once on stable integrated inputs if earlier work-order filters omitted affected behavior, including secrets/automation/backendapp/task service/remote-auth/MCP/proxy and lifecycle affected boundaries. Carry forward valid focused evidence instead of rerunning successful broad checks after doc-only changes. Record missing Postgres, resource timeouts, known base failures, and actual limits explicitly. Capture screenshots during the required journeys using synthetic data; provide at least one suitable HTTPS image in a future UI PR before publishing. Live MCP provider and Kubernetes transport stay unverified unless separately authorized and actually exercised.

## Files and dependencies

Existing fixture architecture, `apps/web/e2e/tests/auth/org-secrets.spec.ts`, `mobile-org-secrets.spec.ts`, shared org fixture helper only if reused, affected existing Shared journeys, public docs, specs/ADR/plan/work orders. Depends on tasks 01-04. During implementation consult repository `/e2e`, `/mobile-parity`, and `/docs-maintainer` guidance before their owned changes. No second fixture backend or bespoke permission test runner.

## Results

Public documentation updated in team-access (explanation), organizations (explanation/reference), agents-and-profiles, executors, automation-and-mcp (existing how-to/reference pages) and websocket-api (reference). README and screenshot catalog searched; their existing statements/media do not require replacement. No broad page reorganization or new diagram is needed: the owning policy table and links explain the added contract.

Spec validation, all-spec lint, 36 linter tests, 63 public-doc validator tests and 58 published pages passed. Final documentation reconciliation and the PR-description draft are complete. Focused desktop/320px browser runs passed with actual credential-consuming task processes, attribution and safe revoked prompt rejection. The canonical `make test-e2e` command failed and was stopped before all projects completed as detailed below; screenshot handling is recorded below. No hosted checks, deployment, external provider or live Kubernetes behavior is established.

Final-check environment: the first full backend race commands exposed macOS temporary-path alias failures (`/var` versus `/private/var`) in unrelated worktree fixtures. The same focused tests fail under the default path and pass under task-owned physical `TMPDIR=/private/tmp/kandev-org-secret-verification.Eq5EgS`. The final full command uses this physical path and writes `/tmp/org-secrets-final-backend-race.log`; no unrelated path-handling production changes were made. Initial broad failure output was truncated, so final logs are the authoritative complete diagnostic evidence.

Focused browser completion: final desktop and 320px phone org journeys both passed (16.9s / 19.5s; 54.3s runner total). Existing Shared manager/collaborator journeys passed separately on the same relevant behavior (2/2). The org journeys exercise administrator creation, explicit sharing confirmation, non-admin manager native repository/MCP bindings and persisted reload, profile selectors, actual repo-free task process env delivery, actor/input usage, policy narrowing, marked known-unsent rejection and retained draft, plus rejection again after reload. Initial-load failure preserves the dirty draft. The final retry classifier has marked/unmarked replay controls in 66 focused frontend tests.

The primary session visually inspected desktop editor and phone editor/repository screenshots: aligned desktop controls, stacked contained phone controls, readable policy and no document overflow. Synthetic captures and raw logs/traces remain local-only; desktop/phone HTTPS screenshots are published separately in the PR. No real credential or live provider is shown.

Full task-handler race suite passed (142.120s), including native pre-acceptance rejection versus persisted replay. Final changed-Go lint passed across all changed packages after the adapter validation extraction; the late handler and identity-context packages also passed their focused lint reruns with zero issues. SQLguard passed. The final canonical E2E command failed and was stopped before all projects completed, as detailed below. An earlier intentional pre-repair run was also stopped; neither run establishes a full pass.

Broad browser check limitation: the final `make test-e2e` run passed routing (9/9, 38.5s) and completed auth (63 passed, 3 failed, 2 skipped, 5.7m). Org desktop and existing Shared cases passed in auth. Failures: `coordinator-watch-projects-reader.spec.ts` omits required `task_agent_profile_id`; `plugin-personal-settings.spec.ts` attempts to reinstall an existing fixture version in its isolated `.kandev/plugins` directory; `plugin-settings-member.spec.ts` expects `Ctrl+Alt+P` while macOS renders `⌘+⌥+P`. The fixture files and relevant owners are unchanged from the pinned baseline; these browser failures were not rerun on a separate baseline browser. The suite was stopped during its 3,565-case Chromium project after 18 passing cases because it was already red and the remainder was disproportionate to this change. Therefore the canonical command is **failed/incomplete**, not passed. Substitute verification used the source-affected Chromium/mobile inventory with ordinary worker limits, as detailed next. Raw partial log: `/tmp/org-secrets-canonical-e2e.log`. Product requirements remain unchanged.


Final affected-browser results: the 49-file inventory selected 71 Chromium and 72 mobile cases with zero discovery errors. Chromium initially passed 69/71 in 7.5 minutes; the remaining two cases reproduced and then passed after causal test-only readiness fixes (2 passed in 32.9s). The executor mode test now waits for its enclosing fieldset to enable before keyboard input; the pending-MCP test waits for agent output proving prompt preparation accepted the original setup before editing it. Existing behavior assertions remain. Production source was unchanged during these runs.

Mobile completed with 71 passed, 1 failed, 0 skipped in 10.3 minutes. The plugin profile creation case timed out at the first invalid-form Create action after its name became blank. That same case passed unchanged in isolation with tracing enabled (13.9s). No repair or baseline claim is made: the original intermittent form-initialization failure remains a verification gap. The org journey and personal/Shared/MCP/automation siblings passed. Full logs, the isolated trace, synthetic failure screenshot and causal readiness analysis remain local-only; this Results section retains the consequential observations. An isolated pass does not establish a clean mobile batch.

Final frontend oxlint and direct TypeScript checks passed after the two readiness edits; formatter and E2E sleep lint passed. Final spec validation (489 decisions / 2,252 specifications), all-spec lint, public-doc validation (58 pages) and diff whitespace checks passed. Earlier validator unit suites remain valid because their source did not change. Independent correctness, conformance and simplicity review findings are resolved in the owning work-order Results. The original step-2 outcome is implemented with local native/browser evidence; full-suite gaps remain explicit and the PR publishes HTTPS UI images separately from its source branch. The initial Ship checkpoint did not commit or publish; the follow-up request authorizes PR delivery and AI-review remediation.

Cleanup: all managed browser/fixture runners exited, the isolated PostgreSQL container and baseline comparison worktree were removed, and the task-owned physical TMPDIR was removed after scoped process verification. Raw synthetic evidence remains local-only outside the published source tree.

Publication preparation: the contribution-guideline review corrected the personal-only Copy/Move description and qualified unverified browser baseline claims. Raw logs, traces, screenshots and the PR-description staging draft are excluded from the source branch. Fresh desktop and 320px phone org journeys passed again (17.4s / 21.6s); separately published immutable screenshot URLs were anonymously verified against their compressed files. The primary and contribution reviewer agree publication is appropriate for review, with the documented suite gaps retained.

### Required-command evidence at the initial Ship checkpoint

| Required command | Recorded result |
| --- | --- |
| `pnpm install --frozen-lockfile` from `apps/` | Passed before frontend checks |
| Org desktop E2E file | Passed; 16.9s case, and 17.4s publication refresh |
| Org 320px phone E2E file | Passed; 19.5s case, and 21.6s publication refresh |
| Web `lint`, `typecheck`, `i18n:check` | Each passed |
| `python3 scripts/list-docs.py validate` | Passed: 489 decisions / 2,252 specifications |
| `python3 scripts/lint-spec-files.test.py` | Passed: 36 tests |
| `python3 scripts/lint-spec-files.py --all` | Passed |
| `node scripts/validate-public-docs.mjs` | Passed: 58 pages |
| `make test-e2e` | Failed/incomplete; failures and stopped sweep recorded above |
| `git diff --check` | Passed |

The initial process-value assertion is superseded under task 06: repository-free launch skips setup scripts, so preparation success did not prove delivery. The corrected journey reads the existing actual child-process environment receipt, with a wrong-value failure control. The final review-remediation results supersede that part of the initial browser evidence.
