# Pilot journeys

See [domain recipes](domains.md) and [the registration inventory](inventory.txt) for additional surfaces.
Start with the user goal. Paths below are relative to apps/web/e2e.
Use the regular Kanban layout and a disposable Git repository with a main
branch and a mock-agent profile. Managed tests get these from seedData in
fixtures/test-base.ts. Wait for the workspace and profile to resolve.

## [Create a task](../../../../../apps/web/e2e/tests/task/create-task.spec.ts)

From New Task in the sidebar, enter a unique title and a synthetic description
such as /e2e:simple-message. Check the repository, branch and agent. Start
the task once. Use pages/kanban-page.ts and pages/session-page.ts.
Check the task URL, reload and verify that the same ID and one matching task
remain. If Start stays disabled, inspect profile compatibility and branch
resolution. The Office layout uses a different entry point.

## [Continue a conversation](../../../../../apps/web/e2e/tests/chat/composer-focus-after-send.spec.ts)

Open the created session. Send two distinct messages, waiting for idle between
sends. The composer should retain focus without another click. Observe one
bubble per message, a response in the same session and completion of the
stream. Reload to check retained history. Use helpers/session.ts to seed
the idle state in automated runs. Check socket connectivity if idle never
arrives. The focus regression alone does not establish persisted history.

## [Recover a paused session](../../../../../apps/web/e2e/tests/session/pause-resume-recovery.spec.ts)

Use a workflow step that stays in place on cancellation. In the session send
/slow 8s, wait for the busy state and cancel. Send a new message once input
returns. Check the session ID, earlier history and a single new response.
For [phone recovery](../../../../../apps/web/e2e/tests/session/mobile-pause-resume-recovery.spec.ts),
queue a message while busy, cancel, reload and confirm Auto-run stays off.
Enable it explicitly and observe one delivery. Check the Escape preference
and composer focus before diagnosing a shortcut failure.

## Companion checks

- [durable-reattachment.spec.ts](../../../../../apps/web/e2e/tests/session/durable-reattachment.spec.ts)
- [mobile-creation-auto-focus.spec.ts](../../../../../apps/web/e2e/tests/task/mobile-creation-auto-focus.spec.ts)
- [mobile-composer-focus-after-send.spec.ts](../../../../../apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts)
- [mobile-repeated-native-resume.spec.ts](../../../../../apps/web/e2e/tests/session/mobile-repeated-native-resume.spec.ts)
