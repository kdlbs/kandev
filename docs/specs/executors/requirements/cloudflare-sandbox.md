---
status: draft
system: executors
created: 2026-12-15
owners:
  - kandev
---

# Cloudflare Sandbox executor

## Overview

An operator installs the [Cloudflare plugin](https://github.com/kdlbs/kandev-plugin-cloudflare)
to offer Linux task environments through the existing [remote executor contract](remote-executor-plugins.md).
A sandbox is one running container. Its files can disappear when the container stops.
A Worker is the operator's Cloudflare application that controls access to the sandboxes.

## Requirements

### REQ-EXECUTORS-CLOUDFLARE-001: Installation and selection

#### Acceptance criteria

- **AC-EXECUTORS-CLOUDFLARE-001.1:** A clean installation shall identify itself as Cloudflare Sandbox. It shall contribute exactly one executor provider, with no template page, chat action, greeting, event subscription or public webhook.
- **AC-EXECUTORS-CLOUDFLARE-001.2:** Operators shall configure a trusted Worker and a masked credential. Missing, invalid or incompatible settings shall prevent launch with a safe diagnostic. Validation shall allocate no sandbox.
- **AC-EXECUTORS-CLOUDFLARE-001.3:** Desktop and phone users shall be able to save, reopen and select a profile with a valid lifetime in minutes. The form shall show the limit and reject invalid values. A disabled provider shall leave saved profiles visible and unavailable.

### REQ-EXECUTORS-CLOUDFLARE-002: Sandbox execution and loss

#### Acceptance criteria

- **AC-EXECUTORS-CLOUDFLARE-002.1:** One admitted launch shall create at most one sandbox across retries and lost replies. An interrupted launch shall leave either confirmed absence or a resource that Kandev can recover for cleanup.
- **AC-EXECUTORS-CLOUDFLARE-002.2:** A successful task shall use the Kandev runtime inside that sandbox for prompts, terminal, files and Git. Invalid runtime content or failed authentication shall prevent task startup.
- **AC-EXECUTORS-CLOUDFLARE-002.3:** HTTP requests and WebSocket reconnects shall reach the requested runtime through a valid lease. Expired or mismatched leases shall fail. Provider credentials shall stay out of task code, URLs, logs, inventory and browser responses.
- **AC-EXECUTORS-CLOUDFLARE-002.4:** After a restart or ordinary agent stop, a user shall recover only the original surviving workspace. The session shall show its absolute expiry. A lost or expired sandbox shall never resume as an empty replacement.
- **AC-EXECUTORS-CLOUDFLARE-002.5:** The provider shall end access at expiry and remove the sandbox. Authorized cleanup shall affect only the recorded resource. Uncertain deletion shall remain retryable. A network failure alone shall never confirm loss.

## Exclusions

The first version excludes durable snapshots, shared workspaces, public previews,
embedded editors, account provisioning and automatic migration of template installations.
The general [provider requirements](remote-executor-plugins.md) still govern host permissions,
credential delivery, recovery and desktop and phone behavior.
