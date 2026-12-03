---
created: 2026-12-03
status: in-progress
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
legacy_specs: []
---

# Implementation Plan: LLM Gateway in provider usage limits

## Overview

Add LLM Gateway to the opt-in provider usage-limit engine: a client-safe account
identity and catalog defaults for its free, subscription and paid tiers.

## Scope

In scope: the `llmgateway` account prefix and kind in the usage bindings, and
three `llmgateway` entries in `limit_catalog.json`.

Out of scope: an LLM Gateway usage client and plan-based tier detection. Without
a usage reading there is no plan to detect, so the tier comes from the existing
rules and the owner's per-profile tier override.

## Technical approach

OpenCode profiles are already keyed by the provider of their model, so an
`llmgateway/...` model already gets its own account key. This plan only names
that account and gives the catalog its defaults; no new code path.

## Work orders

- [x] [Task 01: LLM Gateway account and catalog defaults](task-01-llmgateway-account-and-catalog.md)

## Changed-path coverage

Task 01 owns the `llmgateway` entries of `internal/agent/usage/limit_catalog.json`,
the LLM Gateway identity in `internal/backendapp/usage_bindings.go`, their tests,
and the documents in this plan package.
