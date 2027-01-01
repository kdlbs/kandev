---
status: current
system: release
requirements:
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-001
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-002
---

# Stable release PR merge system design

## Purpose and boundaries

The release system owns the merge of the generated version PR and the signed
tag that identifies its source. The workflow binds the merge request to the
PR URL and head SHA that the `Create release PR` step returns.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-001` | [Token use and tag verification](#token-use-and-tag-verification) |
| `REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-002` | [Recovery in the merge step](#recovery-in-the-merge-step) |

## Recovery in the merge step

The normal Stable `prepare` job first calls `gh pr merge` with `--admin`,
`--squash`, and `--match-head-commit`. A successful command passes control to
`Select merged release commit`.

After HTTP 502, 503, or 504, the merge step reads the same PR because GitHub
can complete the merge before the client receives the error. It uses
`gh pr view` to read `state`, `headRefOid`, and `baseRefName`. It accepts
`MERGED` only for the expected head and the `main` target. It retries only
for `OPEN` with the same head and target.

The step recognizes a transient response from either GitHub CLI diagnostic
form: `HTTP 502:` through `HTTP 504:`, or `non-200 OK status code: 502`
through `non-200 OK status code: 504`. Only a line that starts with the
diagnostic, optionally after the `failed to merge pull request:` prefix,
counts. Gateway text inside a response body is not a transient response.

The step waits 15 seconds before the second attempt and 30 seconds before the
third. It waits before reading the PR to give GitHub time to report the result.
After a transient error on the final attempt, it still reads the PR. If the
PR remains open after that read, the step fails.

The step fails when the PR state is unavailable or when its head, target, or
state cannot support recovery. It also fails on other merge errors, including
authentication, authorization, and ruleset rejections. Logs include the PR URL,
expected head, attempt number, and reason. For transient responses, the step
records the HTTP status in place of the response body.

## Token use and tag verification

The protected `release` environment supplies `RELEASE_PR_BYPASS_TOKEN`. The
merge step passes the administrator token to the guarded `gh pr merge` command.
It removes that token from the environment inherited by helpers, so only the
merge subprocess receives it. PR reads use `GITHUB_TOKEN`, which also creates
the release branch and PR.

`Select merged release commit` verifies the PR head and the GitHub-reported
merge commit. The job fetches `origin/main` and checks that it contains that
commit. Tag signing uses the verified merge commit and the configured signing
identity. [Release workflow](../../../../.github/workflows/release.yml)

The token and ruleset boundaries follow the existing release decision.
[Stable release PR ruleset bypass ADR](../../../decisions/2026-08-17-release-pr-ruleset-bypass.md)
