---
status: active
system: workspaces
created: 2026-08-25
owners:
  - kandev
---

# Worktree Base Refresh Requirements

## Overview

The workspace system owns the base ref for a task worktree. A host worktree can
use a local base without remote publication. Remote refresh improves freshness,
but it must not prevent intentional local development.

Remote materialization has a different contract. If Kandev has no usable local
base, it must obtain the selected branch before it creates the worktree.

## Terminology

- **Local base:** A valid local ref that Kandev can use to create the worktree.
- **Best-effort refresh:** A remote refresh attempt that can fall back to a
  local base.
- **Required materialization:** A remote fetch that is necessary because no
  usable local base exists.
- **Fetched remote base:** The remote-tracking ref from a successful fetch.

## Requirements

### REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001: Local-First Worktree Base

**Intent:** Preserve local development while Kandev attempts to refresh remote
state before worktree creation.

**User story:** As a workspace user, I want Kandev to create worktrees from my
local branches without publishing them first.

#### Acceptance criteria

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.1:** When pull-before-worktree is
  disabled, Kandev shall use an available local base without remote access.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.2:** When pull-before-worktree is
  enabled and a local base exists, Kandev shall attempt a remote refresh before
  it creates or recreates the worktree.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.3:** When refresh has an
  authentication, network, timeout, missing-branch, or non-cancellation Git
  error, Kandev shall use the local base and show a credential-safe warning.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.4:** When the refresh succeeds,
  Kandev shall preserve local-only commits and include compatible remote
  commits when one ref contains the other.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.5:** When local and remote refs
  diverge, Kandev shall preserve the selected local base and show a warning.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.6:** When no local base exists,
  Kandev shall stop preparation if required materialization cannot provide the
  selected branch.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.7:** When one repository in a
  multi-repository task has a usable local fallback, its refresh error shall not
  stop the task agent.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.8:** When required materialization
  fails for any repository, Kandev shall stop the task agent and identify that
  repository in a credential-safe error.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.9:** When an authenticated remote
  advertises zero refs, Kandev shall use the marked local baseline from
  `REQ-WORKSPACES-EMPTY-REMOTE-REPOSITORIES-001`.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.10:** When the caller cancels
  preparation, Kandev shall stop without creating a fallback worktree.

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.11:** When a task repository is
  linked to a GitHub pull request, Kandev shall use the pull request's current
  base branch for materialization when live provider state is available, and
  shall retain the stored base when the provider lookup is unavailable.
  Cross-repository bases also obey criteria .15 through .19.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.12:** When polling observes that a
  linked pull request's non-empty base branch changed, Kandev shall update the
  matching task repository base without failing the pull-request sync if that
  secondary update is unavailable.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.13:** When required refresh for a
  pull-request task proves that the requested remote base no longer exists,
  Kandev shall use a different configured fallback only after that fallback
  refresh succeeds, and shall identify both branches in a warning. Without a
  usable fallback, preparation shall fail with a missing-remote-ref
  classification. Authentication, network, timeout, cancellation, divergent,
  uncertain, and other unproven failures remain fatal for pull-request tasks.
  This branch-only fallback does not apply to a repository-qualified PR base.

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.14:** When a base refresh fails,
  backend diagnostics shall identify the repository, operation, branch, and
  failure category. Known causes shall have a fixed diagnostic explanation.
  Unknown causes shall remain explicitly unknown. Diagnostics shall exclude
  credentials, remote URLs, and raw command output. Existing refresh and
  fallback decisions shall remain unchanged.

#### Repository-qualified PR bases

The workspace system owns base resolution and materialization. The task system
retains provider association ownership.
Delivery: [Fork PR base resolution](../../../plans/fork-pr-base-resolution/plan.md).

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.15:** For a PR-linked checkout, base resolution shall preserve the target repository and branch. A same-named fork branch shall not replace that target. Before applying live PR data, Kandev shall match the PR head repository and branch to the attached checkout, or to the validated contribution source when the attachment is the PR base repository.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.16:** Before required materialization succeeds, Kandev shall verify the target commit in the checkout. A provider-supplied base commit shall remain tied to its repository and branch.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.17:** When a cross-repository base cannot be resolved or fetched, required preparation shall fail without substituting a repository default. Errors shall preserve cancellation and omit credentials.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.18:** Automatic fallback and default-branch recovery shall preserve an explicit PR target. They shall not change repository defaults, push destinations, or another attachment's base.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.19:** Ordinary repository defaults and same-repository fallback behavior shall remain compatible. Every required repository must resolve independently; one valid repository shall not hide an unresolved fork base.

