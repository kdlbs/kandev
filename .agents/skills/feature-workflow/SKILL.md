---
name: feature-workflow
description: Route assigned feature phases to planning, implementation, review or delivery checks.
---

# Feature workflow

Read the current assignment and the original request. Follow the row that
describes the work requested now. Load only its reference and the applicable
skills before starting the phase. Inspect the tool output. If it is
discarded or truncated, read the missing sections before acting. Report
unavailable guidance. To implement reviewed work orders, skip the `fix`, `spec`
and `plan` skills unless the orders are missing or wrong. The prompt-precedence
gate in spec-driven-development owns implementation authorization; step labels
and plan status alone do not grant it.

| Responsibility | Read | Outcome |
|---|---|---|
| Create a requested plan package | [Analysis](references/analysis.md) | Reviewable design package and verification scenarios |
| Implement approved work or correct a finding | [Implementation](references/implementation.md) | Tested changes and current proof |
| Open an authorized PR before review and start CI | [Pre-review publication](references/ci.md) | Confirmed PR head and pending checks |
| Independently review and validate the implementation | [Review](references/review.md) | Reviewer verdict and reproducible findings |
| Publish reviewed work and address feedback | [Delivery](references/delivery.md) | Verified PR and remaining limitations |

The assigned step's instructions decide who edits, reviews, pushes and approves.
Where they differ from the defaults in these references, follow the step.
Quality checks and required CI still apply.

For a stale approval or a request to recheck during delivery, load
[renewing approval](references/renewal.md). Confirm the active step before
acting on a resumed session. Use the existing reviewer and delivery sessions.

Use the [evidence handoff](references/evidence-handoff.md) to transfer results
between phases. The workflow controls session selection, transitions and
communication. Work in the assigned session. Never create a worker, change
workflow settings or infer permission to message, publish or merge.

On entry and after a correction, reconcile the assignment with the
[decision history](references/evidence-handoff.md#requirement-changes).
Before calling `step_complete_kandev`, check the current phase, ownership
and latest instructions. Require fresh passing results for the current
inputs. A failure, missing proof, pending correction or explicit stop means
**report status without signaling completion**. Never signal to report a
blocker. A signal can outlive a turn. If one is already pending when work
changes, flag it to the coordinator and verify the actual step before
continuing. A later message does not cancel it.

For Implement, require the entire `handoff --phase implement` check to return
`action=complete`. For Delivery, require `handoff --phase delivery` with the
approved report. A failed implementation gate never permits a completion
signal. During a Review correction loop, only the assigned reviewer may pass
the corrected inputs.

In a single conversation, apply the same checks to each requested phase.
Distinguish a fresh check by the same agent from independent agent review.
If independence is required and unavailable, report the gap. A standalone
implementation request does not add a separate review phase. Respect narrower
instructions such as a code-only review and disclose the resulting QA gaps.
