# Kanban switch review replay

The plugin route regression reproduced two failures. Workflow invalidation
cleared a typed input, and a direct task link never called the metadata
loader. The draft regression also reproduced an empty workspace draft
when a New Task dialog unmounted without a close event.

Chromium on `125521796f54` passed 12 cases and failed the plugin journey.
The test removed boot metadata and waited for the workflow steps request
before opening the plugin. Disabled Home bypassed the first loader location.
The loader now runs above the listing gate. Only initial plugin entry waits
for data. Later refreshes preserve the mounted form.

On `766d3dc0375f`, 329 Home tests and 121 focused web checks passed.
These runs overlap. They cover plugin refresh, direct task routing, hiding
the Threads jump, retaining workspace actions in reordered sidebars,
avoiding duplicate pinned actions, and recovering draft text on unmount.
Typecheck and changed-file lint passed.

The grouped desktop replay passed. On phone the recovery URL check
timed out while reporting the expected URL. The isolated phone case
passed and the desktop trace reproduced the timeout after the session
response and chat had appeared. Playwright's predicate URL matcher waits
for a load event. The retry test now waits for the successful session
response and chat, checks the current task and session IDs directly,
and checks the phone picker before teardown turns Kanban back on.

The final managed replay on `2866b2b03be8` passed 13 desktop cases,
10 phone cases and the authenticated access case. The plugin check
observed the workflow request before navigation. Both recovery checks
verified the session after retry. The phone task switcher remained hidden.
The external capture index is
`/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/visual-index.txt`.
