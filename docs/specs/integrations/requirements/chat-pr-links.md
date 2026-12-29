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

- **AC-INTEGRATIONS-CHAT-PR-001.1:** Live and replayed user and assistant prose shall show a compact inline PR icon and number at each recognized GitHub PR link, including bare URLs, named and reference links. Preserve meaningful custom labels and original destinations. No trailing cards shall appear. Exclude raw views, code, hidden content, tools, unrelated hosts and ambiguous bare numbers. Rendering shall never change task associations.
- **AC-INTEGRATIONS-CHAT-PR-001.2:** Hover or keyboard focus shall reveal owner, repository, number and available title, state and checks. Click or Enter shall open the original link. On touch, tapping the chip shall reveal the same details with an explicit link to GitHub. Details shall wrap within the viewport, dismiss without navigating and leave the reader at the same message. While a lookup is pending, details shall show the PR identity and a loading label when no title is available. Failed lookups shall clear that label and leave a usable link.
- **AC-INTEGRATIONS-CHAT-PR-001.3:** On desktop and phone, each PR icon shall show only the PR's own state, whether or not the PR is linked to the task: green for open, gray for draft, purple for merged and red for closed. The icon shall update as that state changes. Checks, reviews, queues and mergeability shall not change it. The icon shall be gray while the state is unknown or unavailable. The number shall stay readable and vertically centered with the icon.
- **AC-INTEGRATIONS-CHAT-PR-001.4:** Details shall retain localized state and checks text in both themes. When known, running, passed and failed checks shall have distinct yellow, green and red accents independent of the PR outcome. Details shall never infer checks from an open or merged state.
- **AC-INTEGRATIONS-CHAT-PR-001.5:** Once a link is recognized, loading, failure, late metadata, changing checks and opening or closing details shall not change chip dimensions, rewrap prose, change message height or move the reading position. This shall hold both at the latest message and when reading earlier messages on desktop and phone.
- **AC-INTEGRATIONS-CHAT-PR-001.6:** Kandev shall look up the title and state of each mentioned PR that the workspace's GitHub access permits, including PRs in repositories that were not added to the workspace. A refused lookup shall behave as a failed lookup. A message with many mentions shall load without a burst of simultaneous provider requests.

### REQ-INTEGRATIONS-CHAT-PR-002: Register task work

**Intent:** Find every PR the agent works on from the existing task PR menu.

#### Acceptance criteria

- **AC-INTEGRATIONS-CHAT-PR-002.1:** An equipped agent shall register each confirmed PR it creates, reviews, fixes or updates for the task, skip background examples, verify the linked set before completion and disclose failures or unavailable tools.
- **AC-INTEGRATIONS-CHAT-PR-002.2:** Registration shall accept any authorized workspace repository that matches the PR, including one outside the task checkout. Several matching workspace entries shall not prevent registration. Kandev shall choose one consistently, preferring an entry attached to the calling task. Replays, concurrent branch discovery and reload shall preserve one entry per repository and number. Unknown, inaccessible or explicitly detached targets shall stay unlinked.
- **AC-INTEGRATIONS-CHAT-PR-002.3:** New observations shall appear in task reads and the PR menu without attaching repositories, changing comparisons, granting mutations or triggering automation. Existing active links shall retain their settings. Unlink shall remove only the chosen association and preserve inline PR mentions.

## Out of scope

Historical association backfill, prompt picker and queue changes, GitLab cards,
and adding repositories to the workspace.

## Implementation Plans

- [Chat PR links](../../../plans/chat-pr-links/plan.md)
- [Observation repository selection](../../../plans/observation-repository-selection/plan.md)
- [Chat PR status colors](../../../plans/chat-pr-status-colors/plan.md)
- [Inline PR mentions](../../../plans/inline-chat-pr-mentions/plan.md)
- [Chat PR lifecycle status](../../../plans/chat-pr-lifecycle-status/plan.md)
