---
status: active
system: agents
created: 2026-12-26
owners:
  - kandev
---

# Unified Grok CLI requirements

## Overview

Agents owns runtime identity, profile compatibility and the capabilities users can select. Unified Grok means the 2.x CLI combining Grok and Cursor. Legacy Cursor means the separate date-versioned runtime. Users need an installed executable and an account or API key with access to the selected model.

## Requirements

### REQ-AGENTS-GROK-001: Identify and maintain the runtime

**Intent:** Users can distinguish installations and choose the correct update path.

#### Acceptance criteria

- **AC-AGENTS-GROK-001.1:** Fresh supported hosts get unified Grok. Setup lists Grok once even with aliases, never marks any agent as recommended, preserves distinct legacy installations and gives actionable install or migration guidance for missing or older versions.
- **AC-AGENTS-GROK-001.2:** A check shows the running native version and whether a newer native release exists. Failed or inconsistent checks show unknown with retry. Checking never installs software or switches channels.

### REQ-AGENTS-GROK-002: Move work without losing Cursor access

**Intent:** Users can try Grok with their preferred model while retaining their previous setup.

#### Acceptance criteria

- **AC-AGENTS-GROK-002.1:** A user can explicitly create a Grok profile from Cursor, review incompatible settings and cancel without changes. Saving preserves the original profile, session bindings and credentials. Missing authentication offers sign-in and retry. No elevated permissions transfer.
- **AC-AGENTS-GROK-002.2:** After login, upgrade or model change, available models and settings reflect the active account and model. Unavailable selections require correction. A new chat uses the selected model and mode, and reopening it restores its history.

### REQ-AGENTS-GROK-003: Connect tools and terminal sessions

**Intent:** Users can choose chat or a native terminal and verify tool connectivity.

#### Acceptance criteria

- **AC-AGENTS-GROK-003.1:** The diagnostic probe reports HTTP and SSE advertisement separately from actual MCP initialization and tool discovery. A rejected or silent server cannot produce a successful discovery report.
- **AC-AGENTS-GROK-003.2:** Unified Grok terminal sessions in an isolated local worktree receive the selected model and project tools. Automatic approval requires explicit opt-in. Unsafe configuration conflicts stop launch with recovery guidance. Cleanup preserves user configuration and unrelated sessions.

On desktop and phone, selection, cancellation, retry and save remain keyboard accessible, labelled and usable without horizontal page scrolling.

## Out of scope

Remote terminal passthrough, transferring transcripts across providers, changing subscriptions, automatically replacing installations and retiring legacy Cursor.
