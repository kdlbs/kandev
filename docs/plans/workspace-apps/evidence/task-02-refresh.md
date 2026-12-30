# Plugin refresh and pinned Quick Chat

Before the fix, workflow edits cleared the plugin context. A rejected
read prevented the next edit from starting a fresh read. When a second
edit arrived during a pending request, the older title won. All three
failures were observed with the real store and workflow event handler
and controlled metadata responses. Chromium also reproduced a running
Quick Chat with no sidebar indicator while its shortcut was pinned.

At `9068b039daf0`, 127 focused tests passed, including startup, Home,
workflow events, plugin context, sidebar and Quick Chat activity.
Typecheck, formatting and changed-file lint passed. The managed runner
passed five Chromium and two mobile Chrome cases. Both projects checked
disabled routes and plugin creation. Chromium also verified the two-tab
edit and app switch, then running and unseen chat activity in light and
dark themes. The shared lock covered the verification run.

The replay was limited to affected browser cases. The new picker images
come from this run. Other visual checks retain their previously reviewed
images from `2866b2b03be8` and `dca273cb02da`. Their hashes were verified
and the diff leaves those layouts, startup preference, save conflict
handling, task return and launcher history unchanged.

## Pinned chat captures

The expanded sidebar shows a blue dot on the shortcut during the turn.
The collapsed group shows a green dot after the turn completes.

- `/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-7da47-ity-without-Kanban-in-light-chromium/pinned-light.png`
  SHA-256 `dbca7a299059c8d6963c91dfa077bddd40051d5d21695b32f137204b2ef9b1ea`
- `/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-b718f-vity-without-Kanban-in-dark-chromium/pinned-dark.png`
  SHA-256 `1be0624eaccd1327cfab64bb9144be3422c8c3b36996abb3c8b9d12db052f369`
- `/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-7da47-ity-without-Kanban-in-light-chromium/rail-light.png`
  SHA-256 `c1464abff8ff7233e0aa7bb32f84415e180c479b760ceeea250ff1d7ec81ed20`
- `/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-b718f-vity-without-Kanban-in-dark-chromium/rail-dark.png`
  SHA-256 `b6d99977af80d02c9520df2ea32a9acb3fb62cfcecc93574f20fe1b74e75000e`
