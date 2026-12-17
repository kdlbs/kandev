---
id: "01-deploy"
specification_version: 1
title: "Deploy previews across Sprite generations"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PREVIEW-SPRITES-001
acceptance_criteria:
  - AC-PLATFORM-PREVIEW-SPRITES-001.1
  - AC-PLATFORM-PREVIEW-SPRITES-001.2
system_design:
  - ../../specs/platform/system-design/preview-sprite-deployment.md
---

# Task 01: Deploy previews across Sprite generations

## Summary

Implement permission-aware preview uploads and installation. Exercise both
filesystem ownership models, ordinary-UID startup/readiness, and recovery
through isolated local fixtures. Transfer hosted provider validation to the
next phase without changing product acceptance.

## In scope

Private staging before upload, part access, assembly, cleanup, protected
installation paths, staged app/archive promotion with rollback, and repeat
deployment.

## Out of scope

Changing Fly defaults, modifying live PR instances, rotating credentials,
changing the build format or altering public readiness policy.

## Acceptance

- Both generations start the new revision twice with ordinary user privileges.
- Failed transfer preserves the last archive and cleans its own staging area.
- Denied setup reports the stage and prevents publication.
- A denied archive promotion leaves the running handler serving only prior web assets.
- A failed final app promotion rolls back the previously promoted startup script and archive.

These implementation checks do not change the linked product acceptance
criteria. Hosted provider evidence remains required before AC-PLATFORM-
PREVIEW-SPRITES-001.1 can be accepted; see Validation handoff.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/preview/sprite_ops.go",
    "apps/backend/cmd/preview/sprite_ops_test.go",
    "apps/backend/cmd/preview/sprite_ops_atomicity_test.go",
    "apps/backend/cmd/preview/sprite_ops_startup_test.go",
    "apps/backend/cmd/preview/build.go",
    "apps/backend/cmd/preview/deploy.go",
    "apps/backend/cmd/preview/public_readiness.go"
  ],
  "scenarios": [
    {
      "id": "v1",
      "owner": "01-deploy",
      "ac": [
        "AC-PLATFORM-PREVIEW-SPRITES-001.1"
      ],
      "setup": "Local writable-path fixture with ordinary service UID and readable upload parts",
      "action": "Install and start two distinguishable revisions; write data/log output and check each revision module through the production readiness checker",
      "expected": "Both revisions run as the ordinary user, data and redirected logs are writable, readiness accepts each local HTML/JS entry, and the normal path makes no sudo calls",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run 'TestPreview(SpriteDeployment|SpriteArchiveFailure|SpriteApplicationPromotionFailure|SpriteStartupAndPublicReadiness|Upload)|TestBuildExtractScript' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "v2",
      "owner": "01-deploy",
      "ac": [
        "AC-PLATFORM-PREVIEW-SPRITES-001.1"
      ],
      "setup": "Local protected-path fixture with ordinary service UID, protected system directories and inaccessible uploaded parts",
      "action": "Install and start two distinguishable revisions; exercise the narrow setup shim and check each revision module through the production readiness checker",
      "expected": "Both revisions run as the ordinary user, only fixed setup paths use the shim, data/log writes succeed, and readiness accepts each local HTML/JS entry",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run 'TestPreview(SpriteDeployment|SpriteArchiveFailure|SpriteApplicationPromotionFailure|SpriteStartupAndPublicReadiness|Upload)|TestBuildExtractScript' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "recovery",
      "owner": "01-deploy",
      "ac": [
        "AC-PLATFORM-PREVIEW-SPRITES-001.2"
      ],
      "setup": "Seed a live revision and archive, stage a distinct candidate, and deny a late executable-link permission after candidate extraction",
      "action": "Attempt the denied redeploy, inspect the live binary, HTML, assets and archive bytes, then retry the same staged candidate after restoring access",
      "expected": "Transfer failure preserves prior bytes and cleans only its staging directory; denied late setup leaves the complete prior app and archive unchanged and keeps candidate files unpublished; retry installs the candidate and promotes its exact archive bytes",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run 'TestPreview(SpriteDeployment|SpriteArchiveFailure|SpriteApplicationPromotionFailure|SpriteStartupAndPublicReadiness|Upload)|TestBuildExtractScript' -count=1 -v) && (cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run '^TestWithSpriteUploadStaging' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "publication-window",
      "owner": "01-deploy",
      "ac": [
        "AC-PLATFORM-PREVIEW-SPRITES-001.2"
      ],
      "setup": "Install a prior revision and archive, stage a distinct candidate, and use the extraction command's mv boundary to pause and deny final archive promotion while the real webapp.Handler reads the live app directory",
      "action": "Request the prior and candidate JavaScript assets while archive promotion is paused, release the denial, then inspect the restored app and archive",
      "expected": "The handler continues returning 200 with prior asset bytes and returns 404 for candidate assets during the denied archive operation; rollback preserves the prior complete app and exact archive bytes without exposing candidate assets",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run '^TestPreviewSpriteArchiveFailureKeepsLiveHandlerOnPreviousAssets$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "app-promotion-rollback",
      "owner": "01-deploy",
      "ac": [
        "AC-PLATFORM-PREVIEW-SPRITES-001.2"
      ],
      "setup": "Install a prior revision and archive, stage a distinct candidate with different startup settings, and deny the final staged-app move to /app/apps",
      "action": "Inspect the app, running-handler asset response, startup script and archive after the app promotion failure",
      "expected": "The prior app remains installed and served, the prior startup script and exact archive bytes are restored, and the failed candidate archive is not published",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run '^TestPreviewSpriteApplicationPromotionFailureRollsBackStartupAndArchive$' -count=1 -v)",
      "surfaces": []
    }
  ]
}
```

## Verification

The implementation scenarios use local fixtures to prove the shell, service
UID, installed module, logging and recovery boundaries. These fixtures exercise
the production readiness checker against a local TLS endpoint; they do not prove
provider API behavior or public-provider readiness.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run 'TestPreview(SpriteDeployment|SpriteArchiveFailure|SpriteApplicationPromotionFailure|SpriteStartupAndPublicReadiness|Upload)|TestBuildExtractScript' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -run '^TestWithSpriteUploadStaging' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/preview -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -c -o /tmp/preview-sprite-nonroot-check/preview.test ./cmd/preview)
# Run from /tmp with writable fixture directories as UID/GID 65534.
setpriv --reuid=65534 --regid=65534 --clear-groups env -i HOME=/tmp/preview-sprite-nonroot-check/home-full TMPDIR=/tmp/preview-sprite-nonroot-check/tmp-full PATH=/usr/bin:/bin /tmp/preview-sprite-nonroot-check/preview.test -test.count=1
bash scripts/lint-go-changed apps/backend/cmd/preview/sprite_ops.go apps/backend/cmd/preview/sprite_ops_test.go apps/backend/cmd/preview/sprite_ops_startup_test.go
git diff --check
```

