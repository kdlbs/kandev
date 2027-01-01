const FULL_CI_LABEL = "run-full-ci";
const SSO_PATHS = Object.freeze([
  ".github/scripts/sso-test-results.py",
  ".github/scripts/sso_test_results_test.py",
  ".github/scripts/sso_editor_clock_overlay.py",
  ".github/scripts/sso_editor_clock_overlay_test.py",
  ".github/workflows/sso-account-lifecycle-validation.yml",
  "apps/backend/cmd/plugin-fixture/auth_v2*",
  "apps/backend/internal/auth/**",
  "apps/backend/internal/authz/**",
  "apps/backend/internal/backendapp/auth*",
  "apps/backend/internal/backendapp/boot_state*",
  "apps/backend/internal/backendapp/orgs.go",
  "apps/backend/internal/backendapp/sso_*",
  "apps/backend/internal/backendapp/testdata/team-sso/**",
  "apps/backend/internal/gateway/websocket/access*",
  "apps/backend/internal/gateway/websocket/sso_*",
  "apps/backend/internal/launcher/maintenance_auth*",
  "apps/backend/internal/launcher/maintenance_sso*",
  "apps/backend/internal/org/**",
  "apps/backend/internal/orgunit/**",
  "apps/backend/internal/plugins/auth_login*",
  "apps/backend/internal/plugins/sso*",
  "apps/web/app/auth/**",
  "apps/web/components/settings/account/sso-account-card.tsx",
  "apps/web/components/settings/sso/**",
  "apps/web/e2e/fixtures/team-sso.ts",
  "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
  "apps/web/e2e/tests/auth/team-sso.spec.ts",
  "apps/web/hooks/domains/auth/**",
  "apps/web/lib/api/domains/auth-api*",
  "apps/web/lib/auth/**",
]);

const FULL_ADMISSION_JOB = "Full CI Request Admitted";
const CANDIDATE_REVISION_STEP_PREFIX = "Verify tested revision ";
const TRANSIENT_RETRY_DELAYS_MS = Object.freeze([1000, 3000, 8000]);
const TRANSIENT_NETWORK_CODES = new Set([
  "ECONNREFUSED",
  "ECONNRESET",
  "EAI_AGAIN",
  "ENOTFOUND",
  "EPIPE",
  "ETIMEDOUT",
  "UND_ERR_CONNECT_TIMEOUT",
  "UND_ERR_HEADERS_TIMEOUT",
  "UND_ERR_SOCKET",
]);

function result(admit, reason, runSso = false) {
  return { admit, reason, runSso };
}

function isTransientGitHubError(error) {
  const status = error?.status ?? error?.response?.status;
  if (Number.isInteger(status)) return status === 429 || status >= 500;
  return typeof error?.code === "string" && TRANSIENT_NETWORK_CODES.has(error.code);
}

async function withTransientRetry(operation, options = {}) {
  const delays = Array.isArray(options.delays) ? options.delays : TRANSIENT_RETRY_DELAYS_MS;
  const sleep =
    typeof options.sleep === "function"
      ? options.sleep
      : (delayMs) => new Promise((resolve) => setTimeout(resolve, delayMs));
  for (let attempt = 0; ; attempt += 1) {
    try {
      return await operation();
    } catch (error) {
      if (!isTransientGitHubError(error) || attempt >= delays.length) throw error;
      await sleep(delays[attempt]);
    }
  }
}

function matchesPath(path, pattern) {
  if (pattern.endsWith("/**")) {
    return path.startsWith(pattern.slice(0, -2));
  }
  if (pattern.endsWith("*")) {
    const prefix = pattern.slice(0, -1);
    return path.startsWith(prefix) && !path.slice(prefix.length).includes("/");
  }
  return path === pattern;
}

function isSsoApplicable(files) {
  return evaluateSsoImpact(files, Array.isArray(files) ? files.length : null).runSso;
}

function evaluateSsoImpact(files, expectedCount) {
  if (!Array.isArray(files) || !Number.isInteger(expectedCount) || files.length !== expectedCount) {
    return { known: false, runSso: true };
  }
  const paths = [];
  for (const file of files) {
    if (
      typeof file?.filename !== "string" ||
      typeof file.status !== "string" ||
      !["added", "removed", "modified", "renamed", "copied", "changed"].includes(file.status)
    ) {
      return { known: false, runSso: true };
    }
    paths.push(file.filename);
    if (file.status === "renamed") {
      if (typeof file.previous_filename !== "string") return { known: false, runSso: true };
      paths.push(file.previous_filename);
    }
  }
  return {
    known: true,
    runSso: paths.some((path) => SSO_PATHS.some((pattern) => matchesPath(path, pattern))),
  };
}

