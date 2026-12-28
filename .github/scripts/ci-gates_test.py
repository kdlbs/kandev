#!/usr/bin/env python3
"""Execute required-gate shell programs against dependency outcome fixtures."""
import ast
import importlib
import itertools
import os
from pathlib import Path
import re
import subprocess
import tempfile
import textwrap
import unittest

import yaml

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github/workflows"
GATE_MODULE = importlib.import_module("full-ci-gate")


def actions_condition(expression, context):
    """Evaluate only the Actions expression subset exercised by these fixtures."""
    expression = expression.strip().removeprefix("${{").removesuffix("}}").strip()
    expression = expression.replace("always()", "True").replace("!cancelled()", "active")
    values = {"active": not context.get("cancelled", False)}
    paths = sorted(set(re.findall(r"\b(?:github|needs|inputs|vars)(?:\.(?:[\w-]+|\*))+", expression)), key=len, reverse=True)
    for index, path in enumerate(paths):
        value = context
        for component in path.split("."):
            if component == "*":
                continue
            if isinstance(value, list):
                value = [item.get(component) for item in value]
            else:
                value = value.get(component) if isinstance(value, dict) else None
        placeholder = f"context_{index}"
        values[placeholder] = value
        expression = expression.replace(path, placeholder)
    expression = expression.replace("&&", " and ").replace("||", " or ")
    tree = ast.parse(expression, mode="eval")

    def evaluate(node):
        if isinstance(node, ast.Constant):
            return node.value
        if isinstance(node, ast.Name) and node.id in values:
            return values[node.id]
        if isinstance(node, ast.BoolOp):
            operands = [evaluate(value) for value in node.values]
            for value in operands[:-1]:
                if bool(value) == isinstance(node.op, ast.Or):
                    return value
            return operands[-1]
        if isinstance(node, ast.Call) and isinstance(node.func, ast.Name) and node.func.id == "format":
            template, *args = map(evaluate, node.args)
            return template.format(*args)
        if isinstance(node, ast.Call) and isinstance(node.func, ast.Name) and node.func.id == "contains":
            items, item = map(evaluate, node.args)
            return item in (items or [])
        if isinstance(node, ast.UnaryOp) and isinstance(node.op, ast.Not):
            return not evaluate(node.operand)
        if isinstance(node, ast.Compare) and len(node.ops) == 1 and len(node.comparators) == 1:
            left = evaluate(node.left)
            right = evaluate(node.comparators[0])
            if isinstance(node.ops[0], ast.Eq):
                return left == right
            if isinstance(node.ops[0], ast.NotEq):
                return left != right
        raise AssertionError(f"unsupported workflow expression: {ast.dump(node)}")

    return evaluate(tree.body)


class ResolverApi:
    repository = "kdlbs/kandev"

    def get_pull(self, _number):
        return {"head": {"sha": "a" * 40}}

    def get_workflow_id(self, _workflow):
        return 731


def gate(workflow, job):
    source = (WORKFLOWS / workflow).read_text().split(f"  {job}:\n", 1)[1]
    source = re.split(r"\n  [\w-]+:\n", source)[0]
    marker = "      - name: Verify required jobs and evidence\n"
    if marker in source:
        step = source.split(marker, 1)[1].split("\n      - name: ", 1)[0]
    else:
        step = source.rsplit("      - name: ", 1)[1]
    script = textwrap.dedent(step.split("        run: |\n", 1)[1])
    env = {key: "success" for key in re.findall(r"^          (\w+_RESULT):", step, re.M)}
    return source, script, env


