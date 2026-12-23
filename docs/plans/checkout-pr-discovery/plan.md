---
created: 2026-12-22
status: done
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCOVERY-001
  - REQ-INTEGRATIONS-CHAT-PR-002
system_design:
  - ../../specs/integrations/system-design/github-pr-discovery-health.md
  - ../../specs/integrations/system-design/chat-pr-links.md
legacy_specs: []
---

# Implementation Plan: Discover PRs from secondary checkouts

## Overview

On December 22, the plugin push at 20:54:20 UTC carried the basename
`kdlbs-kandev-plugin-session-cost-feature-investigate-token-co-9dc`.
The active checkout mapped it to `kdlbs/kandev-plugin-session-cost`, but
`resolvePushRepo` compared the tag against the display name and its prefix.
The repository ID was empty. The plugin watch in a different session stayed
on an older branch. Core #6103 was found at 20:54:53. The agent issued no
explicit link calls for either URL. Plugin #26 was absent from task storage.
The fixup also preserves watches for other active branches of the same
repository, makes watch repoints conditional on the searching state, and keeps
push detection retryable after temporary checkout-inventory or task-repository
lookup errors.

## Scope

Restore [discovery](../../specs/integrations/requirements/github-pr-discovery-health.md)
and reinforce [registration](../../specs/integrations/requirements/chat-pr-links.md).
Existing requirements cover both failures. Leave historical rows, explicit
unlinks, automation authority, polling intervals and rendered UI unchanged.
Publication is deferred to the assigned PR step.

## Technical approach

First route named events through the active session checkout mapping in
`event_handlers_github.go`. Use the exact basename logic in
`event_handlers_git.go` without its single-row fallback. A slash replacement
alone can collide with another repository. Keep the existing provider lookup
and the post-push retry path even when another session owns an old watch.
Preserve searches for active checkout branches and update stale watches only
while they remain searching. Re-arm push detection after temporary resolution
errors, without routing ambiguous names. Then reinforce the existing system
prompt at PR creation and fixup.

| Event | Resolution | Proof |
| --- | --- | --- |
| GitHub push, status or switch | Attached checkout ID and live branch | Two task links after retry |
| GitLab push | Same resolver, existing provider dispatch | Zero GitHub calls |
| Empty or legacy tag | Primary or unique legacy match | Resolver controls |
| Ambiguous or detached checkout | No provider action | Negative controls |

## Tests

Order 01 covers discovery .4 and .7 through resolver, active-branch, race and
retry tests, and .1 through a delayed second PR and independent task readback.
Order 02 covers chat PR 002.1 through a two-URL workflow rehearsal, including a
same-repository fixup without plan-update authorization, and the prompt test.
Commands and evidence are in each order.

## E2E tests

Nonvisual. Verify the task association collection consumed by the existing menu.
No markup, interaction or viewport change requires browser previews.

## Work orders

- [x] [Task 01: Resolve checkout events](task-01-checkout.md)
- [x] [Task 02: Reconcile work URLs](task-02-registration.md)

## Verification results

The focused orchestrator and prompt tests and changed-file Go lint passed. The delayed secondary-checkout regression saves both repository-scoped links exactly once. Added coverage verifies deleted-link tolerance, retry re-arming after transient inventory and task-link errors, active-branch watch ownership and a concurrent PR-promotion race. The registration walkthrough covers same-repository fixups, multiple URLs, background URLs and incomplete or unavailable readback. See the work orders for commands and evidence.

## Risks

A guessed repository could link unrelated work. A prompt alone cannot ensure
agent compliance. Verify automatic discovery independently of agent actions.
