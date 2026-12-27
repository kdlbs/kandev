# Review corrections

Reviewer: session 490291b5-70e7-4868-9292-1b8e22dbb462.
Base: 38849ea3141c92f55678bb7a506dfedbca44d000; unpublished working tree.

- B1: removed the migration form's redundant initial refresh effect. Added a real
  form-hook integration regression for initial discovery then launch edits.
- B2: initial draft eligibility ends permanently after a launch-key edit. Revert
  retains a completed snapshot or becomes stale after an abandoned pending request.
  StrictMode still settles. Added revert, pending/revert and StrictMode cases.
- B3: Refresh evicts the shared baseline before probing. Cache-wide epoch fences
  pre-refresh publication without unbounded per-key generation state. A concurrent
  unrelated refresh can suppress an optional cache write, but not its result.
  Added actual-manager failed-refresh coverage plus non-OK/error and controlled
  delayed-completion cases at the reuse boundary.
- S1: extracted reuse behavior, removed redundant outer lookup, named 30-second
  TTL. Changed-file Go lint passes with zero issues.
- S2: removed unused ProfilesCard displayName prop and two unused locale keys
  across nine locales; regenerated pseudo. i18n checks pass.
- S3: added desktop and phone saved-header-to-form geometry assertions (0-32px).
- S4: .cursor/mcp.json and .cursor/.kandev-mcp-imports.json untouched and unstaged.

## Verification

B2 and B3 reproduced before the fixes: extra probe on revert and request 2 reused
stale success after failed Refresh. B1 regression was added after the traced fix;
no test-first claim is made for B1.

- Focused discovery, model/form hook and capability helper tests: 30 passed.
- `go test -trimpath -race -tags fts5 ./internal/agent/hostutility -run Profile`: passed.
- Changed-file Go lint: zero issues; changed-file Oxlint: passed.
- `pnpm run i18n:pseudo` and `pnpm run i18n:check`: passed.
- Desktop layout browser checks: 3 passed; phone layout browser checks: 3 passed.
  Both saved-editor gap assertions passed (0-32px). Managed runs rebuilt current
  production inputs before browser verification.

Review remains with the assigned reviewer. Prior work-order evidence is historical
until corrected inputs are reviewed; no completion signal has been sent.

## R1 correction

The reviewer accepted B1-B3 and S1-S4, then found that the reuse wrapper cached
fresh Copilot preflight failures that the original flight deliberately returned
without caching. The wrapper now invokes a revision-rebind/cache callback only
on a shared-baseline hit. Fresh probes retain their existing cache behavior and
are no longer written twice.

Added `TestProfileCopilotPreflightFailureIsNotCached`: a fake inventory runner
and real local mount conflict produce unsupported, then repairing the local
manifest allows the second identical non-refresh request to succeed. Before the
fix it returned cached unsupported with one inventory call; after the fix it
succeeds with two. Existing cross-profile revision-rebinding coverage remains.

- `go test -trimpath -race -tags fts5 ./internal/agent/hostutility -run 'Profile|Copilot'`: passed.
- Changed-file Go lint: zero issues. `git diff --check`: passed.
- Logs: `/tmp/profile-r1-red.log`, `/tmp/profile-r1-green.log`, `/tmp/profile-r1-lint.log`.
- Changed code for this correction: `profile_probe.go`, `profile_reuse_test.go`.

The optional pre-existing manual Refresh/edit/revert loading issue remains open:
refresh at B, edit to C before its reply, then revert to B can retain loading.
No frontend code changed in this correction. Reviewer recheck of R1 is pending;
no workflow completion signal is issued.

## Final review and evidence reconciliation

Reviewer session 490291b5-70e7-4868-9292-1b8e22dbb462 passed the corrected
working tree over HEAD 38849ea3141c92f55678bb7a506dfedbca44d000. B1-B3, S1-S4
and R1 are resolved. This is independent code review with inspection of the
implementation test logs, not independently executed QA.

New receipt attempts combine the correction checks above with unchanged evidence
from the original implementation. The desktop/phone ready, loading and error
captures are retained: the corrections change probe eligibility and cache
publication, not rendered markup. Six layout checks were rerun after the layout
and localization cleanup. R1 only changes backend cache writes for fresh versus
reused probes; the race-enabled Profile/Copilot suite includes duplicate revision
rebinding and preflight repair. The earlier controller, duplication and browser
journey evidence is retained for unaffected behavior. No tests or captures are
represented as rerun after R1 unless explicitly recorded above. Real-provider
Grok certification remains outside this local simulated verification.
