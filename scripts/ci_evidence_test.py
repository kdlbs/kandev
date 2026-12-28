import hashlib
import importlib.util
import io
import json
import re
import unittest
from pathlib import Path
from unittest.mock import patch
from zipfile import ZipFile

import yaml


MODULE_PATH = Path(__file__).with_name("ci_evidence.py")
SPEC = importlib.util.spec_from_file_location("ci_evidence", MODULE_PATH)
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)

HEAD = "a" * 40
HEAD_B = "d" * 40
MERGE = "b" * 40
MERGE_B = "e" * 40
BASE = "c" * 40
REPO = "kdlbs/kandev"
PR = 42
SOURCE_REPO_ID = 700
BASE_REPO_ID = 701
RUN_ID = 88


def pull(merge=MERGE, base=BASE, head=HEAD, number=PR):
    return {
        "number": number,
        "state": "open",
        "created_at": "2026-01-01T00:00:00Z",
        "base": {"ref": "main", "sha": base, "repo": {"id": BASE_REPO_ID, "full_name": REPO}},
        "head": {"ref": "feature", "sha": head, "repo": {"id": SOURCE_REPO_ID, "name": "kandev", "full_name": "contributor/kandev"}},
        "merge_commit_sha": merge,
    }


def association(current=None, association_head=None, number=None):
    value = current or pull()
    return {
        "number": number if number is not None else value["number"],
        "head": {
            "ref": "feature",
            "sha": association_head or value["head"]["sha"],
            "repo": {"id": SOURCE_REPO_ID, "name": "kandev", "url": "https://api.github.com/repos/contributor/kandev"},
        },
        "base": {"ref": "main", "sha": value["base"]["sha"], "repo": {"id": BASE_REPO_ID, "full_name": REPO}},
    }


def run(pulls=None, head=HEAD, merge=MERGE, run_attempt=2, status="completed", conclusion="success"):
    return {
        "id": RUN_ID,
        "event": "pull_request",
        "head_sha": head,
        "path": ".github/workflows/full-ci.yml",
        "head_branch": "feature",
        "head_repository": {"id": SOURCE_REPO_ID, "name": "kandev", "full_name": "contributor/kandev"},
        "pull_requests": [association()] if pulls is None else pulls,
        "run_attempt": run_attempt,
        "status": status,
        "conclusion": conclusion,
        "run_started_at": "2026-01-01T00:01:00Z",
        "merge_sha_for_fixture": merge,
    }


