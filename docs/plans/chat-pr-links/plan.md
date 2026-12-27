---
created: 2026-12-14
status: done
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
  - REQ-INTEGRATIONS-CHAT-PR-002
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
legacy_specs: []
---

# Chat PR links

## Overview

Deliver cards independently so existing conversations benefit immediately.
Then verify agent registration against the same two-repository conversation.

## Scope

Include GitHub chat links and current-task observations. Exclude picker,
queue, historical writes, checkout changes and new provider support.

## Technical approach

Share Markdown destination extraction between user and assistant messages. Extend the existing URL parser with strict chat validation, reuse scoped PR data and localize all new labels.

Adapt the URL input and agent guidance from #4808. Resolve workspace identity on the server, persist an observation source in github_task_prs, protect read-only operations and project the linked set through useTaskPR. Update explicit MCP specs and public tool documentation.

| Provider | Transport and identity | Behavior and evidence |
| --- | --- | --- |
| GitHub | Markdown HTTPS URL | Identity fallback in chat-pr-cards tests |
| GitHub | MCP observation URL resolved to repository ID and number | Register or fail closed in TestPRObservation |
| GitHub and GitLab | Existing explicit MCP fields | Keep attachment rules in task_change_request_tools_test.go |
| Other hosts | Ordinary Markdown | Preserve links without provider calls |

## ASCII UI preview

### UI-01 Chat below a completed message

```text
Both PRs are ready. [Core] [Website]
[ kdlbs/kandev #5887   Open   Checks passed ]
[ Release highlights                        ]
[ kdlbs/landing #199                        ]
```

Keep prose and stack links in the scrolling conversation. The second card
shows loading or unavailable metadata. On phones wrap state and checks onto
the next line within the same tap target. Labels are illustrative. Verify
keyboard focus, wrapping and replay for AC-INTEGRATIONS-CHAT-PR-001.1 and AC-INTEGRATIONS-CHAT-PR-001.2.

### UI-02 Task header after registration

```text
[2 PRs v]
  kdlbs/kandev #5887   Open
  kdlbs/landing #199   Open
```

Reuse the task menu and phone disclosure. Each row opens the matching PR.
After unlink the existing single shortcut remains. Verify AC-INTEGRATIONS-CHAT-PR-002.2
and AC-INTEGRATIONS-CHAT-PR-002.3 with the menu open and after reload.

## Tests

- AC-INTEGRATIONS-CHAT-PR-001.1 and AC-INTEGRATIONS-CHAT-PR-001.2 in chat-pr-cards.test.tsx, “preserves prose and deduplicates links” and “renders identity on lookup failure”.
- AC-INTEGRATIONS-CHAT-PR-002.1 in sysprompt/task_change_request_test.go, TestRegistrationGuidance and mcp/server/task_change_request_tools_test.go, TestObservationURL.
- AC-INTEGRATIONS-CHAT-PR-002.2 and AC-INTEGRATIONS-CHAT-PR-002.3 in github/service_pr_unwatched_test.go, TestPRObservation with authorization, concurrent discovery, persistence, detach and automation cases.

## E2E tests

Run each under apps/web/e2e/tests/chat in chromium and its mobile-prefixed
counterpart in mobile-chrome. Use deterministic provider fixtures.
- chat-pr-cards.spec.ts covers UI-01, live and replayed Markdown, duplicate links, code, long labels and failed metadata.
- task-pr-observations.spec.ts covers UI-02 and AC-INTEGRATIONS-CHAT-PR-002.1 with a scripted agent registering both example PRs, checking the linked set, skipping a third reference, reloading and unlinking one.

## Work orders

- [x] [Render GitHub cards in chat](task-01-chat-cards.md)
- [x] [Register and surface agent work](task-02-register-work.md)

## Verification results

Implementation and verification completed on 2026-12-14.

- Backend: `go test -trimpath -tags fts5 ./internal/sysprompt ./internal/mcp/handlers ./internal/mcp/server ./internal/github ./internal/backendapp ./internal/orchestrator ./internal/task/handlers -count=1` passed.
- Web: `pnpm run typecheck`, targeted Vitest (`chat-pr-cards.test.tsx`, `task-github-pr-url.test.ts`, `pr-topbar-button`), changed-file Oxlint with `--deny-warnings`, `pnpm run i18n:check`, and `pnpm run i18n:ratchet` passed.
- Browser: Playwright passed on `chromium` and `mobile-chrome` for `chat-pr-cards` and `task-pr-observations`.
- Docs and hygiene: `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check` passed.

## Risks

Streaming may duplicate links or expose stale provider data after switching workspaces.

Branch detection may race with registration or restore a detached association. Test source preservation and suppression across restart.
