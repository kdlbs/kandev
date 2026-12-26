---
status: draft
system: integrations
created: 2026-12-25
owners:
  - kandev
---

# Remote Repository Search Requirements

## Overview

Repository pickers load the 100 most recently active repositories of each
connected GitHub or GitLab account. A user with access to more repositories
must be able to find the others by typing, and must be able to tell a search
with no match from a search that is running or has failed.

The integration system owns this contract because it owns listing and searching
provider repositories. The task system owns how a picker ranks the results; see
[repository picker ranking](../../tasks/requirements/repository-picker-ranking.md).

## Terminology

- **Recent list:** The up to 100 most recently active repositories of a
  provider that a picker loads before the user types.
- **Repository path:** The provider path including its owner or namespace, such
  as `kdlbs/kandev` or `group/subgroup/project`.
- **Eligible repository:** A repository that the picker can already offer under
  existing connection, workspace scope and automation-visibility rules.

## Requirements

### REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001: Find any accessible repository

**Intent:** Remove recent activity as a condition for finding a repository.

**User story:** As a user with access to thousands of repositories, I want the
picker to search my provider when I type, so that I can start a task in a
repository that has been quiet for a long time.

#### Acceptance criteria

- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1:** When the user types at
  least three characters that occur in the path of an eligible GitHub or GitLab
  repository, the picker shall list that repository even if it is absent from
  the recent list. Matching shall ignore case and accept text that spans the
  namespace and name, such as `group/project`. Shorter text shall keep
  filtering the recent list and may also show matches found by the provider.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.2:** When the typed text occurs
  in a GitLab project's display name but not in its path, the picker shall list
  that project.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.3:** When more than 100
  repositories of a provider match, the picker may omit some matches, but shall
  keep repositories whose name or path equals the typed text ahead of partial
  matches, regardless of their activity.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.4:** While the search input is
  empty, the picker shall show the recent list. Clearing the input shall
  restore it without waiting for the provider.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.5:** Search shall offer only
  eligible repositories. A picker limited to one provider shall search only that
  provider, and the workspace repository scope editor shall keep searching
  outside the saved scope.

### REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002: Truthful search progress and failure

**Intent:** Never report a repository as missing before the provider answered.

**User story:** As a user searching for a repository, I want to see whether the
search is still running or has failed, so that I do not conclude that the
repository does not exist or that I lack access.

#### Acceptance criteria

- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1:** From the first typed
  character until the search settles, the picker shall show a loading
  indication, keep already loaded matches selectable, and not show the
  "No repositories found." message.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.2:** The picker shall send at
  most one search per provider for each pause in typing. A response for earlier
  text, or for a previous workspace, shall not replace the results or error of
  the current text.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3:** When a provider's search
  fails or exceeds its time limit, the picker shall show that provider's error
  and a way to retry, keep matches from the recent list and other providers
  selectable, and not show the "No repositories found." message.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.4:** Typing or pasting a
  supported repository URL shall keep its existing behavior and shall not start
  a GitHub or GitLab search.
- **AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.5:** When the user refreshes or
  retries with text in the search input, the picker shall repeat the search with
  current provider data and keep the typed text.

## Out of scope

- Search behavior inside plugin repository providers, which already receive the
  search text.
- Loading more than 100 results per provider or adding result pagination.
- Matching repository descriptions or topics.
- Changing which repositories a connection, workspace scope or automation
  identity can access.

## Implementation plans

- [Remote repository search](../../../plans/remote-repository-search/plan.md)