class GateTests(unittest.TestCase):
    # @covers AC-CI-VERIFY-001.7
    def test_direct_pr_always_skips_expensive_jobs(self):
        workflow_routes = {
            "backend-tests.yml": {
                "quick": {"changes", "static_checks", "test"},
                "full": {
                    "sdk_builder", "sdk_package", "test_shards", "repository_tests",
                    "test_ambient_env", "postgres-boot", "sidebar-resources", "postgres-18",
                    "test-windows",
                },
            },
            "frontend-tests.yml": {
                "quick": {"changes", "frontend", "frontend-gate"},
                "full": {"frontend_tests"},
            },
            "e2e-tests.yml": {
                "quick": {"changes", "e2e-report"},
                "full": {
                    "helper_compile", "build", "e2e", "playwright_image", "e2e-containers",
                    "e2e-kubernetes-compatibility", "desktop-e2e",
                },
            },
        }
        for workflow_name, routes in workflow_routes.items():
            jobs = yaml.safe_load((WORKFLOWS / workflow_name).read_text())["jobs"]
            expected_job_ids = routes["quick"] | routes["full"]
            self.assertSetEqual(set(jobs), expected_job_ids, workflow_name)
            for name in routes["full"]:
                self.assertIn("needs.changes.outputs.full", jobs[name].get("if", ""), (workflow_name, name))

            for mode in ("unset", "false", "true"):
                variables = {} if mode == "unset" else {"KANDEV_REVIEW_FIRST_CI": mode}
                for draft in (False, True):
                    for fork in (False, True):
                        for labels in ([], ["safe-to-review"]):
                            context = {
                                "github": {
                                    "event_name": "pull_request",
                                    "event": {"pull_request": {
                                        "draft": draft,
                                        "head": {"repo": {"full_name": (
                                            "contributor/kandev" if fork else "kdlbs/kandev"
                                        )}},
                                        "labels": [{"name": label} for label in labels],
                                    }},
                                },
                                "inputs": {"full_suite": False},
                                "vars": variables,
                            }
                            full = actions_condition(jobs["changes"]["outputs"]["full"], context)
                            case = (workflow_name, mode, draft, fork, labels)
                            self.assertFalse(bool(full), case)

                            context["needs"] = {
                                "changes": {
                                    "outputs": {
                                        "run": "true",
                                        "full": "true" if full else "false",
                                        "sidebar_resources": "true",
                                    }
                                },
                                "build": {"outputs": {"selection": ""}},
                            }
                            for name in routes["full"]:
                                self.assertFalse(actions_condition(jobs[name]["if"], context), (case, name))

                            verdict_name = {
                                "backend-tests.yml": "test",
                                "frontend-tests.yml": "frontend-gate",
                                "e2e-tests.yml": "e2e-report",
                            }[workflow_name]
                            self.assertEqual(
                                actions_condition(jobs[verdict_name]["name"], context),
                                {
                                    "backend-tests.yml": "Backend quick checks",
                                    "frontend-tests.yml": "Frontend quick checks",
                                    "e2e-tests.yml": "E2E quick checks",
                                }[workflow_name],
                                case,
                            )

        sso_jobs = yaml.safe_load(
            (WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text()
        )["jobs"]
        heavy_jobs = ("validate", "access-ui-browser", "prerequisite-focused")
        for mode in ("unset", "false", "true"):
            variables = {} if mode == "unset" else {"KANDEV_REVIEW_FIRST_CI": mode}
            context = {
                "github": {"event_name": "pull_request"},
                "inputs": {"full_suite": False},
                "vars": variables,
            }
            for name in heavy_jobs:
                self.assertFalse(actions_condition(sso_jobs[name]["if"], context), (mode, name))

            context["needs"] = {name: {"result": "skipped"} for name in heavy_jobs}
            self.assertFalse(actions_condition(sso_jobs["sso-gate"]["if"], context), mode)

    # @covers AC-CI-VERIFY-006.1
    def test_sso_concurrency_routes(self):
        workflow = yaml.safe_load((WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text())
        concurrency = workflow["concurrency"]
        self.assertIs(concurrency["cancel-in-progress"], False)

        def key(event="pull_request", full=False, run_id=7, head="abc"):
            github = {"event_name": event, "run_id": run_id, "event": {}}
            if event == "pull_request":
                github["event"]["pull_request"] = {"number": 42, "head": {"sha": head}}
            prefix, expression = concurrency["group"].split("${{", 1)
            return prefix + str(actions_condition("${{" + expression, {"github": github, "inputs": {"full_suite": full}}))

        self.assertEqual(key(), key(run_id=8))
        self.assertEqual(len({key(), key(head="def"), key(full=True), key(full=True, run_id=8),
                              key("workflow_dispatch"), key("workflow_dispatch", run_id=8), key("unknown")}), 7)

        for order in ("ABC", "ACB"):
            active = {key(head=rev, run_id=index) for index, rev in enumerate(order)}
            self.assertEqual(len(active), 3)
            self.assertNotIn(key(full=True, head="C"), active)
            self.assertNotIn(key("workflow_dispatch"), active)

    # @covers AC-CI-VERIFY-006.1
    def test_sso_verdict_allocation(self):
        jobs = yaml.safe_load((WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text())["jobs"]
        verdict = jobs["sso-gate"]
        verify = verdict["steps"][-1]
        children = ["validate", "prerequisite-focused", "access-ui-browser"]
        self.assertCountEqual(verdict["needs"], children)
        results = ("skipped", "success", "failure", "cancelled", "")
        for mode, route in itertools.product(("true", "false", ""), ("direct", "full", "manual")):
            context = {
                "inputs": {"full_suite": route == "full"},
                "github": {"event_name": "workflow_dispatch" if route == "manual" else "pull_request"},
                "vars": {"KANDEV_REVIEW_FIRST_CI": mode},
            }
            required = route != "direct"
            for child in children:
                self.assertEqual(actions_condition(jobs[child]["if"], context), required)
            self.assertEqual(actions_condition(verify["env"]["EXPECT_RUN"], context), required)
            for triple in itertools.product(results, repeat=3):
                context["needs"] = {name: {"result": value} for name, value in zip(children, triple)}
                case = (mode, route, triple)
                runs = actions_condition(verdict["if"], context)
                self.assertEqual(runs, required or triple != ("skipped",) * 3, case)
                self.assertFalse(actions_condition(verdict["if"], dict(context, cancelled=True)), case)
                if runs and not required:
                    env = dict(EXPECT_RUN="false", VALIDATE_RESULT=triple[0],
                               PREREQUISITE_RESULT=triple[1], BROWSER_RESULT=triple[2],
                               GITHUB_OUTPUT=os.devnull)
                    result = subprocess.run(["bash", "-c", verify["run"]], env=env, capture_output=True)
                    self.assertNotEqual(result.returncode, 0, case)

    # @covers AC-CI-VERIFY-006.1
    def test_cancelled_verdict_matrix(self):
        suites = {"backend-tests": "test", "frontend-tests": "frontend-gate",
                  "e2e-tests": "e2e-report", "sso-account-lifecycle-validation": "sso-gate"}
        wrappers = yaml.safe_load((WORKFLOWS / "full-ci.yml").read_text())["jobs"]
        jobs = [yaml.safe_load((WORKFLOWS / f"{name}.yml").read_text())["jobs"][job]
                for name, job in suites.items()]
        for job in jobs + [wrappers[f"{suite}-gate"] for suite in ("backend", "frontend", "e2e")]:
            for cancelled in (True, False):
                for admit in ("true", "false", ""):
                    context = {"cancelled": cancelled, "needs": {"admission": {"outputs": {"admit": admit}}}}
                    with self.subTest(job=job["name"], cancelled=cancelled, admit=admit):
                        self.assertIn("!cancelled()", job["if"])
                        self.assertEqual(actions_condition(job["if"], context),
                                         not cancelled and (job in jobs or admit == "true"))
        for suite in ("backend", "frontend", "e2e"):
            step = wrappers[f"{suite}-gate"]["steps"][-1]
            env = dict.fromkeys(step["env"], "success")
            if suite == "backend":
                env["SSO_REQUIRED"] = "true"

            def passes(**changes):
                return subprocess.run(["bash", "-c", step["run"]], env={**env, **changes},
                                      capture_output=True).returncode == 0

            self.assertTrue(passes())
            for name in env:
                for value in ("failure", "cancelled", "skipped", ""):
                    self.assertFalse(passes(**{name: value}), (suite, name, value))
            if suite == "backend":
                self.assertTrue(passes(SSO_REQUIRED="false", SSO_RESULT="skipped", SSO_VERDICT=""))

    # @covers AC-CI-VERIFY-006.2
    def test_cleanup_permissions(self):
        workflow = yaml.load((WORKFLOWS / "full-ci-gate.yml").read_text(), Loader=yaml.BaseLoader)
        jobs = workflow["jobs"]
        self.assertIn("closed", workflow["on"]["pull_request_target"]["types"])
        self.assertEqual([k for k, v in jobs.items() if v["permissions"]["actions"] == "write"],
                         ["cancel_obsolete", "start_full_ci"])
        observer = jobs["observe_cleanup"]
        self.assertEqual(set(observer["permissions"].values()), {"read"})
        checkout, observe = observer["steps"]
        self.assertTrue(checkout["uses"].startswith("actions/checkout@"))
        self.assertEqual(checkout["with"], {"ref": "${{ github.workflow_sha }}", "persist-credentials": "false"})
        self.assertEqual(observe["run"], "python3 .github/scripts/full-ci-gate.py --observe-obsolete")
        self.assertEqual(observe["env"]["KANDEV_PR_CLEANUP"], "${{ vars.KANDEV_PR_CLEANUP }}")
        for action in ("closed", "synchronize", "reopened"):
            for mode in ("", "bad", "observe", "closed-full", "closed-all", "closed-and-superseded"):
                context = {"github": {"event_name": "pull_request_target", "event": {"action": action}},
                           "vars": {"KANDEV_PR_CLEANUP": mode}}
                self.assertEqual(actions_condition(observer["if"], context),
                                 mode == "observe" and action != "reopened")
                self.assertEqual(actions_condition(jobs["resolve"]["if"], context), action != "closed")
                self.assertEqual(actions_condition(jobs["cancel_obsolete"]["if"], context), action == "synchronize")

        cleanup = yaml.load(
            (WORKFLOWS / "obsolete-pr-cleanup.yml").read_text(), Loader=yaml.BaseLoader
        )
        self.assertEqual(cleanup["on"]["pull_request_target"]["types"], ["closed"])
        self.assertNotIn("workflow_dispatch", cleanup["on"])
        self.assertEqual(cleanup["permissions"], {})
        self.assertEqual(cleanup["concurrency"]["cancel-in-progress"], "false")
        self.assertEqual(cleanup["concurrency"]["queue"], "max")
        self.assertIn("github.repository_id", cleanup["concurrency"]["group"])
        self.assertIn("github.event.pull_request.number", cleanup["concurrency"]["group"])
        writer = cleanup["jobs"]["cancel_merged_direct"]
        self.assertEqual(writer["permissions"], {
            "actions": "write", "contents": "read", "pull-requests": "read",
        })
        self.assertEqual(writer["runs-on"], "ubuntu-latest")
        checkout, cancel = writer["steps"]
        self.assertRegex(checkout["uses"], r"^actions/checkout@[0-9a-f]{40}$")
        self.assertEqual(checkout["with"], {
            "ref": "${{ github.workflow_sha }}", "persist-credentials": "false",
        })
        self.assertEqual(cancel["run"], "python3 .github/scripts/full-ci-gate.py --cancel-merged-direct")
        self.assertEqual(cancel["env"]["KANDEV_PR_CLEANUP"], "${{ vars.KANDEV_PR_CLEANUP }}")
        for action, merged, base, repo_id, mode in itertools.product(
            ("closed", "synchronize"), (True, False), ("main", "other"),
            ("1131388506", "other"), ("", "observe", "bad", "merged-direct"),
        ):
            context = {
                "github": {
                    "event_name": "pull_request_target",
                    "repository_id": repo_id,
                    "event": {
                        "action": action,
                        "pull_request": {"merged": merged, "base": {"ref": base}},
                    },
                },
                "vars": {"KANDEV_PR_CLEANUP": mode},
            }
            expected = (
                action == "closed" and merged and base == "main"
                and repo_id == "1131388506" and mode == "merged-direct"
            )
            with self.subTest(action=action, merged=merged, base=base, repo_id=repo_id, mode=mode):
                self.assertEqual(actions_condition(writer["if"], context), expected)

    # @covers AC-CI-VERIFY-006.3
    def test_resolver_identity_table(self):
        workflow = yaml.safe_load((WORKFLOWS / "full-ci-gate.yml").read_text())
        resolve = workflow["jobs"]["resolve"]
        self.assertNotIn("concurrency", workflow)
        self.assertNotIn("concurrency", resolve)
        self.assertEqual(workflow["jobs"]["reconcile"]["concurrency"], {
            "group": "full-ci-gate-${{ needs.resolve.outputs.target_sha }}",
            "cancel-in-progress": False, "queue": "max",
        })
        path = ".github/workflows/backend-tests.yml"
        head = {"repo": {"id": 101}, "ref": "topic", "sha": "a" * 40}
        base = {"repo": {"id": 202}, "ref": "main", "sha": "b" * 40}
        pr = dict(number=42, head=head, base=base)
        ordinary = dict(event="pull_request", workflow_id=7, path=path, head_sha=head["sha"],
                        head_branch="topic", head_repository=head["repo"], status="completed",
                        conclusion="success", run_attempt=1, pull_requests=[pr])

        def hypothetical_key(run, verified_merge):
            # A trusted tested merge would have to be established before allocation.
            identity = ("event", "workflow_id", "path", "status", "conclusion", "run_attempt")
            if (not verified_merge or len(run["pull_requests"]) != 1
                    or any(run[k] != ordinary[k] for k in identity)):
                return None
            member = run["pull_requests"][0]
            source, target = member["head"], member["base"]
            if (source["repo"] != run["head_repository"] or source["sha"] != run["head_sha"]
                    or source["ref"] != run["head_branch"] or target["ref"] != "main"):
                return None
            return (target["repo"]["id"], member["number"], source["repo"]["id"],
                    source["ref"], source["sha"], target["sha"], verified_merge)

        keys = set()
        for change, eligible in [
            ({}, True), ({"pull_requests": [dict(pr, number=43)]}, True),
            ({"pull_requests": [dict(pr, base=dict(base, sha="c"*40))]}, True),
            ({"pull_requests": [dict(pr, head=dict(head, repo={"id": 301}))],
              "head_repository": {"id": 301}}, True),
            ({"pull_requests": []}, False), ({"pull_requests": [pr, pr]}, False),
            ({"head_repository": {"id": 301}}, False), ({"workflow_id": 8}, False),
            ({"event": "merge_group"}, False), ({"run_attempt": 2}, False),
            ({"path": ".github/workflows/full-ci.yml"}, False),
            ({"event": "pull_request_review", "path": ".github/workflows/full-ci-review-signal.yml"}, False),
            *[({"conclusion": value}, False) for value in ("failure", "skipped", "cancelled", None)],
        ]:
            run = {**ordinary, **change}
            github = {"event_name": "workflow_run", "sha": "f"*40, "event": {"workflow_run": run}}
            self.assertTrue(actions_condition(resolve["if"], {"github": github}))
            self.assertIsNone(hypothetical_key(run, None))
            candidate = hypothetical_key(run, "d"*40)
            self.assertEqual(candidate is not None, eligible)
            if eligible:
                self.assertNotIn(candidate, keys)
                keys.add(candidate)

    # @covers AC-CI-VERIFY-005.1
    def test_resolver_event_matrix(self):
        workflow = yaml.safe_load((WORKFLOWS / "full-ci-gate.yml").read_text())
        condition = workflow["jobs"]["resolve"]["if"]
        source_head = "a" * 40
        group_head = "b" * 40

        def run(event, path=".github/workflows/backend-tests.yml", name="Backend Tests"):
            return {
                "event": event,
                "path": path,
                "name": name,
                "head_sha": source_head,
            }

        malformed_signal = run(
            "pull_request_review",
            ".github/workflows/full-ci-review-signal.yml",
            "Full CI Review Signal",
        )
        malformed_signal.update(
            status="completed",
            conclusion="success",
            workflow_id=731,
            repository={"full_name": "kdlbs/kandev"},
            pull_requests=[],
        )
        def check(name, event, eligible, target, ref="refs/heads/main"):
            context = {"github": {"event_name": name, "event": event, "ref": ref}}
            with self.subTest(event=event, ref=ref):
                self.assertEqual(actions_condition(condition, context), eligible)
                if target == "error":
                    with self.assertRaisesRegex(GATE_MODULE.GateError, "safe PR locator"):
                        GATE_MODULE.resolve_status_target(ResolverApi(), name, event)
                else:
                    self.assertEqual(GATE_MODULE.resolve_status_target(ResolverApi(), name, event), target)

        for filename in GATE_MODULE.ALLOWED_WORKFLOWS:
            push = run("push", f".github/workflows/{filename}")
            check("workflow_run", {"workflow_run": push}, False, "")
        for field in ("name", "path"):
            signal = {**run("push"), field: malformed_signal[field]}
            check("workflow_run", {"workflow_run": signal}, True, "")
        check("workflow_run", {"workflow_run": malformed_signal}, True, "error")
        check("workflow_run", {}, True, "")
        for outcome in ("success", "failure", "cancelled", "skipped"):
            pr = dict(run("pull_request"), pull_requests=[], conclusion=outcome)
            check("workflow_run", {"workflow_run": pr}, True, source_head)
        check("workflow_run", {"workflow_run": run("merge_group")}, True, source_head)
        for action in ("opened", "edited", "labeled", "synchronize", "reopened", "unlabeled", "ready_for_review"):
            check("pull_request_target", {"action": action, "pull_request": {"number": 42}}, True, source_head)
        check("merge_group", {"merge_group": {"head_sha": group_head}}, True, group_head)
        dispatch = {"inputs": {"pull_number": "42"}}
        check("workflow_dispatch", dispatch, True, source_head)
        check("workflow_dispatch", dispatch, False, source_head, "refs/heads/topic")

    def test_starter_reruns_only_the_selected_attempt(self):
        jobs = yaml.safe_load((WORKFLOWS / "full-ci-gate.yml").read_text())["jobs"]
        resolve, start = jobs["resolve"], jobs["start_full_ci"]
        find = resolve["steps"][-1]
        self.assertEqual(find["run"], "python3 .github/scripts/full-ci-gate.py --find-waiting-run")
        self.assertIs(find["continue-on-error"], True)
        self.assertEqual(set(resolve["permissions"].values()), {"read"})
        self.assertEqual(start["needs"], "resolve")
        self.assertEqual(start["if"], "needs.resolve.outputs.start_run_id != ''")
        self.assertEqual(start["permissions"], {"actions": "write"})
        self.assertEqual(start["concurrency"], {
            "group": "start-full-ci-${{ needs.resolve.outputs.start_run_id }}", "cancel-in-progress": False})
        (step,) = start["steps"]
        self.assertNotIn("uses", step)

        # (state before, POST status, state after) -> (exit code, POST count)
        cases = ((("completed 1", 0, ""), (0, 1)), (("in_progress 2", 0, ""), (0, 0)),
                 (("completed 2", 0, ""), (0, 0)), (("completed 1", 1, "queued 2"), (0, 1)),
                 (("completed 1", 1, "completed 1"), (1, 1)), (("", 0, ""), (1, 0)))
        for (before, post, after), expected in cases:
            with self.subTest(before=before, post=post, after=after), tempfile.TemporaryDirectory() as root:
                log = Path(root) / "posts"
                log.touch()
                gh = Path(root) / "gh"
                gh.write_text("#!/bin/sh\ncase \"$*\" in\n"
                              f"  *POST*) echo \"$*\" >> '{log}'; exit {post} ;;\n"
                              f"  *) if [ -s '{log}' ]; then echo '{after}'; else echo '{before}'; [ -n '{before}' ]; fi ;;\nesac\n")
                gh.chmod(0o755)
                result = subprocess.run(
                    ["bash", "-e", "-c", step["run"]], capture_output=True, text=True, check=False,
                    env={**os.environ, "PATH": f"{root}{os.pathsep}{os.environ['PATH']}", "RUN_ID": "30",
                         "ATTEMPT": "1", "GITHUB_REPOSITORY": "kdlbs/kandev"})
                posts = log.read_text().splitlines()
                self.assertEqual((result.returncode, len(posts)), expected, result.stderr)
                self.assertTrue(all("repos/kdlbs/kandev/actions/runs/30/rerun" in line for line in posts))

    def test_all_skipped_full_ci_runs_do_not_wake_the_gate(self):
        condition = yaml.safe_load((WORKFLOWS / "full-ci-gate.yml").read_text())["jobs"]["resolve"]["if"]
        for workflow, conclusion, wakes in (("full-ci.yml", "skipped", False), ("full-ci.yml", "success", True),
                                            ("backend-tests.yml", "skipped", True)):
            context = {"github": {"event_name": "workflow_run", "ref": "refs/heads/main", "event": {
                "workflow_run": {"event": "pull_request", "name": "x", "path": f".github/workflows/{workflow}",
                                 "conclusion": conclusion}}}}
            with self.subTest(workflow=workflow, conclusion=conclusion):
                self.assertEqual(bool(actions_condition(condition, context)), wakes)

    def test_label_requests_and_pushes_to_labeled_pull_requests_run_admission(self):
        workflow = yaml.load((WORKFLOWS / "full-ci.yml").read_text(), Loader=yaml.BaseLoader)
        self.assertEqual(workflow["on"]["pull_request"]["types"], ["opened", "labeled", "synchronize", "reopened"])
        cases = (
            ("opened", None, [], False),
            ("opened", None, ["run-full-ci"], True),
            ("labeled", "run-full-ci", ["run-full-ci"], True),
            ("labeled", "small", ["run-full-ci", "small"], False),
            ("synchronize", None, ["small", "run-full-ci"], True),
            ("synchronize", None, ["small"], False),
            ("synchronize", None, [], False),
            ("reopened", None, ["run-full-ci"], True),
            ("reopened", None, [], False),
        )
        for action, label, labels, admits in cases:
            for mode in ("unset", "false", "true"):
                variables = {} if mode == "unset" else {"KANDEV_REVIEW_FIRST_CI": mode}
                context = {"vars": variables, "github": {"run_id": 9, "event": {
                    "action": action, "label": {"name": label},
                    "pull_request": {"number": 42, "head": {"sha": "abc"}, "labels": [{"name": n} for n in labels]}}}}
                with self.subTest(action=action, label=label, labels=labels, mode=mode):
                    self.assertEqual(bool(actions_condition(workflow["jobs"]["admission"]["if"], context)), admits)
                    group = actions_condition(workflow["concurrency"]["group"], context)
                    self.assertEqual(group, "full-ci-42-abc" if admits else "full-ci-noop-9")

    def test_cross_repository_fork_label_admission_ignores_review_first_mode(self):
        workflow = yaml.load((WORKFLOWS / "full-ci.yml").read_text(), Loader=yaml.BaseLoader)
        fork_repo = {
            "full_name": "contributor/kandev",
            "owner": {"login": "contributor"},
        }
        for action, label, labels, requested in (
            ("labeled", "run-full-ci", [], True),
            ("synchronize", None, ["run-full-ci"], True),
            ("reopened", None, ["run-full-ci"], True),
            ("labeled", "small", ["run-full-ci"], False),
        ):
            for mode in ("true", "false", ""):
                context = {
                    "vars": {"KANDEV_REVIEW_FIRST_CI": mode} if mode else {},
                    "github": {"run_id": 9, "event": {
                        "action": action,
                        "label": {"name": label},
                        "pull_request": {
                            "number": 6245,
                            "head": {"sha": "a" * 40, "repo": fork_repo},
                            "base": {"ref": "main", "repo": {
                                "full_name": "kdlbs/kandev", "owner": {"login": "kdlbs"}
                            }},
                            "labels": [{"name": name} for name in labels],
                        },
                    }},
                }
                with self.subTest(action=action, label=label, labels=labels, mode=mode):
                    self.assertEqual(
                        context["github"]["event"]["pull_request"]["head"]["repo"]["full_name"],
                        "contributor/kandev",
                    )
                    self.assertEqual(
                        bool(actions_condition(workflow["jobs"]["admission"]["if"], context)),
                        requested,
                    )

    def test_cross_repository_fork_keeps_current_label_independent_of_review_first_mode(self):
        workflow = yaml.load((WORKFLOWS / "full-ci.yml").read_text(), Loader=yaml.BaseLoader)
        fork_repo = {
            "id": 202,
            "full_name": "sakur35a/kandev",
            "owner": {"login": "sakur35a"},
        }
        cases = (
            ("labeled", "run-full-ci", [], True),
            ("labeled", "small", ["run-full-ci"], False),
            ("synchronize", None, ["run-full-ci"], True),
            ("synchronize", None, [], False),
            ("reopened", None, ["run-full-ci"], True),
            ("reopened", None, [], False),
        )
        for action, label, labels, requested in cases:
            for mode in ("true", "false", ""):
                context = {
                    "vars": {"KANDEV_REVIEW_FIRST_CI": mode} if mode else {},
                    "github": {"run_id": 9, "event": {
                        "action": action,
                        "label": {"name": label},
                        "pull_request": {
                            "number": 6245,
                            "head": {"sha": "a" * 40, "repo": fork_repo},
                            "base": {
                                "ref": "main",
                                "repo": {"full_name": "kdlbs/kandev", "owner": {"login": "kdlbs"}},
                            },
                            "labels": [{"name": name} for name in labels],
                        },
                    }},
                }
                with self.subTest(action=action, label=label, labels=labels, mode=mode):
                    self.assertEqual(
                        context["github"]["event"]["pull_request"]["head"]["repo"]["full_name"],
                        "sakur35a/kandev",
                    )
                    self.assertEqual(bool(actions_condition(workflow["jobs"]["admission"]["if"], context)), requested)

    def test_preflight_controls_admission(self):
        jobs = yaml.safe_load((WORKFLOWS / "full-ci.yml").read_text())["jobs"]
        admission = jobs["admission"]
        self.assertEqual(admission["outputs"]["admit"], "${{ steps.quick.outputs.admit }}")
        self.assertEqual(admission["outputs"]["reuse_backend"], "${{ steps.quick.outputs.reuse_backend }}")
        self.assertEqual(admission["outputs"]["reuse_frontend"], "${{ steps.quick.outputs.reuse_frontend }}")
        quick = admission["steps"][-1]
        self.assertEqual(quick["id"], "quick")
        self.assertEqual(quick["if"], "steps.admission.outputs.admit == 'true'")
        self.assertIn("full-ci-gate.py --quick-admission", quick["run"])
        for name in ("admitted", "backend", "frontend", "e2e", "sso"):
            self.assertIn("needs.admission.outputs.admit == 'true'", jobs[name]["if"])

    def test_quick_admission_helper_comes_from_the_merge_base_parent(self):
        steps = yaml.safe_load((WORKFLOWS / "full-ci.yml").read_text())["jobs"]["admission"]["steps"]
        merge, checkout, decide, quick = steps
        self.assertEqual(checkout["with"], {"ref": "${{ steps.merge.outputs.sha }}",
                                            "sparse-checkout": ".github/scripts", "persist-credentials": False})
        self.assertIn(".github/scripts/full-ci-admission.cjs", decide["with"]["script"])
        self.assertEqual(quick["run"], "python3 -I .github/scripts/full-ci-gate.py --quick-admission")
        for step in (merge, checkout, decide):
            self.assertNotIn("if", step)

        parent, head = "a" * 40, "b" * 40
        cases = ((f"{parent} {head}", 0, True), (f"{parent} {parent}", 0, False), (parent, 0, False),
                 (f"{parent} {head} {parent}", 0, False), (f"{head} {parent}", 0, False),
                 ("", 0, False), (f"{parent} {head}", 1, False))
        for parents, status, accepted in cases:
            with self.subTest(parents=parents, status=status), tempfile.TemporaryDirectory() as root:
                gh = Path(root) / "gh"
                gh.write_text(f"#!/bin/sh\necho '{parents}'\nexit {status}\n")
                gh.chmod(0o755)
                output = Path(root) / "output"
                output.touch()
                result = subprocess.run(
                    ["bash", "-e", "-c", merge["run"]], capture_output=True, text=True, check=False,
                    env={**os.environ, "PATH": f"{root}{os.pathsep}{os.environ['PATH']}", "PR_HEAD": head,
                         "GITHUB_SHA": "c" * 40, "GITHUB_REPOSITORY": "kdlbs/kandev", "GITHUB_OUTPUT": str(output)},
                )
                self.assertEqual(result.returncode == 0, accepted, result.stderr)
                self.assertEqual(output.read_text(), f"sha={parent}\n" if accepted else "")

    def test_label_only_full_ci_keeps_admission_and_suite_routes(self):
        full_ci = (WORKFLOWS / "full-ci.yml").read_text()
        full_ci_workflow = yaml.load(full_ci, Loader=yaml.BaseLoader)
        self.assertIn("name: Full CI Request", full_ci)
        self.assertIn("pull_request:", full_ci)
        self.assertIn("types: [opened, labeled, synchronize, reopened]", full_ci)
        self.assertIn("github.event.action == 'labeled'", full_ci)
        self.assertIn("github.event.label.name == 'run-full-ci'", full_ci)
        self.assertNotIn("KANDEV_REVIEW_FIRST_CI", full_ci)
        self.assertNotIn("pull_request_target:", full_ci)
        self.assertNotIn(": write", full_ci)
        self.assertIn("github.event.pull_request.number", full_ci)
        self.assertIn("github.event.pull_request.head.sha", full_ci)
        self.assertIn("cancel-in-progress: false", full_ci)
        self.assertNotIn("workflow_dispatch:", full_ci)
        self.assertNotIn("ref: ${{ github.event.pull_request.base.sha }}", full_ci)
        for reusable_workflow in (
            "backend-tests.yml",
            "frontend-tests.yml",
            "e2e-tests.yml",
            "sso-account-lifecycle-validation.yml",
        ):
            use = f"    uses: ./.github/workflows/{reusable_workflow}\n"
            self.assertIn(use, full_ci)
            caller = re.split(r"\n  [\w-]+:\n", full_ci.split(use, 1)[1])[0]
            self.assertIn("    with:\n      full_suite: true\n", caller)
        self.assertIn("needs.admission.outputs.run_sso == 'true'", full_ci)
        self.assertIn("pull-requests: read", full_ci)
        self.assertNotIn("actions: write", full_ci)
        self.assertNotIn("contents: write", full_ci)
        self.assertIn("backend.outputs.verdict", full_ci)
        self.assertIn("sso.outputs.verdict", full_ci)
        for terminal_name in (
            "Run Backend Tests",
            "Frontend Tests Passed",
            "E2E Tests Passed",
        ):
            gate_id = {
                "Run Backend Tests": "backend-gate",
                "Frontend Tests Passed": "frontend-gate",
                "E2E Tests Passed": "e2e-gate",
            }[terminal_name]
            gate = full_ci_workflow["jobs"][gate_id]
            self.assertEqual(gate["name"], terminal_name)
            self.assertEqual(
                gate["if"],
                "${{ !cancelled() && needs.admission.outputs.admit == 'true' }}",
            )
        self.assertIn("backend.outputs.verdict", full_ci)
        self.assertIn("frontend.outputs.verdict", full_ci)
        self.assertIn("e2e.outputs.verdict", full_ci)

        for workflow_name, terminal_job in (
            ("backend-tests.yml", "test"),
            ("frontend-tests.yml", "frontend-gate"),
            ("e2e-tests.yml", "e2e-report"),
            ("sso-account-lifecycle-validation.yml", "sso-gate"),
        ):
            source = (WORKFLOWS / workflow_name).read_text()
            with self.subTest(workflow=workflow_name):
                self.assertIn("workflow_call:", source)
                self.assertIn("full_suite:", source)
                self.assertIn("outputs:", source)
                self.assertIn("jobs." + terminal_job + ".outputs.verdict", source)

        backend = (WORKFLOWS / "backend-tests.yml").read_text()
        frontend = (WORKFLOWS / "frontend-tests.yml").read_text()
        e2e = (WORKFLOWS / "e2e-tests.yml").read_text()
        for workflow in (backend, frontend, e2e):
            self.assertEqual(
                yaml.safe_load(workflow)["jobs"]["changes"]["outputs"]["full"],
                "${{ inputs.full_suite || github.event_name != 'pull_request' }}",
            )
            self.assertIn("inputs.full_suite", workflow)
            self.assertIn("github.event_name != 'pull_request'", workflow)
            self.assertIn("merge_group:", workflow)
            self.assertIn("workflow_dispatch:", workflow)
        self.assertIn("inputs.full_suite ||", backend)
        self.assertIn("needs.changes.outputs.full == 'true'", backend)
        self.assertIn("FULL_REQUIRED: ${{ needs.changes.outputs.full }}", backend)
        static_checks = re.split(r"\n  [\w-]+:\n", backend.split("  static_checks:\n", 1)[1])[0]
        self.assertIn("if: needs.changes.outputs.run == 'true'", static_checks)
        static_job_policy = static_checks.partition("    steps:\n")[0]
        self.assertNotIn("outputs.full", static_job_policy)
        self.assertIn("inputs.full_suite ||", frontend)
        self.assertIn("needs.changes.outputs.full == 'true'", frontend)
        self.assertIn("steps.test-only.outputs.run || steps.detect.outputs.run", e2e)
        self.assertIn("inputs.full_suite || github.event_name != 'pull_request'", e2e)
        self.assertIn("needs.changes.outputs.full == 'true'", e2e)

        gate_workflow = (WORKFLOWS / "full-ci-gate.yml").read_text()
        self.assertIn("pull_request_target:", gate_workflow)
        self.assertIn("workflow_run:", gate_workflow)
        self.assertIn("merge_group:", gate_workflow)
        self.assertIn("workflow_dispatch:", gate_workflow)
        self.assertIn("statuses: write", gate_workflow)
        # An existing PR's event base can predate the workflow and its helper.
        checkouts = re.findall(r"^          ref: (.+)$", gate_workflow, re.M)
        trusted_ref = (
            "${{ github.event_name == 'pull_request_target' && github.workflow_sha || "
            "github.event_name == 'merge_group' && github.event.merge_group.base_sha "
            "|| 'refs/heads/main' }}"
        )
        self.assertEqual(
            checkouts, [trusted_ref, trusted_ref, "${{ github.workflow_sha }}", "${{ github.workflow_sha }}"]
        )
        self.assertIn("refs/heads/main", gate_workflow)
        self.assertIn("persist-credentials: false", gate_workflow)
        self.assertNotIn("pull_request_review:", gate_workflow)
        self.assertIn("Full CI Review Signal", gate_workflow)
        self.assertIn("actions: read", gate_workflow)
        review_signal = (WORKFLOWS / "full-ci-review-signal.yml").read_text()
        self.assertIn("pull_request_review:", review_signal)
        self.assertIn("permissions: {}", review_signal)
        self.assertIn("actions/upload-artifact@", review_signal)
        self.assertNotIn("actions/checkout@", review_signal)
        checkout = gate_workflow.split("uses: actions/checkout@", 1)[1].split("\n\n", 1)[0]
        self.assertNotIn("github.event.pull_request.head.sha", checkout)
        self.assertEqual(gate_workflow.count("uses: actions/download-artifact@"), 1)
        review_signal_download = gate_workflow.split(
            "uses: actions/download-artifact@", 1
        )[1].split("\n\n", 1)[0]
        self.assertIn("name: full-ci-review-signal", review_signal_download)
        self.assertIn("repository: ${{ github.repository }}", review_signal_download)
        self.assertIn("run-id: ${{ github.event.workflow_run.id }}", review_signal_download)
        self.assertNotIn("pull_request:", gate_workflow)
        gate_script = (ROOT / ".github/scripts/full-ci-gate.py").read_text()
        for required_job in (
            "Run Backend Tests",
            "Frontend Tests Passed",
            "E2E Tests Passed",
            "Architecture boundaries do not regress",
            "All action refs are SHA-pinned",
            "Harness files pass lint",
        ):
            self.assertIn(required_job, gate_script)
        self.assertIn('"Full CI Gate"', gate_script)
        self.assertIn("workflow_path(run.get(\"path\"), repository_name(api))", gate_script)

    def test_selected_workflows(self):
        shadow = importlib.import_module("ci-shadow")
        source = (WORKFLOWS / "e2e-tests.yml").read_text()
        self.assertIn("fromJSON(needs.build.outputs.allocation).e2e_matrix", source)
        for enabled, hosts in [('false', ['ubuntu-latest']*2), ('true', ['burst']*2)]:
            plan = shadow.allocation(2, 1, '123', enabled, '100', 'burst')
            self.assertEqual([r['runner'] for r in plan['e2e_matrix']['include']], hosts)
            self.assertEqual(plan['docker'], [1])
        for invalid in [(0,1),(29,1),(2,0),(2,7)]:
            with self.assertRaises(ValueError):
                shadow.allocation(*invalid, '123', 'false', '', '')

    def test_required_evidence(self):
        shadow = importlib.import_module("ci-shadow")
        identity = dict(sha='a',runId='4',runAttempt='1')
        cases = [dict(project='chromium',file='tests/a',testId='a',outcome='expected')]
        catalog = dict(source=identity,cases=cases)
        proposal = dict(impact=dict(merge='a',mode='selected'),files=['tests/a'],count=1,dockerCount=1)
        shards = [dict(cohort=c,shard=1,shardCount=1,exitCode=0) for c in ('normal','containers')]
        shadow.verify(proposal, catalog, identity, cases, shards)
        for bad in ([], shards[:1], shards*2, [shards[0],dict(shards[1],exitCode=1)]):
            with self.assertRaises(ValueError):
                shadow.verify(proposal,catalog,identity,cases,bad)
        for bad in (dict(identity,sha='b'),dict(identity,runAttempt='2')):
            with self.assertRaises(ValueError):
                shadow.verify(proposal,catalog,bad,cases,shards)

    # @covers AC-PLATFORM-CI-PERFORMANCE-005.4
    # @covers AC-CI-QUICK-REUSE-002.1
    def test_all_required_gates_reject_unknown_skips_failures_and_cancellations(self):
        for workflow, job in [("frontend-tests.yml", "frontend-gate"),
                              ("backend-tests.yml", "test"), ("e2e-tests.yml", "e2e-report")]:
            with self.subTest(workflow=workflow), tempfile.TemporaryDirectory() as directory:
                source, script, env = gate(workflow, job)
                env.update(RUN_REQUIRED="true", SIDEBAR_REQUIRED="false",
                           FULL_REQUIRED="true",
                           REUSE_STATIC_CHECKS="false", REUSE_FRONTEND="false",
                           RUNNER_PLAN="{}", SKIP_REASON="irrelevant-paths",
                           GITHUB_STEP_SUMMARY=str(Path(directory)/"summary"),
                           GITHUB_OUTPUT=str(Path(directory)/"output"))
                # The consolidated report must prove reports exist, not only green shard jobs.
                for filename in ("apps/web/e2e/retry-summary.json", "apps/web/e2e/timing-profile.json", "apps/web/e2e/merged-report.json"):
                    target = Path(directory) / filename
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text("{}")
                if "SIDEBAR_RESOURCES_RESULT" in env:
                    env["SIDEBAR_RESOURCES_RESULT"] = "skipped"

                def run(overrides):
                    return subprocess.run(["bash", "-c", script], env={**os.environ, **env, **overrides},
                                          cwd=directory, capture_output=True, text=True).returncode

                self.assertEqual(run({}), 0)
                if job == "test":
                    self.assertNotEqual(run({"REUSE_STATIC_CHECKS": "true"}), 0)
                    self.assertEqual(run({"REUSE_STATIC_CHECKS": "true", "STATIC_CHECKS_RESULT": "skipped"}), 0)
                elif job == "frontend-gate":
                    self.assertNotEqual(run({"REUSE_FRONTEND": "true"}), 0)
                    self.assertEqual(run({"REUSE_FRONTEND": "true", "FRONTEND_RESULT": "skipped"}), 0)
                self.assertNotEqual(run({"RUNNER_PLAN": ""}), 0)
                for key in [k for k in env if k.endswith("_RESULT") and k != "SIDEBAR_RESOURCES_RESULT"]:
                    for outcome in ("failure", "cancelled", "skipped", ""):
                        self.assertNotEqual(run({key: outcome}), 0, (workflow, key, outcome))
                skipped = {k: "skipped" for k in env if k.endswith("_RESULT") and k not in ("CHANGES_RESULT", "REPORT_RESULT")}
                self.assertEqual(run({**skipped, "RUN_REQUIRED": "false"}), 0)
                self.assertNotEqual(run({**skipped, "RUN_REQUIRED": ""}), 0)
                quick = {"RUN_REQUIRED": "true", "FULL_REQUIRED": "false"}
                if job == "test":
                    quick["STATIC_CHECKS_RESULT"] = "success"
                elif job == "frontend-gate":
                    quick["FRONTEND_RESULT"] = "success"
                self.assertEqual(run({**skipped, **quick}), 0)
                if job == "test":
                    self.assertEqual(run({**skipped, "RUN_REQUIRED": "false", "SIDEBAR_REQUIRED": "true", "SIDEBAR_RESOURCES_RESULT": "success"}), 0)
                    self.assertNotEqual(run({"SIDEBAR_REQUIRED": "true", "SIDEBAR_RESOURCES_RESULT": "skipped"}), 0)
                    self.assertNotEqual(run({"SIDEBAR_REQUIRED": ""}), 0)

                if job == "e2e-report":
                    selected = dict(KANDEV_E2E_SELECTION='storage', E2E_KUBERNETES_COMPATIBILITY_RESULT='skipped')
                    self.assertEqual(run(selected), 0)
                    self.assertNotEqual(run(dict(selected, E2E_CONTAINERS_RESULT='skipped')), 0)
                    self.assertNotEqual(run(dict(selected, E2E_RESULT='cancelled')), 0)
                    self.assertIn("E2E Tests Passed", source)
                    self.assertIn("if: always()", source)
                    Path(directory, "apps/web/e2e/merged-report.json").unlink()
                    self.assertNotEqual(run({}), 0)

    def test_sso_browser_uses_the_tested_revision_and_contributes_to_verdict(self):
        workflow = "sso-account-lifecycle-validation.yml"
        text = (WORKFLOWS / workflow).read_text()
        browser = text.split("\n  access-ui-browser:\n", 1)[1].split("\n  prerequisite-focused:\n", 1)[0]
        self.assertIn("if: inputs.full_suite || github.event_name != 'pull_request'", browser)
        self.assertIn("ref: ${{ github.sha }}", browser)
        self.assertIn('test "$(git rev-parse HEAD)" = "$EXPECTED_TESTED_REVISION"', browser)
        source, script, results = gate(workflow, "sso-gate")
        self.assertIn("needs: [validate, prerequisite-focused, access-ui-browser]", source)
        with tempfile.TemporaryDirectory() as directory:
            for expected, conclusion in (("true", "success"), ("false", "skipped")):
                for browser_result in ("success", "skipped", "failure", "cancelled", ""):
                    env = {
                        **os.environ,
                        **dict.fromkeys(results, conclusion),
                        "EXPECT_RUN": expected,
                        "BROWSER_RESULT": browser_result,
                        "GITHUB_OUTPUT": str(Path(directory) / "output"),
                    }
                    result = subprocess.run(["bash", "-c", script], env=env, capture_output=True)
                    self.assertEqual(result.returncode == 0, browser_result == conclusion)

    def test_sso_upgrade_baselines_and_rehomed_checks(self):
        text = (WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text()
        validate = text.split("\n  validate:\n", 1)[1].split("\n  access-ui-browser:\n", 1)[0]
        entries = validate.split("\n    services:\n", 1)[0].split("\n          - order: ")[1:]
        baselines = sorted(
            (entry.split('"')[1], entry.split('pg_version: "')[1].split('"')[0])
            for entry in entries if "upgrade_baseline: true" in entry
        )
        self.assertEqual(len(entries), 5)
        self.assertEqual(baselines, [(order, "19") for order in ("01", "04", "05")])
        self.assertEqual(re.findall(r"image: postgres:(.+)", text), ["${{ matrix.pg_version }}", "19"])
        # A step conditioned on a major that the matrix does not run would silently never execute.
        self.assertNotIn("matrix.pg_version ==", text)

        def condition(name):
            step = validate.split(f"      - name: {name}\n", 1)[1].split("\n      - name: ", 1)[0]
            return step.split("        if: ", 1)[1].split("\n", 1)[0]

        self.assertEqual(condition("Run pinned historical upgrade matrix"), "matrix.upgrade_baseline")
        self.assertEqual(condition("Build pinned prior recovery helper"), "matrix.order == '02'")

        focused = text.split("\n  prerequisite-focused:\n", 1)[1].split("\n  sso-gate:\n", 1)[0]
        for command in ("go run -trimpath ./cmd/sqlguard ./internal",
                        "-race -count=1 ./internal/persistence/storeconformance"):
            self.assertIn(command, focused)
        self.assertNotIn("Run order 04 persistence guards", validate)

    def test_sso_ci_uses_the_whole_runner(self):
        text = (WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text()
        self.assertNotIn("GOMAXPROCS", text)
        commands = re.findall(r"go test (?:[^\n]*\\\n)*[^\n]*", text)
        self.assertGreater(len(commands), 10)
        for command in commands:
            # Packages share one PostgreSQL service, so only multi-package runs stay serial.
            packages = len(re.findall(r"\./internal/|\$packages", command))
            self.assertEqual(" -p=1 " in command, packages > 1, command)

    def test_sso_database_jobs_skip_durability_before_running_tests(self):
        text = (WORKFLOWS / "sso-account-lifecycle-validation.yml").read_text()
        jobs = (("validate", "access-ui-browser"), ("prerequisite-focused", "sso-gate"))
        self.assertEqual(text.count("    services:\n      postgres:\n"), len(jobs))
        for job, following in jobs:
            body = text.split(f"\n  {job}:\n", 1)[1].split(f"\n  {following}:\n", 1)[0]
            name = "      - name: Disable durability on the disposable database\n"
            step = body.split(name, 1)[1].split("\n      - name: ", 1)[0]
            self.assertIn("job.services.postgres.id", step)
            for setting in ("fsync", "synchronous_commit", "full_page_writes"):
                self.assertIn(f"ALTER SYSTEM SET {setting} = off", step)
            self.assertIn("pg_reload_conf()", step)
            self.assertLess(body.index(name), body.index("go test "))

    def test_unknown_pr_base_runs_e2e_instead_of_creating_an_exemption(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        step = workflow.split("      - name: Detect relevant changes\n", 1)[1].split("      - name:", 1)[0]
        script = textwrap.dedent(step.split("        run: |\n", 1)[1])
        with tempfile.TemporaryDirectory() as directory:
            subprocess.run(["git", "init", "-q", directory], check=True)
            output = Path(directory) / "outputs"
            result = subprocess.run(["bash", "-c", script], cwd=directory, capture_output=True, text=True,
                                    env={**os.environ, "EVENT_NAME": "pull_request", "BASE_REF": "missing",
                                         "GITHUB_OUTPUT": str(output)})
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("run=true", output.read_text())

    def test_each_shard_requires_its_blob_upload(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        for name in ("Upload blob report", "Upload containers blob report"):
            step = workflow.split(f"      - name: {name}\n", 1)[1].split("      - name:", 1)[0]
            self.assertIn("if-no-files-found: error", step)

    def test_go_test_exemption_only_overrides_a_verified_relevant_pr_diff(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        self.assertIn("run: ${{ steps.test-only.outputs.run || steps.detect.outputs.run }}", workflow)
        self.assertIn("if: github.event_name == 'pull_request' && steps.detect.outputs.run == 'true' && steps.detect.outputs.base != ''", workflow)
        self.assertIn("BASE_SHA: ${{ steps.detect.outputs.base }}", workflow)
        self.assertIn('ci-test-only-changes.py --base "$BASE_SHA" --event pull_request', workflow)
        self.assertIn("SKIP_REASON: ${{ needs.changes.outputs.reason }}", workflow)

    def test_bootstrap_does_not_wait_for_a_separate_allocation_job(self):
        for workflow in ("backend-tests.yml", "frontend-tests.yml", "e2e-tests.yml"):
            source = (WORKFLOWS / workflow).read_text()
            self.assertNotIn("  runner_plan:\n", source)
            changes = re.split(r"\n  [\w-]+:\n", source.split("  changes:\n", 1)[1])[0]
            self.assertNotIn("    needs:", changes)
            self.assertIn("plan: ${{ steps.plan.outputs.plan }}", changes)
        self.assertNotIn("  e2e-gate:\n", (WORKFLOWS / "e2e-tests.yml").read_text())


if __name__ == "__main__":
    unittest.main()
