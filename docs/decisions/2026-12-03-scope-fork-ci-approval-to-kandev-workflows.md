# ADR-2026-12-03-scope-fork-ci-approval-to-kandev-workflows: Scope fork CI approval to Kandev workflows

**Status:** proposed
**Date:** 2026-12-03
**Area:** backend, GitHub, security

## Context

GitHub can hold public fork CI until a maintainer allows an Actions run to
start. Kandev already detects this state. A workspace maintainer wants selected
review workflows to handle the approval on eligible linked PRs.

## Decision

A workspace manager can grant this authority by saving an explicit opt-in on a
Kandev workflow. A task's current workflow and PR link must authorize the
operation in the workspace's GitHub repository scope. The server verifies the
current PR head and exact run before using the workspace automation connection
to approve it. The PR popup shows the source of the policy.

## Consequences

- Existing and newly created workflows start with approval off.
- Opt-in authorizes eligible runs when PR sync detects the hold on a linked PR.
  Maintainers can use the existing GitHub PR trigger filters to control which
  contributions enter that workflow automatically.
- The workspace automation credential must be allowed to approve Actions runs
  on the base repository. Each approval targets one run ID and uses the
  provider's fork approval operation.

## Alternatives considered

- **Workspace-wide default.** One setting applies to unrelated workflows and
  makes the scope difficult to see from a PR.
- **Agent prompt or PR-level switch.** An agent prompt gives a task agent the
  approval decision. A PR-level switch requires repeated setup for each PR.

## Related design

- [GitHub fork CI auto-approval](../specs/integrations/system-design/github-fork-ci-auto-approval.md)
