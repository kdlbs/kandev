const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const test = require("node:test");

const {
  decideFullCiAdmission,
  isSsoApplicable,
  SSO_PATHS,
} = require("./full-ci-admission.cjs");

const HEAD = "a".repeat(40);
const BASE = "b".repeat(40);
const MERGE = "c".repeat(40);
const MERGE_B = "d".repeat(40);
const BASE_B = "e".repeat(40);
const PULL_NUMBER = 42;
const CURRENT_RUN_ID = 900;

function pullRequest(overrides = {}) {
  return {
    number: PULL_NUMBER,
    state: "open",
    base: { ref: "main", sha: BASE, repo: { id: 701, full_name: "kdlbs/kandev" } },
    head: { sha: HEAD, ref: "topic", repo: { id: 700, name: "kandev", full_name: "contributor/kandev" } },
    merge_commit_sha: MERGE,
    changed_files: 0,
    labels: [{ name: "run-full-ci" }],
    ...overrides,
  };
}

function previousRun(id, overrides = {}) {
  return {
    id,
    event: "pull_request",
    head_sha: HEAD,
    head_branch: "topic",
    head_repository: { id: 700, name: "kandev", full_name: "contributor/kandev" },
    status: "completed",
    conclusion: "success",
    run_attempt: 1,
    created_at: `2026-12-23T12:00:${String(id % 60).padStart(2, "0")}Z`,
    pull_requests: [{ number: PULL_NUMBER, head: { sha: HEAD, ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } }],
    ...overrides,
  };
}

function suiteGate(name, conclusion = "success") {
  return {
    name,
    status: "completed",
    conclusion,
    steps: [{ name: `Verify tested revision ${MERGE}`, status: "completed", conclusion: "success" }],
  };
}

function githubFixture({ pullRequests, runs = [], jobs = {}, attemptJobs = {}, files = [], failFiles = false, associated = [] } = {}) {
  const calls = { pull: 0, runs: 0, runFilters: [], jobs: [], files: [], associated: [] };
  const defaultPull = pullRequest({ changed_files: files.length });
  const pullValues = pullRequests ?? [defaultPull];
  const github = {
    rest: {
      pulls: {
        get: async () => {
          calls.pull += 1;
          const index = Math.min(calls.pull - 1, pullValues.length - 1);
          return { data: pullValues[index] };
        },
        listFiles: async ({ page }) => {
          calls.files.push(page);
          if (failFiles) throw new Error("PR file list unavailable");
          return { data: page === 1 ? files : [] };
        },
      },
      repos: {
        listPullRequestsAssociatedWithCommit: async ({ commit_sha, page, per_page }) => {
          calls.associated.push({ commit_sha, page, per_page });
          const offset = (page - 1) * per_page;
          return { data: associated.slice(offset, offset + per_page) };
        },
      },
      actions: {
        listWorkflowRuns: async ({ page, head_sha, event }) => {
          calls.runs += 1;
          calls.runFilters.push({ head_sha, event });
          const matching = runs.filter((run) => run.head_sha === head_sha && run.event === event);
          return {
            data: {
              total_count: matching.length,
              workflow_runs: page === 1 ? matching : [],
            },
          };
        },
        listJobsForWorkflowRunAttempt: async ({ run_id, attempt_number, page }) => {
          calls.jobs.push([run_id, attempt_number]);
          const found = attemptJobs[run_id]?.[attempt_number] ?? (attempt_number === 1 ? jobs[run_id] ?? [] : []);
          return {
            data: {
              total_count: found.length,
              jobs: page === 1 ? found : [],
            },
          };
        },
      },
    },
  };
  return { github, calls };
}

function request(github, overrides = {}) {
  return decideFullCiAdmission({
    github,
    owner: "kdlbs",
    repo: "kandev",
    pullNumber: PULL_NUMBER,
    eventAction: "labeled",
    eventLabel: "run-full-ci",
    eventHeadSha: HEAD,
    eventHeadRepositoryId: 700,
    eventBaseSha: BASE,
    currentRunId: CURRENT_RUN_ID,
    ...overrides,
  });
}

test("only the run-full-ci label event can request a full set", async () => {
  const { github, calls } = githubFixture();

  const result = await request(github, { eventLabel: "bug" });

  assert.deepEqual(result, { admit: false, reason: "unrelated-label", runSso: false });
  assert.equal(calls.pull, 0);
  assert.equal(calls.runs, 0);
});

test("a push or reopen counts while the label is live", async (t) => {
  for (const eventAction of ["synchronize", "reopened"]) {
    await t.test(eventAction, async () => {
      const { github } = githubFixture();
      const result = await request(github, { eventAction, eventLabel: undefined });
      assert.equal(result.admit, true);
    });
  }
});

