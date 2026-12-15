---
created: 2026-12-15
status: draft
requirements:
  - REQ-TASKS-QUICK-CHAT-KUBERNETES-001
system_design:
  - ../../specs/tasks/system-design/quick-chat-kubernetes-repositories.md
legacy_specs: []
---

# Implementation Plan: Kubernetes repository Quick Chat

## Outcome and baseline

Allow repository-backed ordinary Quick Chat on explicitly selected Kubernetes
or a Kubernetes workspace default, including when Local/Worktree are disabled.
Preserve host isolation defaults and recorded bindings across retry and resume.

Baseline: refreshed `origin/main` **3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9**.
Fetched without switching `codex/pr-inbox-attention`; no existing work was changed.
[PR #5906](https://github.com/kdlbs/kandev/pull/5906) is already included as
`8eff90c30`; retain its repository-free behavior and regression coverage.
The reported v0.109.0 live failure is context, not evidence for this revision.

The user subsequently authorized implementation through the ship skill. Changes
remain uncommitted; deployment and shared-dev changes remain outside
authority. Publication was separately authorized after the implementation handoff. Requirement/design stay draft until required acceptance is established.
Execution evidence and outstanding gaps are recorded in the work order.

## Scope and implementation sequence

The original work order covers backend selection, binding retention, regression
coverage, copy, and authoritative docs. No new dependencies, schema, profile
picker, generalized remote-executor abstraction, or clone/cleanup subsystem.

1. Extend existing handler tests to express new Kubernetes selection and recovery
   invariants. Retain #5906's repository-free and non-Kubernetes Worktree cases.
2. In `task_http_handlers.go`, resolve explicit/default executor before choosing
   Worktree fallback. Reuse the native executor service/type. In
   `quick_chat_executor_profile.go`, allow repository Kubernetes profile resolution
   and reject zero/multiple visible usable profiles before new allocation.
3. In `quick_chat_creation.go` and retry profile preparation, remove blanket
   repository rewrites for recorded Kubernetes bindings. Persist missing profile
   repairs before session allocation and preserve authoritative session bindings.
   Avoid changing normal resume unless a focused regression exposes a gap.
4. Verify remote clone/preparation using the existing task runtime. Extend the
   Kubernetes compatibility smoke for actual pod execution and multiple repositories.
   Stop and revisit scope if the ordinary pipeline lacks the required capability.
5. Localize the existing repository helper and error guidance; reconcile active
   specs, public executor/Quick Chat docs, and a proposed successor to ADR0038.
   Re-run affected checks once on the integrated change.

## Compatibility matrix

| Input / stage | Intended behavior | Evidence required |
| --- | --- | --- |
| Repository + explicit Kubernetes | Use that executor and its sole usable profile | HTTP capture plus persisted-session readback |
| Repository + omitted executor, Kubernetes default | Same Kubernetes behavior | HTTP and real pod clone |
| Explicit host choice, Kubernetes default | Isolated Worktree | Selection regression |
| Repository + Local, Worktree, unset | Existing Worktree isolation | Existing host tests and dirty-checkout assertion |
| Repository + other executor kind, new task | Existing Worktree fallback | Retained Docker/plugin tests |
| No repository | Existing #5906 behavior | Existing built-in/plugin tests |
| Retry/resume with stored binding | Keep recorded executor/profile; native access checks | Durable store, restart and admission regression |
| Kubernetes + host-only repository | Useful ordinary preparation failure; no host fallback | Retained-session failure and unchanged host checkout |

Existing tests that explicitly expect repository retry to clear a stored profile
must be narrowed to legacy host repair; add preservation cases for valid recorded
bindings. Do not delete these persistence-boundary checks wholesale.

## ASCII UI preview

UI-01: Existing Add repository picker, before selecting a repository.
Same composition on desktop and phone; retain current phone sheet/picker shell,
scroll/focus behavior, 44px targets, and accessible names. Only helper copy changes.
Illustrative wording; structural requirement is accurate guidance before selection.

```text
Add repository
[Search repositories...             ]
Local chats use isolated host worktrees.
Kubernetes chats clone selected branches.
Uncommitted local changes are excluded.
[ repository / branch              ]
```

UI-02: Existing setup error region for zero/multiple Kubernetes profiles.
Keep prompt, selected repositories, attachments, agent and creation recovery UI.

```text
[ Existing prompt and repository chips ]
[ Profile unavailable / choice required ]
[ Existing Executors / New Task guidance ]
```

No new navigation or runtime selector. Rendered desktop/phone tests inspect both
picker help and failure recovery (AC .6); drawings are not live UI evidence.

## Verification strategy

Use the detailed scenarios and exact commands in the
[work order](task-01-kubernetes-repositories.md). Handler regressions establish
selection, preallocation rejection, durable repair, idempotent retry and policy
compatibility. Runtime verification must cross binding persistence into actual
remote preparation; passing a capture-orchestrator test cannot prove pod cloning.

Extend existing Playwright repository/startup coverage and the existing
`kubernetes-compat` smoke; do not create a new test service or Kubernetes harness.
A mocked browser test proves copy/recovery only. The real pod check is required
before claiming Kubernetes acceptance and must be reported blocked if unavailable.

## Bounded live acceptance (future, isolated instance)

Use a disposable instance/namespace with a known working Kubernetes profile,
compatible installed agent, reachable Git remotes and configured native credentials.
Confirm an ordinary Kubernetes task clones successfully first. Configure Local
and Worktree disabled only in that isolated instance; keep live triggers disabled.

- Submit repository Quick Chat with explicit Kubernetes while workspace default
  is host; then submit with omitted executor and Kubernetes default. Both must
  record Kubernetes/profile A, reach agent-ready in pods, and read a committed
  marker at each selected branch, including two repositories in order.
- Capture task/session/environment IDs and independent API readbacks; verify no
  host worktree allocation or source checkout changes. A 200 creation receipt
  alone is insufficient. Ask the agent to read markers to prove usable context.
- Drop a creation response and retry its token. Change default and add profile B;
  restart backend and resume. IDs and binding A remain, opening prompt occurs
  once, and later messages still use the original context.
- Revoke A or disable its executor: recovery blocks without fallback. Restore
  access and explicitly recover the same conversation. Zero/multiple profiles
  reject NEW submissions before allocation; previously accepted A stays bound.
- Make clone credentials/URL invalid: observe retained failure and no agent
  startup against empty context. Correct the dependency and use ordinary retry.
  Delete test conversations through native lifecycle; inspect pod/PVC cleanup
  according to the profile's retention policy, then restore isolated settings.

Do not change shared-dev to perform these checks. Record image/commit, cluster
version, profile nonsecret metadata, observed states and any untested branches.

## Estimate

One focused upstream PR: approximately 2-3 engineering days including existing
fixture extensions and isolated Kubernetes acceptance, roughly 10-16 source,
test and documentation files plus locale catalogs. Most runtime code should
remain untouched. Re-estimate if plural remote clone or durable resume requires
new behavior in the ordinary task pipeline; do not hide that as Quick Chat glue.

## Consequential decisions and risks

Recommended scope: no new executor_profile_id API field or chooser. Multiple
profiles keep the established New Task escape path. Adding explicit profile
selection would expand API, draft persistence, UI and localization scope.

Recommended compatibility: only Kubernetes gains NEW repository execution;
non-Kubernetes defaults retain Worktree. Recorded bindings remain authoritative
rather than being rewritten by today's repository rule. Legacy incomplete rows
without a binding retain historical host behavior; they do not migrate silently.

Maintainer decision before merge: accept the narrow exception to ADR0038 and
reconcile its active requirement. Source-checkout safety remains mandatory.
Native ARM64 Kind acceptance now proves multi-repository preparation and managed-PVC
restart/resume. The checked-in Linux/x64 matrix remains unexecuted locally.
No material question blocks this proposal; the recommendations remain proposals.

## Guidance applied

[arc-07](https://service-signals.dev.int.stackoverflow.net/signals/arc-07.md):
record the changed isolation decision rather than silently contradict ADR0038.
[doc-01](https://service-signals.dev.int.stackoverflow.net/signals/doc-01.md) and
[arc-05](https://service-signals.dev.int.stackoverflow.net/signals/arc-05.md):
document executor precedence, errors and recovery in native API/spec sources;
no new request shape. Retain upstream Go/Gin and TypeScript contracts rather
than introduce a separate Stack OpenAPI framework for this behavioral change.
[dev-02](https://service-signals.dev.int.stackoverflow.net/signals/dev-02.md) /
[dev-06](https://service-signals.dev.int.stackoverflow.net/signals/dev-06.md):
use upstream changed-file Go lint, web lint/typecheck and existing test tooling.
No CI replacement or Stack-specific PRism installation in the upstream project.

## Destination amendment

Task 02 extends the reviewed PR head d2a3e1ad. Its UI-02 and optional profile
contract supersede the original no-picker and helper-only scope for new
repository chats. Keep Task 01 evidence as historical baseline. The new
work can start on that head independently of the paused broader Task 01
acceptance checks. Implement server validation before sending profile IDs,
then integrate the composer and run the paired desktop and phone scenarios.

UI-02 (AC .6 to .9). Keep the existing composer. Labels are illustrative.

```text
Desktop
[web-app / main]                          [x]
[How does sign-in work?                Send]
[Run on: Kubernetes / Dev v]         [Agent]
  Host worktree
  Kubernetes / Dev     *
  Kubernetes / Staging

Phone
[web-app / main] [x]
[Prompt          Send]
[Run on: Dev v]
[Agent]
+-----------------------+
| Run on                |
| Host worktree         |
| Kubernetes / Dev    * |
| Kubernetes / Staging  |
+-----------------------+
```

Hide the row for host-only use. A single compatible remote gets a label.
Show committed branch guidance in the picker. For SSH or Sprites fallback,
show the host warning and Remove repository below the draft. Block Send
while resolving, when a choice is required, or when no destination is usable.
Offer retry on load failure and New Task for unsupported destinations.
Use a phone bottom sheet with focus return. Capture both layouts for all states.

## Work orders

- [ ] [Task 01: Kubernetes repository Quick Chat](task-01-kubernetes-repositories.md)
- [ ] [Task 02: Repository destinations](task-02-repository-destinations.md)

## Verification results

Planning checks passed: `python3 scripts/list-docs.py validate` (476 decisions,
2183 specifications), `python3 scripts/lint-spec-files.py --all`, baseline input
path existence and new-artifact whitespace checks. New files remain untracked,
unstaged and uncommitted. Implementation checks remain pending; no backend,
browser, cluster, or deployed behavior has been validated.

## Execution baseline (2026-12-15)

User explicitly requested implementation through the ship skill. Worktree
`codex/quick-chat-kubernetes-repositories` starts at fresh origin/main
`94b6b9602e865bab1fec182b34d1eb7247ea2926`; the two intervening commits
affect GitHub check colors and feeder dependency admission, not Quick Chat.
No publication or shared-dev changes authorized. Bounded documentation and E2E
source work is delegated in disjoint scopes; main owns backend and integration.
Recorded executor/profile bindings are preserved on all existing chats, including
non-Kubernetes records, rather than normalizing them by current repository rules.
Only genuinely unbound legacy repository tasks receive historical Worktree fallback.
This narrows the old profile-clearing tests to unbound legacy repair and protects
existing recorded bindings as requested.

## Review refinements

Independent correctness review found supported legacy Local aliases and profile-only
recorded bindings. New HTTP cases failed before correction and passed afterward.
Host fallback recognizes Local/Worktree aliases; only repository rows lacking BOTH
executor and profile are unbound. A profile-only retry leaves the native runtime
to resolve the saved profile parent, ignoring a conflicting request executor.
The shared missing-profile copy was made executor-neutral across all locales.
Evidence review added one Kubernetes clone-URL request-assembly test with an
existing host-only directory rejection and valid remote/branch control. This
protects assembly, not actual pod startup or retained-session failure handling.
Both reviewers found no remaining actionable issues after targeted reassessment.

The original full Go run failed host path assertions and unchanged worktree
recovery at symlinked `/var` paths. Canonical `/private/tmp` plus ignored global Git
config fixes path/URL expectation interference, but missing-checkout recovery
still fails on macOS at `cd /dev/fd/3: Not a directory`. No production executor
or worktree code changed; these failures remain explicit broader-suite gaps.

Native Kind verification requires Linux/x64. Its Docker runner does not mount
the daemon socket and CI explicitly uses a host runner to avoid path/daemon
mismatch. Do not describe Docker-in-Docker on this Mac as equivalent evidence.
Existing hosted compatibility jobs discover both new Kubernetes scenarios;
real cloning, restart/resume and cleanup remain unexecuted locally.

The isolated worktree was moved to `quick-chat-k8s/kandev` after native commands
finished: Playwright's chromium ignore `/kubernetes\/.*\.spec\.ts/` matched the
old `quick-chat-kubernetes/` ancestor, producing zero desktop tests. Without
changing project configuration, moving to a neutral directory restored discovery
of five targeted tests. Native Kind test discovery separately finds two scenarios.

Canonical-temp full handler package passed (122.346s); focused native executor
selection/admission/resume/clone tests passed (3.275s); real task-service ownership
and account-revocation checks passed (1.584s). Final changed-package Go lint passed.
Initial desktop selection ran five tests: four passed, one existing repository-free
opening-message check timed out at its default five-second poll while the UI was
still starting Mock. The controlled rerun failed identically, and the same check failed with untouched
HEAD production source through a Go overlay baseline; none of these runs is green. Source production repo-free behavior remains unchanged.

## Final implementation and acceptance handoff

The implementation, documentation and regression work is present, unstaged and
uncommitted. All five changed-behavior scenario groups have passing evidence.
The work order remains blocked on the originally listed broader-check gaps rather
than claiming an all-green package. No publication, deployment or shared-dev edit.

- Native ARM64 Kind v0.33.0 / Kubernetes v1.36.1 passed explicit and workspace-default
  repository Quick Chat with native instance policy disabling Local/Worktree. Both
  selected committed branches in real pods; dirty host checkouts were unchanged.
- Explicit managed-PVC conversation preserved task/session/executor/profile and
  pod identity through same-token retry, default/profile-list drift, real backend
  stop/restart (different boot IDs), resume and a follow-up mock-agent round trip.
  Exactly one opening user message remained. EmptyDir creation passed separately.
- Native cleanup removed all test pods/PVCs and restored policy. The owned backend,
  Kind nodes, image and synthetic state/kubeconfig were removed. A Kind cleanup
  attempt encountered an existing user kubeconfig lock; retry with owned
  KUBECONFIG completed without touching that lock or other clusters.
- Full handlers, focused native executor/admission/auth, Go lint, web lint/typecheck,
  19 Vitest checks, specification/catalog and i18n checks passed. Desktop repository
  flow and phone flow passed; both helper screenshots were inspected and readable.
  Shared missing-profile rendered guidance and uncertain-creation browser checks passed.
- Broader executor suite is not green on macOS: unchanged recovery fails at
  `cd /dev/fd/3: Not a directory` even with canonical temporary paths. The existing
  repository-free opening-message retry browser test fails on both this change and
  untouched HEAD production source (same expected-one/observed-zero 5s poll).
  These are retained failures, not fixes silently added to this PR.

The native acceptance uses the checked-in API/Git/session helpers in a temporary
ARM64 adapter, not the Linux/x64 Playwright provisioning layer. Its first execution
exposed an invalid test setup: system executor status cannot be PATCHed. Both
permanent and temporary tests now use the supported revisioned instance-policy
API, await active, and restore the prior disabled list. The explicit lifecycle
profile uses managed PVC because existing emptyDir successor-journal recovery
is outside this change. Real vendor authentication and emptyDir resume were not tested.

Independent correctness and plan/evidence reviews completed; confirmed Local-alias,
profile-only-binding and generic-error-copy findings were fixed with focused
regressions. Targeted reassessment accepted the corrected policy/storage test setup
and returned real consumer evidence. No outstanding in-scope review finding.

Nonsecret evidence, raw command outcomes, native adapter/source hashes and captures:
`/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/`.
Next: run the existing Linux/x64 compatibility CI after separately authorized
publication, and resolve or explicitly disposition the broader baseline checks
before marking this work order done.

## Contributor review and publication authorization

The user explicitly authorized a contributor-guidelines subagent review, joint
PR-description drafting, draft PR publication and one concise follow-up comment
on issue #5478. A fresh read-only reviewer found no actionable source/test/contract
blocker; the change reuses the existing Kubernetes boundary and the issue includes
maintainer discussion. The description retains the exact unchecked checklist,
passing scoped/native acceptance and unresolved broader-check limits.
Upstream write access is absent; the public SanderKnape/kandev fork is the verified
head target. Fresh desktop/phone evidence uses commit-pinned images on a separate
fork media branch. Publication does not mark the paused verification work complete.

## Maintainer PR fix-up

The current-main merge had locale conflicts in the Traditional Chinese repository
help strings. The resolution preserves the PR wording for both host Worktree and
Kubernetes cloning. The review fix maps a missing or inaccessible selected
executor to a localized request rejection before task allocation. Other executor
and profile lookup errors remain retryable server errors.

Focused checks passed on 2026-12-15. The backend handler test covered missing
explicit and workspace-default executors, plus an unexpected storage error. The
frontend setup-error test and locale validation passed. The full paused acceptance
scope remains unchanged.
