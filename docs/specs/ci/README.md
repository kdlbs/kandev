---
status: active
system: ci
specification_version: 1
migration: in_progress
owners:
  - kandev
---

# CI automation system

## Purpose

The CI automation system defines base-controlled GitHub Actions behavior for
contributor pull requests. It owns the trust gates for AI review, preview
deployment, and pull request walkthrough generation.
It also owns executable-input and credential boundaries for publication
workflows. The [release system](../release/README.md) retains release channel,
artifact, signing, and backfill semantics.

## Ownership

- Maintainer approval labels and their persistence rules.
- Direct contributor allowlist gates and their fail-closed behavior.
- Workflow event filters and job-level authorization expressions.
- Review-first verification and merge evidence.
- Permissions and credential boundaries for review, preview, walkthrough, and
  publication jobs.
- Workflow contract tests for these boundaries.
- Pull request documentation coverage and explicit exceptions.
- Pull request UI evidence checks and persistent maintainer exceptions.

## Exclusions

- The review provider prompts and provider-specific agent behavior.
- The preview deployment command and its infrastructure.
- The walkthrough skill, renderer, and artifact format.
- Kandev application state or user-interface behavior.

## Migration

The new shared trust contract replaces the label portions of the
[Claude fork review allowlist requirement](../integrations/requirements/claude-fork-review-allowlist.md)
and the
[PR walkthrough requirement](../ui/requirements/pr-walkthrough.md). Provider
and walkthrough behavior remains in those canonical owning systems.
