# Office QA record

Revision `d9817d3948e5`, 12–13 December 2026. Disposable SQLite workspaces,
local standalone execution, English Chromium and mobile Chrome emulation.
Hold unattended use that depends on approval or schedule changes. The package
is proposed. No product fix was applied during these observations.

## Reproduced defects

| Order | How to reproduce | Actual evidence and impact |
| --- | --- | --- |
| 01 | Enable skill approval, read it back and submit a skill as a signed coordinator. | HTTP 201 returned approved with the author recorded. A reviewer never got to decide before that state was returned. |
| 02 | Require task approval, create without an override and move In Review to Done in the browser. | Empty approvers, HTTP 200 and persisted Done. Explicit approvers blocked correctly. A separate signed agent completion returned 409. |
| 03 | Start an assigned task, wait for idle, switch to Advanced and send. Reload and repeat. | Both desktop sends failed, as did a narrow-screen send on another task. The message handler tried generic resume. The orchestrator requires the Office scheduler. The submitted text and error persisted in Advanced. Simple comments resumed correctly. |
| 04 | Move one card through a scoped action and another through its status picker to In Progress. Leave the third in Todo. | The same dashboard response reported two in the breakdown and zero in the headline. Reload did not repair it. The running-agent count is independent. |
| 05 | Save a Monday 09:00 UTC cron as Webhook, then try clearing its expression. | Both saved the routine and retained the enabled cron. Preserving it on blank input matches the existing contract. The success feedback conceals that consequence. Five unnamed comboboxes and three unlabeled fields also appeared on detail. |
| 06 | Keep Home open while adding an agent and the parent open during delegation. Watch the first heartbeat and subsequent refreshes. | Agent and child were missing until reload. A first assignment briefly read Finished before Live. A completed duration moved from 23 to 88 seconds on unrelated activity. The CEO still read Never run after its first heartbeat. The returned handoff existed in chat history before it appeared in the sampled open view and was visible after reopening. |
| 07 | Try to add a second CEO. Deep-link to Permissions at 360 px. | HTTP 500 for a known role conflict. The active tab was offscreen, dates became ellipses and icon controls lacked accessible names. Use Assistant with explicit permissions for a Chief of Staff. |
| 08 | Open Advanced at 375 by 790. | The title and switch overlap. Editor width was 177 px, with Files and Terminal squeezed alongside. |
| 09 | Run the desktop suite with shared fixture history. | Chat after restart retried with no executor configuration. Review timed out waiting for another provider. A first timer probe fired but its routine run failed. All passed on fresh attempts. The causes are unresolved. A separate catch-up test matched a sidebar item containing saved and belongs to order 05. |

## Positive controls and limits

- Created Chief of Staff through New Agent as an Assistant reporting to CEO.
  Made it project lead and assigned a new task through the UI. The running
  count went from zero to one and back. The workflow stayed Todo until changed.
  A simple follow-up created a task comment run and a separate reply. A terminal
  write produced a visible file and a one-line diff in Advanced.
- A signed fixture request using the observed scope created a child assigned
  to CEO. The runner finished. A direct update outside the task scope returned
  403. With project chat access and Assign tasks saved and reloaded, a simulated
  agent action during a real UI chat turn returned 201, woke the current
  runner, and produced a follow-up in the original conversation. Turning off
  Assign tasks and repeating returned 403 with no additional worker run.
  This verifies enforcement and coordination. The test driver issued the action.
- Saved AGENTS.md in the instruction editor, created an inline receipt skill,
  selected it on the agent and checked persistence after reload. The two task
  runs shared one session and recorded five skills each. The initial prompt
  included the instruction and task code. The resume prompt contained the new
  comment and current scope. GPT-6 Luna ran separately with the deployed skill
  directory copied into an isolated repository and the two exact assembled
  prompts. Its first output was `FINCH-318 JASPER-219 VIOLET-491`. A CLI resume
  preserved these three markers and appended `BRONZE-909`. Office itself used
  the mock provider. Autonomous live provider delegation remains unverified.
- On 13 December UTC the unmodified five-minute Coordinator heartbeat fired
  at 12:40:07. Pausing through the list produced Off and Armed. Run now was
  refused with 409. The 12:45 slot advanced to 12:50 without a run. After
  reactivation the 12:45:15 manual and 12:50:07 automatic runs finished.
  All three used distinct sessions and one routine continuation scope. No
  board task was created for these wakes. Agent Runs showed the terminal result.
- First suite pass covered 362 passing checks, three failed and two skipped
  across desktop, mobile and routing. All three failed checks passed on rerun.
  The follow-up selection passed 43 checks including these three. These counts
  overlap. The exploratory probes are separate from the scripted checks.
  The first pass also covered 897 frontend tests and 33 tested backend packages.
  No physical phones, production workspaces, long-running soak or full live
  provider matrix were exercised.

## Repeat the focused browser selection

From the repository root with installed dependencies, run the following.

```bash
(cd apps/web && pnpm e2e:run --host --shards 3 'tests/office/(advanced-mode|simple-advanced-toggle|new-task-dialog|office-agent-chat|realtime-dashboard|agent-launch-context|agent-skills-ui|session-lifecycle|agent-error-handling|task-update-permission|taskless-routine-session|scheduler-events|office-review-author-exclusion|routine-catch-up-policy-ui)\.spec\.ts')
```

The recorded rerun used the existing build with `--no-build`. Follow the manual
steps above for interactions the current tests do not assert.

## Additional visibility check

The workspace manager's Home card showed an Agent chat pill during a chat.
Order 06 should verify the intended summary exclusion and explicitly test a
non-manager view. No unauthorized transcript access was observed or inferred.
