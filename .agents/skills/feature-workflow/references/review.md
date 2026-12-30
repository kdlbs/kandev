# Independent review

If delivery is active, follow [renewal](renewal.md) for a scoped independent
recheck and direct verdict to delivery. Do not signal completion of PR.
The full initial Review procedure follows.

When the assigned step explicitly authorizes the reviewer to fix and push,
follow [reviewer-owned corrections](#reviewer-owned-corrections). It replaces
the read-only, patch handoff and external feedback rules below.

When a PR exists, check the remote head and [CI obligations](ci.md).
Use [integrated QA](../../../../VERIFICATION.md) while lightweight CI runs;
don't wait for a full matrix that has not been requested. A held fork run may
remain an explicit delivery blocker. Report its URL to a maintainer without
taking privileged actions.

Read the original request, design, acceptance criteria and
[evidence handoff](evidence-handoff.md). Revalidate the package and compare
the actual changes with the intended behavior. Record the base and reviewed
HEAD SHAs. Inspect commits since the merge base plus staged, unstaged and
untracked changes, even when the working tree is clean.

For a versioned package, rerun the [implementation check](evidence-handoff.md#implementation-check)
on entry. An automatic transition does not establish readiness. If the
check fails, keep Review open, report the exact gaps and continue feasible
independent checks. Require a fresh passing check before approval.

Use `python3 scripts/plan.py context <package> --phase review --json`
to locate orders and gaps. Run one integrated review. Challenge the original
plan against user preferences, especially unnecessary steps and visual clutter.
Reuse fresh secondary evidence by inspecting it and recording your own findings.
Repeat affected and adjacent probes after fixes, widening for shared inputs or
uncertain impact. Issue fresh approval for the revised identity.

Review every scenario whose `blocking_gate` is `implement` or `review`.
Carry each approved delivery obligation forward in `deferred_obligations`
exactly as reported by the implementation handoff. Hosted, staging and device
scenarios need matching proof kinds; simulated proof cannot pass them. Keep
review-only proof in the approved report for final delivery validation.

Keep the review checkout read-only. Run checks that can write files in an
isolated disposable checkout matching the reviewed inputs, including local
changes. If isolation or input parity is unavailable, block that check.

Choose reviewer-specific synthetic data before browser setup where the
scenario permits. Confirm it is visible in the relevant state. See the
[proof requirements](review-report.md) before capturing. Keep deterministic
fixtures intact when required. Never alter an image to defeat a hash check.

Run [`/code-review`](../../code-review/SKILL.md) and [`/qa`](../../qa/SKILL.md)
as one review. Reuse valid evidence for unchanged behavior. Independently
exercise the main outcome and the most consequential plausible failure.
Include a reviewer-designed adversarial probe as specified in QA. Rerunning
the implementer's suite alone leaves independent QA blocked.
Continue every feasible authorized check before returning. If a physical
device is unavailable, exercise the available browsers and report the
device gap separately. Do not pause merely because a check remains to run.
Use [selection and rechecks](../../qa/references/ui-review.md#select-and-recheck)
to classify changed paths. Combine applicable rows.

| Risk | Independent probe |
|---|---|
| Instructions or documentation | Check links, commands, a representative example and an invalid or blocked case. |
| CLI | Check exit status, output and effects in a disposable environment. Exercise an invalid invocation without changing the host. |
| API, persistence or integration | Exercise the boundary, read back the effect independently and check invalid input or dependency failure. |
| Rendered UI | Walk primary and recovery paths with [isolated controls](../../control-kandev/SKILL.md). Inspect actual desktop and applicable phone views with the [UI guide](../../qa/references/ui-review.md). |
| Mobile interaction | Check touch targets, keyboard, focus, navigation and layout using [mobile parity](../../mobile-parity/SKILL.md). |
| Lifecycle, streaming or isolation | Interrupt and resume. Check persisted state, duplicate delivery, stale events and workspace isolation. |
| Shared architecture or tooling | Probe affected consumers. Name uncovered risks and recommend [broad verification](../../verify/SKILL.md) when focused checks cannot establish compatibility. |

Run `/verify` only with explicit authorization or when PR/CI remediation
requires it. Its formatter requires isolation. Report failures and formatting
diffs to the implementer without fixing or committing them. Block any
required outcome that remains unproven.

## Verdict and correction loop

Give each judgment its own **pass**, **fail** or **blocked** verdict and
cite the supporting observation. Missing required proof blocks approval.

- **Correctness** — report the primary outcome and independent probe.
- **Acceptance coverage** — map each criterion to observed behavior.
- **Regression protection** — for a documented TDD exemption, assess the
  replacement checks. Otherwise check the failing and passing case. If
  test-first evidence is missing, disclose the gap and independently
  demonstrate the regression test catches the defect in isolation.
- **Evidence** — match the tested inputs, open the proof and check freshness.

For visible changes, independently inspect desktop and applicable phone
layouts, including recovery states. For each, cite a capture and give
separate **simplicity** and **visual quality** verdicts. Explain whether
the next action is obvious and whether hierarchy, spacing and legibility
hold up. Explain inapplicable layouts. Separate optional polish from defects.

The implementer owns build and behavior fixes. If QA cannot run, send the
blocking command, head and failure immediately to the existing implementer
when authorized. Continue unaffected review, then yield with Review open.
Keep the candidate read-only. For a published PR apply the [initial review
window](../../pr-fixup/references/waiting.md#initial-review-window).
Group QA, CI and external findings against one stable candidate before
requesting corrections. Avoid a push per comment.
Before handing off, cover applicable loading, empty, partial failure, retry,
changed selection and recovery states. Check whether the next action stays
visible and usable across layouts. Record blocked paths. Include any
[authorized patch](#localized-corrections) in one correction batch. Recheck the
updated candidate and renew approval. Delivery owns the full CI request.
A late finding invalidates approval and evidence for the changed head.
When a probe fails, test related cases that share the same cause. For a
timing issue, try partial state, local edits and a stale reply after a fresh
update. Include regressions already checked in the same message so the
implementer can target the fix. Report urgent risks immediately. If a fix
arrives during review, separate old observations from the new candidate.

1. For a failure, give the implementer the scenario, reproduction steps,
   expected and observed outcome, severity and evidence. For a blocker,
   name the missing prerequisite and next safe action.
2. Keep Review open. Use an authorized handoff to the existing implementer.
   Name one CI owner, include any active waiter and separate required runs,
   and request a direct reply with the corrected candidate identity, proof
   and pending checks or a blocker. If authority, recipient or delivery is
   uncertain, report the findings and pause. Never assume a sent message
   means a fix was made.
3. Check returned proof against the changed inputs. Independently repeat
   failed and adjacent scenarios and preserve the original finding. Pause
   on recurring failure or scope changes.
4. Require the implementer's independent verdict for any reviewer patch
   included in the candidate. Only the assigned reviewer may pass Review.
   Validate the private [review report](review-report.md) for a versioned package before
   approval or a completion signal. Require exit zero, `action=approved`
   and every applicable judgment to pass. Send the verdict, tested inputs,
   evidence pointers and nonblocking limitations to delivery. Include the
   assigned reviewer session ID in the private handoff for renewed approval.

For example, a required phone capture that cannot be opened blocks the
visual verdict even when the browser test passed. Inspect a fresh capture
and recheck the affected interaction before approving.

## Localized corrections

Default to findings only. After finishing independent exploration, an
explicitly authorized reviewer can fix localized copy, spacing, hierarchy
or responsive layout in a separate writable copy of the exact reviewed
head. Keep code review and the shared checkout read-only. If isolation,
permission or a second reviewer is missing, route the finding instead.

Preserve the failing observation. Check the patch on affected layouts.
Leave state transitions, recovery logic, persistence, shared behavior and
scope changes to the implementer. Send a private patch accessible to the
implementer with its base SHA and focused proof. Never push from Review.
For example, adjust a clipped Analyze button here. Route a missing Analyze
action after partial failure to the implementer.

Return to read-only review. Verify the integrated result and record who
independently checked the patch and on which inputs. Self-checks alone
cannot approve it. A changed patch needs another independent check.

## Reviewer-owned corrections

Use only when the assigned step explicitly authorizes the reviewer to edit and
push. A step title or a request for review alone grants no such authority.

1. Confirm the implementer's session is idle, the checkout is clean and HEAD
   matches the PR. Only one session may edit a shared checkout at a time.
2. Finish exploring before editing. Compare the running UI with the approved
   mocks named in the plan, or its UI preview, in every state they show.
   Report intentional differences.
3. Fix findings directly, starting with UI. Add or update a focused test for
   changed behavior. Send the implementer one batch only for a redesign or a
   large backend, data or concurrency change. Do not edit until they reply.
4. Recheck the affected states, refresh their evidence and save the approved
   report for the final head. Commit with normal hooks and push to the same PR.
5. List your commits in the handoff. Delivery checks them independently, which
   satisfies the second check required for reviewer edits. Leave CI and
   external comments to Delivery.