test("label removal and other event actions never admit work", async (t) => {
  for (const eventAction of ["unlabeled", "edited", "opened"]) {
    await t.test(eventAction, async () => {
      const { github, calls } = githubFixture();
      const result = await request(github, { eventAction });
      assert.deepEqual(result, { admit: false, reason: "unrelated-label", runSso: false });
      assert.equal(calls.pull, 0);
      assert.equal(calls.runs, 0);
    });
  }
});

test("a live open main pull request with the exact label admits one set", async () => {
  const { github, calls } = githubFixture({
    files: [{ filename: "apps/backend/internal/auth/session.go", status: "modified" }],
  });

  const result = await request(github);

  assert.deepEqual(result, { admit: true, reason: "admitted", runSso: true });
  assert.equal(calls.pull, 2);
});

test("a removed label, closed PR, wrong base, or moved head fails admission", async (t) => {
  const cases = [
    ["removed label", pullRequest({ labels: [] }), "label-removed"],
    ["closed PR", pullRequest({ state: "closed" }), "closed-pr"],
    ["wrong base", pullRequest({ base: { ref: "release", sha: BASE } }), "wrong-base"],
    ["moved head", pullRequest({ head: { sha: "c".repeat(40), repo: { full_name: "contributor/kandev" } } }), "stale-head"],
  ];

  for (const [name, pr, reason] of cases) {
    await t.test(name, async () => {
      const { github, calls } = githubFixture({ pullRequests: [pr] });
      const result = await request(github);
      assert.equal(result.admit, false);
      assert.equal(result.reason, reason);
      assert.equal(calls.runs, 0);
    });
  }
});

test("a same-commit head from a different fork is stale admission metadata", async () => {
  const { github, calls } = githubFixture({
    pullRequests: [pullRequest({ head: { sha: HEAD, ref: "topic", repo: { id: 702 } } })],
  });

  const result = await request(github);

  assert.equal(result.admit, false);
  assert.equal(result.reason, "stale-head-repository");
  assert.equal(calls.runs, 0);
});

test("an admitted candidate rechecks the live PR after path selection", async () => {
  const { github } = githubFixture({
    pullRequests: [pullRequest(), pullRequest({ head: { sha: "c".repeat(40), repo: { full_name: "contributor/kandev" } } })],
    files: [{ filename: "apps/web/components/example.tsx", status: "modified" }],
  });

  const result = await request(github);

  assert.deepEqual(result, { admit: false, reason: "stale-head", runSso: false });
});

test("active and successful admitted full runs coalesce duplicate label deliveries", async (t) => {
  for (const prior of [
    previousRun(101, { status: "in_progress", conclusion: null }),
    previousRun(102),
  ]) {
    await t.test(prior.status === "in_progress" ? "active" : "successful", async () => {
      const { github } = githubFixture({ runs: [prior], jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] } });
      const result = await request(github);
      assert.equal(result.admit, false);
      assert.equal(result.reason, prior.status === "in_progress" ? "duplicate-active" : "duplicate-completed");
    });
  }
});

test("a run for the same PR head but an older base merge does not block admission", async () => {
  const { github } = githubFixture({
    pullRequests: [pullRequest({
      base: { ref: "main", sha: BASE_B, repo: { id: 701, full_name: "kdlbs/kandev" } },
      merge_commit_sha: MERGE_B,
    })],
    runs: [previousRun(150, { status: "in_progress", conclusion: null })],
    jobs: { 150: [suiteGate("Full CI Request Admitted")] },
  });

  const result = await request(github, { eventBaseSha: BASE_B });

  assert.equal(result.admit, true);
  assert.equal(result.reason, "admitted");
});

test("retries transient GitHub API failures during admission", async () => {
  const prior = previousRun(152);
  const { github } = githubFixture({
    runs: [prior],
    jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] },
  });
  let failures = 2;
  const listJobs = github.rest.actions.listJobsForWorkflowRunAttempt;
  github.rest.actions.listJobsForWorkflowRunAttempt = async (args) => {
    if (failures > 0) {
      failures -= 1;
      const error = new Error("Server Error");
      error.status = 502;
      throw error;
    }
    return listJobs(args);
  };

  const result = await request(github, { retryDelaysMs: [0, 0] });

  assert.equal(result.reason, "duplicate-completed");
  assert.equal(failures, 0);
});

test("does not retry permanent GitHub API failures", async () => {
  const { github } = githubFixture({ runs: [previousRun(153)] });
  let attempts = 0;
  github.rest.actions.listJobsForWorkflowRunAttempt = async () => {
    attempts += 1;
    const error = new Error("Not Found");
    error.status = 404;
    throw error;
  };

  await assert.rejects(request(github, { retryDelaysMs: [0, 0] }), /Not Found/);
  assert.equal(attempts, 1);
});