Run the local package and lint commands sequentially. Run specification and
plan validation after documentation changes. The hosted checks remain in the
Validation handoff below.

## Files likely touched

- `apps/backend/cmd/preview/sprite_ops.go`
- `apps/backend/cmd/preview/deploy.go`
- `apps/backend/cmd/preview/sprite_ops_test.go`
- `apps/backend/cmd/preview/sprite_ops_atomicity_test.go`
- `apps/backend/cmd/preview/sprite_ops_startup_test.go`

## Dependencies

None.

## Risks

The highest risk is passing assembly and failing on the bundled system
link or log redirection. Verify a fresh v2 startup through the public module.

## Parallelism

sequential

## Inputs

Use the linked deployment design and requirements, existing bounded-part and
archive replacement tests, and the archive layout in `build.go`.

## Results

The upload and installation changes are implemented. The Sprite 1 and Sprite 2 shell fixtures each install two distinguishable revisions; archive failure, staging cleanup, denied setup and retry behavior pass locally. A late-denial regression checks setup recovery, a live-handler regression checks prior assets remain served during denied archive promotion, and a final-app-promotion regression checks startup/archive rollback. The local fixtures exercise the production readiness checker against a local test endpoint; they do not establish provider API behavior, public-provider readiness or hosted service identity.

