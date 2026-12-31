---
status: draft
system: agents
created: 2026-12-27
owners:
  - kandev
---

# Native ChatGPT sign-in for Codex

> [Agent readiness overview](agent-readiness-overview.md) proposes replacing the presentation part of AC-AGENTS-CODEX-LOGIN-001.1. The current text applies until that requirement is active.

## Overview

An operator can connect the selected Codex runtime from Kandev without reading terminal output. Agents owns provider identity and [setup readiness](agent-setup-readiness.md). The login belongs to the operating-system account running Codex on the Kandev server. It can affect other users of that runtime.

## Terminology

- **Browser sign-in** lets the local Codex process receive the browser redirect.
- **Device authorization** lets a browser on another machine approve a one-time code issued to Codex.
- **Remote client** means a browser or phone connected to Kandev. A remote executor is a separate machine or isolated environment running the task.

## Requirements

### REQ-AGENTS-CODEX-LOGIN-001: Connect the intended Codex installation

**Intent:** Make sign-in a short, verifiable step that returns to the current work.

**User story:** As an operator setting up Codex for a task, I want to approve sign-in in my browser and resume my draft without handling an API key.

#### Acceptance criteria

- **AC-AGENTS-CODEX-LOGIN-001.1:** Open-source Kandev shall offer authorized operators one Sign in with ChatGPT action by default, without a deployment opt-in, for an installed, signed-out Codex ACP or enabled native Codex runtime. Desktop onboarding, Settings including installation results, and compatible Start Task drafts shall open the same flow. Phone Settings and Start Task shall offer equivalent actions.
- **AC-AGENTS-CODEX-LOGIN-001.2:** When the browser can receive the local callback, the user shall be able to continue in a browser without entering a code. Otherwise the flow shall offer device authorization with the target, copyable code, verified provider link, waiting feedback and Cancel. Device authorization shall work without a public Kandev callback URL. A blocked browser launch shall leave a user-activated link. The user shall be able to switch from an unreachable callback to device authorization.
- **AC-AGENTS-CODEX-LOGIN-001.3:** Only matching completion and fresh confirmation of ChatGPT authentication on the selected runtime shall close the flow as successful. The originating row shall update automatically. Ready drafts shall show no setup row. Title, prompt, attachments, selections and focus shall survive the return. Sign-in shall never submit a task.
- **AC-AGENTS-CODEX-LOGIN-001.4:** Cancel, expiry, an unavailable method, failed verification or a conflicting attempt shall provide a safe exit or retry. Stale results shall never complete another attempt. An unsupported CLI shall retain an explicit terminal fallback where permitted. Device authorization disabled by policy shall not retry the same method automatically.
- **AC-AGENTS-CODEX-LOGIN-001.5:** The service shall restrict attempts to their authorized initiator and target. Other clients shall never receive codes or links. No tokens, account details, codes or sign-in links shall enter durable Kandev state, telemetry, chat or shared events. Sign-in shall leave remote provisioning choices and unrelated credentials unchanged.
- **AC-AGENTS-CODEX-LOGIN-001.6:** Keyboard and touch users shall be able to complete, cancel and retry with visible focus, announced state changes, localized labels, at least 44px touch targets and no horizontal scrolling at 320px. Copy failure shall leave selectable text.

## Out of scope

Kandev account login, custom OAuth client registration, account switching, hosted or commercial app-server authentication, remote executor login, transfer and synchronization. Existing API-key profiles, non-Codex flows and executor admission retain their current behavior.

## Implementation plans

- [Codex ChatGPT login](../../../plans/codex-chatgpt-login/plan.md)
