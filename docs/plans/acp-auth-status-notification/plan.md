---
created: 2026-12-07
status: done
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# ACP authentication status notifications

## Overview

Allow the advisory `auth/status_update` notification on shared ACP client connections. Keep authentication recovery tied to typed errors from session operations. One work order delivers this connection-level change.

## Scope

### In scope

- Allow the exact inbound `auth/status_update` notification on ACP connections used by task sessions, capability probes, and one-shot utility prompts.
- Preserve default handling for other vendor notifications and all inbound requests.
- Verify notification order with a wire-level test.

### Out of scope

- Parse or store the notification payload.
- Change session authentication classification or recovery behavior.
- Add user-facing configuration or UI.

## Technical approach

`apps/backend/internal/agentctl/server/acp/connection.go` adds the method name through the SDK's existing `WithAllowedExtensionNotifications` option in `NewClientSideConnectionWithLogger`. The option matches inbound notification names exactly. It does not change request dispatch. Existing Copilot session events use the same option and retain their explicit caller opt-in.

`apps/backend/internal/agentctl/server/acp/client.go` forwards allowed notifications to the registered callback. The ACP adapter currently ignores `auth/status_update`. Probe and utility clients do not register a notification callback, so they ignore its payload. The SDK keeps the notification queue in connection memory. Kandev stores no state for this advisory notification.

An authentication cause still comes from a typed authentication rejection from `session/new`, `session/load`, or `session/resume`. Agentctl returns that cause in `details.session_failure`. The backend stores it in the task session's `last_agent_error` metadata. The web app reads the cause and shows the existing recovery card.

## Compatibility matrix

| Provider | Transport | ACP path | Identity or capability shape | Intended behavior | Evidence | Unsupported-shape fallback |
| --- | --- | --- | --- | --- | --- | --- |
| ACP providers using the shared helper | JSON-RPC over agent pipes | Task session | The advisory notification needs no session identity. | Accept the exact method, pass it to the callback, and ignore its payload. Preserve typed session-operation authentication errors. | `TestAuthStatusNotificationDoesNotLogProtocolError`; session authentication tests below. | Other unknown vendor notifications stay outside the allowlist. Requests keep normal SDK dispatch. |
| ACP providers using the shared helper | JSON-RPC over agent pipes | Capability probe | Shared connection for `initialize` and `session/new`. | Accept and ignore the advisory notification while discovery continues. | The probe uses `NewClientSideConnectionWithLogger`; the connection test covers wire dispatch. | Other unknown vendor notifications stay outside the allowlist. |
| ACP providers using the shared helper | JSON-RPC over agent pipes | Utility prompt | Shared connection for `initialize`, `session/new`, and `session/prompt`. | Accept and ignore the advisory notification while inference continues. | The utility executor uses `NewClientSideConnectionWithLogger`; the connection test covers wire dispatch. | Other unknown vendor notifications stay outside the allowlist. |

## Tests

| Acceptance criterion | Evidence |
| --- | --- |
| AC-AGENTS-SESSION-AUTHENTICATION-001.5 | `apps/backend/internal/agentctl/server/acp/client_extension_notification_test.go`: `TestAuthStatusNotificationDoesNotLogProtocolError`, `TestClientAllowedExtensionNotifications`, and `TestClientDefaultRejectsCopilotVendorNotification`. |
| AC-AGENTS-SESSION-AUTHENTICATION-001.1 | `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_test.go`: `TestNewSessionAuthenticationFailureDoesNotMarkMCPServersFailed`, `TestLoadSessionAuthenticationFailureDoesNotMarkMCPServersFailed`, and `TestResumeSessionAuthenticationFailureDoesNotMarkMCPServersFailed`. |
| AC-AGENTS-SESSION-AUTHENTICATION-001.1 | `apps/backend/internal/agentctl/server/adapter/transport/acp/auth_required_test.go`: `TestMaybeEmitAuthRequired_AuthenticationRequiredErrorEmitsEvent`. |

## Work orders

- [x] [Task 01: Accept the advisory ACP auth status notification](task-01-accept-status-notification.md)

## Verification results

- `go test -trimpath -count=1 ./internal/agentctl/server/acp -run 'TestAuthStatusNotification|TestClientAllowedExtensionNotifications|TestClientDefaultRejectsCopilot'` from `apps/backend` — passed.
- `go test -trimpath -count=1 -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run 'Test(New|Load|Resume)SessionAuthenticationFailure|TestMaybeEmitAuthRequired'` from `apps/backend` — passed.
- `python3 scripts/list-docs.py validate` — passed.
- `python3 scripts/lint-spec-files.py --all` — passed.
- `git diff --check` — passed.

## Risks

- ACP peers can send the advisory notification before the initialize response. The shared SDK allowlist must process it without changing session state.
