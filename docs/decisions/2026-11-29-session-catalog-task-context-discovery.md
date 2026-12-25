# ADR-2026-11-29-session-catalog-task-context-discovery: Discover session catalogs from each task's own launch context

**Status:** accepted
**Date:** 2026-11-29
**Area:** backend, protocol, frontend

## Context

[Issue 5237](https://github.com/kdlbs/kandev/issues/5237#issuecomment-6773837684)
asks that an explicit saved-profile refresh reach running sessions of that
profile, so a user can see newly available models and modes without losing the
conversation. The settings editor already runs a saved-profile probe in a
generic host utility. The first implementation published that utility's result
to every eligible session when the installer identity matched.

Provider research showed that a catalog depends on more than the installed CLI:

- OpenCode consumes GitLab credentials for provider and model activation, and
  reads directory agents for modes.
- Claude ACP and Codex ACP derive permission modes from project and session
  settings.
- The utility and the task run in different working directories, even without
  wrappers. Generated and model environment variables can also differ.
- Native Codex 0.169.0, tested with the actual binary, returned a changed
  catalog to a new process after its configured catalog file was replaced. A
  retained process kept returning the old `model/list` result. Its
  [catalog processor](https://github.com/openai/codex/blob/d32063f96c2dff1dc96af839b3952abb6acfeda4/codex-rs/app-server/src/request_processors/catalog_processor.rs#L304-L360)
  uses a warm cache, so calling the live adapter again is not a fresh read.

Generic-to-task equality therefore cannot be inferred, and a live-adapter read
cannot observe new configuration.

## Decision

- **Saved-only gate.** Only `POST /api/v1/agent-profiles/:id/model-catalog/refresh`
  for a saved profile can publish. A successful saved-profile probe gates the
  fan-out but supplies no session candidates. Draft, automatic and failed probes
  publish nothing.
- **Fresh sealed per-session probe.** Each authorized session on an eligible
  Local or Worktree execution gets its own fresh helper process. The helper is
  launched from that execution's sealed launch context: the final executable,
  argv, `exec.Cmd.Environ()` and cwd that the process manager recorded when the
  generation started. The helper only reads the catalog. It never starts or
  resumes a thread, sends a prompt or changes configuration, and it is never
  attached to the live session.
- **Exact-version qualified capabilities.** A provider is eligible only through
  an internal, versioned task-probe capability that names one exact runtime
  version and launch shape, for example `codex_app_server_model_list_v1@0.171.0`.
  There are no version ranges. ACP, custom, wrapped and unrecognized runtimes
  stay notice-only until they meet the same contract with their own evidence.
- **Remote, isolated and unknown executors are notice-only.** Docker, SSH,
  Sprites, Kubernetes, plugin-provided remote executors and unknown locality
  never get an automatic task probe, whatever the provider capability says.
- **Candidates are never provider authority.** A published candidate list is a
  revisioned, `task_probe_v1`-sourced projection. It does not admit a model to
  the live adapter, change effective settings or settle startup discovery.
  Records without complete `task_probe_v1` provenance are read as
  `context_unverified` notices.
- **Consented restart.** A candidate the live provider does not advertise
  becomes active only after the user explicitly restarts the session. The
  restart resumes the original native conversation and keeps the draft.

## Consequences

- Each session's candidates reflect its own working directory, credentials,
  project configuration and runtime, at the cost of one bounded helper process
  per eligible session per refresh.
- Initial positive coverage is limited to the exact native Codex versions in
  the capability table. Bumping the managed pin requires requalifying the new
  version with native evidence.
- Every ACP provider, custom or wrapped runtime, and every remote executor shows
  a notice that tells the user to refresh the session, rather than candidate
  choices.
- The agentctl discovery action must stay backend-only: authenticated control
  credentials, an exact `X-Instance-ID` and refusal in every browser proxy.
- The sealed launch context is private agentctl memory. It never reaches the
  backend, SQL, events or the browser.

## Alternatives Considered

- **Transfer the generic settings-probe result.** Rejected. The utility does
  not share the task's working directory, credentials, project settings or
  session settings, and the research above shows that each of these changes
  the catalog. Generated-key or credential-name exclusions cannot make the two
  contexts equal.
- **Installer-digest predicate.** Rejected. Matching installer identity, or
  matching physical host and profile, says nothing about the inputs listed
  above. It was the predicate of the first implementation and admitted
  candidates the task could not use.
- **Launch-context attestation.** A never-approved proposal
  (`catalog_launch_context_v1`) would have compared HMAC fingerprints of the
  utility's and the task's final environment, executable, argv and cwd over a
  new authenticated agentctl route, with per-flight HKDF keys, request nonces,
  purpose grants derived from the control credential and replay ledgers.
  Rejected:
  - An equal launch snapshot does not prove equal provider account state,
    provider-loaded auth or project files, or session configuration. Unequal
    contexts, the normal case on a host, still produce no candidates.
  - Secret binding consistency cannot be proven: secret `Get` and `Reveal` are
    separate operations and `UpdatedAt` is not an atomic generation. Ambient
    environment drift during a flight would need a new ownership fence.
  - It required a new key-derivation protocol and its own security review,
    while the existing `instanceIDGuard` still accepts requests without an
    instance header.
- **Universal notice-only.** Rejected. It would never offer candidates on any
  ordinary host path, so it would not fulfil
  AC-AGENTS-SESSION-CATALOG-001.1. It applies only where no qualified
  capability exists.
- **Automatic restart.** Rejected. The issue's selected comment rejects
  automatic restart because work may be running in the session, and asks for an
  explicit flow instead. Restarting is also not guaranteed to restore every
  provider, so the user must choose it.
- **Other rejected acquisition shortcuts.** Reusing the live process's warm
  cache cannot see new configuration. Copying task secrets into the settings
  utility moves credentials out of their trust boundary. Creating or loading a
  conversation to obtain a catalog changes session state.

No requirement changes to the
[session catalog refresh requirements](../specs/agents/requirements/session-catalog-refresh.md).
The
[session catalog refresh design](../specs/agents/system-design/session-catalog-refresh.md)
and the
[task-context discovery design](../specs/agents/system-design/session-catalog-task-discovery.md)
carry the technical contract.