test("a completed prior run without revision evidence does not establish a duplicate", async () => {
  const prior = previousRun(151);
  const { github } = githubFixture({
    runs: [prior],
    jobs: { 151: [{ name: "Full CI Request Admitted", status: "completed", conclusion: "success" }] },
  });

  const result = await request(github);

  assert.equal(result.admit, true);
  assert.equal(result.reason, "admitted");
});

test("filters workflow history by immutable head and event before pagination", async () => {
  const unrelated = Array.from({ length: 1_005 }, (_, index) => previousRun(index + 1, { head_sha: "c".repeat(40) }));
  const prior = previousRun(2_000);
  const { github, calls } = githubFixture({ runs: [...unrelated, prior], jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] } });

  const result = await request(github);

  assert.equal(result.reason, "duplicate-completed");
  assert.deepEqual(calls.runFilters, [{ head_sha: HEAD, event: "pull_request" }]);
});

test("a refreshed association head still identifies the immutable run and fork", async () => {
  const prior = previousRun(2_001, {
    pull_requests: [{ number: PULL_NUMBER, head: { sha: "d".repeat(40), ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } }],
  });
  const { github } = githubFixture({ runs: [prior], jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] } });

  const result = await request(github);

  assert.equal(result.reason, "duplicate-completed");
});

test("multiple direct PR associations are ambiguous even when one matches the candidate", async () => {
  const prior = previousRun(2_005, {
    status: "in_progress",
    conclusion: null,
    pull_requests: [
      { number: PULL_NUMBER, head: { sha: HEAD, ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } },
      { number: PULL_NUMBER + 1, head: { sha: HEAD, ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } },
    ],
  });
  const { github } = githubFixture({ runs: [prior], jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] } });

  const result = await request(github);

  assert.deepEqual(result, { admit: false, reason: "ambiguous-run-association", runSso: false });
});

test("empty fork associations resolve through the immutable head commit", async () => {
  const prior = previousRun(2_002, { pull_requests: [] });
  const { github, calls } = githubFixture({
    runs: [prior],
    jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] },
    associated: [{ number: PULL_NUMBER, head: { sha: "d".repeat(40), ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } }],
  });

  const result = await request(github);

  assert.equal(result.reason, "duplicate-completed");
  assert.deepEqual(calls.associated, [{ commit_sha: HEAD, page: 1, per_page: 100 }]);
});

test("empty association fallback rejects multiple associated PRs instead of counting one match", async () => {
  const prior = previousRun(2_006, { pull_requests: [] });
  const { github } = githubFixture({
    runs: [prior],
    jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] },
    associated: [
      { number: PULL_NUMBER, head: { sha: HEAD, ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } },
      { number: PULL_NUMBER + 1, head: { sha: HEAD, ref: "topic", repo: { id: 700 } }, base: { ref: "main", sha: BASE, repo: { id: 701 } } },
    ],
  });

  const result = await request(github);

  assert.deepEqual(result, { admit: false, reason: "ambiguous-run-association", runSso: false });
});

test("same head from a different fork is not an active admission", async () => {
  const prior = previousRun(2_003, {
    status: "in_progress",
    conclusion: null,
    head_repository: { id: 999 },
  });
  const { github } = githubFixture({ runs: [prior], jobs: { [prior.id]: [suiteGate("Full CI Request Admitted")] } });

  const result = await request(github);

  assert.equal(result.admit, true);
});

test("skipped gate placeholders from an unrelated label do not block admission", async () => {
  const prior = previousRun(2_004, { status: "in_progress", conclusion: null });
  const { github } = githubFixture({
    runs: [prior],
    jobs: { [prior.id]: [
      suiteGate("Admit Full CI Request", "skipped"),
      suiteGate("Full CI Request Admitted", "skipped"),
      suiteGate("Run Backend Tests", "skipped"),
    ] },
  });

  const result = await request(github);

  assert.equal(result.admit, true);
});

test("sparse retry history still prevents duplicate admission", async () => {
  const activeRetry = previousRun(25, { run_attempt: 2, status: "in_progress", conclusion: null });
  const { github, calls } = githubFixture({
    runs: [activeRetry],
    attemptJobs: { 25: { 1: [suiteGate("Full CI Request Admitted")], 2: [suiteGate("Retried job")] } },
  });
  assert.deepEqual(await request(github), { admit: false, reason: "duplicate-active", runSso: false });
  assert.deepEqual(calls.jobs, [[25, 2], [25, 1]]);
});

