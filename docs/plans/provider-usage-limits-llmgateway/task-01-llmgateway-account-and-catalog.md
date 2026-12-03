---
id: "01-llmgateway-account-and-catalog"
title: "LLM Gateway account and catalog defaults"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-LLMGATEWAY-001.3
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 01: LLM Gateway account and catalog defaults

## Summary

Name the `llmgateway` account in the provider limits API and add LLM Gateway
free, subscription and paid defaults to the embedded limit catalog.

## In scope

- `accountPrefixLLMGateway` and `accountKindLLMGateway` in `usage_bindings.go`.
- Three `llmgateway` catalog entries with their provenance.

## Out of scope

An LLM Gateway usage client and plan-based tier detection.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/usage/ -run 'LimitCatalog')
(cd apps/backend && go test -p 2 ./internal/backendapp/ -run 'OpenCodeUsageBinding|ProviderLimit')
python scripts/lint-spec-files.py --all
```
