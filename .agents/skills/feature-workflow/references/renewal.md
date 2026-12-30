# Renewing approval during delivery

Use when a hook, conflict resolution, CI fix, review correction or other edit
changes reviewed inputs. Check the active step, checkout, latest user limits,
requesting session and existing approval. Keep the delivery step open.
When the step authorizes [carried approval](delivery.md#carried-approval),
fixes that meet its conditions do not need renewal.
Never waive a failed gate, skip hooks or send a completion signal for a
different session's step.

## Delivery owner

1. Preserve the previous candidate and first failure privately. Compare the
   actual base, HEAD, index, working files and untracked paths. Check the
   [delivery handoff](evidence-handoff.md#delivery-check) first when only
   approved delivery attempts were appended. A valid result needs no renewal.
2. Finish authorized corrections. Format affected files before rechecking.
   Reopen stale orders, retain earlier attempts and record fresh observations
   under the new digest. Keep deferred checks and their approvals intact.
   Never change a digest on an old result. Run the full implementation handoff.
3. When the workflow authorizes communication, use the existing task and
   reviewer session. Resolve the reviewer from the previous handoff and
   session history. Discover `list_task_sessions_kandev` if needed. The
   primary session can be the delivery agent. Never guess a recipient.
4. Send the request with `message_task_kandev`, explicitly setting the same
   `task_id` and the reviewer's `session_id`. Include the delivery session ID
   for the reply, workspace, branch, package, base, old and new identities,
   changed paths, reason, evidence locations, remaining risks and interrupted
   action. Ask for the verdict and approved report back in this session.
   Keep private paths in task messages only.
5. Check acceptance. With a stable operation ID, reconcile an ambiguous send
   using `get_task_message_operation_kandev` before retrying. Do not send a
   second request for the same outstanding candidate. Finish safe independent
   work and yield. A queued message is not approval. A final chat summary
   alone does not wake the reviewer.
6. On reply check the sender, verdict, base, candidate and approved report
   digest against the live checkout and delivery check. Address findings with the same reviewer. Require the current
   approved report and a passing delivery handoff before marking ready.
   Under an authorized [draft workflow](ci.md), publish a corrected draft
   when required for CI. Keep approval and delivery open for that head. Resume
   at the first incomplete action after checking existing commits, remote
   head and PR. Avoid duplicate pushes, PRs and acknowledgment messages.

## Assigned reviewer

Reconcile the request with the original user intent and prior report.
Independently verify the delta and the implementation handoff. Reuse
unaffected evidence where permitted. Preserve the independent probe,
all required judgments and the evidence rules in the [review report](review-report.md).

| Verified delta | Minimum renewed checks |
| --- | --- |
| Formatting only | Reproduce the pinned formatter on the prior files in isolation and compare bytes. Verify all other inputs and file modes. Recheck affected tests. Whitespace-insensitive diffs alone are insufficient. |
| Documentation | Check affected instructions, commands, links and claims. |
| Tests or fixtures | Inspect assertion and fixture changes for weakened coverage. Run affected cases. |
| Rendered behavior | Recheck changed and adjacent paths in the running app and inspect affected viewports for usability and visual defects. |
| Conflicts, shared inputs or uncertain impact | Reconcile both sides, expand regression checks and repeat integrated verification as needed. |

If prior inputs cannot be reconstructed, treat scope as uncertain. Never
carry an old approval to a new identity. Save a separate validated verdict
for the current inputs. During delivery send approval or actionable findings
directly to the requesting delivery session using the same routing and
acceptance checks above. Include identity, base, evidence and next action.
Stop without signaling or moving the task, even after a pass.

When communication is unauthorized, unavailable or ambiguous, report the
specific blocker and intended recipient. Do not create a replacement session.
In a single conversation without a separate reviewer, follow the original
review requirements and disclose any missing independence.