test("failed admitted work waits for targeted recovery and cancelled work can be replaced", async (t) => {
  await t.test("failed full suite", async () => {
    const failed = previousRun(103, { conclusion: "failure" });
      const { github } = githubFixture({ runs: [failed], jobs: { [failed.id]: [suiteGate("Full CI Request Admitted")] } });
    const result = await request(github);
    assert.deepEqual(result, { admit: false, reason: "targeted-recovery-required", runSso: false });
  });

  await t.test("cancelled full suite", async () => {
    const cancelled = previousRun(104, { conclusion: "cancelled" });
      const { github } = githubFixture({ runs: [cancelled], jobs: { [cancelled.id]: [suiteGate("Full CI Request Admitted", "cancelled")] } });
    const result = await request(github);
    assert.equal(result.admit, true);
    assert.equal(result.reason, "replacement-after-cancellation");
  });

  await t.test("failed admission with no suite gate", async () => {
    const failed = previousRun(105, { conclusion: "failure" });
    const { github } = githubFixture({ runs: [failed], jobs: { [failed.id]: [{ name: "Admit Full CI Request", status: "completed", conclusion: "failure" }] } });
    const result = await request(github);
    assert.equal(result.admit, true);
  });
});

test("SSO runs when a changed path matches or file-list impact is unknown", async (t) => {
  await t.test("matching auth path", async () => {
    const { github } = githubFixture({ files: [{ filename: "apps/backend/internal/auth/session.go", status: "modified" }] });
    const result = await request(github);
    assert.equal(result.runSso, true);
  });

  await t.test("file count mismatch", async () => {
    const { github } = githubFixture({
      pullRequests: [pullRequest({ changed_files: 2 })],
      files: [{ filename: "apps/web/components/example.tsx", status: "modified" }],
    });
    const result = await request(github);
    assert.equal(result.admit, true);
    assert.equal(result.runSso, true);
    assert.equal(result.reason, "admitted-with-unknown-sso-impact");
  });

  await t.test("incomplete path metadata", async () => {
    const { github } = githubFixture({
      files: [{ status: "renamed", filename: "apps/web/components/example.tsx" }],
    });
    const result = await request(github);
    assert.equal(result.admit, true);
    assert.equal(result.runSso, true);
    assert.equal(result.reason, "admitted-with-unknown-sso-impact");
  });

  await t.test("unavailable file list", async () => {
    const { github } = githubFixture({ failFiles: true });
    const result = await request(github);
    assert.equal(result.admit, true);
    assert.equal(result.runSso, true);
    assert.equal(result.reason, "admitted-with-unknown-sso-impact");
  });
});

test("SSO path applicability mirrors the existing workflow filter", () => {
  const workflow = readFileSync(".github/workflows/sso-account-lifecycle-validation.yml", "utf8");
  const pathBlock = workflow.split("    paths:\n")[1].split("  workflow_dispatch:")[0];
  const workflowPaths = pathBlock
    .split("\n")
    .filter((line) => line.startsWith("      - "))
    .map((line) => line.slice("      - ".length));

  assert.deepEqual(SSO_PATHS, workflowPaths);
  assert.equal(isSsoApplicable([{ filename: "apps/backend/internal/auth/session.go", status: "modified" }]), true);
  const applies = (filename) => isSsoApplicable([{ filename, status: "modified" }]);
  for (const filename of [
    "apps/backend/internal/backendapp/sso_refresh_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/plugins/sso_fence.go",
    "apps/web/components/settings/sso/sso-settings.tsx",
  ]) assert.equal(applies(filename), true, filename);
  for (const filename of [
    "apps/web/components/example.tsx",
    "apps/web/e2e/tests/auth/org-secrets.spec.ts",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/launcher/launcher.go",
    "apps/backend/internal/task/service/service.go",
    "apps/pnpm-lock.yaml",
    "Makefile",
    "docs/specs/auth/README.md",
    "docs/ci-merge-queue.md",
  ]) assert.equal(applies(filename), false, filename);
});

test("SSO path applicability includes both sides of renames and fails closed on incomplete metadata", async (t) => {
  const outside = "docs/ci-merge-queue.md";
  const inside = "apps/backend/internal/auth/session.go";

  await t.test("renamed out of SSO scope", () => {
    assert.equal(isSsoApplicable([{ filename: outside, previous_filename: inside, status: "renamed" }]), true);
  });

  await t.test("renamed into SSO scope", () => {
    assert.equal(isSsoApplicable([{ filename: inside, previous_filename: outside, status: "renamed" }]), true);
  });

  await t.test("rename without its previous path is unknown", () => {
    assert.equal(isSsoApplicable([{ filename: outside, status: "renamed" }]), true);
  });
});
