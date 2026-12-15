---
status: active
system: integrations
created: 2026-12-14
owners:
  - kandev
---

# GitHub pull requests in chat

## Overview

A release task may produce two PRs and discuss dozens more. Integrations owns
which contributions belong to the task and which provider data chat can show.
A mention is a link in conversation. An observation is a durable, read-only
task association for work the agent undertook.

## Requirements

### REQ-INTEGRATIONS-CHAT-PR-001: Recognize mentions

**Intent:** Open the right PR from a conversation even when provider data is unavailable.

#### Acceptance criteria

- **AC-INTEGRATIONS-CHAT-PR-001.1:** Live and historical user and assistant messages shall show one compact card per distinct GitHub PR URL identity in message order, including bare URLs and named Markdown links. Code, tool output, unrelated hosts, and ambiguous bare numbers shall produce no cards. Rendering shall preserve prose and never change task associations.
- **AC-INTEGRATIONS-CHAT-PR-001.2:** Each card shall open the PR by keyboard or touch, identify owner, repository and number, and show title, state and checks when available to the viewer. Missing data shall leave a usable link without invented status. Long names shall wrap on phones.
- **AC-INTEGRATIONS-CHAT-PR-001.3:** On desktop and phone, each linked PR icon shall follow the corresponding Kandev PR status color as data changes. Merged and closed cards shall show purple and red respectively even with only provider state. Unknown status shall stay neutral.
- **AC-INTEGRATIONS-CHAT-PR-001.4:** Cards shall retain localized state and checks text in both themes. When known, running, passed and failed checks shall have distinct yellow, green and red accents independent of the PR outcome. Cards shall never infer checks from an open or merged state.

### REQ-INTEGRATIONS-CHAT-PR-002: Register task work

**Intent:** Find every PR the agent works on from the existing task PR menu.

#### Acceptance criteria

- **AC-INTEGRATIONS-CHAT-PR-002.1:** An equipped agent shall register each confirmed PR it creates, reviews, fixes or updates for the task, skip background examples, verify the linked set before completion and disclose failures or unavailable tools.
- **AC-INTEGRATIONS-CHAT-PR-002.2:** Registration shall accept a unique authorized workspace repository, including one outside the task checkout. Replays, concurrent branch discovery and reload shall preserve one entry per repository and number. Unknown, ambiguous, inaccessible or explicitly detached targets shall stay unlinked.
- **AC-INTEGRATIONS-CHAT-PR-002.3:** New observations shall appear in task reads and the PR menu without attaching repositories, changing comparisons, granting mutations or triggering automation. Existing active links shall retain their settings. Unlink shall remove only the chosen association and preserve chat cards.

## Out of scope

Historical association backfill, prompt picker and queue changes, GitLab cards,
and adding repositories to the workspace.

## Implementation Plans

- [Chat PR links](../../../plans/chat-pr-links/plan.md)
- [Chat PR status colors](../../../plans/chat-pr-status-colors/plan.md)