function currentPullRequestState(pull, { pullNumber, eventHeadSha, eventHeadRepositoryId, eventBaseSha }) {
  if (!pull || pull.number !== pullNumber) return result(false, "wrong-pr");
  if (pull.state !== "open") return result(false, "closed-pr");
  if (pull.base?.ref !== "main") return result(false, "wrong-base");
  if (!/^[0-9a-f]{40}$/.test(eventBaseSha) || pull.base?.sha !== eventBaseSha) {
    return result(false, "stale-base");
  }
  if (!/^[0-9a-f]{40}$/.test(eventHeadSha) || pull.head?.sha !== eventHeadSha) {
    return result(false, "stale-head");
  }
  if (!Number.isInteger(eventHeadRepositoryId) || !Number.isInteger(pull.head?.repo?.id)) {
    return result(false, "unavailable-head");
  }
  if (pull.head.repo.id !== eventHeadRepositoryId) return result(false, "stale-head-repository");
  if (!Array.isArray(pull.labels)) return result(false, "unavailable-labels");
  if (!pull.labels.some((label) => label?.name === FULL_CI_LABEL)) {
    return result(false, "label-removed");
  }
  return result(true, "current");
}

async function listWorkflowRuns(github, owner, repo, workflowId, eventHeadSha) {
  const runs = [];
  let totalCount = null;
  for (let page = 1; page <= 10; page += 1) {
    const response = await github.rest.actions.listWorkflowRuns({
      owner,
      repo,
      workflow_id: workflowId,
      event: "pull_request",
      head_sha: eventHeadSha,
      per_page: 100,
      page,
    });
    const values = response?.data?.workflow_runs;
    if (!Array.isArray(values)) throw new Error("workflow run history is invalid");
    if (totalCount === null) totalCount = response.data.total_count;
    if (!Number.isInteger(totalCount) || totalCount < 0) {
      throw new Error("workflow run history count is invalid");
    }
    runs.push(...values);
    if (runs.length >= totalCount) return runs;
    if (values.length === 0) break;
  }
  throw new Error("workflow run history is incomplete");
}

async function listWorkflowJobs(github, owner, repo, runId, attempt) {
  const jobs = [];
  let totalCount = null;
  for (let page = 1; page <= 10; page += 1) {
    const response = await github.rest.actions.listJobsForWorkflowRunAttempt({
      owner,
      repo,
      run_id: runId,
      attempt_number: attempt,
      per_page: 100,
      page,
    });
    const values = response?.data?.jobs;
    if (!Array.isArray(values)) throw new Error("workflow job history is invalid");
    if (totalCount === null) totalCount = response.data.total_count;
    if (!Number.isInteger(totalCount) || totalCount < 0) {
      throw new Error("workflow job history count is invalid");
    }
    jobs.push(...values);
    if (jobs.length >= totalCount) return jobs;
    if (values.length === 0) break;
  }
  throw new Error("workflow job history is incomplete");
}

function associationMatchesCandidate(association, pull) {
  if (!association || association.number !== pull.number) return false;
  const sourceRepoId = pull.head.repo.id;
  const targetRepoId = pull.base.repo?.id;
  return association.head?.repo?.id === sourceRepoId
    && association.head?.ref === pull.head.ref
    && association.base?.repo?.id === targetRepoId
    && association.base?.ref === pull.base.ref
    && association.base?.sha === pull.base.sha;
}

async function listAssociatedPullRequests(github, owner, repo, headSha) {
  const pulls = [];
  for (let page = 1; page <= 10; page += 1) {
    const response = await github.rest.repos.listPullRequestsAssociatedWithCommit({
      owner,
      repo,
      commit_sha: headSha,
      per_page: 100,
      page,
    });
    const values = response?.data;
    if (!Array.isArray(values)) throw new Error("commit pull request association is invalid");
    pulls.push(...values);
    if (values.length < 100) return pulls;
  }
  throw new Error("commit pull request association is incomplete");
}

async function belongsToCandidate(github, owner, repo, run, pull, eventHeadSha) {
  if (run.event !== "pull_request" || run.head_sha !== eventHeadSha) return false;
  if (run.head_repository?.id !== pull.head.repo.id) return false;
  if (run.head_branch !== pull.head.ref) return false;
  const associations = run.pull_requests;
  if (Array.isArray(associations) && associations.length > 0) {
    if (associations.length !== 1) return "ambiguous";
    return associationMatchesCandidate(associations[0], pull);
  }
  const associatedPulls = await listAssociatedPullRequests(github, owner, repo, eventHeadSha);
  if (associatedPulls.length > 1) return "ambiguous";
  return associatedPulls.length === 1 && associationMatchesCandidate(associatedPulls[0], pull);
}

function namedJob(jobs, name) {
  const matches = jobs.filter((job) => job?.name === name);
  if (matches.length > 1) throw new Error(`run contains duplicate admission job ${name}`);
  return matches[0];
}

async function latestAdmissionJob(github, owner, repo, run) {
  const count = run.run_attempt;
  if (!Number.isInteger(count) || count < 1 || count > 20) {
    throw new Error("workflow run attempt history is invalid or exceeds the supported limit");
  }
  for (let attempt = count; attempt >= 1; attempt -= 1) {
    const jobs = await listWorkflowJobs(github, owner, repo, run.id, attempt);
    const marker = namedJob(jobs, FULL_ADMISSION_JOB);
    if (marker) return marker;
  }
  return undefined;
}