These criteria do not require a provider refresh for valid reused worktrees.
An explicit user-selected base branch remains authoritative across provider
refreshes until the user establishes a new comparison-target association.
Existing comparison-fetch failures keep their non-blocking status behavior
after workspace creation.

#### Repository checkout defaults

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.20:** A request-driven repository
  settings save that omits the default branch or pull-before-worktree choice
  shall preserve that choice from another successful save, including when the
  other save completed after this request first observed the repository. This
  applies to a rename, other settings edits, and a secret-binding replacement.
  Branch-only and refresh-only saves shall preserve the omitted companion
  choice in either write order, including enabling and disabling refresh.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.21:** A supplied valid default branch
  shall replace that choice; an explicitly blank branch shall retain its
  existing clear meaning. Explicit false shall disable pull-before-worktree.
  Omission shall preserve each choice independently, and a later successful
  explicit write to the same choice shall win. Null shall keep its current
  per-surface meaning: omission on optional-pointer save surfaces, rejection
  on a settings surface that declares the choice non-nullable. Creation
  defaults and other settings' update behavior shall remain unchanged.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.22:** The successful repository
  save response and its existing update event shall report both checkout
  choices committed by that mutation, including preserved choices changed
  before its write. An intervening later save shall not redefine that
  mutation's response or event. A failed, rejected, or cancelled-before-commit
  save shall leave no partial changes from that request and emit no success
  event. Repository settings and an accompanying secret-binding replacement
  shall succeed or roll back together under the existing failure contract.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.23:** Existing authorization,
  validation, read-only admission, and error outcomes shall continue to apply.
  Exact administration saves shall retain their timestamp precondition at the
  write boundary, including after a disjoint edit. Intentional complete-model
  writes and conditional default-branch recovery shall retain their established
  semantics. Desktop and phone users shall receive the same persistence
  outcome through existing supported save routes.

Delivery: [Preserve repository checkout defaults](../../../plans/preserve-repository-checkout-defaults/plan.md).
These criteria cover only the two checkout choices in request-driven settings
saves. They do not promise partial preservation for every repository field,
global event ordering, or freshness at the time a response is received.

#### Required refresh verification cause

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.24:** When a required refresh of an
  existing checkout branch cannot verify the refreshed ref, Kandev shall
  preserve the verification cause in the returned error and in a structured
  warning log, using the refresh warning detail when present and the warning
  summary otherwise. The preserved cause shall not include credentials, remote
  URLs, or raw command output. A verified refreshed ref and every existing
  fallback decision shall keep their current behavior.

#### Selected base identity

The following criteria clarify missing-base substitution under criteria .6,
.8, .13, and .19. Refresh fallback to the same selected local branch remains
subject to criteria .1 through .5.

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.25:** When a caller explicitly
  selects a base for new worktree materialization, Kandev shall use that base
  or fail preparation. A missing selection shall not become a repository
  default, including when the caller explicitly selects the configured default.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.26:** When preparation cannot
  resolve that selection, its error shall identify the requested ref and
  repository. It shall create no worktree or runnable workspace from another
  base and shall not start the agent. With refresh disabled, this failure
  shall perform no automatic remote-default lookup or additional fetch.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.27:** Automatic repository-default
  substitution shall require a separately recorded inherited or automatic
  default selection. An absent, invalid, or stale selection record for a
  non-empty base shall grant no substitution permission. A later explicit
  selection, including the same branch name, shall remove that permission.
  Eligible inherited/default recovery shall retain its existing warnings and
  refresh restrictions. A repository-qualified PR target shall remain strict.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.28:** Every required attachment
  shall satisfy its own selection policy before agent startup. One available
  base shall not hide an unresolved explicit base on another attachment,
  including two attachments of the same repository. A failed attempt shall
  preserve valid reused checkouts. After deliberate repository repair, retry
  shall use the original selection without requiring a replacement task.

These criteria apply when materialization needs a new source base. They do not
revalidate an already valid reused checkout or discard its local changes.
Authenticated empty-remote bootstrap retains criterion .9.
Older attachments with ambiguous non-empty bases can now require deliberate
repair instead of automatic branch substitution.

Delivery: [Explicit worktree base selection](../../../plans/explicit-worktree-base-selection/plan.md).

#### Lock contention recovery

