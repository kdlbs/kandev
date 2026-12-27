# Finding a user journey

Search [inventory.txt](inventory.txt) for a route, page, command, provider,
panel or Playwright project. For a route with parameters use IDs returned by
the fixture. Start with a synthetic workspace on main, mock-fast and an idle
task from [the pilot](README.md). Use the managed project's test-base fixtures
for automated runs. For each directory below select the spec whose title
matches the goal, inspect its setup and run its exact relative path with
`pnpm e2e:run --host --project chromium tests/<domain>/<file>.spec.ts` from
apps/web. Use mobile-chrome with mobile-named cases. Record unavailable
prerequisites as blocked. Close overlays and reset the disposable instance
between independent probes. Never mutate a real workspace.

### Workbench, task creation and Kanban

Open Home, switch workspace and select the board. Create and move one card.
Compare card counts and workflow step after reload. Check filters, hidden
columns and workspace leakage. Use [Kanban](../../../../../apps/web/e2e/tests/kanban)
and [tasks](../../../../../apps/web/e2e/tests/task).

### Conversation, planning and collaboration

Open a seeded session, send a prompt and switch between chat and Plan.
Check one delivery, preserved draft and selection across reload. Try a second
authorized fixture participant for sharing. Check disabled access separately.
Use [chat](../../../../../apps/web/e2e/tests/chat) and
[session](../../../../../apps/web/e2e/tests/session).

### Commands, panels, files and terminals

With a running local task, open the command palette and select a command by
visible name. Open Files and Terminal, create a synthetic file and compare
its contents across panels. Check keyboard focus and layout after reopening.
Use [layout](../../../../../apps/web/e2e/tests/layout),
[terminal](../../../../../apps/web/e2e/tests/terminal) and
[search](../../../../../apps/web/e2e/tests/search). For a dynamic command
check the registering provider in the inventory and inspect the live palette.

### Git, worktrees, review and integrations

Edit a fixture file, inspect Changes, then open a diff and leave a local
review. Check branch identity and workspace separation after switching tasks.
Use [Git](../../../../../apps/web/e2e/tests/git) and
[review](../../../../../apps/web/e2e/tests/review). Open a provider from
navigation using [mock integrations](../../../../../apps/web/e2e/tests/integrations).
Check missing authorization. Real publishing requires separate authorization.

### Settings, agents, executors, authentication and automation

Open Settings, select the recorded page and edit a reversible preference.
Reload and compare the selected profile, workspace and effective setting.
Restore it. Check disabled providers and failed saves. Use
[settings](../../../../../apps/web/e2e/tests/settings) and the dedicated
[auth](../../../../../apps/web/e2e/tests/auth) project. Create a disabled
automation under a fixture workspace. Keep external triggers off. SSH,
containers and Kubernetes require their respective fixture environments.

### Office, canvas and plugins

Enable Office in a separate disposable instance and open an issue from its
project. Follow the agent and run links and check back navigation. For
[canvas](../../../../../apps/web/e2e/tests/canvas) or
[plugins](../../../../../apps/web/e2e/tests/plugins) use only the owning
suite's synthetic fixtures. Check panel isolation and lifecycle on close.
Use [Office](../../../../../apps/web/e2e/tests/office) for role gates.

### Desktop, CLI and mobile

Run [CLI mode](../../../../../apps/web/e2e/tests/cli-mode) with mock profiles.
Use the phone project to check tap targets, keyboard clearance and overflow.
Native window controls need a desktop host and a separate Tauri run.
A Chromium pass leaves those controls unverified.
