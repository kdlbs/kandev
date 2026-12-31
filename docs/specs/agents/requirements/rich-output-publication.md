---
status: draft
system: agents
created: 2026-12-27
owners:
  - kandev
---

# Rich output publication

## Overview

Task and Office users should see the presentation Kandev accepted even if their
agent omits tool activity. This contract owns delivery. The [catalog](agent-rich-output.md)
owns authoring, component limits, error disclosure and file access.
[File references](rich-output-file-references.md) own feedback about missing files.

## Requirements

### REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001: Publish in the originating conversation

#### Acceptance criteria

- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.1:** On each publication-enabled execution, success shall mean the authorized conversation can recover one standalone presentation in its originating turn. A connected reader shall see it without refreshing even when the agent reports no result. Reload, restart and delayed agent echoes shall preserve one copy and its order.
- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.2:** Internal retries carrying the same verified invocation identity shall return the committed result. A new client call, including after reconnect or on a stateless transport, is a separate invocation. Distinct calls with identical content shall remain distinct. Cancellation before durable admission, invalid content, unavailable storage or invalid conversation authority shall yield no success or partial publication. After durable admission, interruption or a lost reply shall leave the original recoverable by transcript reload without resubmitting.
- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.3:** Task and Office readers on desktop and phone shall see the accepted composition once alongside ordinary chat, including after reconnect. Historical presentations shall remain readable. Changing a CSV shall leave accepted values intact. A missing screenshot shall offer local recovery while adjacent cards remain usable.
- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4:** Supported agents shall retain verifiable MCP call identity, arguments and terminal status across split updates. Untrusted lookalikes, shell titles and unrelated sessions shall never create a native presentation. Rejected calls shall expose the existing error disclosure without a success card.

- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.5:** Without tool activity, text received before publication, the card and subsequent text shall appear in that order live and after reload. Later arrivals shall never extend the earlier text across the card.
- **AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.6:** Older remote runtimes and ongoing executions shall retain their original delivery behavior across upgrades. Each new compatible execution shall use one publishing path throughout reconnect and replay. A backend shall prove receipt support before publication admission; unsupported or unknown readers shall not acknowledge a card they cannot project. If an older backend cannot prove rich-output projection support, it shall not consume or acknowledge publication events, and the publication shall remain recoverable until a compatible backend reconnects.

## Exclusions

No archive of workspace bytes, repair of lost messages from diagnostic logs,
new agent integrations, changes to catalog limits or guarantee that a disconnected
client has painted a successful result.
