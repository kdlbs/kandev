# Task 01 review replay

The 1B corrections changed shared route boot and plugin context. The inherited
resolver suite was replayed against the corrected tree. All 327 tests passed
across 24 files.

The managed Host replay ran the original six Chromium and three mobile startup
cases. It covered the saved startup listing, a bare startup that resumes the
last task, explicit Home and overview, and keeping a selected workspace.
Re-enabling Kanban in the 1B detail journey returned to the retained Threads
listing on both form factors.

The backend regression also covered never-set preferences on cold Threads,
plugin and unknown URLs. Those three routes retained their existing board
payload when Kanban was eligible.

See the scenario receipts for the tested commit, checksums and rendered captures.