def job(job_id, name, conclusion="success", head_sha=HEAD, tested_sha=MERGE, started="2026-01-01T00:00:05Z", completed="2026-01-01T00:00:20Z"):
    steps = [
        {"name": f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{tested_sha}", "status": "completed", "conclusion": "success"},
        {"name": "Run tests", "status": "completed", "conclusion": "success"},
    ]
    if name == "Full CI Request Admitted":
        steps.insert(1, {
            "name": f"Verify workflow definition revision {tested_sha}",
            "status": "completed",
            "conclusion": "success",
        })
    return {
        "id": job_id,
        "name": name,
        "head_sha": head_sha,
        "status": "completed",
        "conclusion": conclusion,
        "started_at": started,
        "completed_at": completed,
        "steps": steps,
    }


def skipped_job(job_id, name):
    return {
        "id": job_id,
        "name": name,
        "head_sha": HEAD,
        "status": "completed",
        "conclusion": "skipped",
        "started_at": "2026-01-01T00:00:05Z",
        "completed_at": "2026-01-01T00:00:20Z",
        "steps": [],
    }


def report_blob(package="github.com/kandev/kandev/internal/example"):
    output = io.BytesIO()
    rows = [
        {"Package": package, "Test": "TestExample", "Action": "pass"},
        {"Package": package, "Test": "TestExample/postgres", "Action": "pass"},
    ]
    with ZipFile(output, "w") as archive:
        archive.writestr("test-results.json", "".join(json.dumps(row) + "\n" for row in rows))
    return output.getvalue()


def artifact(blob, artifact_id=501, name="backend-test-results-1", created="2026-01-01T00:00:10Z", head=HEAD):
    return {
        "id": artifact_id,
        "name": name,
        "expired": False,
        "size_in_bytes": len(blob),
        "created_at": created,
        "digest": "sha256:" + hashlib.sha256(blob).hexdigest(),
        "workflow_run": {
            "id": RUN_ID,
            "repository_id": BASE_REPO_ID,
            "head_repository_id": SOURCE_REPO_ID,
            "head_sha": head,
        },
    }


class CiEvidenceTests(unittest.TestCase):
    def obligation(self, job_name="Backend Tests (1/4)", go=None, order="04-admission"):
        spec = {
            "workflow": "backend-tests.yml",
            "job": job_name,
            "step": "Run tests",
            "approval": {"scope": "delivery", "approved_by": "planner", "rationale": "Broad suite"},
        }
        if go is not None:
            spec["go"] = go
        return {"order": order, "scenario": job_name, "ci": spec}

    def collect_with(self, workflow_run=None, attempts=None, artifacts=None, blobs=None, closing_pull=None, associated=None, obligations=None):
        query = []
        selected_run = workflow_run or run()
        selected_attempts = attempts or {
            1: [job(101, "Backend full suite / Backend Tests (1/4)"), job(103, "Full CI Request Admitted")],
            2: [job(201, "Backend full suite / Backend Tests (1/4)")],
        }
        artifact_values = list(artifacts or [])
        blob_values = blobs or {}
        associated_values = associated or [association()]

        def fake_api(endpoint, binary=False, paginate=False):
            query.append((endpoint, binary, paginate))
            if endpoint == f"pulls/{PR}":
                if closing_pull is not None and len([entry for entry in query if entry[0] == endpoint]) > 1:
                    return closing_pull
                return pull()
            if endpoint.startswith("actions/workflows/full-ci.yml/runs?"):
                return [{"total_count": 1, "workflow_runs": [selected_run]}]
            if endpoint.startswith("actions/workflows/backend-tests.yml/runs?"):
                return [{"total_count": 0, "workflow_runs": []}]
            if endpoint.startswith(f"actions/runs/{RUN_ID}/attempts/") and endpoint.endswith("/jobs?per_page=100"):
                attempt_number = int(endpoint.split("/attempts/")[1].split("/")[0])
                found = selected_attempts.get(attempt_number, [])
                return [{"total_count": len(found), "jobs": found}]
            if endpoint == f"actions/runs/{RUN_ID}/artifacts?per_page=100":
                return [{"total_count": len(artifact_values), "artifacts": artifact_values}]
            if endpoint.startswith("actions/artifacts/") and endpoint.endswith("/zip"):
                artifact_id = int(endpoint.split("/")[2])
                return blob_values[artifact_id]
            if endpoint.startswith(f"commits/{HEAD}/pulls?"):
                return [associated_values]
            raise AssertionError(f"unexpected API request: {endpoint}")

        with patch.object(MODULE, "api", side_effect=fake_api), patch.object(MODULE, "clean_head", return_value=HEAD):
            result = MODULE.collect(PR, obligations or [self.obligation()])
        return result, query

    def test_selects_parent_nested_job_and_records_source_head_merge_sha(self):
        result, query = self.collect_with()

        parent_query = next(endpoint for endpoint, _, _ in query if endpoint.startswith("actions/workflows/full-ci.yml/runs?"))
        self.assertIn(f"head_sha={HEAD}", parent_query)
        self.assertEqual(result[0]["head"], HEAD)
        self.assertEqual(result[0]["tested_sha"], MERGE)
        self.assertEqual(result[0]["attempt"], 2)
        self.assertEqual(result[0]["parent_workflow"], "full-ci.yml")
        self.assertEqual(result[0]["parent_job"], "Backend full suite / Backend Tests (1/4)")

    # @covers AC-CI-QUICK-REUSE-001.3
    def test_reused_backend_exact_step_records_the_direct_quick_producer(self):
        obligation = self.obligation("Backend Static Checks", order="02-suite-verdicts")
        obligation["ci"]["step"] = "Run golangci-lint"
        parent = run(run_attempt=2)
        attempts = [(1, []), (2, [])]
        producer_run = dict(run(run_attempt=1), id=91, path=".github/workflows/backend-tests.yml")
        producer_job = job(911, "Backend Static Checks")
        locator = {
            "version": 1,
            "kind": "backend",
            "workflow": "backend-tests.yml",
            "run_id": 91,
            "job_id": 911,
            "attempt": 1,
            "input_key": "sha256:" + "f" * 64,
        }
        with (
            patch.object(MODULE, "api", return_value=pull()),
            patch.object(MODULE, "clean_head", return_value=HEAD),
            patch.object(MODULE, "admitted_parent", return_value=(parent, attempts)),
            patch.object(MODULE, "verified_reuse_locator", return_value=locator),
            patch.object(
                MODULE, "selected_reused_producer", return_value=(producer_run, 1, producer_job)
            ) as select_producer,
            patch.object(MODULE.GATE, "quick_reuse_locator", return_value=locator),
        ):
            result = MODULE.collect(PR, [obligation])

        self.assertEqual(result[0]["workflow"], "backend-tests.yml")
        self.assertEqual(result[0]["run"], 91)
        self.assertEqual(result[0]["attempt"], 1)
        self.assertEqual(result[0]["job"], 911)
        self.assertEqual(result[0]["step"], "Run golangci-lint")
        self.assertEqual(result[0]["parent_run"], RUN_ID)
        self.assertEqual(result[0]["parent_attempt"], 2)
        self.assertEqual(result[0]["reuse_input_key"], locator["input_key"])
        select_producer.assert_called_once()

    # @covers AC-CI-QUICK-REUSE-001.3
    def test_wrapped_workflow_content_is_read_by_the_reuse_collector(self):
        locator = {
            "version": 1,
            "kind": "backend",
            "workflow": "backend-tests.yml",
            "run_id": 91,
            "job_id": 911,
            "attempt": 1,
            "input_key": "sha256:" + "f" * 64,
        }
        parent = run(run_attempt=1)
        verdict = job(880, MODULE.GATE.full_ci_leaf_verdict_name("backend"))
        verdict.update(run_id=RUN_ID, run_attempt=1)
        marker = (
            f"{MODULE.GATE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind=backend;mode=reused;"
            f"consumer_run={RUN_ID};consumer_attempt=1;decision_attempt=1;"
            f"admission_run={RUN_ID};admission_attempt=1;producer_run={locator['run_id']};"
            f"producer_job={locator['job_id']};producer_attempt=1;input={locator['input_key']}"
        )
        verdict["steps"].append({"name": marker, "status": "completed", "conclusion": "success"})
        changes = job(881, MODULE.GATE.full_ci_leaf_changes_job_name("backend"))
        changes.update(run_id=RUN_ID, run_attempt=1)
        leaf = MODULE.GATE.job_by_name(
            [{"name": MODULE.GATE.full_ci_leaf_job_name("backend"), "status": "completed", "conclusion": "skipped", "run_id": RUN_ID}],
            MODULE.GATE.full_ci_leaf_job_name("backend"),
        )
        admission = job(882, MODULE.GATE.FULL_CI_ADMISSION_JOB)
        admission.update(run_id=RUN_ID, run_attempt=1)
        jobs = [admission, changes, leaf, verdict]

        workflow_text = {
            ".github/workflows/full-ci.yml": (
                "jobs:\n  backend:\n    with:\n      "
                + MODULE.GATE.FULL_CI_LEAF_WORKFLOWS["backend"]["call_input"]
                + "\n"
            ),
            ".github/workflows/backend-tests.yml": (
                "jobs:\n  static_checks:\n    if: "
                + MODULE.GATE.FULL_CI_LEAF_WORKFLOWS["backend"]["reuse_condition"]
                + "\n    steps:\n      - name: "
                + MODULE.GATE.FULL_CI_LEAF_EVIDENCE_PREFIX
                + "kind=backend;mode=reused;...\n"
            ),
        }
        gate_api = MODULE.GATE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requested = []

        def contents_response(method, path, params=None):
            self.assertEqual(method, "GET")
            self.assertEqual(params, {"ref": MERGE})
            filename = path.rsplit("/", 1)[-1]
            content = workflow_text[f".github/workflows/{filename}"].encode()
            blob_sha = hashlib.sha1(f"blob {len(content)}\0".encode() + content, usedforsecurity=False).hexdigest()
            encoded = MODULE.GATE.base64.b64encode(content).decode()
            requested.append(filename)
            return {
                "type": "file",
                "path": f".github/workflows/{filename}",
                "sha": blob_sha,
                "size": len(content),
                "encoding": "base64",
                "content": encoded[:9] + "\n" + encoded[9:],
            }

        gate_api.request = contents_response
        with patch.object(MODULE.GATE, "quick_reuse_locator", return_value=locator):
            result = MODULE.verified_reuse_locator(gate_api, pull(), MERGE, parent, [(1, jobs)], "backend")

        self.assertEqual(result, locator)
        self.assertCountEqual(requested, ["full-ci.yml", "backend-tests.yml", "backend-tests.yml"])

    # @covers AC-CI-QUICK-REUSE-001.3
    def test_reused_static_step_stays_blocked_when_shared_readback_rejects_proof(self):
        obligation = self.obligation("Run Frontend Lint and Build", order="02-suite-verdicts")
        obligation["ci"]["workflow"] = "frontend-tests.yml"
        parent = run(run_attempt=2)
        with (
            patch.object(MODULE, "api", return_value=pull()),
            patch.object(MODULE, "clean_head", return_value=HEAD),
            patch.object(MODULE, "admitted_parent", return_value=(parent, [(1, []), (2, [])])),
            patch.object(
                MODULE, "verified_reuse_locator", side_effect=ValueError("newer frontend quick run failed")
            ),
            self.assertRaisesRegex(ValueError, "newer frontend quick run failed"),
        ):
            MODULE.collect(PR, [obligation])

    # @covers AC-CI-QUICK-REUSE-001.3
    def test_reuse_readback_rejects_a_failed_child_verdict(self):
        parent = run(run_attempt=1)
        verdict = job(880, MODULE.GATE.full_ci_leaf_verdict_name("backend"), conclusion="failure")
        verdict.update(run_id=RUN_ID, run_attempt=1)
        locator = {
            "version": 1,
            "kind": "backend",
            "workflow": "backend-tests.yml",
            "run_id": 91,
            "job_id": 911,
            "attempt": 1,
            "input_key": "sha256:" + "f" * 64,
        }
        marker = (
            f"{MODULE.GATE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind=backend;mode=reused;"
            f"consumer_run={RUN_ID};consumer_attempt=1;decision_attempt=1;"
            f"admission_run={RUN_ID};admission_attempt=1;producer_run={locator['run_id']};"
            f"producer_job={locator['job_id']};producer_attempt=1;input={locator['input_key']}"
        )
        verdict["steps"].append({"name": marker, "status": "completed", "conclusion": "success"})

        with (
            patch.object(MODULE.GATE, "verify_full_ci_leaf_evidence", return_value=None),
            patch.object(MODULE.GATE, "quick_reuse_locator", return_value=locator),
            self.assertRaisesRegex(ValueError, "concluded failure"),
        ):
            MODULE.verified_reuse_locator(
                object(), pull(), MERGE, parent, [(1, [verdict])], "backend"
            )

    def test_standalone_obligations_ignore_held_or_failed_full_ci(self):
        obligation = self.obligation("Harness files pass lint")
        obligation["ci"]["workflow"] = "lint-harness-files.yml"
        direct = run(run_attempt=1)
        harness_job = job(301, obligation["ci"]["job"])
        for parent_status, parent_conclusion in (
            ("action_required", None), ("completed", "failure")
        ):
            parent = run(run_attempt=1, status=parent_status, conclusion=parent_conclusion)
            parent["id"] = 89
            admission = job(890, "Admit Full CI Request", conclusion="failure")
            skipped = skipped_job(891, "Full CI Request Admitted")
            runs = {"full-ci.yml": [parent], "lint-harness-files.yml": [direct]}
            attempts = {89: [(1, [admission, skipped])], RUN_ID: [(1, [harness_job])]}
            with (
                self.subTest(status=parent_status),
                patch.object(MODULE, "api", return_value=pull()),
                patch.object(MODULE, "clean_head", return_value=HEAD),
                patch.object(MODULE, "workflow_runs", side_effect=lambda name, *_: runs[name]) as lookup,
                patch.object(MODULE, "run_attempts", side_effect=lambda item: attempts[item["id"]]),
            ):
                result = MODULE.collect(PR, [obligation])
                self.assertEqual(result[0]["job"], harness_job["id"])
                self.assertEqual([call.args[0] for call in lookup.call_args_list], ["lint-harness-files.yml"])
                with self.assertRaisesRegex(ValueError, "admission|maintainer approval"):
                    MODULE.collect(PR, [obligation, self.obligation()])

    def test_collector_rejects_failed_and_cancelled_aggregate_runs(self):
        for conclusion in ("failure", "cancelled"):
            with self.subTest(conclusion=conclusion):
                with self.assertRaisesRegex(ValueError, "aggregate run did not succeed"):
                    self.collect_with(workflow_run=run(conclusion=conclusion))

    def test_newer_cancelled_admission_marker_cannot_fall_back_to_older_success(self):
        newer = run(run_attempt=1, conclusion="cancelled")
        newer["id"] = 89
        older = run(run_attempt=1)
        older["id"] = 87
        cancelled_marker = job(890, "Full CI Request Admitted", conclusion="cancelled")
        cancelled_marker["steps"] = []

        with (
            patch.object(MODULE, "workflow_runs", return_value=[newer, older]),
            patch.object(
                MODULE,
                "run_attempts",
                side_effect=[
                    [(1, [cancelled_marker])],
                    [(1, [job(871, "Backend full suite / Backend Tests (1/4)"), job(873, "Full CI Request Admitted")])],
                ],
            ),
        ):
            with self.assertRaisesRegex(ValueError, "admission"):
                MODULE.admitted_parent(
                    pull(),
                    pull()["head"],
                    pull()["head"]["repo"],
                    MERGE,
                )

    def test_newer_admission_without_workflow_definition_proof_cannot_pass(self):
        newer = run(run_attempt=1)
        newer["id"] = 89
        older = run(run_attempt=1)
        older["id"] = 87
        marker = job(890, "Full CI Request Admitted")
        marker["steps"] = [
            step for step in marker["steps"]
            if not step["name"].startswith("Verify workflow definition revision ")
        ]

        with (
            patch.object(MODULE, "workflow_runs", return_value=[newer, older]),
            patch.object(
                MODULE,
                "run_attempts",
                side_effect=[
                    [(1, [marker])],
                    [(1, [job(871, "Backend full suite / Backend Tests (1/4)"), job(873, "Full CI Request Admitted")])],
                ],
            ),
        ):
            with self.assertRaisesRegex(ValueError, "workflow definition"):
                MODULE.admitted_parent(
                    pull(),
                    pull()["head"],
                    pull()["head"]["repo"],
                    MERGE,
                )

    def test_explicit_non_admission_allows_older_successful_candidate_evidence(self):
        newer = run(run_attempt=1)
        newer["id"] = 89
        older = run(run_attempt=1)
        older["id"] = 87
        skipped_marker = job(890, "Full CI Request Admitted", conclusion="skipped")
        successful_noop = job(891, "Admit Full CI Request")
        older_marker = job(870, "Full CI Request Admitted")

        with (
            patch.object(MODULE, "workflow_runs", return_value=[newer, older]),
            patch.object(
                MODULE,
                "run_attempts",
                side_effect=[
                    [(1, [successful_noop, skipped_marker])],
                    [(1, [older_marker])],
                ],
            ),
        ):
            selected, _ = MODULE.admitted_parent(
                pull(),
                pull()["head"],
                pull()["head"]["repo"],
                MERGE,
            )

        self.assertEqual(selected["id"], 87)

    def test_native_unrelated_label_skips_before_and_after_admission_preserve_valid_evidence(self):
        def skipped_parent_jobs():
            return [
                skipped_job(890, "Admit Full CI Request"),
                skipped_job(891, "Full CI Request Admitted"),
                *[
                    skipped_job(892 + index, name)
                    for index, name in enumerate(
                        ("Backend full suite", "Frontend full suite", "E2E full suite", "SSO full suite")
                    )
                ],
            ]

        valid_jobs = [(1, [job(871, "Full CI Request Admitted")])]
        noop_jobs = [(1, skipped_parent_jobs())]
        newer_admission = run(run_attempt=1)
        newer_admission["id"] = 89
        older_admission = run(run_attempt=1)
        older_admission["id"] = 87

        for aggregate_conclusion in ("success", "skipped"):
            older_noop = run(run_attempt=1, conclusion=aggregate_conclusion)
            older_noop["id"] = 87
            newer_noop = run(run_attempt=1, conclusion=aggregate_conclusion)
            newer_noop["id"] = 89
            cases = (
                ([newer_admission, older_noop], [valid_jobs], 89),
                ([newer_noop, older_admission], [noop_jobs, valid_jobs], 87),
            )
            for runs, attempts, expected_id in cases:
                with self.subTest(
                    aggregate_conclusion=aggregate_conclusion,
                    newest_is_noop=runs[0] is newer_noop,
                ):
                    with (
                        patch.object(MODULE, "workflow_runs", return_value=runs),
                        patch.object(MODULE, "run_attempts", side_effect=attempts),
                    ):
                        selected, _ = MODULE.admitted_parent(
                            pull(),
                            pull()["head"],
                            pull()["head"]["repo"],
                            MERGE,
                        )

                    self.assertEqual(selected["id"], expected_id)

    def test_cancelled_all_skipped_noop_does_not_fall_back_to_older_success(self):
        cancelled_noop = run(run_attempt=1, conclusion="cancelled")
        cancelled_noop["id"] = 89
        older_admission = run(run_attempt=1)
        older_admission["id"] = 87
        skipped_jobs = [
            skipped_job(890, "Admit Full CI Request"),
            skipped_job(891, "Full CI Request Admitted"),
            *[
                skipped_job(892 + index, name)
                for index, name in enumerate(
                    ("Backend full suite", "Frontend full suite", "E2E full suite", "SSO full suite")
                )
            ],
        ]
        older_marker = job(870, "Full CI Request Admitted")

        with (
            patch.object(MODULE, "workflow_runs", return_value=[cancelled_noop, older_admission]),
            patch.object(
                MODULE,
                "run_attempts",
                side_effect=[
                    [(1, skipped_jobs)],
                    [(1, [older_marker])],
                ],
            ),
        ):
            with self.assertRaisesRegex(ValueError, "all-skipped no-op run concluded cancelled"):
                MODULE.admitted_parent(
                    pull(),
                    pull()["head"],
                    pull()["head"]["repo"],
                    MERGE,
                )

    def test_failed_newest_admission_cannot_fall_back_to_older_success(self):
        for conclusion in ("failure", "cancelled"):
            with self.subTest(conclusion=conclusion):
                newer = run(run_attempt=1, conclusion=conclusion)
                newer["id"] = 89
                older = run(run_attempt=1)
                older["id"] = 87
                failed_admission = job(891, "Admit Full CI Request", conclusion=conclusion)
                skipped_marker = job(890, "Full CI Request Admitted", conclusion="skipped")
                older_marker = job(870, "Full CI Request Admitted")

                with (
                    patch.object(MODULE, "workflow_runs", return_value=[newer, older]),
                    patch.object(
                        MODULE,
                        "run_attempts",
                        side_effect=[
                            [(1, [failed_admission, skipped_marker])],
                            [(1, [older_marker])],
                        ],
                    ),
                ):
                    with self.assertRaisesRegex(ValueError, "admission failed"):
                        MODULE.admitted_parent(
                            pull(),
                            pull()["head"],
                            pull()["head"]["repo"],
                            MERGE,
                        )

    def test_failed_non_admitted_parent_cannot_fall_back_to_older_success(self):
        newer = run(run_attempt=1, conclusion="failure")
        newer["id"] = 89
        older = run(run_attempt=1)
        older["id"] = 87
        successful_noop = job(891, "Admit Full CI Request")
        skipped_marker = job(890, "Full CI Request Admitted", conclusion="skipped")
        older_marker = job(870, "Full CI Request Admitted")

        with (
            patch.object(MODULE, "workflow_runs", return_value=[newer, older]),
            patch.object(
                MODULE,
                "run_attempts",
                side_effect=[
                    [(1, [successful_noop, skipped_marker])],
                    [(1, [older_marker])],
                ],
            ),
        ):
            with self.assertRaisesRegex(ValueError, "aggregate run did not succeed"):
                MODULE.admitted_parent(
                    pull(),
                    pull()["head"],
                    pull()["head"]["repo"],
                    MERGE,
                )

    def test_successful_retry_can_admit_after_failed_initial_attempt(self):
        current = run(run_attempt=2)
        initial_failure = job(890, "Admit Full CI Request", conclusion="failure")
        initial_skipped_marker = job(891, "Full CI Request Admitted", conclusion="skipped")
        successful_retry = job(892, "Admit Full CI Request")
        retry_marker = job(893, "Full CI Request Admitted")

        with (
            patch.object(MODULE, "workflow_runs", return_value=[current]),
            patch.object(
                MODULE,
                "run_attempts",
                return_value=[
                    (1, [initial_failure, initial_skipped_marker]),
                    (2, [successful_retry, retry_marker]),
                ],
            ),
        ):
            selected, attempts = MODULE.admitted_parent(
                pull(),
                pull()["head"],
                pull()["head"]["repo"],
                MERGE,
            )

        self.assertEqual(selected["id"], RUN_ID)
        self.assertEqual(len(attempts), 2)

    def test_wait_guidance_distinguishes_source_head_from_tested_merge_revision(self):
        guidance = (
            MODULE_PATH.parents[1] / ".agents/skills/pr-fixup/references/waiting.md"
        ).read_text(encoding="utf-8")

        self.assertIn("A run's `head_sha` identifies the\nimmutable PR source head", guidance)
        self.assertIn("successful `Verify tested revision <github.sha>` step", guidance)
        self.assertNotIn("head_sha identifies the tested merge revision", guidance)

    def test_full_ci_admission_records_its_workflow_definition_revision(self):
        workflow = yaml.safe_load(
            (MODULE_PATH.parents[1] / ".github/workflows/full-ci.yml").read_text(encoding="utf-8")
        )
        admitted_steps = workflow["jobs"]["admitted"]["steps"]
        matches = [
            step for step in admitted_steps
            if step.get("name", "").startswith("Verify workflow definition revision ")
        ]

        self.assertEqual(len(matches), 1)
        self.assertEqual(
            matches[0]["name"],
            "Verify workflow definition revision ${{ github.workflow_sha }}",
        )
        self.assertEqual(matches[0]["env"]["EXPECTED_WORKFLOW_REVISION"], "${{ github.sha }}")
        self.assertEqual(
            matches[0]["run"],
            'test "$GITHUB_WORKFLOW_SHA" = "$EXPECTED_WORKFLOW_REVISION"',
        )

    def test_preserves_successful_sibling_job_and_its_original_artifact_across_attempts(self):
        blob = report_blob()
        obligations = [
            self.obligation(
                go={"artifact": "backend-test-results-1", "report": "test-results.json", "package": "github.com/kandev/kandev/internal/example", "tests": ["TestExample", "TestExample/postgres"]},
            ),
            self.obligation("Backend Tests (2/4)", order="04-admission"),
        ]
        attempts = {
            1: [
                job(101, "Backend full suite / Backend Tests (1/4)"),
                job(102, "Backend full suite / Backend Tests (2/4)", "failure", started="2026-01-01T00:00:25Z", completed="2026-01-01T00:00:40Z"),
                job(103, "Full CI Request Admitted"),
            ],
            2: [
                job(202, "Backend full suite / Backend Tests (2/4)", started="2026-01-01T00:01:10Z", completed="2026-01-01T00:01:30Z"),
            ],
        }

        result, query = self.collect_with(
            workflow_run=run(conclusion="success"),
            attempts=attempts,
            artifacts=[artifact(blob)],
            blobs={501: blob},
            obligations=obligations,
        )

        self.assertEqual([item["attempt"] for item in result], [1, 2])
        self.assertEqual(result[0]["job"], 101)
        self.assertEqual(result[0]["artifact"], 501)
        self.assertEqual(result[1]["job"], 202)
        self.assertEqual(result[0]["sha256"], hashlib.sha256(blob).hexdigest())
        self.assertTrue(any("attempts/1/jobs" in endpoint for endpoint, _, _ in query))
        self.assertTrue(any("attempts/2/jobs" in endpoint for endpoint, _, _ in query))

    def test_rejects_artifact_bound_to_a_changed_candidate(self):
        blob = report_blob()
        obligation = self.obligation(
            go={"artifact": "backend-test-results-1", "report": "test-results.json", "package": "github.com/kandev/kandev/internal/example", "tests": ["TestExample", "TestExample/postgres"]},
        )

        with self.assertRaisesRegex(ValueError, "artifact.*current candidate"):
            self.collect_with(
                attempts={1: [job(101, "Backend full suite / Backend Tests (1/4)"), job(103, "Full CI Request Admitted")], 2: []},
                artifacts=[artifact(blob, head=HEAD_B)],
                blobs={501: blob},
                obligations=[obligation],
            )

    def test_rejects_job_tested_against_an_old_merge_revision(self):
        with self.assertRaisesRegex(ValueError, "merge revision"):
            self.collect_with(
                attempts={1: [job(101, "Backend full suite / Backend Tests (1/4)", tested_sha=MERGE_B), job(103, "Full CI Request Admitted")], 2: []},
            )

    def test_rest_job_head_is_source_sha_while_candidate_step_proves_merge_sha(self):
        result, _ = self.collect_with()

        self.assertEqual(result[0]["tested_sha"], MERGE)

    def test_rejects_parent_admission_for_same_head_on_older_base_merge(self):
        with self.assertRaisesRegex(ValueError, "no run attributable"):
            self.collect_with(
                workflow_run=run(merge=MERGE_B),
                attempts={
                    1: [
                        job(101, "Backend full suite / Backend Tests (1/4)", tested_sha=MERGE_B),
                        job(103, "Full CI Request Admitted", tested_sha=MERGE_B),
                    ],
                    2: [],
                },
            )

    def test_resolves_empty_fork_association_by_commit_without_full_name(self):
        result, query = self.collect_with(
            workflow_run=run(pulls=[]),
            attempts={1: [job(101, "Backend full suite / Backend Tests (1/4)"), job(103, "Full CI Request Admitted")], 2: []},
        )

        self.assertEqual(result[0]["head"], HEAD)
        self.assertTrue(any(f"commits/{HEAD}/pulls" in endpoint for endpoint, _, _ in query))

    def test_rejects_multiple_direct_associations_even_when_one_matches(self):
        other = association(current=pull(number=PR + 1), number=PR + 1)

        with self.assertRaisesRegex(ValueError, "no run attributable"):
            self.collect_with(workflow_run=run(pulls=[association(), other]))

    def test_empty_association_fallback_requires_one_total_commit_association(self):
        other = association(current=pull(number=PR + 1), number=PR + 1)

        with self.assertRaisesRegex(ValueError, "no run attributable"):
            self.collect_with(workflow_run=run(pulls=[]), associated=[association(), other])

    def test_rejects_direct_association_for_an_older_base_revision(self):
        old_base = association(current=pull(base="9" * 40))

        with self.assertRaisesRegex(ValueError, "no run attributable"):
            self.collect_with(workflow_run=run(pulls=[old_base]))

    def test_plan_ci_selectors_match_candidate_steps_in_actual_workflow_yaml(self):
        root = MODULE_PATH.parents[1]
        plan_paths = (
            root / "docs/plans/threads-new-task-sort/task-01-sort-new-tasks.md",
            root / "docs/plans/verification-delivery-recovery/task-01-handoffs.md",
        )
        selectors = []
        for plan_path in plan_paths:
            content = plan_path.read_text(encoding="utf-8")
            scenario_section = content.split("## Scenarios", 1)[1]
            match = re.search(r"```json\s*(.*?)\s*```", scenario_section, re.DOTALL)
            self.assertIsNotNone(match, plan_path.name)
            document = json.loads(match.group(1))
            selectors.extend(
                scenario["ci"] for scenario in document["scenarios"] if "ci" in scenario
            )

        self.assertGreaterEqual(len(selectors), 2)
        for selector in selectors:
            with self.subTest(workflow=selector["workflow"], job=selector["job"]):
                workflow_path = root / ".github/workflows" / selector["workflow"]
                workflow = yaml.safe_load(workflow_path.read_text(encoding="utf-8"))
                selected_jobs = [
                    job for job in workflow["jobs"].values()
                    if job.get("name") == selector["job"]
                ]
                self.assertEqual(len(selected_jobs), 1)
                names = [step.get("name") for step in selected_jobs[0].get("steps", [])]
                revision_steps = [
                    name for name in names
                    if isinstance(name, str) and name.startswith(MODULE.CANDIDATE_REVISION_STEP_PREFIX)
                ]
                self.assertEqual(revision_steps, ["Verify tested revision ${{ github.sha }}"])
                self.assertIn(selector["step"], names)
                self.assertLess(names.index(revision_steps[0]), names.index(selector["step"]))

    def test_container_workflows_mark_workspace_safe_before_git_steps(self):
        root = MODULE_PATH.parents[1]
        filenames = (
            "backend-tests.yml",
            "frontend-tests.yml",
            "e2e-tests.yml",
            "sso-account-lifecycle-validation.yml",
        )
        for filename in filenames:
            workflow = yaml.safe_load(
                (root / ".github/workflows" / filename).read_text(encoding="utf-8")
            )
            for job_name, job in workflow["jobs"].items():
                if "container" not in job:
                    continue
                steps = job.get("steps", [])
                safe_indices = [
                    index for index, step in enumerate(steps)
                    if "safe.directory" in str(step.get("run", ""))
                ]
                git_indices = [
                    index for index, step in enumerate(steps)
                    if re.search(r"\bgit\b", str(step.get("run", "")))
                    and "safe.directory" not in str(step.get("run", ""))
                ]
                if git_indices:
                    with self.subTest(workflow=filename, job=job_name):
                        self.assertTrue(safe_indices, "container job uses git without safe.directory")
                        self.assertLess(min(safe_indices), min(git_indices))

    def test_rejects_stale_pull_request_merge_revision_after_collection(self):
        with self.assertRaisesRegex(ValueError, "PR changed while collecting"):
            self.collect_with(closing_pull=pull(merge=MERGE_B))

    def test_rejects_incomplete_paginated_history(self):
        payloads = [{"total_count": 2, "workflow_runs": [{"id": 1}]}]
        with patch.object(MODULE, "api", return_value=payloads):
            with self.assertRaisesRegex(ValueError, "incomplete workflow_runs"):
                MODULE.page("actions/workflows/backend-tests.yml/runs", "workflow_runs")

    def test_flattens_complete_paginated_history(self):
        payloads = [
            {"total_count": 2, "workflow_runs": [{"id": 1}]},
            {"total_count": 2, "workflow_runs": [{"id": 2}]},
        ]
        with patch.object(MODULE, "api", return_value=payloads) as api:
            self.assertEqual(MODULE.page("actions/workflows/backend-tests.yml/runs", "workflow_runs"), [{"id": 1}, {"id": 2}])
            self.assertTrue(api.call_args.kwargs["paginate"])


if __name__ == "__main__":
    unittest.main()
