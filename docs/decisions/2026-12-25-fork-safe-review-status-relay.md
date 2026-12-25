# ADR-2026-12-25-fork-safe-review-status-relay: Separate review signals from status writes

**Status:** accepted
**Date:** 2026-12-25
**Area:** infra, workflow

## Context

GitHub limits `GITHUB_TOKEN` permissions for public-fork review events. A
`pull_request_review` workflow cannot reliably write the required candidate
status, even when the workflow declares `statuses: write`. Requiring a push or
another full-CI request after each approval or dismissal would leave stale
same-head status behind.

## Decision

Use a two-workflow relay. The `pull_request_review` signal workflow has no
repository permissions, checks out no source, executes no candidate code, and
uploads the server-provided PR number and source-head SHA as a short-lived
artifact. A base-controlled `workflow_run` publisher accepts artifacts only
from the expected signal workflow identity and path. It treats those values
only as locators, fetches the live open PR, cross-checks the captured SHA
against any available association and current source head, re-reads current
review history, then publishes under the source-head serialization lock. It
never uses the review workflow run's base SHA as the PR head. A signal for a
superseded head does not publish on its replacement. A workflow-run PR
association is not a substitute for the event-time artifact because it is not
guaranteed to preserve the review event's source head; if the artifact is
missing, fail visibly with manual reconciliation instructions. The publisher
does not subscribe to its own runs and uses `queue: max` so a queued failed
hold cannot be replaced by a later same-head event.

Observe the relay on real Kandev PRs after the workflow reaches main. Retain
automatic verification during observation and verify the repository event
policy and publisher before enforcement. No separate repository or fork is
required. Keep independent review protection. Trusted manual reconciliation remains
the recovery path for a missing or failed signal. A failed-signal hold survives
unrelated same-head events and CI completions; only an explicit trusted manual
dispatch may clear it. If the publisher cannot verify the current hold state,
it keeps the gate pending.

## Consequences

Review eligibility can be recalculated without granting write permissions to
the fork-triggered event. The design adds one metadata-only workflow and a
short-lived artifact dependency. A failed completed signal with an
independently attributable current PR head forces the status pending; a signal
that cannot be safely attributed fails visibly with manual reconciliation
instructions. The publisher must validate live repository and head state,
reject conflicting PR associations, and never execute or trust the artifact
as a verdict. Only synchronize cleanup receives `actions: write`.

## Alternatives considered

- Granting `statuses: write` to the review-event workflow does not override
  GitHub's read-only token restriction for fork-originated events.
- A `pull_request_target` review trigger is not available, and a privileged
  comment or dispatch bridge would add an unnecessary write-capable parser.
- Inferring the PR from a review workflow run's head SHA is unreliable because
  review runs can have empty PR associations and identify the base repository.
