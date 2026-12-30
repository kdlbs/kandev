# Workspace app settings review replay

The review fixes were verified at `8db2d3bf56166d332cfe8121598ed7860bb2d1c1` with #6453 merged at
`1c555582079f`. Changed-file lint, web typecheck and 165 focused web tests
passed. The managed runner passed 8 desktop and 5 phone cases.

The Settings checks covered route restoration on desktop, search, focus on
the workspace Apps switch after following Manage apps, the read-only Workflows
link, retry, and live changes made in a second tab. Unit cases covered recovery
selection for a reader and a configurer, warm workspace catalogue rendering,
per-workspace accessible labels and focus during retry.

The affected upstream checks covered plugin creation and refresh, a preserved
draft during an edit from another tab, and the pinned Quick Chat activity
indicator in both themes. The unaffected startup, viewer, conflict and
history visuals remain in the [merged replay](settings-apps-merged-replay.md).

## Updated workspace-switch capture checksums

| Managed project and file | SHA-256 |
| --- | --- |
| `desktop/custom-expanded.png` | `56432f4d36642edd83197b54f7449be9540b66e02bc082d23a670f1ae71d872f` |
| `desktop/custom-rail.png` | `1aa0b1b239ded527cf85e92946cb2b9f65ae39f14301cad7d57033fa1738b76e` |
| `desktop/pinned-light.png` | `dbca7a299059c8d6963c91dfa077bddd40051d5d21695b32f137204b2ef9b1ea` |
| `desktop/rail-light.png` | `c1464abff8ff7233e0aa7bb32f84415e180c479b760ceeea250ff1d7ec81ed20` |
| `desktop/pinned-dark.png` | `1be0624eaccd1327cfab64bb9144be3422c8c3b36996abb3c8b9d12db052f369` |
| `desktop/rail-dark.png` | `b6d99977af80d02c9520df2ea32a9acb3fb62cfcecc93574f20fe1b74e75000e` |
