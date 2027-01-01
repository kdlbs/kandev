---
status: current
system: platform
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-001
  - REQ-PLATFORM-AGENT-VERIFICATION-002
  - REQ-PLATFORM-AGENT-VERIFICATION-003
  - REQ-PLATFORM-AGENT-VERIFICATION-004
  - REQ-PLATFORM-AGENT-VERIFICATION-005
---

# Agent verification system design

## Purpose and boundaries

Platform coordinates local evidence across skills. Existing product specifications own behavior. The PR screenshot check covers presence only. Preserve opt-in broad audits, explicit implementation authorization and sequential execution.

## Requirement mapping

- REQ-PLATFORM-AGENT-VERIFICATION-001 maps to [Review usability and visual quality](#review-usability-and-visual-quality).
- REQ-PLATFORM-AGENT-VERIFICATION-002 maps to [Resume and verify work orders](#resume-and-verify-work-orders).
- REQ-PLATFORM-AGENT-VERIFICATION-003 maps to [Resolve execution order](#resolve-execution-order).
- REQ-PLATFORM-AGENT-VERIFICATION-004 maps to [Exercise isolated journeys](#exercise-isolated-journeys).
- REQ-PLATFORM-AGENT-VERIFICATION-005 maps to [Preserve trustworthy evidence](#preserve-trustworthy-evidence).

## Review usability and visual quality

Both skills load one shared review guide for changed user journeys. Apply it in the owning SDD check too, even when the broad skills are not invoked. For nonvisual changes record why it does not apply. Reuse matching current captures after inspecting them. Exercise interactions directly or inspect a recording paired with assertions. A still cannot establish focus order or interaction cost.

Start from the user's entry point. State the goal, identify the apparent primary action, walk the shortest discoverable path and describe any unnecessary choice, repeated input, jargon, hidden action or unclear success and recovery feedback. Check keyboard focus, touch reach and whether a first-time user can safely back out. Compare with the prior flow when making simplification claims.

Inspect actual rendered desktop and applicable phone views, including affected loading, empty, error, success and long-content states. Compare hierarchy, grouping, typography, spacing, alignment, contrast, density and consistency against adjacent Kandev surfaces. Check zoom, wrapping, scrolling, clipping, obscured controls and changed themes where relevant. Identify the focal point and any competing emphasis. Explain what makes the result easy or difficult to scan.

Record viewport, state, evidence location, observation, user consequence and separate usability and visual judgments. Block acceptance for meaningful friction or defects. Offer optional polish separately. Rerun affected views after fixes. Missing evidence is blocked. No aesthetic score or automatic approval from pixel comparisons.

## Resume and verify work orders

The plan template associates each required scenario with an AC, fixture, action, expected observable outcome and exact command or inspection procedure. Use the narrowest sufficient check. For persistence read back independently, for async actions observe the consumer, for performance compare matched measurements. Reuse lifecycle evidence and existing E2E results. Assign UI inspection once to the integrated journey.

Work orders retain pending, in_progress and done plus paused with reason and cancelled with explicit scope disposition. Replace Resume on progress before handoff or interruption. Read it alongside the contract and current diff before continuing. Results retain scenario ID, observed outcome, revision and dirty state, command, status and evidence reference. Invalidate affected results after edits. Failed, blocked or unrun required cases prevent done. Only promote the package once all retained criteria pass.

## Resolve execution order

A repository reader resolves exact local IDs and explicit relative sibling work-order paths within docs/plans. Reject escaping references, duplicate IDs and cycles. Model start and finish as separate vertices with start preceding finish. A prerequisite finish precedes a dependent start for depends_on or its finish for finishes_after. Only done satisfies either edge. A missing target blocks the affected action. Wave hints never override edges.

Compute readiness from frontmatter. Distinguish active work with a resume point from a paused decision. Report remaining finish blockers even for startable work. Check plan links, checkbox agreement, waves, requirement and AC ownership, design references and required evidence records. Emit stable JSON or readable reasons. Validate selected new packages strictly and report legacy numeric references without guessing or bulk rewrites. Never execute commands embedded in Markdown.

## Exercise isolated journeys

The control skill wraps scripts/dev-isolated and reuses managed Playwright fixtures and page objects in their own runtimes. Keep one owner per instance. Doctor checks selected URLs, usable workspace, connection and required mock capabilities. Use bounded condition waits. Seed only prerequisites. Drive the actual UI for the action under test. Document fixture equivalents, navigation, expected effects, known limitations and recovery in a searchable map.

Observe one task after reload, one streamed response correlated to its session, and retained history without duplicated delivery after interruption and resume. Distinguish mocked provider coverage from real provider behavior.

## Preserve trustworthy evidence

Choose failure probes by changed boundary, including duplicate submission, reconnect, stale delivery and interrupted recovery. On failure preserve diagnostics, confirm readiness, isolate the cause and rerun after remediation. Keep the first failure visible. Track unresolved intermittency separately. Maintenance checks links and exercises mapped journeys on demand, reconciling expected behavior against specifications before correcting guidance or tooling.

Keep a local per-run JSON summary and readable report outside the checkout and disposable instance. Include scope, revision, scenario verdicts, exclusions, attempts and relative artifact links. Verify links after cleanup. Render concise findings with existing rich output when available. Keep a durable textual conclusion in Results even when local artifacts expire.

## Security and recovery

Use synthetic data and private output directories. Omit credentials, raw payloads and sensitive screenshots. Never upload automatically. Record instance ownership and clean up only matching processes and temporary data, including on failure. Preserve evidence and report cleanup failures. Recheck readiness after a surprising result.

## Related decisions

- [Single-session execution](../../../decisions/2026-07-26-single-session-model-switching.md)
- [PR screenshot evidence proposal](../../../decisions/2026-11-16-ui-screenshot-evidence.md)
