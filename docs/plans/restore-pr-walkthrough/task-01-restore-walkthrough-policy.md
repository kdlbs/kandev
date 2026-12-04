---
id: "01-restore-walkthrough-policy"
title: "Restore PR workflow events and verify PR #5701"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-CI-PR-WALK-003
  - REQ-CI-PR-REVIEW-004
  - REQ-CI-PR-FAIL-005
  - REQ-UI-PR-WALKTHROUGH-001
acceptance_criteria:
  - AC-CI-PR-WALK-003.3
  - AC-CI-PR-WALK-003.4
  - AC-CI-PR-REVIEW-004.1
  - AC-CI-PR-REVIEW-004.2
  - AC-CI-PR-FAIL-005.2
  - AC-UI-PR-WALKTHROUGH-001.6
  - AC-UI-PR-WALKTHROUGH-001.9
  - AC-UI-PR-WALKTHROUGH-001.10
system_design:
  - ../../specs/ci/system-design/unified-contributor-pr-automation.md
  - ../../specs/ui/system-design/pr-walkthrough.md
---

# Restore PR workflow events and verify PR #5701

## Scope

Restore event admission for the nine affected workflows. Verify that the
policy covers every event each target file declares.
Record the policy ID, fresh walkthrough run URL, full PR head SHA, and canonical
public URL.
Use the existing same-repository label event to exercise the generation pipeline.

## Acceptance

- One active policy targets the nine exact workflow paths and allows all four
  declared events. The existing workflow contract checks pass.
- A fresh run at the current head of PR #5701 succeeds in its generation,
  publication, and link jobs.
- The final public response is HTTP 200, at the exact canonical URL, with
  non-empty HTML identical to the run artifact. The live PR body has one
  canonical walkthrough callout for that same current head.

## Apply the policy

