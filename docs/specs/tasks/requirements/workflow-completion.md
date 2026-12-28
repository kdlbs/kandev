---
status: active
system: tasks
created: 2026-12-20
owners:
  - kandev
---

# Workflow completion authority and recovery

A task can have several active conversations. The owner is the session selected to execute this visit to a step. A candidate is the work offered for review, including relevant local changes and any selected change request. A wait suspends work until a relevant change or deadline. Reviewers retain responsibility for judgments about the candidate.

See the [entry design](../system-design/workflow-completion.md), [continuity design](../system-design/workflow-completion-continuity.md) and [implementation plan](../../../plans/workflow-completion/plan.md). This extends [source receipts](workflow-completion-outcomes.md) and [explicit completion](workflow-explicit-completion-signal.md).

### REQ-TASKS-STEP-AUTHORITY-001: Enforce the routed completion owner

- **AC-TASKS-STEP-AUTHORITY-001.1:** Peers sharing a step or profile shall be able to send findings and evidence. Their completion attempts shall explain who can finish and leave the owner's claim and handoff untouched.
- **AC-TASKS-STEP-AUTHORITY-001.2:** Each routed visit shall admit only its selected session, including after reuse, restart or replacement. Missing authority shall hold automation. Re-entry and retries shall never duplicate a move or capacity reservation. A late call from the last closed owner turn shall remain eligible until superseded. Ambiguous calls shall explain how to recover. Human moves and unrouted legacy flows shall remain available. Both the original and a referenced recipient shall retain completion access on supported client reuse and resume. Unsupported versions shall expose a recovery route before automatic dispatch.
- **AC-TASKS-STEP-AUTHORITY-001.3:** When the selected session resumes itself after background work, its new turn shall be able to complete the visit or register a wait without a user message, whether it opens with text, reasoning or a tool call. This applies only while the visit, the owner and the last prompted turn are unchanged. Calls through a conversation endpoint retired by a newer prompt, another visit or a replaced owner shall remain refused.

### REQ-TASKS-STEP-AUTHORITY-002: Persist optional completion outcomes

- **AC-TASKS-STEP-AUTHORITY-002.1:** Maintainers shall be able to keep local completion, require an open change request in either state, require a draft, or require readiness for review. Successful required checks, resolved threads and human approval shall be independently selectable with a change request. Defaults shall perform no verification. Settings shall survive editing, copying and transfer until reset. An incompatible transfer or unsupported portable version shall fail before changing saved work. Only steps whose automatic moves occur exclusively on turn completion and which do not complete on entry shall accept PR checks. Incompatible edits and imports shall preserve saved state.

### REQ-TASKS-STEP-AUTHORITY-003: Read authoritative candidate evidence

- **AC-TASKS-STEP-AUTHORITY-003.1:** Verification shall require one authorized, unambiguous linked open request for the candidate repository and revision. Every selected predicate shall hold, including complete thread resolution and current human approval when selected.
- **AC-TASKS-STEP-AUTHORITY-003.2:** Draft success shall never stand in for post-promotion checks. Delayed, incomplete or inconclusive required checks shall keep the step open. An optional reviewer outage alone shall not block it. Current successful checks that demonstrably do not rerun shall remain usable. Each applicable promotion-triggered check shall succeed for the latest promotion. Unknown applicability shall block.
- **AC-TASKS-STEP-AUTHORITY-003.3:** Missing access or proof, held fork runs, unsupported capabilities and provider failures shall return the expected state, observation, available request link and safe next action without provider mutations.

### REQ-TASKS-STEP-AUTHORITY-004: Guard automatic movement with fresh proof

- **AC-TASKS-STEP-AUTHORITY-004.1:** Changed work, entry, owner, policy, link or pending corrections shall invalidate stale admission before movement or capacity reservation. Repeated verification shall be bounded and idempotent. Returning to a previously observed head or restoring old settings shall never restore prior authority.
- **AC-TASKS-STEP-AUTHORITY-004.2:** Every automatic completion path shall enforce configured conditions, including during cancellation and recovery. The owner shall see why advancement stopped and be able to retry. An authorized manual move shall remain explicit.

### REQ-TASKS-STEP-AUTHORITY-005: Build the natural-language step editor and explain blocked steps

- **AC-TASKS-STEP-AUTHORITY-005.1:** Desktop and phone users shall edit the condition and destination in a single readable move rule. Eligible steps shall offer local and PR presets and custom checks. Users shall be able to inspect, edit, reset and reload the saved policy without additional routing fields. Ineligible steps shall omit PR options except for repair.
- **AC-TASKS-STEP-AUTHORITY-005.2:** Users shall see the current wait or blocker, available link, expected result and recovery action at the task after reload. Retry shall expose progress, failure and recovery to keyboard and screen reader users. An authorized user shall be able to select among linked requests without changing the links. A stale selection shall prompt a refresh.
- **AC-TASKS-STEP-AUTHORITY-005.3:** Users shall edit the step name and color, launch behavior, conversation and instructions inline. Up to five applicable collapsed settings groups shall retain access to every applicable conversation, cancellation, capacity, board and archive option. Opening or switching steps shall cause no unintended writes. Autosave, duplicate, refresh and failed saves shall preserve unrelated settings and keep drafts with the correct step.
- **AC-TASKS-STEP-AUTHORITY-005.4:** Users shall add, edit and remove event moves without duplicates, loss of unrelated actions or conversion of relative targets. Each supported trigger shall have one editing location in the rule list. A PR choice or reset shall preserve signal timing. New starter workflows shall provide explicit handoffs while retaining human plan and design approval. Refreshing defaults shall preserve existing workflows and custom templates. Invalid combinations shall stay visible and unsaved with both repair paths. Unsupported actions shall survive editing.
- **AC-TASKS-STEP-AUTHORITY-005.5:** The editor shall provide equivalent keyboard and touch access through anchored desktop menus and phone sheets. It shall restore focus, support localized wrapping and zoom, provide 44 by 44 CSS pixel phone targets and allow read-only inspection without mutation.