Criteria .29 through .34 extend refresh failure recovery. Existing refresh and
base-selection criteria remain active. Delivery belongs to the
[lock recovery plan](../../../plans/git-refresh-lock-recovery/plan.md).

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.29:** When a backend base fetch or
  fast-forward pull reports recognized lock contention, Kandev shall retry
  within that refresh operation. Each command shall have at most four attempts.
  A successful first attempt shall require no retry delay.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.30:** Retries shall share the
  command's existing execution deadline, starting after its first admission.
  Cancellation or deadline expiry shall stop further attempts and retain its
  existing error identity. Cancellation shall create no fallback worktree.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.31:** When a lock failure leaves a
  partial fast-forward, a successful retry shall complete that update through
  Git without discarding independent local changes. A retry shall not require
  an empty index. Changes that prevent a fast-forward shall retain the existing
  failure policy.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.32:** Retries shall preserve the
  selected repository, branch, credential route, and required-refresh policy.
  Other failure categories shall retain their existing behavior. A lock failure
  shall not authorize another base or make an unverified PR base usable.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.33:** When required refresh exhausts
  its lock retries, preparation shall fail through the existing launch-error
  surface. Its error shall identify lock contention, the operation, and the
  attempt count. Diagnostics shall retain repository and branch context without
  credentials, remote URLs, or raw Git output. The error shall permit an
  ordinary launch retry after contention ends.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.34:** Automatic lock recovery shall
  preserve lock files and local content. It shall not remove an unknown lock,
  reset the checkout, force-update a ref, or restart a task automatically.
  Persistent or uncertain failures shall remain visible for deliberate recovery.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35:** When a pull-request task's
  base refresh succeeds and the local base branch has diverged from the
  refreshed remote base, Kandev shall use the refreshed remote base, leave both
  refs unchanged, and show a warning that names both refs. This overrides .5
  for pull-request bases only; the divergence exclusion in .13 applies to
  refresh failures, not to a verified successful refresh. A pull that fails for
  any reason other than a fast-forward refusal, including a deadline,
  cancellation, or exhausted lock retries, shall keep its failure. When a
  missing base falls back to a diverged branch, the warning shall name the
  missing base and both diverged refs.

#### Repositories without a checkout

Git can mark a source repository as bare, either by design or after an
accidental `core.bare` change. Such a repository has no checkout to
fast-forward, but it can still supply a worktree base. Delivery:
[Bare source repository refresh](../../../plans/bare-repository-refresh/plan.md).

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36:** When Git reports the source
  repository as bare and the base fetch succeeds, Kandev shall select the base
  from the local and fetched refs without updating a checkout. Ordinary and
  pull-request tasks shall start without a refresh warning when one ref
  contains the other. Divergence shall retain criteria .5 and .35, and fetch
  failures shall retain their existing policy.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.37:** Kandev shall not change the
  bare setting of a source repository or ask the user to change it in order to
  start a task. Backend diagnostics shall record that the checkout update was
  skipped. If Git still refuses an update because no checkout exists, the
  failure shall have a known category under criterion .14.

### REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002: Fresh base at the first agent start

**Intent:** Opening a task can create its worktree long before an agent runs. The first agent must not start from that old base when nothing has used the worktree.

- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.1:** When the first agent starts in an unused host worktree and pull-before-worktree is enabled, Kandev shall fast-forward that worktree to the refreshed base before the agent receives its prompt.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.2:** A worktree is unused only when no session in its task environment has recorded a turn or has a running agent, the worktree has no changed or untracked files, and its branch has no commits of its own.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.3:** Kandev shall not advance a worktree with an explicit checkout branch, a pull request, a contribution source, or a borrowed or shared environment.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.4:** When any condition is false or cannot be verified, Kandev shall leave the worktree unchanged and start the agent. It shall never reset, rebase, stash, or recreate the worktree for this purpose.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.5:** When the refresh or the fast-forward fails, Kandev shall keep the existing worktree, show a credential-safe warning, and start the agent. Cancellation shall stop the start.
- **AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.6:** In a multi-repository task, each repository shall be evaluated separately.

## Compatibility

This requirement replaces the universal fail-closed refresh behavior from
Kandev v0.92.1. Remote-only executors and branches keep strict materialization.

## Out of scope

- Making setup-script errors fatal.
- Refreshing a valid worktree that Kandev reuses, except as
  REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002 defines.
- Advancing unused checkouts on container, SSH, or other remote executors.
- Adding a background repository-refresh service.
- Resetting, rebasing, merging, or removing local refs.
- Changing agent Git transport after the agent starts.
- Pushing a local branch during worktree preparation.

## System design

- [Worktree Base Refresh System Design](../system-design/worktree-base-refresh.md)
- [Worktree base selection](../system-design/worktree-base-selection.md)
- [Worktree refresh lock recovery](../system-design/worktree-base-refresh-recovery.md)
- [Worktree first-start refresh](../system-design/worktree-first-start-refresh.md)
