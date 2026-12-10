---
created: 2026-12-04
status: complete
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
system_design:
  - ../../specs/platform/system-design/provider-response-attempt-recovery.md
---

# Bound the wait for an agent-owned retry

Keep one owner of the foreground request. Start a bounded wait only on a
supported adapter's structured retry notice; do not infer waiting from silence
or assistant text. OpenCode is the first integration. On expiry, ask only the
current request to stop. A confirmed cancellation may enter existing recovery
policy; an uncertain stop must not authorize an automatic replay.

[Work order: bound native retry wait](task-01-bound-native-retry-wait.md)