### REQ-TASKS-STEP-AUTHORITY-006: Resume durable subscriptions

- **AC-TASKS-STEP-AUTHORITY-006.1:** Sessions shall yield for CI, reviewer replies or trusted external verification without repeated model turns. Relevant changes or deadlines shall resume the intended session once across restarts without implying step completion. Authorized callers shall be able to discover and refresh valid wait sources. A healthy 75-minute CI run inside an explicit two-hour wait shall require no interim inference.
- **AC-TASKS-STEP-AUTHORITY-006.2:** On the same revision, a CI wait shall report a new confirmed failure or success once. Check counts, pending work, superseded runs and conflicting or incomplete observations alone shall leave the session asleep. A new wait on the same outcome shall stay quiet. A confirmed rerun can produce another result. If confirmation remains unavailable, the agent shall receive the existing deadline or observation limit notice without a claim that CI changed.
- **AC-TASKS-STEP-AUTHORITY-006.3:** In desktop and phone chat, each queued or delivered workflow notification shall show a readable source badge. The badge shall name the workflow and the kind of wait when known. Reload shall preserve attribution, including for older messages with a verifiable workflow origin. Identical text from a person or another agent shall retain its actual sender.
- **AC-TASKS-STEP-AUTHORITY-006.4:** Delivery of a workflow notification shall preserve its recorded outcome. It shall neither count as a human correction nor cancel another wait. Genuine new input shall retain its priority over undelivered notifications.

### REQ-TASKS-STEP-AUTHORITY-007: Recover owned job waits

- **AC-TASKS-STEP-AUTHORITY-007.1:** Supported builds, tests and locks shall retain their handle, compact result and protected log reference across reconnection without rerunning commands. Unsupported or lost observation shall give an explicit recovery choice. A managed repository test shall resume its subscriber once with the exit result. An ordinary untracked shell shall report unsupported observation.

### REQ-TASKS-STEP-AUTHORITY-008: Prioritize corrections during waits

- **AC-TASKS-STEP-AUTHORITY-008.1:** Material corrections, steering and cancellation shall supersede waits at the first safe opportunity. Races shall preserve messages, pending questions and running operations without duplicate dispatch. A peer reply, gate outcome and wait callback for the same work shall cause at most one dispatch.

### REQ-TASKS-STEP-AUTHORITY-009: Renew review on changed inputs

- **AC-TASKS-STEP-AUTHORITY-009.1:** Reviewer proof shall apply only to the reviewed inputs. New heads, base drift or local changes shall reopen affected checks and review with the same reviewer where available, carrying unresolved findings. Delivery evidence alone shall preserve unaffected approval. Human approval and CI shall remain separate. Reviewers shall obtain current references through authorized tools. A verdict alone shall never advance a step. Repeated revisions shall require renewed approval even if original content returns.

### REQ-TASKS-STEP-AUTHORITY-010: Coalesce repeated requests and measure recovery

- **AC-TASKS-STEP-AUTHORITY-010.1:** Repeated delivery of one outstanding request shall produce one actionable notification across restarts. Distinct instructions, evidence and unresolved findings shall survive revision changes. Old successes shall never authorize newer work. Operators shall be able to measure duplicate work without message content. A delivered legacy correction shall require acknowledgment before fresh completion and shall never close an unrelated typed finding.

### REQ-TASKS-STEP-AUTHORITY-011: Keep agent review offers advisory

- **AC-TASKS-STEP-AUTHORITY-011.1:** When the previous owner offers review, the next owner shall retain the same completion rules as for an ordinary handoff. A missing, negative or outdated agent verdict and open review findings alone shall never prevent an otherwise eligible transition. This applies to existing requests after restart. A fresh valid completion shall advance once without rewriting review history.
- **AC-TASKS-STEP-AUTHORITY-011.2:** The workflow shall continue to enforce configured signals and change request conditions, including human approval. Owner, current visit, clarification and new work protections shall remain effective. An agent verdict shall neither satisfy these controls nor trigger movement. Stale or unauthorized verdicts shall still fail without changing review evidence.

## Exclusions

No new workflow stage, named-role detection, inferred verdict, automatic publication, promotion, approval of runs, merge, deployment, quota changes or universal process control. Verification confers no additional permissions.
