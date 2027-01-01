---
status: draft
system: agents
created: 2026-12-30
owners:
  - Kandev
---

# Recovery Notices Requirements

## Overview

When a session cannot continue, the user needs one short message and one obvious
next step. This capability defines how an active recovery is presented. Agents
owns it because agents own recovery eligibility.

[Session recovery failures](session-recovery-failures.md) still owns ownership,
history, correlation, diagnostics and eligibility. This capability never makes an
ineligible action available. The [usage-limit notice](claude-session-limit-classification.md)
keeps its own criteria and uses the same shape.

## Terminology

- **Recovery notice:** The active recovery surface at the composer position.
- **Main action:** The one recommended eligible action.
- **Second action:** The one alternative shown beside the main action.
- **Dependent panel:** A Files, Changes or terminal panel whose failure is
  correlated with the session failure that the notice owns.

## Requirements

### REQ-AGENTS-RECOVERY-NOTICE-001: One compact notice

**Intent:** Explain a blocked session in a glance, without an alarming card.

#### Acceptance criteria

- **AC-AGENTS-RECOVERY-NOTICE-001.1:** An active recovery shall show one compact notice with a state icon, a title, one short reason, the main action and at most one second action. Its surface shall be neutral. Only the icon shall use a warning colour, and text shall not be red.
- **AC-AGENTS-RECOVERY-NOTICE-001.2:** Every other eligible action and Technical details shall be in one labelled More actions menu. No eligible action shall be lost, and the menu shall be absent when it would be empty. A notice without an eligible action shall explain the prerequisite and show no inert main action.
- **AC-AGENTS-RECOVERY-NOTICE-001.3:** A consequence that the user must know before acting shall be readable before activation, beside the visible action or in its menu item. Existing confirmations shall remain.
- **AC-AGENTS-RECOVERY-NOTICE-001.4:** Pending and failed attempts shall update the same notice in place. Pending recovery shall name the operation and disable equivalent actions. A failed attempt shall replace the title and reason, keep the original cause in Technical details and offer only actions that remain eligible.
- **AC-AGENTS-RECOVERY-NOTICE-001.5:** Phone shall place the title and reason above one action row with the same actions and order as desktop. Touch targets shall measure at least 44 pixels. Long names, translations and enlarged text shall wrap without horizontal document overflow, and open details shall not add a nested scroll area.
- **AC-AGENTS-RECOVERY-NOTICE-001.6:** Keyboard and touch shall reach the menu and details. Closing the menu, details or a confirmation shall return focus to a surviving control. Existing announcement and focus rules shall remain. All new copy shall use the selected locale.

### REQ-AGENTS-RECOVERY-NOTICE-002: Clear message for each cause

**Intent:** Say what happened in plain words and recommend the action that fits.

#### Acceptance criteria

- **AC-AGENTS-RECOVERY-NOTICE-002.1:** An agent that stopped or was interrupted after startup, without a more specific cause, shall be titled as stopped. Resume shall be the main action when eligible. Use another agent shall be the second action when Resume is offered, and shall open the existing handoff flow. Startup failures and typed causes shall keep their specific titles.
- **AC-AGENTS-RECOVERY-NOTICE-002.2:** A dynamic route that waits for a decision and its session failure shall share one notice. Try next agent shall be the main action and Retry the second action. Stop, Cancel wait when available and the failure's remaining eligible actions shall be in the menu. A known deadline shall be visible. Error class, code and tries shall be in Technical details.
- **AC-AGENTS-RECOVERY-NOTICE-002.3:** An authentication failure shall ask the user to sign in, name the provider when known and name the environment where login is required. Usable login methods and links shall stay visible in the notice. The eligible Resume or Restart session shall be the main action.
- **AC-AGENTS-RECOVERY-NOTICE-002.4:** A storage failure shall name the storage cause and show known measurements. A local capacity failure shall offer Open storage settings as the main action when the user has access, and an eligible Resume as the second action. Other storage failures shall offer their eligible recovery action as the main action. The failure time shall be in Technical details.
- **AC-AGENTS-RECOVERY-NOTICE-002.5:** A managed runtime failure shall name the preparation or startup problem, with its attempt count when known. Retry runtime shall be its only visible action.
- **AC-AGENTS-RECOVERY-NOTICE-002.6:** A managed clone relocation shall say that files must move before the session can resume and that they are safe. Move files and resume shall be the only visible action and shall keep its confirmation. Live progress and an unresolved status check shall appear in the same notice.
- **AC-AGENTS-RECOVERY-NOTICE-002.7:** Every other blocked state, including branch loss, history continuation, a damaged delivery record, a missing profile and a refused recovery, shall use the same notice with its existing explanation and recommended action.

### REQ-AGENTS-RECOVERY-NOTICE-003: Quiet dependent panels

**Intent:** Report one failure once, instead of repeating it in every panel.

#### Acceptance criteria

- **AC-AGENTS-RECOVERY-NOTICE-003.1:** While a visible recovery notice owns the correlated failure, a dependent panel shall show one muted sentence that says its content appears when the session resumes. It shall show no alert icon, title, link, retry or diagnostics.
- **AC-AGENTS-RECOVERY-NOTICE-003.2:** An independent or uncorrelated workspace failure, or one without a visible owner, shall keep its explanation, details and eligible retry. Panels shall change between both states without a reload.
- **AC-AGENTS-RECOVERY-NOTICE-003.3:** A panel that is reconnecting shall keep its progress message. When its workspace becomes available, including read-only, the content shall replace the sentence.

## Out of scope

- New recovery operations, retry authority, eligibility rules or backend fields.
- The startup recovery bar, storage advisory, connection banner, transient retry
  countdown and long-wait notice.
- The neutral stopped-session banner, uncertain-delivery controls and the
  task-level launch error surfaces.
- Failed turns in a usable session, which
  [ACP prompt error continuity](../../platform/requirements/acp-prompt-error-continuity.md) owns.

## Design and delivery

- [System design](../system-design/recovery-notices.md)
- [Implementation package](../../../plans/recovery-notices/plan.md)