function candidateRevision(job) {
  const steps = Array.isArray(job?.steps) ? job.steps : [];
  const matches = steps.filter((step) =>
    typeof step?.name === "string" && step.name.startsWith(CANDIDATE_REVISION_STEP_PREFIX),
  );
  if (matches.length !== 1) return null;
  const sha = matches[0].name.slice(CANDIDATE_REVISION_STEP_PREFIX.length);
  return /^[0-9a-f]{40}$/.test(sha) ? sha : null;
}

async function previousAdmission(github, owner, repo, workflowId, pull, eventHeadSha, testedSha, currentRunId) {
  const runs = await listWorkflowRuns(github, owner, repo, workflowId, eventHeadSha);
  const candidates = [];
  for (const run of runs) {
    if (run.id === currentRunId) continue;
    const belongs = await belongsToCandidate(github, owner, repo, run, pull, eventHeadSha);
    if (belongs === "ambiguous") return result(false, "ambiguous-run-association");
    if (belongs) candidates.push(run);
  }
  candidates.sort((left, right) => Date.parse(right.created_at) - Date.parse(left.created_at));

  for (const run of candidates) {
    const admitted = await latestAdmissionJob(github, owner, repo, run);
    if (!admitted || admitted.conclusion === "skipped") continue;
    const recordedSha = candidateRevision(admitted);
    if (recordedSha && recordedSha !== testedSha) continue;
    if (!recordedSha && run.status === "completed") continue;
    if (run.status !== "completed") return result(false, "duplicate-active");
    if (admitted.status !== "completed") return result(false, "duplicate-active");
    if (recordedSha !== testedSha) continue;
    if (run.conclusion === "cancelled") {
      return result(true, "replacement-after-cancellation");
    }
    if (run.conclusion === "success") return result(false, "duplicate-completed");
    return result(false, "targeted-recovery-required");
  }
  return result(true, "admitted");
}

async function listPullRequestFiles(github, owner, repo, pullNumber) {
  const files = [];
  for (let page = 1; page <= 30; page += 1) {
    const response = await github.rest.pulls.listFiles({
      owner,
      repo,
      pull_number: pullNumber,
      per_page: 100,
      page,
    });
    if (!Array.isArray(response?.data)) throw new Error("pull request file list is invalid");
    files.push(...response.data);
    if (response.data.length < 100) return files;
  }
  return null;
}

async function decideFullCiAdmission(input) {
  return withTransientRetry(() => decideFullCiAdmissionOnce(input), {
    delays: input?.retryDelaysMs ?? TRANSIENT_RETRY_DELAYS_MS,
    sleep: input?.sleep,
  });
}

async function decideFullCiAdmissionOnce({
  github,
  owner,
  repo,
  pullNumber,
  eventAction,
  eventLabel,
  eventHeadSha,
  eventHeadRepositoryId,
  eventBaseSha,
  currentRunId,
  workflowId = "full-ci.yml",
}) {
  const requested = eventAction === "labeled" && eventLabel === FULL_CI_LABEL;
  if (!requested && !["synchronize", "reopened"].includes(eventAction)) {
    return result(false, "unrelated-label");
  }

  const pullResponse = await github.rest.pulls.get({
    owner,
    repo,
    pull_number: pullNumber,
  });
  const currentPull = currentPullRequestState(pullResponse?.data, {
    pullNumber,
    eventHeadSha,
    eventHeadRepositoryId,
    eventBaseSha,
  });
  if (!currentPull.admit) return currentPull;
  const testedSha = pullResponse.data.merge_commit_sha;
  if (!/^[0-9a-f]{40}$/.test(testedSha ?? "")) return result(false, "unavailable-merge-revision");

  const prior = await previousAdmission(
    github,
    owner,
    repo,
    workflowId,
    pullResponse.data,
    eventHeadSha,
    testedSha,
    currentRunId,
  );
  if (!prior.admit) return prior;

  let runSso = true;
  let reason = prior.reason;
  try {
    const files = await listPullRequestFiles(github, owner, repo, pullNumber);
    if (files !== null) {
      const impact = evaluateSsoImpact(files, pullResponse.data.changed_files);
      runSso = impact.runSso;
      if (!impact.known) reason = "admitted-with-unknown-sso-impact";
    } else {
      reason = "admitted-with-unknown-sso-impact";
    }
  } catch {
    reason = "admitted-with-unknown-sso-impact";
  }

  const latestResponse = await github.rest.pulls.get({
    owner,
    repo,
    pull_number: pullNumber,
  });
  const latestPull = currentPullRequestState(latestResponse?.data, {
    pullNumber,
    eventHeadSha,
    eventHeadRepositoryId,
    eventBaseSha,
  });
  if (!latestPull.admit) return latestPull;
  if (latestResponse.data.merge_commit_sha !== testedSha) return result(false, "stale-base");
  return result(true, reason, runSso);
}

module.exports = {
  FULL_CI_LABEL,
  FULL_ADMISSION_JOB,
  CANDIDATE_REVISION_STEP_PREFIX,
  candidateRevision,
  SSO_PATHS,
  decideFullCiAdmission,
  isSsoApplicable,
};
