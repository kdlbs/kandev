---
created: 2026-12-07
status: implemented
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
legacy_specs: []
---

# Preserve idle-suspended Sandboxes during browser focus

The executor system owns compute activation and retained workspace identity. Reuse its existing passive activation guard rather than weakening the Kubernetes transition guard or rolling back a failed launch after state mutations.

Current upstream main `b5a7add14581e1bc62688c663b15850196919d8e` still allows focus Resume for a waiting idle-suspended Sandbox. Upstream #5588 introduced Sandbox lifecycle; #4406 fixes automatic capacity classification and #5484 fixes lock ordering. Searches of current issues and open/closed PRs found no matching repair. The v0.107.0 logs supplied with this task show passive Resume reaching the paused Sandbox rejection and failing the session.

## Sequence and invariants

1. [Recognize idle-suspended Sandboxes before passive resume](task-01-passive-activation.md).
2. Review the implementation against identity preservation, unchanged explicit/event wake, and plain-Pod focus behavior; run the focused race, lint, and documentation checks.

Passive open/focus must return a successful suppressed response without launching, clearing suspension provenance, marking the session failed, or changing native conversation and environment identity. Repeated viewing and a fresh service reading persisted records must preserve that state. Explicit Resume and automatic actionable-event activation must still launch the same conversation. Plain Pods retain focus resume.

The existing guard is simpler than a second runtime activation API or state rollback: canonical environment metadata distinguishes Sandbox from Pod, and existing lifecycle admission rechecks eligibility. No new state, dependency, endpoint, configuration, deployment, or credential changes are needed. Cluster transport and Pod/PVC replacement remain owned by existing runtime tests; this fix tests the real orchestrator launch boundary with a controlled agent boundary.

## Verification limits

Use SQLite-backed launch regressions and existing Sandbox transition tests. Do not operate shared-dev. A live browser/controller acceptance run on the patched build remains separate from local source verification.

## Delivery result

Work order 01 is complete. The focused orchestrator and Sandbox lifecycle race tests, changed-file Go lint, public-doc checks, and specification checks passed. Two initial independent Ship reviews found no actionable issue. Post-publication CodeRabbit feedback led to the focused admission and documentation repairs recorded in the work order; the real browser/controller validation gap remains explicit. The work order records the original failing regression and the local verification limits. Publication follows local verification; shared-dev was not modified.

## Maintainer review correction

Passive activation now also stays suppressed while a Sandbox runtime row records `agent_stopped`. The idle-parking lifecycle can persist this state after it stops the agent and before it completes the Sandbox suspension. This closes the session-open failure window and preserves explicit Resume and actionable event wake. The correction implements the existing Sandbox activation contract in `AC-EXECUTORS-K8S-SANDBOX-001.4`; it does not change the public behavior or require a new specification.

Work order 01 records the regression proof, the unchanged session and runtime state assertions, the manual and automatic activation controls, and the focused verification results.