The original task referenced [PR 5970](https://github.com/kdlbs/kandev/pull/5970), an Office fix whose preview failed. [Job 154334794244](https://github.com/kdlbs/kandev/actions/runs/50061967138/job/154334794244) is valid incident evidence. The PR diff is not itself the implementation requirement; the earlier preview failure investigation and the user's later explicit authorization define this fix's scope.

A sibling Kandev session reported that its Sprite CLI can list PR targets, but none is confirmed disposable. The PR workflow uses its own secret and cannot select a Sprite generation or deploy these uncommitted changes; there is no Kandev tool for an isolated dual-generation run. This does not authorize reusing active previews, inventing PR IDs, or provisioning targets. Live checks require explicit authorization for two isolated PR targets with backend values verified as `sprites_1` and `sprites_2`, plus an approved credentialed runner. Credentials must not be sent in chat.

The initial RED runs reproduced inaccessible-part read failure, linked-part acceptance and protected-path extraction failure. Fixture-only problems were corrected without weakening assertions. Raw stdout from those initial failures was not retained; the prior session notes and the summary below preserve their observed outcomes. This continuation also retained four fixture-only startup-test failures and their fixes in the attempt-2 evidence directory. The first lint run flagged repeated shell `fi` tokens and passed after narrow embedded-shell suppressions.



### Attempt 3: ordinary-user fixture and log access follow-up

A test binary compiled with `go test -trimpath -tags fts5 -c` reproduced a fixture failure when `TestPreviewSpriteDeployment` ran under UID/GID 65534: the fixture set `/usr/local/bin` to 0555 before creating its legacy symlink. The fixture now creates the link first and restores protected directory modes before cleanup. The same test passes as UID 65534 after the fix, and the complete compiled preview package also passes under UID 65534 with isolated writable HOME/TMPDIR.

A separate regression reproduced `chmod` failing on an already-writable, root-owned log. The generated extract script now skips permission changes for an already-writable log; for a non-writable foreign-owned log it changes ownership only on that exact file before setting owner write permission. The added test passes as an ordinary user. The root package test, focused preview tests, staging tests, lint retry, formatting and whitespace checks are recorded in `~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/`.

The first ordinary-user symlink failure, the writable foreign-owned log failure, a compile-only missing import, and the first lint guard failure are retained. The local checks do not replace the required hosted generation checks. No target is confirmed disposable and no approved credentialed runner is available; live verification remains paused. `plan.py validate` passes, `plan.py next` is blocked with v1/v2 outstanding, and the full-package handoff check remains invalid until the order has passing evidence for every required hosted scenario.

Attempt 4 records fresh local results for digest `c59fc855b730e470b67ff63271d603db1798f1c38ffc7396cd0d0db3e9425e4a`. It closes implementation ownership under the 2026-12-17 decision in `plan.md`; hosted AC-PLATFORM-PREVIEW-SPRITES-001.1 checks remain assigned to the next validation phase and are not marked passed.



### Attempt 5: AC-PLATFORM-PREVIEW-SPRITES-001.2 late-denial correction

The sibling reviewer session `bf009ca3-af01-492d-b0b5-89e366f9731a` reported
that late executable-link denial could leave failed app files live and replace
the previous archive. The supplied probe reproduced the finding; its original
output and a fresh run are retained. The new ordinary-UID regression failed
before the production change, then passed after staging the app and pending
archive until setup completed and adding rollback around promotion. It checks
the old binary, HTML, and JS assets, old archive bytes, retained candidate
bytes, and a successful retry using that candidate. This corrects the
implementation of the existing criterion; product acceptance and hosted
validation requirements are unchanged.

Intermediate fixture permission, compile, concurrent-lint, and stale evidence-hash failures remain in the attempt-5 evidence directory beside the final passing reruns; the affected fixtures and hashes were corrected before fresh checks.


### Attempt 6: AC-PLATFORM-PREVIEW-SPRITES-001.2 publication-window correction

On 2026-12-17, the sibling reviewer session
`bf009ca3-af01-492d-b0b5-89e366f9731a` reported that the existing rollback
still allowed the running `webapp.Handler` to observe candidate assets while
the final archive promotion was being denied. Its frozen probe reproduced the
window by returning 404 for `first.js` and 200 for `failed.js`; the prior files
were restored only after the failed operation returned. This finding refines
the implementation of AC-PLATFORM-PREVIEW-SPRITES-001.2 without changing its
product acceptance or the hosted validation requirements.

The new Go regression uses the real `webapp.Handler` over the same
`os.DirFS`-backed live directory used by the running service. It pauses the
archive-stage `mv`, checks the prior asset is 200 and candidate asset is 404,
then denies promotion and checks the prior app and exact archive bytes are
restored. It failed before the production change with the same 404/200 window.
The installer now promotes startup and archive before `/app/apps`, then
promotes the staged app last. An app-promotion failure rolls back startup and
archive. No fallible startup or archive promotion follows the app switch.

The first compile attempt had an unused import; the first behavioral attempt
timed out because the test wrapper lacked its fixture paths; and the first app
rollback attempt used an outdated staging-directory pattern. These are retained
in the attempt-6 evidence directory. The corrected archive test reached the
intended boundary, failed on 404 for the old asset and 200 for the candidate,
then passed after the promotion-order fix. The corrected app rollback test
checks restoration of the previous app, startup script and archive. Local
checks do not replace the required hosted Sprite 1 and Sprite 2 validation.

```json
[
  {
    "id": "v1",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8e9552c71f2012ea754b032713a0acbaaf8f9e64b202152db65f6d06493b8dd1",
    "observed": "The local Sprite 1 writable-path fixture installs two distinguishable revisions and the focused/full package tests pass. Live provider deployments, service UID inspection and public readiness after each deployment remain blocked because no target is confirmed disposable and this session has no Sprites token or approved credentialed runner.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log": "90ecd0a5cb433c3cbc86890aaa3871a7339163f97c31e49f761d8ad93e0dd5a6",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log": "6571597234f33337c3405c86d92a181de7303e6ac68aa20cb0f23c3ebec284fc",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt": "e07634a841cc0a4c7791388ebd43469c47a8cff9dfb95b509482573ca0538c58"
    },
    "verdict": "blocked"
  },
  {
    "id": "v2",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8e9552c71f2012ea754b032713a0acbaaf8f9e64b202152db65f6d06493b8dd1",
    "observed": "The local Sprite 2 protected-path fixture repairs access narrowly, installs two distinguishable revisions as the command user, and the focused/full package tests pass. Live provider deployments, service UID inspection and public readiness after each deployment remain blocked because no target is confirmed disposable and this session has no Sprites token or approved credentialed runner.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log": "90ecd0a5cb433c3cbc86890aaa3871a7339163f97c31e49f761d8ad93e0dd5a6",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log": "6571597234f33337c3405c86d92a181de7303e6ac68aa20cb0f23c3ebec284fc",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt": "e07634a841cc0a4c7791388ebd43469c47a8cff9dfb95b509482573ca0538c58"
    },
    "verdict": "blocked"
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8e9552c71f2012ea754b032713a0acbaaf8f9e64b202152db65f6d06493b8dd1",
    "observed": "Local recovery checks pass: truncated/inaccessible or linked parts do not replace the previous complete archive; only the attempt-owned staging directory is cleaned, cleanup survives canceled upload context, denied setup stops before publication, and a fresh retry installs the new revision.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/staging-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/targeted-tests.log": "90ecd0a5cb433c3cbc86890aaa3871a7339163f97c31e49f761d8ad93e0dd5a6",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/staging-tests.log": "10cd768b496bd972e73d84c98390493df8d47a380d90d555a251feb9e2374e6d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/package-tests.log": "6571597234f33337c3405c86d92a181de7303e6ac68aa20cb0f23c3ebec284fc",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/implementation-summary.txt": "e07634a841cc0a4c7791388ebd43469c47a8cff9dfb95b509482573ca0538c58"
    },
    "verdict": "pass"
  },
  {
    "id": "v1",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "e855f3dad20e1d0644bd8e5ea48e2740e40187b115a115cb31d24d90cdd4c523",
    "observed": "The local writable-path fixture installs and starts two revisions as UID 65534. The generated system link reaches the installed test executable, data writes land under the fixture data directory, log redirection contains the running revision, and the real readiness checker fetches that revision’s installed HTML and JavaScript from a local TLS endpoint. Hosted Sprite 1 deployment, service UID inspection and public readiness remain unverified because no target is confirmed disposable and this session has no approved credentialed runner.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-first.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-path-mapping.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-request-url.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-sudo-reset.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log": "f6b804ae7457f3050a4de40eefea25d323918422a84e83290779cd934bbce97a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test.log": "217d0853ab35f8f408bf3f71791761882db2f29ad1b90db66fba2b1aa82e8c32",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log": "f417d0bf384a0d435483e9da818437e097a6866eda1fc1c76325afa3381fc473",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt": "c25747992b83d8bd5d48e3c66e417fbafe59a638636561faa6223e05fef64b0a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-first.log": "4812e15f77b5b8af3b923bc9641e54026d3b98044ab1c868f22823a70db31d66",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-path-mapping.log": "c50e61e52f395e3aacb648df36e812d07215f934b9d83e0fd73ed41fc94f5d62",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-request-url.log": "c82a09c42046561bc9a5dc745c6d17fe10c9e84efd6abb0ca3fb6a90ac99c413",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-sudo-reset.log": "b4e654fe596c49638d7685bec3cdb117424adad4c24d61f83de24e8c293cd30a"
    },
    "verdict": "blocked",
    "resolution": "Four retained local harness failures and their corrections are documented in the report. The final focused and full package reruns pass; the remaining block is hosted Sprite 1 verification."
  },
  {
    "id": "v2",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "e855f3dad20e1d0644bd8e5ea48e2740e40187b115a115cb31d24d90cdd4c523",
    "observed": "The local protected-path fixture installs and starts two revisions as UID 65534. Service startup runs with a sudo shim that fails if called; data writes, log redirection and the real readiness checker pass for each revision using the installed HTML and JavaScript at a local TLS endpoint. Hosted Sprite 2 deployment, service UID inspection and public readiness remain unverified because no target is confirmed disposable and this session has no approved credentialed runner.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-first.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-path-mapping.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-request-url.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-sudo-reset.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log": "f6b804ae7457f3050a4de40eefea25d323918422a84e83290779cd934bbce97a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test.log": "217d0853ab35f8f408bf3f71791761882db2f29ad1b90db66fba2b1aa82e8c32",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log": "f417d0bf384a0d435483e9da818437e097a6866eda1fc1c76325afa3381fc473",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt": "c25747992b83d8bd5d48e3c66e417fbafe59a638636561faa6223e05fef64b0a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-first.log": "4812e15f77b5b8af3b923bc9641e54026d3b98044ab1c868f22823a70db31d66",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-path-mapping.log": "c50e61e52f395e3aacb648df36e812d07215f934b9d83e0fd73ed41fc94f5d62",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-request-url.log": "c82a09c42046561bc9a5dc745c6d17fe10c9e84efd6abb0ca3fb6a90ac99c413",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/startup-test-sudo-reset.log": "b4e654fe596c49638d7685bec3cdb117424adad4c24d61f83de24e8c293cd30a"
    },
    "verdict": "blocked",
    "resolution": "Four retained local harness failures and their corrections are documented in the report. The final focused and full package reruns pass; the remaining block is hosted Sprite 2 verification."
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "e855f3dad20e1d0644bd8e5ea48e2740e40187b115a115cb31d24d90cdd4c523",
    "observed": "The prior archive preservation, linked-part rejection, bounded upload, staging cleanup after cancellation, and setup-denial retry checks all pass in focused and full package runs. The added startup fixture also confirms the retry installs and serves each local revision without weakening the recovery assertions.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/staging-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/targeted-tests.log": "f6b804ae7457f3050a4de40eefea25d323918422a84e83290779cd934bbce97a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/staging-tests.log": "2eecefd5de2f88b98203fab18ebfb857616146406f41d41179164b5993782736",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/package-tests.log": "f417d0bf384a0d435483e9da818437e097a6866eda1fc1c76325afa3381fc473",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-2/local-verification-report.txt": "c25747992b83d8bd5d48e3c66e417fbafe59a638636561faa6223e05fef64b0a"
    },
    "verdict": "pass",
    "resolution": "Added the startup/readiness boundary and repeated recovery checks against the new work-order input digest."
  },
  {
    "id": "v1",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "1d026d70a0cd626a0f7580ce8a044321b7371201ea2317910dcafccf666e9ab8",
    "observed": "The local writable-path model installs and starts two distinct revisions as UID 65534. Data writes, log redirection and the production readiness checker against each revision’s installed HTML and JavaScript pass over a local TLS endpoint. Root and non-root package suites pass. Hosted Sprite 1 API deployment, hosted service UID and public-provider readiness remain unverified because no target is confirmed disposable and no approved credentialed runner is available.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-after-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-before-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/compile-after-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log": "167eb71a024b624c46bc499d694527379f2e713edbc5769f218fab81266bed4e",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log": "fd9a055e61ad38b03918550c0ed3c69e4849dcde682b35184fdfcd7b5108465a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-after-fix.log": "1cda8fa9d3011851fba96f81784ad244d607e1911ff97ccbc2381a826cf253a6",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log": "8ed4695c8d010f8765a0e397707eecb962972c37954c2c0c55729f298451da27",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt": "57de1542c5b76bc9afafdf8b2c0e82a658f2d79006fe2bf34f27a290781e6031",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-before-fix.log": "6c3d82291bfa26f8dac3964a488783f789761d731918921c8a1dd127c8833c7a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/compile-after-fix.log": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730"
    },
    "verdict": "blocked",
    "resolution": "Local ordinary-user fixtures and package verification pass; hosted Sprite 1 checks remain blocked pending approved isolated targets and a credentialed runner."
  },
  {
    "id": "v2",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "1d026d70a0cd626a0f7580ce8a044321b7371201ea2317910dcafccf666e9ab8",
    "observed": "The local protected-path model installs and starts two distinct revisions as UID 65534. Data writes, log redirection and the production readiness checker pass for each revision over a local TLS endpoint; setup uses a sudo shim that fails if invoked on the protected-path startup case. The foreign-owned writable-log regression also passes. Hosted Sprite 2 API deployment, hosted service UID and public-provider readiness remain unverified because no target is confirmed disposable and no approved credentialed runner is available.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-after-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-before-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-before-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-after-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-compile-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log": "167eb71a024b624c46bc499d694527379f2e713edbc5769f218fab81266bed4e",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log": "fd9a055e61ad38b03918550c0ed3c69e4849dcde682b35184fdfcd7b5108465a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-after-fix.log": "1cda8fa9d3011851fba96f81784ad244d607e1911ff97ccbc2381a826cf253a6",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log": "8ed4695c8d010f8765a0e397707eecb962972c37954c2c0c55729f298451da27",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt": "57de1542c5b76bc9afafdf8b2c0e82a658f2d79006fe2bf34f27a290781e6031",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-before-fix.log": "6c3d82291bfa26f8dac3964a488783f789761d731918921c8a1dd127c8833c7a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-before-fix.log": "a7dfa8df985f95317eae1af7aaa8c07548bd642e25d35550a2eab089f24294a4",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-after-fix.log": "27b45c4f5fb19d9796bff3a79ff1545a87feca695276c46d2eb3729ce34734bd",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-compile-failure.log": "679ab27c08ec73c55cd7f252aa1783bb3f248d74437f88c8ba96cc89d59631c1",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730"
    },
    "verdict": "blocked",
    "resolution": "Local protected-path and log ownership regressions pass; hosted Sprite 2 checks remain blocked pending approved isolated targets and a credentialed runner."
  },
  {
    "id": "recovery",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "1d026d70a0cd626a0f7580ce8a044321b7371201ea2317910dcafccf666e9ab8",
    "observed": "Local archive preservation, linked-part rejection, bounded upload, staging cleanup after cancellation, denied-setup retry and startup readiness checks pass. The ordinary-user fixture and foreign-owned writable-log regressions pass. Root and UID 65534 full package runs pass; scoped lint passes on retry with zero issues, and formatting/whitespace checks pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/staging-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/lint-retry.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/gofmt.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/diff-check.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/whitespace-check.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-before-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-after-fix.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-compile-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/spec-doc-validation.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/spec-lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/plan-check-status.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/targeted-tests.log": "167eb71a024b624c46bc499d694527379f2e713edbc5769f218fab81266bed4e",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/staging-tests.log": "abe64b3fd3b5f4d6a9f3c36a8d30da229da6e47d4ea2f81282772b427f4267a7",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/package-tests.log": "fd9a055e61ad38b03918550c0ed3c69e4849dcde682b35184fdfcd7b5108465a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/nonroot-full-package-tests.log": "8ed4695c8d010f8765a0e397707eecb962972c37954c2c0c55729f298451da27",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/lint.log": "9c6b9e12b6b2a88acd31f1450579d7621d687a639b2813b947a1a2816e24d8ba",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/lint-retry.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/gofmt.log": "b01f92079bc3b709a8cae0fbcd8f00a6e6d250715657a7b93b000c20b8d4fa60",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/diff-check.log": "75ebccfc18cc5b1a8b32589edccfa2e9f53d9f4dcde857010b3235519655e37f",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/whitespace-check.log": "02959c77a2af9e899441ca42fb3e3b816bad6a57b9345efd7627560a2252be60",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-before-fix.log": "a7dfa8df985f95317eae1af7aaa8c07548bd642e25d35550a2eab089f24294a4",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-after-fix.log": "27b45c4f5fb19d9796bff3a79ff1545a87feca695276c46d2eb3729ce34734bd",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/writable-foreign-owned-log-compile-failure.log": "679ab27c08ec73c55cd7f252aa1783bb3f248d74437f88c8ba96cc89d59631c1",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/local-verification-report.txt": "57de1542c5b76bc9afafdf8b2c0e82a658f2d79006fe2bf34f27a290781e6031",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/handoff-check.json": "a60373adbf88969365e581c2c3bb867269da47f3382aec004b71e106586b7730",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/spec-doc-validation.log": "758e89c06f115fc99e2676d0f3b02c38f7f966816b9034196f887c45eaf84c7c",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/spec-lint.log": "fec7d2cb45e968d6722f6de2719173ab15c0435a1f8dc3d4e35087b1e4eb11a4",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-3/plan-check-status.txt": "6fbe56b7bc62664aaa3073180aa3255b76c794445b6b08106625cdb26011dc11"
    },
    "verdict": "pass",
    "resolution": "Retained the non-root symlink and foreign-owned log failures and corrected them; reran affected tests and the complete local package checks successfully."
  },
  {
    "id": "v1",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "c59fc855b730e470b67ff63271d603db1798f1c38ffc7396cd0d0db3e9425e4a",
    "observed": "The local writable-path model installs and starts two revisions as the ordinary service UID; both data/log writes and readiness checks against the served revision HTML/JS pass. Root and UID 65534 full package runs pass. This is local implementation evidence only; hosted Sprite 1 product validation remains required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log": "a5ed51f5efa1b98bb5b948398bf17e67244de01fdaec09683528a8c5072eb10d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log": "37cad18e6a382ff121363e6d6c0a7064df4617743e8ce9830836e05e94dcd390",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log": "44e3de347a74ed985d8e52f949910e1ecd5ec26a573f927b896ce77c5413a703",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt": "f4ae4482b50bd3a946963555638903da1a5d7de6563f0fae2d7e113b8ab7fec3"
    },
    "verdict": "pass",
    "resolution": "The dated phase-ownership decision assigns hosted Sprite 1 checks to the next validation phase. Attempt 4 passes only the local implementation scenario; no hosted result is claimed."
  },
  {
    "id": "v2",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "c59fc855b730e470b67ff63271d603db1798f1c38ffc7396cd0d0db3e9425e4a",
    "observed": "The local protected-path model installs and starts two revisions as the ordinary service UID; the setup shim stays limited to fixed setup operations, data/log writes pass, and the production readiness checker accepts each served revision HTML/JS. The foreign-owned writable-log regression and root/UID 65534 full package runs pass. Hosted Sprite 2 product validation remains required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log": "a5ed51f5efa1b98bb5b948398bf17e67244de01fdaec09683528a8c5072eb10d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log": "37cad18e6a382ff121363e6d6c0a7064df4617743e8ce9830836e05e94dcd390",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log": "44e3de347a74ed985d8e52f949910e1ecd5ec26a573f927b896ce77c5413a703",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt": "f4ae4482b50bd3a946963555638903da1a5d7de6563f0fae2d7e113b8ab7fec3"
    },
    "verdict": "pass",
    "resolution": "The dated phase-ownership decision assigns hosted Sprite 2 checks to the next validation phase. Attempt 4 passes only the local implementation scenario; no hosted result is claimed."
  },
  {
    "id": "recovery",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "c59fc855b730e470b67ff63271d603db1798f1c38ffc7396cd0d0db3e9425e4a",
    "observed": "Archive preservation, linked-part rejection, bounded upload, staging cleanup, denied-setup retry and startup readiness checks pass. Root and UID 65534 package runs pass; scoped Go lint, specification validation/lint, formatting, diff and whitespace checks pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/staging-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-compile.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/spec-doc-validation.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/spec-lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/gofmt.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/diff-check.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/whitespace-check.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/focused-tests.log": "a5ed51f5efa1b98bb5b948398bf17e67244de01fdaec09683528a8c5072eb10d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/staging-tests.log": "b1329745388f02fc71ee59bfbb34201ce963e3f09da91ebed15334620b26e04f",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/package-tests.log": "37cad18e6a382ff121363e6d6c0a7064df4617743e8ce9830836e05e94dcd390",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-compile.log": "07e7f921feefd471d9659be3bc15223bbc8667511eb8da3dc9f3678b4a2b2e42",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/nonroot-full-package-tests.log": "44e3de347a74ed985d8e52f949910e1ecd5ec26a573f927b896ce77c5413a703",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/spec-doc-validation.log": "758e89c06f115fc99e2676d0f3b02c38f7f966816b9034196f887c45eaf84c7c",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/spec-lint.log": "fec7d2cb45e968d6722f6de2719173ab15c0435a1f8dc3d4e35087b1e4eb11a4",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/gofmt.log": "b01f92079bc3b709a8cae0fbcd8f00a6e6d250715657a7b93b000c20b8d4fa60",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/diff-check.log": "75ebccfc18cc5b1a8b32589edccfa2e9f53d9f4dcde857010b3235519655e37f",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/whitespace-check.log": "02959c77a2af9e899441ca42fb3e3b816bad6a57b9345efd7627560a2252be60",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-4/implementation-handoff-report.txt": "f4ae4482b50bd3a946963555638903da1a5d7de6563f0fae2d7e113b8ab7fec3"
    },
    "verdict": "pass",
    "resolution": "The original local failures remain recorded under attempts 1–3. Fresh attempt 4 reruns the affected local checks at digest c59fc855b730e470b67ff63271d603db1798f1c38ffc7396cd0d0db3e9425e4a and passes."
  },
  {
    "id": "v1",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8404088092c686c047d7118f0e9bc51392a301630c23117d1a0040dee7d747dc",
    "observed": "The local writable-path model installs two distinguishable revisions with the ordinary UID; startup and the production readiness checker accept each served revision HTML/JS. The root and UID 65534 full package suites pass. Hosted Sprite 1 API, service UID and public readiness remain unverified and required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log": "2fbaaf22b991f90669fdfa9d6810554224949580a31d8aa50d22418e2c0ebe2d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log": "e76fee9eb19c7e9ea7425e94a197906191a623ca82c843edb28eea95f3e414fd",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log": "59173e83f026bdeb0879035b57d3aebd7450339cde44ba838e468aa811061fec",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log": "ef72c5221cda7fa8e706f09afeca9d48d2e9093399c2a928c8024f7fe85e7a5b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt": "8c1d5c54e01984651c44faaf4a3aa38f5392109937f7b0655bff787db93d9d1c",
      "~/.cache/kdev-control/runs/sprite-review-lSjAq9EI/probe.txt": "9e9c939bb46c4afc2744bf05b8588fbf2ad649bc617763217156eb37de114ec3",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/gofmt.log": "cc98e89fbca3ee6fa9c9ab420d97fc9867245ae64f300f38e034c550b1f87156",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/diff-check.log": "5531b5441cb8d87e4285c30bf96914fd5b706a5abffcdd451ac1f32155b1ec94"
    },
    "verdict": "pass",
    "resolution": "Fresh local writable-path tests pass after the AC-PLATFORM-PREVIEW-SPRITES-001.2 implementation correction. Hosted Sprite 1 validation remains assigned to the next phase and is not claimed."
  },
  {
    "id": "v2",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8404088092c686c047d7118f0e9bc51392a301630c23117d1a0040dee7d747dc",
    "observed": "The local protected-path model installs two distinguishable revisions with the ordinary UID and a bounded setup shim; startup and the production readiness checker accept each served revision HTML/JS. The root and UID 65534 full package suites pass. Hosted Sprite 2 API, service UID and public readiness remain unverified and required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log": "2fbaaf22b991f90669fdfa9d6810554224949580a31d8aa50d22418e2c0ebe2d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log": "e76fee9eb19c7e9ea7425e94a197906191a623ca82c843edb28eea95f3e414fd",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log": "59173e83f026bdeb0879035b57d3aebd7450339cde44ba838e468aa811061fec",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log": "ef72c5221cda7fa8e706f09afeca9d48d2e9093399c2a928c8024f7fe85e7a5b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt": "8c1d5c54e01984651c44faaf4a3aa38f5392109937f7b0655bff787db93d9d1c",
      "~/.cache/kdev-control/runs/sprite-review-lSjAq9EI/probe.txt": "9e9c939bb46c4afc2744bf05b8588fbf2ad649bc617763217156eb37de114ec3",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/gofmt.log": "cc98e89fbca3ee6fa9c9ab420d97fc9867245ae64f300f38e034c550b1f87156",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/diff-check.log": "5531b5441cb8d87e4285c30bf96914fd5b706a5abffcdd451ac1f32155b1ec94"
    },
    "verdict": "pass",
    "resolution": "Fresh local protected-path tests pass after the AC-PLATFORM-PREVIEW-SPRITES-001.2 implementation correction. Hosted Sprite 2 validation remains assigned to the next phase and is not claimed."
  },
  {
    "id": "recovery",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "8404088092c686c047d7118f0e9bc51392a301630c23117d1a0040dee7d747dc",
    "observed": "The reviewer probe and new Go regression reproduce the late-denial publication failure before the fix. After the fix, late denial preserves the prior binary, HTML, JS asset set and exact archive bytes; the staged candidate remains usable and a retry installs it. Private archive assembly, both permission models, readiness, root and UID 65534 full package suites, scoped lint, specification validation/lint, gofmt and whitespace checks pass. Earlier red, fixture, compile and lint-contention attempts remain preserved with hashes.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-review-lSjAq9EI/probe.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/reviewer-probe-reproduction.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/late-denial-red.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-first-fixture-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-second-fixture-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-compile-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/lint-infrastructure-failure.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/spec-doc-validation.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/spec-lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/gofmt.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/diff-check.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/plan-status-before-results.json",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-review-lSjAq9EI/probe.txt": "9e9c939bb46c4afc2744bf05b8588fbf2ad649bc617763217156eb37de114ec3",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/reviewer-probe-reproduction.log": "9e9c939bb46c4afc2744bf05b8588fbf2ad649bc617763217156eb37de114ec3",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/late-denial-red.log": "c0707de58edfa6ddeefbf1129e6c5d0519541c160ffa835f7501f78fbe4483db",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-first-fixture-failure.log": "1a554dabf931f9987f2bb3198126ca6f3eb7e789aa005cb1d61ee930e476ba35",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-second-fixture-failure.log": "a374aff6428f89b02919d14238a3e1310b36d69a224185fc40e261d79d9ab3e9",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests-compile-failure.log": "859d3f55c3e047c58f86afd443626e9e4071ac74c81de0b67c8d7921e844b34c",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/focused-tests.log": "2fbaaf22b991f90669fdfa9d6810554224949580a31d8aa50d22418e2c0ebe2d",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/package-tests.log": "e76fee9eb19c7e9ea7425e94a197906191a623ca82c843edb28eea95f3e414fd",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-compile.log": "59173e83f026bdeb0879035b57d3aebd7450339cde44ba838e468aa811061fec",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/nonroot-package-tests.log": "ef72c5221cda7fa8e706f09afeca9d48d2e9093399c2a928c8024f7fe85e7a5b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/lint-infrastructure-failure.log": "9c6b9e12b6b2a88acd31f1450579d7621d687a639b2813b947a1a2816e24d8ba",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/spec-doc-validation.log": "560ef4fec5a3ed4efd514236465e536c93b227d094bf61bf9ae08d2911ef9135",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/gofmt.log": "cc98e89fbca3ee6fa9c9ab420d97fc9867245ae64f300f38e034c550b1f87156",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/diff-check.log": "5531b5441cb8d87e4285c30bf96914fd5b706a5abffcdd451ac1f32155b1ec94",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/plan-status-before-results.json": "ad1cd2ee2c35b608dc73a7c3f1f823366ed2465eaabca8312e5931c72fac2a1b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-5/implementation-handoff-report.txt": "8c1d5c54e01984651c44faaf4a3aa38f5392109937f7b0655bff787db93d9d1c"
    },
    "verdict": "pass",
    "resolution": "The late-denial path now stages the candidate app and archive until setup succeeds, and attempts rollback if a promotion step fails. The original reviewer evidence and all earlier local failed attempts remain recorded. Hosted checks remain pending in the next phase."
  },
  {
    "id": "v1",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "dff262242e2cad2fb74e35f05ec0e468e618bc0e2d8d43d5b94c6b697c651e16",
    "observed": "The current writable-path local fixture installs and starts two revisions as the ordinary service UID; data/log writes and readiness checks against each served HTML/JS revision pass. The current root and UID 65534 full package suites pass. Hosted Sprite 1 deployment, service UID and public readiness remain unverified and required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log": "e535617fd20c4717e1c4c554d5d960e8325f9003d5be79d777af1725b3cbfb13",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log": "71b302954785307a231d8057dd2f7f7252c107c61f18844373cc019ae6c36a1b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt": "3741d65eb9365f8393f14c0a965a8c2c0848e231e2bdba5bd29c5f3980521d0a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log": "4bd64bb46a6d4fa3b4609115350b3871ee55244547aab55697d9623f4248f299"
    },
    "verdict": "pass",
    "resolution": "Local Sprite 1 implementation evidence was refreshed after the publication-order correction. Hosted Sprite 1 product validation remains required and is not claimed."
  },
  {
    "id": "v2",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "dff262242e2cad2fb74e35f05ec0e468e618bc0e2d8d43d5b94c6b697c651e16",
    "observed": "The current protected-path local fixture installs and starts two revisions as the ordinary service UID with its bounded setup shim; data/log writes and readiness checks against each served HTML/JS revision pass. The current root and UID 65534 full package suites pass. Hosted Sprite 2 deployment, service UID and public readiness remain unverified and required in the next phase.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log": "e535617fd20c4717e1c4c554d5d960e8325f9003d5be79d777af1725b3cbfb13",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log": "71b302954785307a231d8057dd2f7f7252c107c61f18844373cc019ae6c36a1b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt": "3741d65eb9365f8393f14c0a965a8c2c0848e231e2bdba5bd29c5f3980521d0a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log": "4bd64bb46a6d4fa3b4609115350b3871ee55244547aab55697d9623f4248f299"
    },
    "verdict": "pass",
    "resolution": "Local Sprite 2 implementation evidence was refreshed after the publication-order correction. Hosted Sprite 2 product validation remains required and is not claimed."
  },
  {
    "id": "recovery",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "dff262242e2cad2fb74e35f05ec0e468e618bc0e2d8d43d5b94c6b697c651e16",
    "observed": "The frozen reviewer probe and test-first regression reproduce the publication-window failure. The fixed handler serves prior asset bytes with status 200 and returns 404 for candidate assets during denied archive promotion. A denied final app promotion restores the prior app, startup script and exact archive bytes. Focused, root, UID 65534, race, lint, spec and formatting checks pass; hosted Sprite runs remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/reviewer-window-reproduction.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/red-behavior2.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/rollback-tests.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/app-rollback-test-retry.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/staging-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/spec-doc-validation.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/spec-lint.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/format-diff-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/reviewer-window-reproduction.txt": "0c5c76f0921ead749e574a425cac20f8e364cb28bf1e7cec770f20d8e21f92aa",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/red-behavior2.txt": "6cb67840f341601580ee21129fca6e3aa559d49d43a134eb3c23747edb0413b8",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/rollback-tests.txt": "d8cfa488e4f484ed9f63d97f851cd644aac2181bfaeccbf9d9db2eb27bb48196",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/app-rollback-test-retry.txt": "03fb570c0dae26ddbd70d66e199f62597c703f3d0f75019a1adca3a75eb2af5b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log": "e535617fd20c4717e1c4c554d5d960e8325f9003d5be79d777af1725b3cbfb13",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/staging-tests.log": "1bef5667121ce770a32ce47d243ea797c84bc9e9306ecbd75729fa79ebccfeac",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log": "71b302954785307a231d8057dd2f7f7252c107c61f18844373cc019ae6c36a1b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-compile-report.txt": "3741d65eb9365f8393f14c0a965a8c2c0848e231e2bdba5bd29c5f3980521d0a",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/nonroot-package-tests.log": "4bd64bb46a6d4fa3b4609115350b3871ee55244547aab55697d9623f4248f299",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log": "2e11ad610c6c1bbfe1389db98d17c9f9f569bbf8d94918be9abd0782e964bffc",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/spec-doc-validation.log": "560ef4fec5a3ed4efd514236465e536c93b227d094bf61bf9ae08d2911ef9135",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/format-diff-checks.txt": "1d26bc967708d6f8e0cd56c16784fba1bfc4dd25173680fecb18b8101027adfd"
    },
    "verdict": "pass",
    "resolution": "The running handler no longer exposes candidate assets during denied archive promotion; final app promotion failure restores the prior app, startup script and archive. Hosted validation remains pending in the next phase."
  },
  {
    "id": "publication-window",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "dff262242e2cad2fb74e35f05ec0e468e618bc0e2d8d43d5b94c6b697c651e16",
    "observed": "At a controlled denial of final archive promotion, the real handler continues serving the previous JavaScript bytes with status 200 and returns 404 for the candidate module. After the failure returns, the previous complete app and exact archive bytes remain installed. The same test failed before the fix with 404 for the old module and 200 for the candidate.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/reviewer-window-reproduction.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/red-behavior2.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/reviewer-window-reproduction.txt": "0c5c76f0921ead749e574a425cac20f8e364cb28bf1e7cec770f20d8e21f92aa",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/red-behavior2.txt": "6cb67840f341601580ee21129fca6e3aa559d49d43a134eb3c23747edb0413b8",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log": "e535617fd20c4717e1c4c554d5d960e8325f9003d5be79d777af1725b3cbfb13",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log": "2e11ad610c6c1bbfe1389db98d17c9f9f569bbf8d94918be9abd0782e964bffc"
    },
    "verdict": "pass"
  },
  {
    "id": "app-promotion-rollback",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "dff262242e2cad2fb74e35f05ec0e468e618bc0e2d8d43d5b94c6b697c651e16",
    "observed": "A denied final app switch leaves the prior app installed and served; rollback restores the byte-identical prior startup script and archive, and the failed candidate archive is absent from the live path.",
    "evidence": [
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/rollback-tests.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/app-rollback-test-retry.txt",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/rollback-tests.txt": "d8cfa488e4f484ed9f63d97f851cd644aac2181bfaeccbf9d9db2eb27bb48196",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/app-rollback-test-retry.txt": "03fb570c0dae26ddbd70d66e199f62597c703f3d0f75019a1adca3a75eb2af5b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/focused-tests.log": "e535617fd20c4717e1c4c554d5d960e8325f9003d5be79d777af1725b3cbfb13",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/package-tests.log": "71b302954785307a231d8057dd2f7f7252c107c61f18844373cc019ae6c36a1b",
      "~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/race-package-tests.log": "2e11ad610c6c1bbfe1389db98d17c9f9f569bbf8d94918be9abd0782e964bffc"
    },
    "verdict": "pass"
  }
]
```

## Validation handoff

Implementation evidence is refreshed under the dated phase-ownership decision
in [`plan.md`](plan.md#decisions). This handoff does not mark product acceptance
passed and does not change `REQ-PLATFORM-PREVIEW-SPRITES-001` or its criteria.
Attempts 1–5 remain intact under Results with their original hosted blocks and
local failures. Attempt 6 adds the live-handler publication-window and app
promotion rollback results and returns the correction to the existing reviewer
without a workflow completion signal.

### Product acceptance retained

- **AC-PLATFORM-PREVIEW-SPRITES-001.1:** On Sprites 1 and 2, an authorized
  first deployment and a subsequent deployment to the same Sprite must start
the requested revision and pass public readiness without manual permission
repairs, recreation or generation selection.
- **AC-PLATFORM-PREVIEW-SPRITES-001.2:** When transfer is incomplete or access
  fails, deployment must report the failed stage, preserve the prior complete
  archive, keep private upload parts private, and allow a fresh attempt without
  publishing a failed revision.

### Next-phase hosted checks

1. Obtain authorization for two isolated disposable PR targets and an approved
   credentialed runner. Verify each target through the Sprites API has backend
   value `sprites_1` or `sprites_2`. Keep credentials out of chat. Do not reuse
   active previews or provision a target without authorization.
2. Deploy two distinct builds to each target, including a first deployment and
   a subsequent deployment to the same Sprite.
3. After each deployment, capture the verified backend, service process UID,
   entry-module identity, and public readiness result. Retain the output and any
   failure/retry evidence.
4. Do not mark AC-PLATFORM-PREVIEW-SPRITES-001.1 accepted until both generation
   runs pass. Keep AC-PLATFORM-PREVIEW-SPRITES-001.2 tied to the local recovery
   and publication-window checks; record any hosted transfer-specific issue
   separately.

Fresh implementation evidence and report are in
`~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-6/`.
Attempts 1–5 remain preserved with their original results and hashes. The
publication-window correction is returned to the existing reviewer without a
workflow completion signal.

### Current recheck (attempt 7)

The focused regressions, full package suite, race-enabled package suite, and
full suite under UID 65534 passed on the current source tree. The first
ordinary-UID rerun failed because this harness had created root-owned temporary
directories; the preserved retry log passes after those directories were
owned by UID 65534. The changed-file Go lint reported `0 issues`; specification
validation and lint passed; gofmt, `git diff --check`, and the changed-file
trailing-whitespace scan were clean. Exact outputs, including the failed
ordinary-UID setup attempt, are retained under
`~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-7/`.
Hosted Sprite API deployment, process UID, and public readiness remain
unverified and required for product acceptance.
