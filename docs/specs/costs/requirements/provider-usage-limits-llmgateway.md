---
status: draft
system: costs
created: 2026-12-03
owners:
  - kandev
---

# Provider usage limits: LLM Gateway

## Overview

[LLM Gateway](https://llmgateway.io) is an open-source, OpenAI-compatible gateway that OpenCode profiles reach with `llmgateway/<model>` model IDs. With [provider usage limits](provider-usage-limits.md) turned on, an LLM Gateway account needs its own identity and catalog defaults, like OpenRouter and OpenCode Go, so its free, subscription and paid tiers get limits and the operator can reset or block it. Everything here stays behind `features.providerUsageLimits`, off by default.

## Requirements

### REQ-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001: LLM Gateway account and catalog defaults

**Intent:** An OpenCode profile whose model has the `llmgateway` provider prefix is limited as one LLM Gateway account instead of an unknown provider without defaults.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.1:** A host-bound OpenCode profile with an `llmgateway/...` model is bound to the `llmgateway` account, separate from the OpenRouter, OpenCode Go and OpenCode Zen accounts that share the credential file. The provider limits API names it with the client-safe identity `llmgateway` and the account kind `llmgateway`, never the credential path.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.2:** The embedded catalog holds LLM Gateway defaults with provenance: free tier 20 requests per minute counted per model (measured); subscription tier 120 requests per minute and 50 concurrent turns (measured); paid tier 600 requests per minute, 100 concurrent turns and USD budgets of 25 per UTC day and 250 per UTC month (published). Owner and learned values still take precedence.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.3:** Kandev reads no LLM Gateway usage endpoint. The tier comes from the existing rules (free model name or catalog, the profile billing type, or the owner's per-profile tier override), and unknown usage still admits.

## Exclusions

An LLM Gateway usage client and plan-based tier detection are not part of this requirement.
