# Review the user experience

Use this procedure for every affected user journey, including indirect changes
to labels, latency, loading, errors, focus or available actions. For a change
with no visible effect, explain why the review does not apply.

## Walk the flow

Record each required layout and state separately. Inspect the capture
and check focus, hit testing, clipping and obstruction. For a keyboard
overlay measure the control bottom and the unobscured boundary in the
same CSS pixel coordinates. Test while the keyboard state is active.
A resized viewport passing cannot clear a failed overlay. Label simulated
and physical environments accurately. Block any required untested state.

For height-sensitive mobile sheets, pickers and scrollable dialogs, include
a short landscape phone (e.g. 568×320 CSS pixels) in the first pass. Use enough
rows to overflow. Scroll to and activate the last item by touch, then check
keyboard focus and activation. Verify the list has usable height and headers,
search and footers cannot cover the target. Resize across any relevant height
breakpoint with the surface open. Capture failures before requesting fixes.

1. Name the user goal and start where someone would discover the feature.
   Before acting, identify the apparent primary action and expected result.
   Follow the shortest discoverable path. Count avoidable choices, repeated
   inputs and detours. Compare with the previous flow before claiming a
   simplification. Can a new user understand the labels, undo or cancel safely,
   and tell whether the action worked?
2. Exercise keyboard navigation, focus return and relevant touch interactions.
   Try recovery from likely errors. Watch for hidden controls, misleading
   defaults and lost input. Inspect the actual interaction or a current
   recording with assertions. A still cannot prove how the flow behaves.
3. Inspect current rendered captures at desktop and applicable phone sizes.
   Include changed empty, loading, error, success and long-content states,
   affected themes and zoom. Use matching existing evidence where possible.
   Look at the images yourself. A screenshot path or passing test alone
   cannot establish visual quality. When approved mocks exist, compare each
   state side by side with its mock and report every difference.
4. Describe where the eye goes first. Compare with neighboring Kandev views
   for hierarchy, grouping, whitespace, density, typography, alignment,
   contrast and control consistency. Look for competing emphasis, awkward
   wrapping, clipping, obscured actions and unnecessary scrolling. Identify
   what could be removed or combined without losing meaning.

## Report two judgments

For each layout record the revision, viewport, state, steps and evidence.
Give **simplicity** and **visual quality** separate pass, fail or blocked
verdicts. Justify each with an observation and its effect on the user.
For example, two equally prominent submit buttons make the next step
ambiguous even if both work. A clipped phone footer can hide the only exit.
Explain the smallest useful correction. Keep personal polish preferences
separate from defects.

Check accessible names, keyboard focus, contrast and reachability alongside
the visual inspection. Record `proof_environment` and `simulated_provider`
for local runs. Simulated checks do not prove hosted, staging or physical
device behavior; keep each required environment's result separate.

Meaningful friction or a visual defect fails the affected check. A missing
required view or interaction blocks that judgment. Neither permits overall
success. After an in-scope fix, repeat the affected path and inspect fresh
captures. Retain the original finding alongside the new result.

## Select and recheck

Run `node scripts/kdev-control.mjs select --base <revision> --json` from
the repository root. Read each reason alongside the affected acceptance
criteria. Manually classify every review path and check exclusions before
selecting the owning spec and adjacent journeys from the feature map.
For each viewport record separate simplicity and visual observations,
their user impact, a verdict and a capture in Results.

If a managed run is waiting for a shared build lock, check the holder
and recent build progress. Allow active compilation to finish within
the task or runner deadline. If neither sets one, record a bounded wait
based on recent comparable builds before waiting. A launcher startup
timeout covers startup only. Continue unrelated checks without starting a competing
build. Never remove another job's lock or stop its process. If the run
exits before tests start, preserve the logs and retry the isolated check
once contention clears, subject to the limits below. Report an exhausted
budget as blocked with the last observed stage and the command to resume.

When a probe fails, keep its bundle and recheck doctor. Classify the
cause as environment, harness, guidance, product or unresolved. Only for
authorized, reversible corrections use
`node scripts/kdev-control.mjs retry --authorized <cause> [<cause> ...]`
with the full cause history. On repair, make one focused correction and
rerun the failing and adjacent scenarios. On recurrence, missing authority,
uncertain delivery or a destructive retry, pause with evidence and the
next safe step. Never retry a write solely because its observer timed out.
