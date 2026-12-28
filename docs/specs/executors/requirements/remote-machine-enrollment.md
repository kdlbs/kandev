---
status: active
system: executors
created: 2026-12-14
owners:
  - kandev
---

# Remote machine enrollment requirements

## Overview

An administrator can register several machines with one Kandev instance
without SSH, inbound ports, VPN setup, or preinstalled Kandev tools. Each machine
opens an outbound connection after the administrator approves it, and each
machine can be revoked on its own. This is batch 1 of
[issue #5892](https://github.com/kdlbs/kandev/issues/5892), tracked by
[issue #5894](https://github.com/kdlbs/kandev/issues/5894). It covers
registration, presence, and revocation. Enrolled machines cannot run tasks
until a later batch adds placement.

The executor system owns this contract because enrolled machines are execution
environments. Authentication owns user identity and the `org.config.manage`
scope. Workspaces own the workspace that a link targets.

## Terminology

- **Enrollment link:** an expiring, closable link for one workspace. It has a
  public ending and a separate shared secret. Any number of machines can use
  it until it expires or an administrator closes it.
- **Ending:** the public last part of a link's address. The system generates it
  or an administrator chooses it. It selects a link but authorizes nothing.
- **Shared secret:** server-generated words that a person types into the
  helper's hidden prompt. It proves that the person may request enrollment.
- **Helper:** the temporary foreground process that runs on the machine,
  submits the claim, and holds the outbound connection.
- **Claim:** one machine's request to enroll. It carries the machine's own
  public key, a claim ID, and descriptive facts (host name, OS, CPU, local
  account, project directory).
- **Machine:** the registration that a valid claim creates. Its identity is the
  public key that the helper generated for that claim.
- **Fingerprint:** a short, stable digest of the machine's public key. The helper
  and the dashboard both show it.
- **Pairing address:** the address that serves the bootstrap script, helper
  downloads, and claims. **Control address:** the address that accepts the
  machine's outbound connection. In this batch both default to the same
  address, but they are recorded separately.

## Requirements

### REQ-EXECUTORS-MACHINE-ENROLL-001: Reusable expiring enrollment link

**Intent:** One link and one secret are enough for any number of machines,
without per-machine codes or ordering.

**User story:** As an administrator, I want to create one expiring link for a
workspace, so that I can enroll several machines without preparing each one.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-001.1:** When an administrator creates a link
  with a workspace, label, expiry, and address, the system shall show one
  command of the form `curl -fsS <address>/m/<ending> | sh`, and shall show the
  shared secret separately from the command. A generated ending shall have six
  characters.
- **AC-EXECUTORS-MACHINE-ENROLL-001.2:** While a link is active, an
  administrator can show and copy its shared secret again. The link list shall
  not contain the secret until the administrator asks for it. After the link
  closes or expires, the system shall refuse to show the secret.
- **AC-EXECUTORS-MACHINE-ENROLL-001.3:** While a link is active, the system
  shall accept valid claims from any number of machines, one after another or at
  the same time, without a use count, slot, or required order.
- **AC-EXECUTORS-MACHINE-ENROLL-001.4:** The system shall accept a link address
  only when it uses HTTPS, or when it uses HTTP with `localhost` or an IP literal
  in a loopback, RFC 1918, `100.64.0.0/10`, or IPv6 unique-local range. The
  create form shall default the address to the dashboard's current origin.
- **AC-EXECUTORS-MACHINE-ENROLL-001.5:** When an administrator closes a link,
  or its expiry passes, the system shall reject new claims for that link with
  the same response that an unknown link produces.
- **AC-EXECUTORS-MACHINE-ENROLL-001.6:** The link list shall show each link's
  workspace, label, expiry, state (`active`, `expired`, or `closed`), and the
  number of machines that it created.
- **AC-EXECUTORS-MACHINE-ENROLL-001.7:** The shared secret shall be four common
  English words separated by dashes, for example `maple-river-candle-fox`. The
  helper's secret prompt shall accept the words in any letter case, with dashes,
  spaces, or nothing between them.
- **AC-EXECUTORS-MACHINE-ENROLL-001.8:** An administrator can choose the link's
  ending when creating it. The system shall accept 3 to 32 lowercase letters,
  digits, and dashes that start and end with a letter or digit, and shall
  convert uppercase letters to lowercase. The form shall show the resulting
  link address before the link is created. A blank ending shall produce a
  generated one.
- **AC-EXECUTORS-MACHINE-ENROLL-001.9:** When the chosen ending belongs to an
  active link, the system shall create nothing, say that the ending is in use,
  and keep the entered values. After a link closes or expires, its ending shall
  be available again. A new link with that ending shall not accept the old
  link's secret or change the old link's machines.

### REQ-EXECUTORS-MACHINE-ENROLL-002: Platform-verified bootstrap and local confirmation

**Intent:** The same typed command works on every supported machine and
verifies what it runs.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-002.1:** When the command runs on Linux or macOS
  with an x64 or arm64 CPU, the bootstrap script shall download the matching
  helper, verify its SHA-256 digest against the value in the script, and stop
  before running it if the digests differ.
- **AC-EXECUTORS-MACHINE-ENROLL-002.2:** When the operating system or CPU is
  unsupported, the script shall name the detected platform and the supported
  platforms, then exit with a nonzero status without downloading a helper.
- **AC-EXECUTORS-MACHINE-ENROLL-002.3:** The bootstrap shall not need
  administrator privileges, clipboard access, SSH, an inbound port, or a
  preinstalled Kandev tool. It shall write files only to a temporary directory
  that it removes when the helper exits.
- **AC-EXECUTORS-MACHINE-ENROLL-002.4:** Before submitting a claim, the helper
  shall show the destination address, local account, project directory, and
  the machine's fingerprint. It shall then read the shared secret without
  echoing it and ask for confirmation. If the person declines, the helper shall
  exit without contacting the claim endpoint.
- **AC-EXECUTORS-MACHINE-ENROLL-002.5:** The dashboard shall show, for each
  active link, direct helper downloads for each supported platform with their
  SHA-256 digests, and the equivalent `agentctl connect <link-url>` command.
- **AC-EXECUTORS-MACHINE-ENROLL-002.6:** Before the bootstrap script downloads
  the helper, it shall say what it is downloading, and in a terminal it shall
  show progress. When it cannot connect within 15 seconds, or the download
  stalls for 60 seconds, the script shall name the Kandev address, say how to
  recover, and exit with a nonzero status.
- **AC-EXECUTORS-MACHINE-ENROLL-002.7:** When Kandev rejects a secret that the
  person typed at a terminal, the helper shall say so and ask for the secret
  again, without another download or confirmation and with the same fingerprint.
  When Kandev reports too many rejected attempts, the helper shall say to wait a
  minute and then ask again. When the secret does not come from a terminal, the
  helper shall exit with a nonzero status after the first rejection.
- **AC-EXECUTORS-MACHINE-ENROLL-002.8:** When the person presses Ctrl+C at the
  secret or confirmation prompt, the helper shall exit at once, submit no
  further claim, and leave the terminal echoing typed text.

### REQ-EXECUTORS-MACHINE-ENROLL-003: Independent claims

**Intent:** Machines that enroll at the same time cannot see or affect each
other, even when they share a name and network.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-003.1:** When two machines with the same host
  name and the same source address submit valid claims at the same time, the
  system shall create two pending machines with different fingerprints.
- **AC-EXECUTORS-MACHINE-ENROLL-003.2:** When a helper retries the same claim,
  the system shall return the original machine and shall not create another.
  A retry that reuses a claim ID with a different public key shall be rejected.
- **AC-EXECUTORS-MACHINE-ENROLL-003.3:** A helper shall learn the state only of
  its own machine, by proving possession of that machine's private key. The link
  secret shall not reveal or change any other machine's state.
- **AC-EXECUTORS-MACHINE-ENROLL-003.4:** When one claim is pending, denied,
  stalled, or retried, the system shall continue to accept and decide other
  claims for the same link.

### REQ-EXECUTORS-MACHINE-ENROLL-004: Authorized review, approval, and revocation

**Intent:** Only authorized users control which machines connect, and each
decision affects one machine.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-004.1:** Only a user with `org.config.manage`
  shall create or close links, list machines, approve or deny claims, revoke
  machines, or dismiss ended entries. Other users shall receive a forbidden
  response and shall not see the settings entry.
- **AC-EXECUTORS-MACHINE-ENROLL-004.2:** For each machine, the dashboard shall
  show the fingerprint, host name, OS, CPU, local account, project directory,
  link label, workspace, and state. Approving or denying one machine shall not
  change any other machine.
- **AC-EXECUTORS-MACHINE-ENROLL-004.3:** When an administrator approves a
  machine after its link expired or closed, including when the close and the
  approval happen at the same time, exactly one outcome shall be committed: the
  machine is either approved before the close, or shown as `expired` and the
  approval is rejected.
- **AC-EXECUTORS-MACHINE-ENROLL-004.4:** When a link expires or closes, its
  pending machines shall become `expired`, and their helpers shall report the
  result and exit. Machines already approved shall remain approved.
- **AC-EXECUTORS-MACHINE-ENROLL-004.5:** When an administrator revokes a
  machine, the system shall close its current connection within five seconds
  and shall reject every later connection attempt that uses its key.
- **AC-EXECUTORS-MACHINE-ENROLL-004.6:** An administrator can dismiss a machine
  whose state is `denied`, `expired`, `revoked`, or `ended`. Dismissing it shall
  remove it from the list.

### REQ-EXECUTORS-MACHINE-ENROLL-005: Pairing abuse resistance

**Intent:** Guessing or omitting the secret produces nothing visible, and the
secret never leaks.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-005.1:** When a claim has a missing or wrong
  secret, or names an unknown, expired, or closed link, the system shall return
  one generic rejection, create no machine, and send no dashboard update.
- **AC-EXECUTORS-MACHINE-ENROLL-005.2:** When one source address sends more than
  10 rejected claims in one minute, or a link receives more than 30 rejected
  claims in one minute, the system shall answer later claims from that address
  or for that link with HTTP 429 until the window ends. Valid claims shall not
  count toward either limit.
- **AC-EXECUTORS-MACHINE-ENROLL-005.3:** The shared secret shall not appear in
  the command, any URL, any command-line argument, or any log entry on the
  machine or the server. The server shall store it only in encrypted form, with
  a key that is not in the database. Only a user with `org.config.manage` in the
  link's organization shall be able to read it.

### REQ-EXECUTORS-MACHINE-ENROLL-006: Outbound connection and presence

**Intent:** An approved machine stays connected through short failures, and
leaves when its helper exits.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-006.1:** The machine's outbound connection shall
  authenticate with the machine's own key, never with the link secret. It shall
  use the control address that the server returned for the claim.
- **AC-EXECUTORS-MACHINE-ENROLL-006.2:** The dashboard shall show each machine
  as `pending`, `online`, `disconnected`, `expired`, `denied`, `revoked`, or
  `ended`, and shall update the state without a page reload within five seconds
  of a change.
- **AC-EXECUTORS-MACHINE-ENROLL-006.3:** When the connection drops or the
  backend restarts, the helper shall keep reconnecting with the same identity.
  The machine shall return to `online` without a new approval or a duplicate
  entry.
- **AC-EXECUTORS-MACHINE-ENROLL-006.4:** Closing the browser shall not affect
  connected machines. When the helper exits, the machine shall become `ended`,
  and the helper shall leave no service, saved key, or reusable credential on
  the machine.
- **AC-EXECUTORS-MACHINE-ENROLL-006.5:** An approved machine shall not appear as
  a task execution target in this batch.

### REQ-EXECUTORS-MACHINE-ENROLL-007: Localized desktop and phone management

**Intent:** An administrator can manage enrollment from a desktop browser or a
phone.

#### Acceptance criteria

- **AC-EXECUTORS-MACHINE-ENROLL-007.1:** All new dashboard copy shall be
  available in every supported locale. Commands, codes, fingerprints, and
  secrets shall not be translated.
- **AC-EXECUTORS-MACHINE-ENROLL-007.2:** On a phone-width viewport, every
  capability in AC-001.1, AC-001.2, AC-001.6, AC-001.8, AC-002.5, and AC-004.1 to
  AC-004.6 shall be available, with touch-sized controls and no horizontal page scrolling.
- **AC-EXECUTORS-MACHINE-ENROLL-007.3:** The link dialog shall explain that the
  helper runs with the local account's privileges, that the secret can be shown
  again while the link is active, and that each fingerprint should match the one that the machine shows.
- **AC-EXECUTORS-MACHINE-ENROLL-007.4:** When the `features.remoteMachines`
  flag is off, the settings entry and every enrollment endpoint shall be
  unavailable.

## Out of scope

- Launching tasks on enrolled machines, terminal handoff, persistent services,
  and managed private connectivity. Later batches of issue #5892 own these.
- Windows machines. The helper set includes a Windows binary, but this batch
  supports only Linux and macOS.
- Federation across Kandev instances and adopting CLI processes that were
  started without the helper.
- Choosing the shared secret, changing the ending or secret of an existing link,
  and showing the secret of a closed or expired link.
