# PR Head Remote Verification

Use this procedure before every push, immediately after every push, after a
rebase or other history rewrite, and before declaring fixup complete. It
verifies the live PR head even when the local branch has no upstream or has a
stale remote-tracking ref.

Read fresh PR metadata with `scripts/pr-state --summary <PR>`. Resolve the head
repository from `pr.head_repository_owner` and `pr.head_repository_name`, and
the branch from `pr.head_ref_name`. For GitHub, use the exact repository URL
`https://github.com/<owner>/<repository>.git`; do not infer the target from a
local remote name. Require the PR to remain open and the local branch name to
match `pr.head_ref_name`.

Query the live branch tip every time with:

```bash
git ls-remote https://github.com/<owner>/<repository>.git \
  refs/heads/<pr.head_ref_name>
```

Require the returned OID to equal `pr.head_ref_oid` from the same fresh PR
snapshot before pushing. Do not use `@{upstream}`, configured upstream refs, or
cached remote-tracking refs for this comparison. If either OID differs, refresh
PR state and investigate the concurrent head change before continuing.

For a normal push, target the resolved repository and ref explicitly:

```bash
git push https://github.com/<owner>/<repository>.git \
  HEAD:refs/heads/<pr.head_ref_name>
```

Before a rebase or other history rewrite, save the OID from a fresh PR snapshot
after confirming it matches the live ref. After rewriting, refresh PR metadata
and query the live ref again. Require both OIDs to remain equal to the saved
pre-rewrite OID. If either changed, stop and reconcile the concurrent update;
do not replace the saved lease OID with the new value and overwrite that work.
Use the saved pre-rewrite OID as the explicit force-with-lease expectation:

```bash
git push \
  --force-with-lease=refs/heads/<pr.head_ref_name>:<saved-pre-rewrite-oid> \
  https://github.com/<owner>/<repository>.git \
  HEAD:refs/heads/<pr.head_ref_name>
```

Never use an unconditional force-push. Immediately after pushing, read fresh PR
metadata and repeat the live `git ls-remote` query. Require both OIDs to equal
local `HEAD`. Before declaring fixup complete, repeat that check and also
verify a clean worktree and non-conflicting mergeability.
