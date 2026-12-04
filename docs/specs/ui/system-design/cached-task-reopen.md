---
status: current
requirements:
  - REQ-UI-TASK-NAVIGATION-RESPONSIVENESS-001
system: ui
created: 2026-11-30
owners:
  - kandev
---

# Reopening a cached conversation

Supports [task navigation responsiveness](../requirements/task-navigation-responsiveness.md), criteria 001.19 and 001.20.

The session-entry owner starts or joins the bounded history request after subscription readiness. The read does not depend on optional panel data. Keep existing ownership,
deduplication, turn coverage and generation checks. Leaving a conversation
retires that consumer's right to apply the reply. The shared request can finish
and any current consumer can still apply it. The held-response task-switch
test verifies that leaving retires the visible status. The deduplicated message
request tests verify that consumers share the request and its snapshot.

Agent replies register their module-stable link renderer with the shared static
Markdown cache. The cache identifies both the normalized content and the renderer
configuration. All registered renderers share the existing entry and character
limits. React mounts the cached elements under the current task and file-link
providers. Active streaming text continues to use its motion renderer.

Measure selection, subscription acknowledgement, history request, reply and
first frame containing the newest message separately.

The shared chat surface presents a localized polite status outside its scrolling message list while an entry with cached messages remains pending. Use a short presentation delay to avoid flashing on fast reads. Scope the delay and status to the selected entry. Clear them on settlement, switch or unmount. Place the status at the top of the conversation pane on desktop and phone. Overlay it above the scroll owner to preserve scroll and composer focus. Use existing history recovery on error and keep routine background reconciliation quiet.

See the [delivery plan](../../../plans/cached-task-reopen/plan.md).
