---
name: feature-workflow
description: Route an assigned feature development phase by responsibility. Use for feature planning, implementation with evidence, independent validation, or reviewed delivery even when the workflow prompt names no skills.
---

# Feature workflow

Read the current assignment and the original request. Follow the row that
describes the work requested now. Load only its reference and the applicable
skills before starting the phase. If any required guidance is unavailable,
report the gap before proceeding. Step names, model names and the existence
of a plan confer no authority.

| Responsibility | Read | Outcome |
|---|---|---|
| Create a requested plan package | [Analysis](references/analysis.md) | Reviewable design package and verification scenarios |
| Implement approved work or correct a finding | [Implementation](references/implementation.md) | Tested changes and current proof |
| Independently review and validate the implementation | [Review](references/review.md) | Reviewer verdict and reproducible findings |
| Publish reviewed work and address feedback | [Delivery](references/delivery.md) | Verified PR and remaining limitations |

Use the [evidence handoff](references/evidence-handoff.md) to transfer results
between phases. The workflow controls session selection, transitions and
communication. Work in the assigned session. Never create a worker, change
workflow settings or infer permission to message, publish or merge.

In a single conversation, apply the same checks to each requested phase.
Distinguish a fresh check by the same agent from independent agent review.
If independence is required and unavailable, report the gap. A standalone
implementation request does not add a separate review phase. Respect narrower
instructions such as a code-only review and disclose the resulting QA gaps.
