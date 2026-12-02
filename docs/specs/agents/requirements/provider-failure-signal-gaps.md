---
status: active
system: agents
created: 2026-12-03
updated: 2026-12-03
owners:
  - kandev
---

# Provider Failure Signal Gaps Requirements

## Overview

Some provider failures reach Kandev in a shape the existing classification
paths miss, so a quota-limited candidate looks healthy or its reset time is
lost:

- An ACP agent can end a prompt normally (`end_turn`) after its only
  assistant text was a provider quota notice. The turn then completes as a
  success and dynamic routing never sees the quota failure.
- OpenCode can state a relative reset in seconds or join its units with
  commas and "and". The adapter parsed neither, so the reset was dropped or
  cut short.

## Requirements

### REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-001: Quota notice on a normal prompt return

**Intent:** A prompt whose assistant output is only a provider quota notice is
a quota failure, not a completed turn.

**User story:** As an operator using a dynamic profile, I want a candidate
that answered with its provider's quota notice to fail as quota-limited, so
that routing moves on instead of recording an empty success.

#### Acceptance criteria

- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.1:** The notice "You have reached
  your current quota for this period. Your limit will reset in N ..." shall
  classify as `quota_limited` with high confidence when it opens the current
  turn's assistant output, and its relative duration (days, hours, minutes)
  shall give the reset from the observation time. The same words quoted later
  in the output shall stay ordinary output.
- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.2:** Other provider notices, such as
  the Codex usage-limit and credit notices, shall keep their existing handling:
  they shall not settle a prompt that the agent completes successfully.
- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.3:** When the notice arrives in
  several chunks, a chunk shall stay diagnostic only while the joined reset
  phrase is a whole or partial duration list. Any other text after it ends the
  correlation and is ordinary output.
- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.4:** A complete notice shall settle
  the running prompt as that quota failure, as an OpenCode stderr quota
  diagnostic does. A prompt that returns normally, not cancelled, while the
  notice is its last assistant text, complete or ending on a whole duration,
  shall settle as that quota failure. Output after the notice shall keep the
  normal completion and the replay fence.
- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.5:** A handed-off, abandoned, or
  user-cancelled prompt shall not settle from a notice, so text whose owner is
  ambiguous cannot fail another turn.

### REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-002: OpenCode relative reset units

**Intent:** An OpenCode relative reset keeps its full duration.

#### Acceptance criteria

- **AC-AGENTS-PROVIDER-FAILURE-SIGNALS-002.1:** The OpenCode stderr adapter
  shall accept seconds as a reset unit and units joined by spaces, a comma, or
  "and" (for example `Resets in 3 days, 4 hours and 19 min`). A zero duration
  shall give no reset.

## Out of scope

- An external error rule catalog and keyword handling for unmapped HTTP
  statuses.
- Recovery card presentation for providers other than OpenCode.
