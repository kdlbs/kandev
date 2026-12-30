# Plugin actions and drafts across tabs

The pre-fix modules at `f5cf731c61c7` reproduced the five review issues
in focused tests. The plugin form lost its input on workflow invalidation.
A direct task link lacked creation context. A customized sidebar lost its
visible utilities, while a deliberately hidden row stayed hidden. A live
session still offered the Threads jump. Unmounting New Task lost the draft.

On `dca273cb02da`, 139 focused tests passed. The plugin cases use the
application store, the workflow socket handler and the plugin context API.
They stub metadata responses. With Kanban enabled the loader made no
additional request. The draft tests cover both unmount and successful
submission. Typecheck, lint and formatting passed.

The managed replay passed 14 Chromium, 10 mobile Chrome and one authenticated
case under the shared lock. One tab held a typed plugin draft while another
renamed a workflow step and enabled Kanban. The first tab received refreshed
workflow metadata, showed New Task after the switch and kept the draft.
The task palette test checked that Create New Task was absent when off.

The expanded customized sidebar showed Quick Chat, Quick terminal and
plugin actions. The collapsed rail kept Quick Chat. The two captures are
attached to the pull request. The other 66 captures are indexed at
`/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/index.txt`.
