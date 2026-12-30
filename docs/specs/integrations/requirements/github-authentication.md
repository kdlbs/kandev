---
status: active
system: integrations
created: 2026-07-19
owners:
  - Kandev
---
# Workspace GitHub Authentication Requirements

## Overview

GitHub credentials must not silently cross workspace boundaries. A local workspace may only need a human PAT or a named `gh` CLI account, while unattended company automation benefits from a GitHub App's short-lived, repository-scoped installation tokens. Users also need to keep work and personal automation under different GitHub Apps without operating separate Kandev deployments.

Host families and host-specific authentication policy are defined by the
[GitHub Enterprise host requirements](github-enterprise-hosts.md).

## Requirements

### REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001: Workspace GitHub Authentication

**Intent:** GitHub credentials must not silently cross workspace boundaries. A local workspace may only need a human PAT or a named `gh` CLI account, while unattended company automation benefits from a GitHub App's short-lived, repository-scoped installation tokens. Users also need to keep work and personal automation under different GitHub Apps without operating separate Kandev deployments.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.1:** Every workspace chooses exactly one automation source: PAT, a named `gh` CLI account, a verified GitHub App installation, or the migration-only `legacy_shared` source.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.2:** GitHub App registration is configured from the workspace GitHub settings flow. There is no singleton GitHub App settings page and no automatically active deployment App.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.3:** A workspace may select a GitHub App registration already known to the Kandev deployment, import an existing GitHub App that the user owns, or create a new GitHub App through GitHub's App Manifest flow. Import and creation guide the user through ownership, callback, webhook, permission, visibility, and installation requirements.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.4:** The deployment stores a catalog of GitHub App registrations because a user may intentionally reuse one App across workspaces. Each workspace still explicitly selects and connects an App installation independently. Selecting an existing registration never binds another workspace automatically.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.5:** Users who require independent root credentials, bot identity, revocation, or ownership create a separate registration for each trust boundary. Work and personal workspaces can therefore use different Apps.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.6:** Reusing one registration shares its App private key, client secret, webhook secret, permission policy, and bot identity. Installation tokens, workspace repository scope, connection generation, broker leases, health, and personal OAuth tokens remain workspace isolated.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.7:** A newly created App defaults to private, meaning GitHub permits installation only on the account that owns it. The user may explicitly choose public when the same App must be installable on other GitHub accounts or organizations. Public does not list the App in Marketplace, reveal secrets, or grant repository access without installation approval.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.8:** PAT and named CLI automation act as the verified human account. A separate `My GitHub` connection is only offered when workspace automation uses a GitHub App, because App installations are not people and cannot provide authenticated-viewer semantics.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.9:** When a Local or Worktree task inherits executor Git credentials, every Kandev-managed GitHub checkout shall use the current host `gh` clone protocol for the repository's validated GitHub host. Host-specific configuration takes precedence over global configuration, and SSH is used when neither scope provides a supported protocol.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.10:** Every Local or Worktree launch and resume shall re-evaluate the inherited clone protocol. The system shall reconcile the Kandev-managed checkout before task preparation continues. This behavior shall not require a backend restart. Kandev shall not rewrite the origin of a user-managed local checkout.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.11:** When a Local or Worktree task launches or resumes, the system shall inspect each attached Kandev-managed GitHub checkout before the agent starts. This behavior includes a prepared workspace that the task reuses.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.12:** The system shall reconcile each managed checkout to the canonical transport for the current task policy. It shall not rewrite an already-canonical origin or a user-managed local checkout.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.13:** The public guide shall explain historical managed defaults, preserved upgrade policies, and recovery through explicit task-access selection. It shall distinguish managed checkouts, user-managed checkouts, and remote executors.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.14:** When the managed `gh` shim resolves the real GitHub CLI, it shall skip every `PATH` candidate inside a Kandev shim directory, whichever `agentctl` that candidate links to or copies, and every candidate that is the running `agentctl` executable. A nested shim invocation below a fixed depth bound shall still launch the real CLI, so a `gh` extension that calls `gh` keeps working. At the bound the shim shall fail with an error that names the nesting and shall launch no process.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.15:** When a managed task launches without a per-run overlay, the agent subprocess shall receive the complete launch-composed environment, including the managed helper path, broker URL, and lease. A fresh agent started in a promoted workspace-only execution shall receive the current managed Git environment. When an attached repository requires a managed GitHub lease, a credential preparation failure shall stop the launch and report a credential error before the process starts.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.16:** During App installation and personal authorization, Kandev shall verify access to the exact selected installation through the authorizing user's credentials. An accessible installation on a later results page shall remain eligible. Other accessible installations shall not authorize the selected installation.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.17:** When GitHub cannot complete installation-access verification, Kandev shall report an error instead of treating that error as confirmed absence. A failed callback shall preserve the previous connection. Existing bounded installation retries shall remain available for confirmed absence immediately after installation.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.18:** When personal tokens refresh, verified access to the selected installation shall permit the existing atomic token rotation. Confirmed loss of access or a definitive authentication error shall invalidate the personal connection. Other verification errors shall preserve its stored status and tokens, and shall fail the current request.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.19:** On Linux, Kandev-managed GitHub CLI requests shall not create a D-Bus session through automatic discovery. This applies when the bus address is absent, empty, or requests autolaunch, including repeated credential and authentication checks.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.20:** Without an accessible user bus, credential lookup shall still resolve a valid file-stored token for the selected host and login. It shall not change the active account or substitute another identity.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.21:** Credential lookup shall preserve access through an explicit concrete bus address or an existing discoverable user bus. Later requests shall recognize a user bus that appears after service startup, without a Kandev restart.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.22:** The bus policy shall affect only Kandev-managed GitHub CLI command environments on Linux. It shall preserve each caller's credential-selection environment, leave the parent environment unchanged, and preserve behavior on other operating systems. Criterion 001.27 separately defines the environment that agentctl children inherit.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.23:** Native GitHub pull request creation shall resolve `gh` using the task PATH and, on Windows, the task PATHEXT so the managed shim can use the repository-scoped lease. If the task PATH is missing or has no usable `gh`, the command shall fail without searching the agentctl process PATH.

- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.24:** On launch and resume of a managed task with no attached repositories, ordinary `gh` commands shall use the workspace's named CLI or PAT account with its provider-granted permissions, including writes. Changing the host's active login shall not change this identity. Kandev shall not switch the host login or change the agent's own authentication.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25:** Without a usable managed identity, `gh` shall give a safe actionable error instead of using ambient credentials. App access requires an attached repository. A revoked grant or wrong host shall not select another identity. Unrelated scratch work shall remain possible.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26:** Explicit executor-profile credentials and executor inheritance shall retain precedence. Scratch access itself shall not carry over into repository-bound execution; account access there is the separate grant in criterion 001.28. Other providers shall not gain new grants.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27:** On Linux, processes started by agentctl, including agents, shells, and terminals, shall inherit an explicit session bus address. Running `gh` in them shall not create a D-Bus session through automatic discovery. An explicit concrete address in the agentctl environment or in task configuration shall take precedence. Behavior on other operating systems shall not change.

- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28:** In a managed task with attached GitHub repositories and a PAT or named CLI connection, a `gh` command that targets an unattached repository on the connection host shall run with that account and its provider-granted permissions, including writes. This applies to repository flags, environment selectors, URL arguments, API paths, and the current checkout.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29:** Under the same conditions, HTTPS Git clone, fetch, and push for an unattached repository on that host shall use the same account. Attached repositories shall keep their own routing. A denied or failed attached-repository credential shall not fall back to account access. SSH remotes and other hosts shall not change.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.30:** App or legacy connections, executor inheritance, explicit profile tokens, unauthorized actors, and unavailable brokers shall receive no account access. Missing account access shall not fail a launch or change attached-repository behavior, and shall not select an ambient credential.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.31:** Disconnecting or replacing the connection, switching to executor inheritance, or ending the session shall stop later account credential redemption, including reissue.

### REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-002: Executor HTTPS access through host GitHub CLI

