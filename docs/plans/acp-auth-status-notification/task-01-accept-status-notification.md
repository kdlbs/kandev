---
id: "01-accept-status-notification"
title: "Accept the advisory ACP auth status notification"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-AGENTS-SESSION-AUTHENTICATION-001.1
  - AC-AGENTS-SESSION-AUTHENTICATION-001.5
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Accept the advisory ACP auth status notification

Register the exact inbound notification on the common agentctl ACP client connection. Verify that a subsequent notification is processed and unrelated vendor methods still require their own opt-in.

Run from `apps/backend`:

```sh
go test ./internal/agentctl/server/acp -run 'TestAuthStatusNotification|TestClientAllowedExtensionNotifications|TestClientDefaultRejectsCopilot'
go test -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run 'Test(New|Load|Resume)SessionAuthenticationFailure|TestMaybeEmitAuthRequired'
```
