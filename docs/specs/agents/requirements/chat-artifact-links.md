---
status: active
system: agents
created: 2026-12-14
owners:
  - kandev
---

# Chat artifact links

## Overview

Agents owns how task agents reference files they produce in replies. Tasks owns
the session workspace context. The existing file viewer and rich-output image
cards retain their own interaction contracts.

## Requirements

### REQ-AGENTS-CHAT-ARTIFACT-LINKS-001: Inspect a generated file from chat

#### Acceptance criteria

- **AC-AGENTS-CHAT-ARTIFACT-LINKS-001.1:** Task agent instructions shall direct agents to keep generated files in the workspace, use workspace-relative Markdown links for follow-up references and avoid sandbox export links. Screenshot guidance shall retain native file previews.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-001.2:** On desktop and phone, activating a valid generated PNG link in live or restored chat shall open the original image in the session file viewer, preserving the task URL and browser tab count. Closing the viewer shall return to the conversation.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-001.3:** An empty or rejected destination, including an unsupported sandbox link, shall leave the label readable without link styling, link focus, navigation or a file read. The client shall never substitute another file based on its name.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-001.4:** Supported web links, task references, fragments, ordinary local paths, linked images and native preview actions shall retain their existing behavior. Missing or denied files reached through valid paths shall retain the existing error presentation.

### REQ-AGENTS-CHAT-ARTIFACT-LINKS-002: Resolve published sandbox references

A sandbox reference is a logical name for a workspace artifact published in the
same task session and turn. The name alone confers no file access.

- **AC-AGENTS-CHAT-ARTIFACT-LINKS-002.1:** On successful native preview publication, automatically retain an exact sandbox name for the workspace file. Allow the publisher to declare a distinct export name. Only a confirmed, unique association within the originating session, turn and repository may resolve.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-002.2:** Live and restored agent replies on desktop and phone shall display mapped inline images and open mapped links through the same controls and authorization as their workspace equivalents, including when history loads in parts.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-002.3:** Unmapped, malformed, conflicting and rejected destinations shall never trigger file reads or navigation. Preserve formatted link labels and show accessible localized unavailable text for stripped inline images. Valid targets that later disappear or lose access retain normal file errors.
- **AC-AGENTS-CHAT-ARTIFACT-LINKS-002.4:** Keep existing workspace, web, native card and task link behavior. Never read a shared export directory, infer ownership from filename similarity, or change historical message text.

## Out of scope

Copying arbitrary host exports, immutable file archives, sandbox mounts, new permissions, transcript rewrites, viewer
controls and changes to Office agent instructions.

## Implementation plans

- [Sandbox references](../../../plans/sandbox-references/plan.md)

- [Chat image links](../../../plans/chat-image-links/plan.md)