**Intent:** Local and Worktree tasks can use an available host GitHub CLI credential for HTTPS Git operations.
This extends executor inheritance without changing workspace automation identity or managed task access.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.1:** In executor mode, Local and Worktree tasks shall use an available host CLI credential for each eligible attached GitHub host. HTTPS credential lookup shall work without a separate global credential-helper setup.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.2:** The bridge shall preserve every valid inherited Git configuration entry, its value, and its order. This includes multiple entries for hooks and notes, and meaningful repeated helper entries.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.3:** Explicit profile or executor tokens shall retain precedence over the host login. Managed task authentication shall never fall back to the host bridge after a broker failure.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.4:** The bridge shall apply only to eligible attached GitHub hosts on Local and Worktree executors. Remote executors, unrelated hosts, and other providers shall receive no host credential bridge.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.5:** When the host CLI is absent, unauthenticated, or exceeds its lookup deadline, task preparation shall continue without the optional bridge. Existing Git helpers and SSH behavior shall remain available. Caller cancellation shall remain cancellation.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.6:** Initial launch, resume, and prepared-workspace agent start shall apply the current eligibility rules before task commands run. Repeated preparation shall not accumulate bridge entries.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-002.7:** The bridge shall change only the task execution environment. It shall not write Git configuration files, persist tokens, change workspace automation identity, or rewrite repository remotes.

#### Exclusions

This requirement does not provide repository permissions, create an SSH key, or validate token permissions through a network request.
It does not change managed repository materialization, credential snapshots, UI controls, or credential routing for remote executors.

### REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003: Connect a known existing installation

**Intent:** An authorized operator can connect independently configured workspaces to an App that is already installed, without reinstalling it or changing its repository grant.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1:** When an authorized operator starts onboarding with a registered App and a positive existing installation ID, Kandev shall return a user authorization URL for that App. Starting or abandoning authorization shall leave the workspace's current connection unchanged.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2:** When authorization succeeds, Kandev shall connect only the requested installation, after verifying the authorizing GitHub user's access and the selected App's association with that installation. A normal OAuth callback containing code and state shall suffice. A conflicting installation ID shall fail without replacing the current connection.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3:** Expired, replayed, wrong-registration, or otherwise invalid authorization shall not replace a connection. If the initiating Kandev user loses management authority, or the destination connection changes while authorization is pending, the callback shall fail rather than overwrite current state. Restoring the old visible identity after a different connection was saved shall not revive the old authorization attempt.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4:** With successful persistence, a pending attempt shall survive backend restart with its selected installation and authorization policy intact. Existing pending new-installation and personal authorization attempts shall retain their original meaning after upgrade.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.5:** Two independently configured workspaces shall be able to connect the same App installation through separate verified authorizations. Disconnecting one shall leave the other connected and shall not uninstall the GitHub App or change its repository grant.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6:** Omitting the existing installation selection shall retain the current new-installation flow. Existing PAT, named CLI, personal authorization, task Git policy, and host-specific OAuth policy shall retain their behavior. An explicitly invalid installation selection shall fail instead of starting a different flow.
- **AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7:** When GitHub denies authorization, installation access is absent, or a provider request fails, Kandev shall report an error without treating the failure as successful onboarding. A consumed failed attempt requires a fresh start. A suspended installation shall retain the existing suspended connection behavior rather than be reported active.

#### Scope and prerequisites

The operator supplies a known installation ID and uses the existing registered callback URL. The App must already be registered in Kandev, installed on GitHub, and reachable with its configured credentials. OAuth authorization is required for each workspace. This capability does not add an installation picker, automatic connection reuse, App registration through configuration, worker credential changes, or new rendered UI.

## System design

The migrated technical source is split into [part 1](../system-design/github-authentication-01.md), [part 2](../system-design/github-authentication-02.md), [part 3](../system-design/github-authentication-03.md).
The [GitHub CLI session bus design](../system-design/github-cli-session-bus.md)
defines the command environment for criteria 001.19 through 001.22 and 001.27.
The [existing-installation design](../system-design/github-existing-installation.md)
defines requirement 003 without changing personal identity ownership.

The [account access design](../system-design/github-account-access.md)
defines criteria 001.28 through 001.31.

## Implementation plans

The [account access package](../../../plans/github-account-access/plan.md)
delivers criteria 001.28 through 001.31.

The [existing-installation onboarding package](../../../plans/github-existing-installation/plan.md)
tracks requirement 003 as one API-first change, including local verification and remaining live acceptance.

The [installation access repair](../../../plans/github-installation-access-check/plan.md)
clarifies criteria 001.16 through 001.18 and corrects the provider verification path.
The [original authentication package](../../../plans/github-authentication/plan.md)
records the earlier delivery. Its completed work remains historical evidence.
The [CLI D-Bus autolaunch repair](../../../plans/github-cli-dbus-autolaunch/plan.md)
implements criteria 001.19 through 001.22.
