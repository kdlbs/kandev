---
name: qa
description: Run targeted adversarial QA for an assigned independent feature review, a user QA request, or an actionable PR/CI finding.
---

# QA

## Planner Entry

An assignment to independently validate a feature under repository rules
activates [feature review](../feature-workflow/references/review.md) even
without a skill name. Apply the phases below to the selected risks. For
instructions or documentation, exercise examples and failure cases instead
of launching an unrelated app. Otherwise run only on a user QA request or
an actionable PR/CI finding.

For assigned independent feature QA, run all feasible checks now. Keep
separate proof for the [review report](../feature-workflow/references/review-report.md).
Derive at least one adversarial probe from the
acceptance criteria that goes beyond rerunning the supplied tests. Vary an
input, state or action sequence the tests miss. If the suite already covers
the risk, use a different way to observe the outcome. Record the scenario,
why it could fail, exact steps, expected and actual results and proof.
For example, after a duration formatter passes whole-minute tests, try 65
seconds and check for `1:05` including the leading zero.

Mindset: you are not confirming it works — you are discovering where it breaks.

## Available skills

- **`/tdd`** — Use when unit or integration coverage is missing.
- **`/e2e`** — Use when a user-facing flow lacks browser coverage.

## Capabilities and proof provenance

Before local controls, run
`node scripts/kdev-control.mjs doctor --capabilities --json`. It checks local
tools and installed Chromium without opening an app, reading credentials or
contacting providers. Exhaust safe local alternatives before pausing. Record
unavailable hosted, staging or device prerequisites as blockers; do not create
or request credentials.

Mark local control and synthetic provider results with
`proof_environment: "local_simulated"` and `simulated_provider: true`.
They cannot satisfy hosted, staging or physical-device checks. Preserve the
first failure and allow at most two retries for recognized transient runner
or build contention on idempotent steps. Stop on authentication, credential,
product assertion or non-idempotent write failures. Never retry a write
because its observer timed out.

---

## Before starting: create the pipeline

Run this checklist once per integrated candidate. Use the existing package
as the tracker. After fixes recheck affected and adjacent paths, broadening
when dependencies or uncertainty warrant it. The independent reviewer owns
the final design assessment, including whether the original plan was simple
enough for the user.

1. **Understand the intent** — Read task/PR/commits to understand what was built
2. **Trace the wiring** — Verify the feature is actually connected end-to-end
3. **Test the happy path** — Run the feature as a user would
4. **Try to break it** — Boundary values, error paths, concurrency, auth
5. **Verify test coverage** — Check for missing tests and report gaps
6. **Report** — Summarize findings with verdict

Keep one concise verdict with evidence pointers and any open limitations.

---

## Phase 1: Understand the intent

Mark task 1 as in_progress.

Read the task description, PR, or recent commits to understand what was built and what it should do. Identify:
- The expected behavior (happy path)
- System boundaries (user input, API endpoints, external data)
- Integration points (what calls what, data flow end-to-end)

Mark task 1 as completed.

---

## Phase 2: Trace the wiring

Mark task 2 as in_progress.

Before testing behavior, verify the feature is actually connected:
- Exports are imported and used (not just defined)
- API routes have consumers (frontend calls them, or tests exercise them)
- Data flows end-to-end: input -> handler -> storage -> response -> display
- New config/env vars are documented and have defaults

If something is orphaned or unwired, stop and report it — no point testing disconnected code.

Mark task 2 as completed.

---

## Phase 3: Test the happy path

Apply the [rendered UI review](references/ui-review.md) during this walk
and again for affected recovery states in phase 4.

Mark task 3 as in_progress.

Run the feature as a user would. For backend changes, call the API. For frontend changes, trace the UI flow. For both, follow the full path:
- Does the basic use case work?
- Does the response/output match expectations?
- Is the data persisted correctly?

Mark task 3 as completed.

---

## Phase 4: Try to break it

Select probes from the changed boundaries. For task or session changes
use [lifecycle evidence](../tdd/references/lifecycle-evidence.md). Probe
reconnection and stale events on live updates, reload and independent
readback for writes, and workspace switches for isolation. Exercise the
highest-impact plausible failure first. Use [control-kandev](../control-kandev/SKILL.md)
for isolated reproduction and the mapped journeys.

Follow [selection and rechecks](references/ui-review.md#select-and-recheck) before retrying.

Preserve the first failure. Recheck readiness and confirm the observation
method before attributing the issue. Distinguish product, environment,
harness and documentation failures. After remediation repeat the failing
path and adjacent affected behavior. Report unexplained intermittency as
unresolved even if a retry passes.

Mark task 4 as in_progress.

Systematically test these categories (skip what doesn't apply):

**Boundary values:**
- Empty input, nil/null, zero, negative numbers, max values
- Empty arrays/maps, single element, very large collections
- Strings: empty, whitespace-only, special characters, very long

**Error paths:**
- What happens when dependencies fail (DB down, API timeout, invalid response)?
- Are errors surfaced clearly or silently swallowed?
- Does the system recover or get stuck in a bad state?

**Concurrency:**
- What happens with simultaneous requests to the same resource?
- Race conditions: create/update/delete at the same time
- Does it handle duplicate submissions?

**Authorization:**
- Can the feature be accessed without proper auth?
- Does it respect permission boundaries?

Mark task 4 as completed.

---

## Phase 5: Verify test coverage

Mark task 5 as in_progress.

Check that the implementation has tests covering the behaviors you just verified:
- Are the happy path and key error paths tested?
- Are edge cases from Phase 4 covered?
- Are tests at the right level: unit for pure logic, integration for boundaries, E2E for critical browser flows?
- Do tests assert behavior/state/output rather than implementation details or mock behavior?
- If tests are missing, report the exact behavior and recommended test level.
  Leave implementation and regression fixes to the assigned implementer in Review.
- Avoid snapshot tests unless the snapshot change will be deliberately reviewed.

Mark task 5 as completed.

---

## Phase 6: Report

Mark task 6 as in_progress.

Summarize what was tested and what was found:

**Verified working:**
- List of behaviors confirmed working

**Issues found:**
- file:line - description, how to reproduce, severity (blocker/suggestion)

**Missing test coverage:**
- Behaviors that work but have no automated test

**Experience:** Include the separate simplicity and visual quality judgments
and evidence, or give the reason they do not apply.

**Verdict:** Complete only when all required checks pass. Distinguish
confirmed issues from blocked checks and list both when applicable.

Mark task 6 as completed.
