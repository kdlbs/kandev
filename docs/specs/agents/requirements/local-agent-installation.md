---
status: active
system: agents
created: 2026-12-27
owners:
  - kandev
---

# Local agent installation requirements

## Overview

An operator choosing a coding agent should be able to install its CLI as the
account running Kandev. Agents owns the install choices and determines whether
the resulting command is available. The host needs network access and a
writable user directory. Authentication is a separate step.

## Requirements

### REQ-AGENTS-LOCAL-INSTALL-001: Prioritize commonly used agents

**Intent:** Make current providers easy to find on desktop and phone.

#### Acceptance criteria

- **AC-AGENTS-LOCAL-INSTALL-001.1:** Browse and onboarding shall offer eligible missing agents in curated order starting with Claude, Codex, OpenCode, GitHub Copilot, Antigravity and Grok, followed by remaining choices in their existing order. An eligible explicit Browse hint comes first once. Tools follow agents.
- **AC-AGENTS-LOCAL-INSTALL-001.2:** Missing Gemini and Cursor shall receive no install promotion, even via hints or empty states. Their installed entries, profiles and saved sessions shall remain usable. When no eligible choices remain, omit install prompts.

### REQ-AGENTS-LOCAL-INSTALL-002: Install Claude Code as the host user

**Intent:** Allow a regular user to set up Claude without write access to system npm packages.

#### Acceptance criteria

- **AC-AGENTS-LOCAL-INSTALL-002.1:** With a read-only global package directory, an authorized local install shall make Claude Code discoverable after refresh and restart without elevation or a global bridge install. The configured managed bridge shall still launch.
- **AC-AGENTS-LOCAL-INSTALL-002.2:** If download, execution or discovery fails, Settings shall explain the failed step and allow retry. A successful retry shall move Claude to installed agents without claiming sign-in. Read-only users shall see no install action.

## Out of scope

Usage tracking, changing default profiles, removing adapters, and remote executor
provisioning. [Antigravity setup](antigravity-acp-agent.md) owns its CLI and runtime behavior.