Use the [administrator setting](../../../GITHUB-OPERATIONS.md#pr-workflow-event-policy)
or the equivalent REST request. Read the current policy list with inherited
policies included. If an identical active policy already exists, use its ID.
If the earlier walkthrough-only policy exists, update it with these targets
and events.
If the list is still empty, create the policy with this request.

```bash
gh api --method POST -H 'X-GitHub-Api-Version: 2026-03-10' \
  repos/kdlbs/kandev/actions/policies --input - <<'JSON'
{
  "name": "Allow existing PR workflow events",
  "enforcement": "active",
  "conditions": {
    "workflow_path": {
      "include": [
        ".github/workflows/claude-code-review.yml",
        ".github/workflows/opencode-code-review.yml",
        ".github/workflows/pr-docs.yml",
        ".github/workflows/pr-size-label.yml",
        ".github/workflows/pr-ui-evidence.yml",
        ".github/workflows/pr-walkthrough.yml",
        ".github/workflows/pr-walkthrough-reconcile.yml",
        ".github/workflows/preview-env.yml",
        ".github/workflows/revoke-ready-to-merge.yml"
      ],
      "exclude": []
    }
  },
  "rules": [{
    "type": "restrict_action_events",
    "parameters": {
      "allowed_events": ["pull_request_target", "pull_request", "merge_group", "workflow_dispatch"]
    }
  }]
}
JSON
```

Verify the saved enforcement, exact include paths, and all four events in the
repository policy list. If the API denies access, apply the same policy with
a repository administrator through the settings page.

## Verification

Run the local contract checks from the repository root.

```bash
set -e
for workflow in claude-code-review opencode-code-review pr-docs pr-size-label \
  pr-ui-evidence pr-walkthrough preview-env revoke-ready-to-merge; do
  python3 ".github/scripts/$workflow-workflow-contract_test.py"
done
bash .github/scripts/pr-walkthrough-history_test.sh
python3 scripts/pr-walkthrough-pr-body.test.py
```

Observe new `pull_request_target` runs after policy activation. Inspect
available runs and jobs from normal PR activity. Treat deliberately skipped
jobs as distinct from jobs that ran. Verify the policy scope for workflows
that have yet to receive a matching event.

```bash
for workflow in claude-code-review opencode-code-review pr-docs pr-size-label \
  pr-ui-evidence pr-walkthrough pr-walkthrough-reconcile preview-env revoke-ready-to-merge; do
  gh api --method GET "repos/kdlbs/kandev/actions/workflows/$workflow.yml/runs" \
    -f event=pull_request_target -F per_page=5 \
    --jq '.workflow_runs[] | {path, id, created_at, conclusion, html_url}'
done
```

Verify that #5701 is non-draft and same-repository. GitHub still exposes its
pull head ref after merge. Capture that full head and add the label with a
maintainer account. If the label is already present and a fresh run is needed,
remove it before adding it again. If GitHub delivers no eligible event for
#5701, record that result and observe another eligible walkthrough run for
policy verification. The workflow run for #5701 still requires separate
verification.

```bash
set -euo pipefail
walkthrough_pr=$(gh api repos/kdlbs/kandev/pulls/5701)
jq -e '.draft == false and .head.repo.full_name == "kdlbs/kandev"' <<< "$walkthrough_pr"
walkthrough_head=$(jq -er '.head.sha' <<< "$walkthrough_pr")
test "$(gh api repos/kdlbs/kandev/git/ref/pull/5701/head --jq '.object.sha')" = "$walkthrough_head"
walkthrough_requested_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
gh api --method POST repos/kdlbs/kandev/issues/5701/labels \
  -f 'labels[]=generate-pr-walkthrough'
gh api --method GET repos/kdlbs/kandev/actions/workflows/pr-walkthrough.yml/runs \
  -f event=pull_request_target -f head_sha="$walkthrough_head" \
  -f created=">=${walkthrough_requested_at}" \
  --jq '.workflow_runs[] | {id, html_url, head_sha, created_at, status, conclusion, pull_requests:[.pull_requests[].number]}'
```

If GitHub has yet to list the new run, repeat the read. Set
`walkthrough_run_id` to that fresh run ID in the same shell. The artifact name
and render receipt identify #5701 even when run metadata omits the merged PR.
Watch the run and verify the individual jobs. Generation can report success
after a model failure, so publication and linking both need to succeed.

```bash
gh run watch "$walkthrough_run_id" --repo kdlbs/kandev --exit-status --interval 15
gh api "repos/kdlbs/kandev/actions/runs/$walkthrough_run_id/jobs" |
  jq -e '[
    .jobs[] | select(.conclusion == "success") | .name
  ] | contains(["pr-walkthrough-generate", "pr-walkthrough-publish", "pr-walkthrough-link"])'
```

Use the same shell to compare the public response with the artifact and verify
the latest PR description. The body helper returns 3 for an exact match.

```bash
set -euo pipefail
walkthrough_dir=$(mktemp -d)
gh run download "$walkthrough_run_id" --repo kdlbs/kandev \
  --name "pr-walkthrough-5701-$walkthrough_head" --dir "$walkthrough_dir"
jq -e --arg head "$walkthrough_head" '.pr_number == 5701 and .head_sha == $head' \
  "$walkthrough_dir/diagnostics/render-complete.json"
walkthrough_url="https://walkthrough.kandev.ai/pr/5701/${walkthrough_head:0:12}.html"
curl --fail --silent --show-error --location --max-time 30 \
  --output "$walkthrough_dir/public.html" \
  --write-out '%{http_code}\t%{content_type}\t%{url_effective}\n' \
  "$walkthrough_url" > "$walkthrough_dir/public.response"
IFS=$'\t' read -r walkthrough_status walkthrough_type walkthrough_final < "$walkthrough_dir/public.response"
test "$walkthrough_status" = 200
test "$walkthrough_final" = "$walkthrough_url"
printf '%s\n' "$walkthrough_type" | rg -qi '^text/html(;|[[:space:]]|$)'
test -s "$walkthrough_dir/public.html"
cmp -- "$walkthrough_dir/docs/pr-walkthrough/pr-5701.html" "$walkthrough_dir/public.html"
gh api repos/kdlbs/kandev/pulls/5701 > "$walkthrough_dir/pr.json"
jq -e --arg head "$walkthrough_head" '.head.sha == $head' "$walkthrough_dir/pr.json"
walkthrough_body_status=0
python3 scripts/pr-walkthrough-pr-body \
  --github-response "$walkthrough_dir/pr.json" --output "$walkthrough_dir/expected.json" \
  --url "$walkthrough_url" --pr-number 5701 --head-sha "$walkthrough_head" \
  --require-existing || walkthrough_body_status=$?
test "$walkthrough_body_status" -eq 3
```

## Files and dependencies

- [Repository administrator runbook](../../../GITHUB-OPERATIONS.md#pr-workflow-event-policy)
- [CI system design](../../specs/ci/system-design/unified-contributor-pr-automation.md#pr-workflow-event-admission)
- Repository administration access for the policy and maintainer credentials
  for the label event.

## Results

Read back active policy 22111 with the nine exact paths and all four events.
The policy admitted the fresh `pull_request_target` run for #5701 at retained
head `e71b63e743157483354f5c85aaaef198e00e3e31`. Generation and publication
succeeded, and the link job ran in the successful workflow. The public URL
returned HTTP 200 and 106,904 bytes of HTML
identical to the run artifact. The render receipt binds that artifact to
the full head SHA. The live PR description has the exact managed callout
for that URL. The read-only helper returned 3 for an exact match.
[Fresh run](https://github.com/kdlbs/kandev/actions/runs/47233423627) · [Public walkthrough](https://walkthrough.kandev.ai/pr/5701/e71b63e74315.html) · [PR description](https://github.com/kdlbs/kandev/pull/5701)
