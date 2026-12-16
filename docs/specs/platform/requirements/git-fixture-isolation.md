---
status: active
system: platform
created: 2026-12-15
owners:
  - kandev
---

# Git fixture isolation requirements

## Overview

Platform owns shared repository validation. Contributors must be able to run
the harness, specification and architecture lint tests from a hook or a merge
check without redirecting later Git operations in their checkout.

## Terminology

A fixture is a temporary repository created by a test. The caller repository
is the checkout selected by the invoking process, including any linked worktrees.

## Requirements

### REQ-PLATFORM-GIT-FIXTURE-ISOLATION-001: Preserve the caller repository

**Intent:** A validation run can create test repositories without changing
where Git looks for the contributor's files.

**User story:** As a contributor, I want checks on a candidate merge to leave
my checkout usable for the next pull.

#### Acceptance criteria

- **AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.1:** Given inherited Git settings
  pointing outside the fixture, all three suites shall initialize, stage and
  inspect fixture files with the same outcomes as in a clean environment.
- **AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.2:** After a successful check or
  a failing child command and temporary directory cleanup, caller configuration,
  index, refs and working files shall remain unchanged and Git shall still
  resolve the original checkout.
- **AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.3:** Repository guidance for merge
  checks shall give agents a way to run tests without forwarding a live Git
  directory paired with a temporary working directory and explain how to
  verify the caller afterwards.

## Out of scope

Runtime branch refresh, automatic repair of user configuration, unrelated
test frameworks and changes to how production linters select their inputs.
