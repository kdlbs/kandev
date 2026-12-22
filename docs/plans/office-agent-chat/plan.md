---
created: 2026-12-02
status: in_progress
requirements:
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
system_design:
  - ../../specs/office/system-design/agent-chat.md
legacy_specs: []
---

# Persistent Office agent chat

[Issue #5655](https://github.com/kdlbs/kandev/issues/5655) adds a dedicated place to talk with an Office agent. First prove an authorized send and reply through the native Office runtime. Then expose that flow in the sidebar and verify it on desktop and phone.

## Scope

- One durable conversation per Office workspace and agent, reachable from a dedicated chat route.
- The selected agent receives explicit user messages through the ordinary Office scheduler. Conversation identity, message retries, and access checks hold across reload and restart.

The first slice excludes historical transcript import, connecting a messaging account, new task delegation powers, and scheduled reports.

## Work orders

| Order | Work order                                                                    | Verified result                                                                                                                                     |
| ----- | ----------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1     | [Persist and deliver Office chat](task-01-persist-and-deliver-office-chat.md) | An authorized first send and mock agent reply persist across reload, including duplicate admission and task data isolation cases.                   |
| 2     | [Open agent chat from the sidebar](task-02-open-agent-chat-from-sidebar.md)   | A manager can open, send, retry, and reopen chat on desktop and phone. Existing task conversations keep their history. |

Validate in an isolated Office workspace using a mock agent. Check that existing task conversations are readable after restart.

## ASCII UI preview

UI-01: Desktop, open Chat from the Agents sidebar

```text
Agents                        Engineer
  Engineer    [Chat]      ------------------------------
  Reviewer    [Chat]      You
                              What's next for the release?

                              Engineer
                              The reviewer is checking the build.

                              [ Message Engineer... ] [Send]
```

UI-02: Phone, chat and send state

```text
[Back]   Engineer
----------------------------
You
What's next for the release?

Queued for Engineer
----------------------------
[ Message Engineer... ]
                      [Send]
```

A header and composer frame a scrolling message list. Desktop retains the sidebar. Phone opens a full-width route and offers a header link to the agent profile. With no history, the composer can send the first message. A saved message that could not be queued shows the reason and Retry when eligible. A submission rejected before saving keeps the draft in the composer. Labels, focus order, and responsive regions are contractual. Sample text and spacing illustrate the layout. Covers AC-001.1, AC-001.4, and AC-002.2 from the linked requirements.

## Verification

- Backend coverage in Work Order 1 checks authorized routing, durable creation, retry identity, blocked states, and alternate task read paths.
- Browser coverage in Work Order 2 checks end-to-end replies, reload and explicit send behavior, sidebar navigation, and phone interaction.
- In the isolated preview, use a mock Office agent to send a message and wait for its reply. Return to Tasks, reopen Chat, and verify both entries and a clean board. Check that viewing the empty chat generates no run.
- In the live workspace, verify the feature route and existing task history after restart. Use a real-provider message to verify the selected project and its live task scope.
- Verify a project agent can send one message to another card’s current runner, finish its own turn, then receive one scheduler wake and post the worker’s result in the original conversation. Keep the delivery card open.
