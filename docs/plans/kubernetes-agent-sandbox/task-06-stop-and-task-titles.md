---
id: "06-stop-and-task-titles"
title: "Keep stopped Sandboxes paused and label task links"
status: done
wave: 6
depends_on: ["05-cluster-parity"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.4
  - AC-EXECUTORS-K8S-SANDBOX-001.6
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Keep stopped Sandboxes paused and label task links

## Evidence

On the isolated fixture, the inline Sandbox session stopped at 18:17:22. A new Kubernetes execution bootstrapped at 18:17:24. The existing terminal reconnected to it without a user choosing Resume. The environment terminal WebSocket calls a get-or-create path on attachment, so a reconnect can start replacement compute. The prior cluster coverage used a forced stop without keeping a browser terminal open. The user confirmed that the workspace file survived resume.

The Active sessions response returns task IDs. The desktop table displays a shortened ID, and the phone card also uses IDs. Both links already target the correct task.

## Implementation

1. Preserve authorization for terminal access. Separate passive attachment and automatic default-terminal setup from intentional workspace activation. Check the passive path at the Sandbox transition boundary, including reconnects that overlap final Stop. Keep explicit Resume and explicit terminal open available, and retain the plain Pod path and sibling behavior. Start from the environment terminal handler, workspace execution and materialization paths, and Sandbox lifecycle transition guard. Update existing terminal hooks only where automatic attachment or creation needs a different request.
2. Resolve the task title after task authorization for live and retained rows. Share the title lookup logic where practical. Use the existing task ID for the destination, and use the title for the desktop link and phone card, including its accessible name. Cover missing titles with a compatible ID fallback. Keep session identifiers in the existing details.

## Acceptance and verification

- Extend the Kind scenario to keep an ordinary terminal attach active or retrying across the same non-forced Stop used by the UI. Use the controller observation and Pod identity to prove no replacement appears during reconnect. Then verify that intentional Resume restores the same volume and its uncommitted file. Keep the existing sibling and plain Pod assertions.
- Extend inventory tests for authorized live and paused titles and the existing denied-task case. Extend the profile browser cases to look for task titles and check the link destination at desktop and phone widths. Include a long title in the phone check.

Run from the repository root. Use the existing 10 GiB systemd memory limit for heavy local runs.

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/kubernetes ./internal/agent/handlers ./internal/gateway/websocket)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'Kubernetes|GetOrEnsureExecutionForEnvironment' -timeout=90s)
cd apps
pnpm --filter @kandev/web test lib/api/domains/kubernetes-api.test.ts components/settings/kubernetes-sessions-card.test.tsx hooks/domains/session/use-ensure-default-terminal-ordinary.test.ts
pnpm --filter @kandev/web e2e:run --host --project=chromium kubernetes-sandbox-profile
pnpm --filter @kandev/web e2e:run --host --project=mobile-chrome kubernetes-sandbox-profile
KANDEV_E2E_CONTAINERS=1 pnpm --filter @kandev/web e2e:run --host --project=containers kubernetes-agent-sandbox
```

## ASCII UI preview

UI-06 covers Active sessions after final Stop in the [plan](plan.md#ascii-ui-preview).

```text
Desktop table
  Task                   Session    Status
  Review Inline Sandbox  ea9fb21e   Sandbox: Paused

Phone card
  Review Inline Sandbox
  Session: ea9fb21e
  Sandbox: Paused
```

The desktop task title is the link. The phone card keeps its existing touch target and scrolls with the page. Other controls remain in the existing layout.

## Results

The focused Kubernetes, shell handler, terminal gateway and lifecycle Go checks passed. The full lifecycle package reached its ten-minute timeout during the legacy confirmed-mode suite.

All 27 focused web tests passed. The desktop and phone Playwright cases passed on the rebuilt web bundle. A browser check against the isolated Tailscale instance confirmed that both layouts display the task title and link to the original task ID.

The fresh Kind run passed. A non-forced Stop removed the Pod while an ordinary terminal was open. A new WebSocket connection for that terminal was rejected, and the workspace volume kept its UID. Reset preserved the paused workspace. Explicit terminal creation then brought up replacement compute, and session resume retained the uncommitted file. The same run exercised the Pod control, named template, warm worker, private Git access, and cleanup. The focused browser and Kind runs reused prebuilt artifacts and skipped the unrelated global artifact freshness checks. The runners and the Kind control-plane container had 10 GiB systemd memory limits with swap disabled.
