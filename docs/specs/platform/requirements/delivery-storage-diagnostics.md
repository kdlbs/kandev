---
status: active
system: platform
created: 2026-10-27
updated: 2026-12-22
owners:
  - kandev
---

# Delivery storage diagnostics requirements

## Overview

Users need the actual storage cause when agent output pauses or a session fails.
The message must identify the affected runtime and a useful recovery action.

Platform owns this contract because it owns delivery evidence across executors.
The existing [delivery contract](durable-agent-delivery.md) retains storage and admission authority.
The [agent recovery contract](../../agents/requirements/session-recovery-failures.md) retains session recovery behavior.

This proposal covers storage diagnostics, including their desktop and phone presentation.
It does not change cleanup policy or infer why disk usage grew.

## Terminology

- **Current observation:** A recent storage report from the currently owned runtime.
- **Failure snapshot:** Storage evidence captured when the reported operation failed.
- **Unknown measurement:** A value that the source cannot establish. It is different from zero.

## Requirements

### REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001: Accurate storage causes

**Intent:** Distinguish host capacity problems from delivery limits and other storage errors.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.1:** Reports shall distinguish low disk space, filesystem allocation exhaustion, filesystem quota exhaustion, journal limits, stream limits, oversized events, and unclassified storage errors.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.2:** The owning agentctl shall report capacity from its executor's monitored filesystem. Reports shall identify journal or workspace storage and shall not substitute backend-host capacity.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.3:** Known measurements shall include their observation time and units. Reports shall distinguish filesystem availability, required write capacity, retained bytes, and configured limits.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.4:** Unknown measurements shall remain unknown. Malformed values, unsupported fields, and old error text shall not establish low disk capacity or a specific limit.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.5:** A terminal storage cause shall retain its failure snapshot across reload and reconnect. A later capacity sample shall not rewrite that historical cause.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.6:** Diagnostics shall exclude prompts, tool output, credentials, raw provider errors, and arbitrary paths. Existing ownership and permission restrictions shall apply.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-001.7:** When a recorded write failure blocks delivery, live health shall retain its validated reason and measurements. An untyped secondary error shall preserve the diagnosed cause of the same unresolved failure.

### REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002: Storage pressure visibility

**Intent:** Expose a blocked output path even when that path cannot save another event.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.1:** When owner-verified status reports a storage warning or storage pressure, connected chat shall show that observation without another journal event or prompt, unless the user dismissed the composer notice under requirement 004.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.2:** Current pressure, recovered capacity, and unavailable observations shall remain distinct. After 90 seconds without a fresh observation, the UI shall label measurements as last reported.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.3:** A pressure observation shall not establish process termination, prompt failure, turn completion, or permission to repeat an instruction.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.4:** Fresh recovery shall clear only the corresponding live condition, subject to its clearance threshold. It shall not resolve historical failures, delivery uncertainty, or other recovery restrictions.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.5:** Delayed observations from a previous execution or native generation shall not replace current diagnostics. Unrelated sessions shall retain independent state.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.6:** When SQL persistence fails but control traffic remains available, the live warning shall remain available to connected users. It shall not claim durable persistence.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.7:** Observation work shall remain bounded and independent of browser count. Unsupported peers and failed status requests shall preserve ordinary recovery behavior without a false healthy result.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.8:** At 90% filesystem usage or above, users shall receive an advisory warning. After usage falls below 85%, that warning shall clear.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.9:** Warning sampling shall use a 30-second interval and share valid samples across tasks on the same proven filesystem. Available fresh samples shall be reusable.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.10:** The advisory shall leave running tasks and prompt admission unchanged. Existing write-capacity protection shall remain independent of the warning threshold and sample cache.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.11:** Local, SSH, Sprites, Docker, and Kubernetes environments shall retain independent observations. A shared profile, hostname, path string, or filesystem identifier alone shall not establish shared storage.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.12:** Concurrent tasks shall reuse one capacity sample within a proven shared agentctl environment and filesystem. Separate executor filesystems shall receive separate samples.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.13:** Capable agentctl instances shall support the advisory independently of durable delivery. Without a configured journal, workspace capacity shall remain explicitly identified as workspace storage.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.14:** Background warning checks shall reuse existing executor connections. They shall not start, restore, or wake an inactive remote environment solely to collect capacity.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.15:** After a turn settles, current delivery health shall remain observable while its runtime connection remains owned. A fresh, supported recovery report shall clear the matching live pressure without another prompt.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.16:** Capacity and delivery pressure shall retain independent observation ages. A capacity refresh shall not make old pressure current. After 90 seconds without a pressure observation, its visible headline shall say last reported.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.17:** Missing, unsupported, failed, or replaced-owner delivery reports shall not establish recovery. Healthy capacity alone shall not clear pressure or its historical failure evidence.

### REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003: Actionable recovery presentation

