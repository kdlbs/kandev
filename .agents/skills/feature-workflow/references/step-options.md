# Optional step rules

These rules are off by default. Apply a section only when the assigned step or
the user explicitly grants it. A step title, a plan or this file grants nothing.
Within a granted section, these rules replace conflicting defaults in the other
phase references. Everything else in those references still applies.

## Reviewer-owned corrections

Grant: the reviewer may edit and push to the PR.

1. Confirm the implementer is idle, the checkout is clean and HEAD matches the
   PR. Only one session may edit a shared checkout at a time.
2. Finish exploring before editing. Compare the running UI with the approved
   mocks named in the plan, or its UI preview, in every state they show.
   Report intentional differences.
3. Fix findings directly, starting with UI. Add or update a focused test for
   changed behavior. Send the implementer one batch only for a redesign or a
   large backend, data or concurrency change. Do not edit until they reply.
4. Recheck the affected states, refresh their evidence and save the approved
   report for the final head. Commit with normal hooks and push to the same PR.
5. List your commits in the handoff. Leave CI and external comments to Delivery.
6. **Delivery:** on entry, always check those commits independently and record
   the result, whether or not carried approval is granted. This is the second
   check required for reviewer edits. Keep their UI decisions and raise
   disagreements with the reviewer. Do not finish Delivery without it.

## Carried approval

Grant: the Review verdict stands for fixes that change neither visible UI nor
intended behavior. Examples are lint, types, test stability and a refactor that
existing tests cover.

1. For each fix, record the commit, reason and affected checks. State why
   visible UI and intended behavior are unchanged.
2. For a versioned package, require `action=complete` from the delivery handoff
   on the approved head before the first fix. After the last fix, refresh the
   affected evidence and require `action=complete` from
   `handoff --phase implement`. The delivery handoff rejects the old report once
   reviewed inputs change, so do not rerun it. Never edit the approved report
   or its digests.
3. Follow [renewal](renewal.md) if a fix changes visible UI or intended
   behavior, if you are unsure, or if delivery obligations are still open.

Required checks must still pass on the final head.

## Questions to the planning session

Grant: a blocked or unsure implementer may message the session that planned the
work. Without this grant, report the blocker to the user.

- **Implementer:** ask instead of guessing when the plan is unclear or
  contradicts the code, the design cannot work, a design, UX, data or security
  choice is not covered, or the same problem survives two attempts. Send one
  message with the question, evidence, attempts, options, recommendation and
  your session ID. Continue independent work. Otherwise end the turn without
  signaling. After two replies without a resolution, report it to the user.
- **Planner:** check the evidence against the code, then reply with one decision
  and its reason. Record a design change under
  [Decisions](evidence-handoff.md#requirement-changes) and update the affected
  orders. Do not edit product code or advance the step. Ask the user before
  changing scope, requirements or permissions.