**Intent:** Help users recover the affected session without unnecessary loss of conversation context.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.1:** Chat shall show the specific storage cause before Technical details. High usage, immediate write pressure, and historical interruptions shall use different wording.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.2:** Local runtime capacity failures shall offer the existing Storage settings entry when the viewer has access. Remote failures shall identify executor storage instead.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.3:** Physical capacity guidance shall explain how to free space and continue the same session. It shall not recommend journal deletion or a fresh conversation as a capacity remedy.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.4:** Existing recovery admission, pending state, Stop, and uncertainty rules shall remain authoritative. The UI shall not start cleanup, change policy, or resume a session itself. Requirement 005 defines backend-owned automatic resume.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.5:** Technical details and copied diagnostics shall retain only validated evidence. Users shall see the failure time separately from the latest observation time.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.6:** Desktop and phone shall expose the same cause, measurements, details, and eligible actions. Phone and coarse-pointer targets shall measure at least 44 pixels.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.7:** The phone advisory shall remain a compact row above the composer. Recovery actions shall follow [recovery notices](../../agents/requirements/recovery-notices.md), and expanded details shall retain one bounded scroll owner.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.8:** All new copy and measurement formatting shall use the selected locale. Every shipped real locale shall include the new copy.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.9:** The 90% advisory shall show usage and available capacity when known. It shall not claim that work paused or offer Resume without a separate recovery cause.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.10:** Each visible chat composer shall show at most one advisory row with vertical padding. Extra guidance and measurements shall remain available through explicit disclosure.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-003.11:** A blocked-output headline shall lead with the established cause or report delivery blocked when the cause is unknown. Free-space guidance and disk usage in that headline require evidence of low disk space. When another cause owns the headline, a concurrent high-usage advisory shall expose its measurements in Details with its own label.

### REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004: Composer notice dismissal

Users shall be able to dismiss the Storage row like the merged PR notice.

- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.1:** Each visible composer Storage notice shall expose a labelled Dismiss control. Activating it shall hide the row and its expanded details immediately.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.2:** Dismissal shall apply to the current task within the browser tab session. It shall survive reload, task switching, and later observations, including pressure changes. Other tasks shall remain independent. A fresh tab session shall start without that dismissal.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.3:** Dismissal shall change presentation only. Monitoring, stored health, historical failure cards, recovery restrictions, and composer drafts shall remain unchanged.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.4:** Desktop and phone shall expose the same dismissal action. Keyboard users shall be able to activate it. Phone and coarse-pointer hit targets shall measure at least 44px in both dimensions, without clipping or document overflow.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.5:** If browser storage is unavailable, dismissal shall still hide the mounted notice without an error. Persistence across remount or reload is then not guaranteed.

### REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005: Automatic resume after low disk space

**Intent:** Agents stopped by low disk space shall continue without user action once space is available.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1:** When Kandev stops a turn because of low disk space, a full filesystem, or an exhausted disk quota, it shall record that cause separately from a user cancellation. The stop shall not complete a workflow step.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2:** After the session's own runtime reports writable storage continuously for 60 seconds, Kandev shall send one message to the same conversation. The message shall say that the agent stopped because of low disk space, that space is available again, and that it should check any interrupted command and continue.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.3:** The message shall be visible in chat. Kandev shall not resend the original prompt or directly repeat a tool call.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.4:** A new or queued user message, Stop, archive, deletion, reset, or a pending question or permission shall take precedence over automatic resume. User-cancelled turns shall never resume automatically.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.5:** Kandev shall send at most three consecutive automatic resumes. A normally completed turn or a user message shall reset the count. After the limit, chat shall explain that automatic continuation stopped and existing manual recovery shall remain available.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.6:** The pending resume and its count shall survive a backend restart. Resume shall wait until existing recovery restores the session's runtime. An uncertain earlier send shall not be repeated.
- **AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.7:** Automatic resume shall cover interactive and workflow task sessions. Office, automation-owned, dynamically routed, and passthrough sessions, and older runtimes without the recorded cause, shall keep their existing behavior.

## Out of scope

- Changes to journal quotas, disk reserves, acknowledgment, retention, or cancellation policy.
- Automatic cleanup, new cleanup permissions, or changes to cleanup defaults.
- Disk growth forecasting, cross-task incident grouping, or disk usage attribution.
- Recovery from erased native state, or replacement of uncertain instructions.

## Design and delivery

- [System design](../system-design/delivery-storage-diagnostics.md).
- [Implementation package](../../../plans/delivery-storage-diagnostics/plan.md).
- [Post-turn recovery fix package](../../../plans/delivery-storage-recovery/plan.md).

- [Automatic resume design](../system-design/delivery-storage-auto-resume.md).
- [Automatic resume package](../../../plans/low-disk-auto-resume/plan.md).
- [Composer notice dismissal package](../../../plans/storage-notice-dismissal/plan.md).
