#!/usr/bin/env python3
"""Contract tests for persistence gates and bounded backend test summaries."""

import ast
import json
import os
import textwrap
import re
import shlex
import subprocess
import sys
import tempfile
from pathlib import Path
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = REPO_ROOT / ".github" / "workflows" / "backend-tests.yml"
BACKEND_WORKFLOW = WORKFLOW
PTY_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "pty-compatibility.yml"
BASE_IMAGE_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "ci-base-image.yml"
LINT_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "lint-action-pinning.yml"
STORECONFORMANCE_PACKAGE = "github.com/kandev/kandev/internal/persistence/storeconformance"
DURABLE_RETENTION_PACKAGE = "github.com/kandev/kandev/internal/agentctl/server/process"
DURABLE_RETENTION_TEST = "TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit"
STORECONFORMANCE_UPGRADES = (
    REPO_ROOT / "apps" / "backend" / "internal" / "persistence" / "storeconformance" / "testdata" / "upgrades"
)
REQUIRED_STORE_CATALOG = (
    REPO_ROOT / "apps" / "backend" / "internal" / "persistence" / "requiredstores" / "catalog.go"
)
REQUIRED_STORECONFORMANCE_TESTS = (
    "TestStoreCatalogCompleteness",
    "TestStoreConformance",
    "TestUpgradeFixtureManifest",
    "TestPreviousStableUpgrade",
)
REQUIRED_SQLITE_STORES = (
    "agent-settings",
    "analytics",
    "auth",
    "auth-hostnames",
    "automation",
    "canvas",
    "coordinator",
    "delivery",
    "editor",
    "github",
    "gitlab",
    "jira",
    "linear",
    "message-queue",
    "notification",
    "office",
    "office-config-sync",
    "organization-units",
    "organizations",
    "plugin-command-receipts",
    "plugin-instance-state",
    "plugin-instances",
    "plugin-marketplace",
    "plugin-settings",
    "plugin-source-issue-links",
    "plugin-state",
    "plugin-user-state",
    "prompt-sync",
    "prompts",
    "quick-terminal",
    "runtime-flags",
    "schema-meta",
    "secrets",
    "sentry",
    "ssh-connections",
    "storage",
    "system-settings",
    "task",
    "task-share",
    "telemetry-contract",
    "terminal",
    "user",
    "utility",
    "workflow",
    "workflow-sync",
)
REQUIRED_SQLITE_BASE_SCENARIOS = ("fresh", "replay", "crud")
REQUIRED_SQLITE_CAPABILITIES = {
    "agent-settings": ("boolean", "conflict", "timestamp"),
    "analytics": ("timestamp",),
    "auth": ("boolean", "conflict", "timestamp", "transaction"),
    "auth-hostnames": ("conflict", "timestamp"),
    "automation": ("boolean", "conflict", "timestamp", "transaction"),
    "canvas": ("boolean", "conflict", "timestamp", "transaction"),
    "coordinator": ("boolean", "conflict", "timestamp", "transaction"),
    "delivery": ("conflict", "timestamp", "transaction"),
    "editor": ("conflict", "timestamp"),
    "github": ("boolean", "conflict", "timestamp"),
    "gitlab": ("boolean", "conflict", "timestamp"),
    "jira": ("boolean", "conflict", "timestamp"),
    "linear": ("boolean", "conflict", "timestamp"),
    "message-queue": ("boolean", "conflict", "timestamp", "transaction"),
    "notification": ("boolean", "conflict", "timestamp"),
    "office": ("boolean", "conflict", "timestamp", "transaction"),
    "office-config-sync": ("boolean", "conflict", "timestamp"),
    "organization-units": ("conflict", "timestamp"),
    "organizations": ("boolean", "conflict", "timestamp"),
    "plugin-command-receipts": (),
    "plugin-instance-state": ("boolean", "conflict", "timestamp"),
    "plugin-instances": ("boolean", "conflict", "timestamp"),
    "plugin-marketplace": ("boolean", "conflict", "timestamp"),
    "plugin-settings": ("boolean", "conflict", "timestamp"),
    "plugin-source-issue-links": ("conflict", "transaction"),
    "plugin-state": ("boolean", "conflict", "timestamp"),
    "plugin-user-state": ("boolean", "conflict", "timestamp"),
    "prompt-sync": ("boolean", "conflict", "timestamp"),
    "prompts": ("conflict", "timestamp"),
    "quick-terminal": ("conflict", "timestamp"),
    "runtime-flags": ("boolean", "conflict", "timestamp"),
    "schema-meta": (),
    "secrets": ("conflict", "timestamp", "transaction"),
    "sentry": ("boolean", "conflict", "timestamp"),
    "ssh-connections": ("conflict", "transaction"),
    "storage": ("conflict", "timestamp", "transaction"),
    "system-settings": ("conflict", "timestamp"),
    "task": ("boolean", "conflict", "timestamp", "transaction"),
    "task-share": ("conflict", "timestamp"),
    "telemetry-contract": ("conflict", "timestamp"),
    "terminal": ("boolean", "conflict", "timestamp"),
    "user": ("boolean", "conflict", "timestamp"),
    "utility": ("boolean", "conflict", "timestamp"),
    "workflow": ("conflict", "timestamp", "transaction"),
    "workflow-sync": ("boolean", "conflict", "timestamp"),
}

POSTGRES_18_DIGEST = "sha256:4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280"


def step_block(workflow: str, name: str) -> str:
    marker = f"      - name: {name}\n"
    _, separator, remainder = workflow.partition(marker)
    if not separator:
        raise AssertionError(f"backend-tests.yml has no {name!r} step")
    return remainder.partition("\n      - name: ")[0]


def job_block(workflow: str, job: str, next_job: str) -> str:
    marker = f"  {job}:\n"
    _, separator, remainder = workflow.partition(marker)
    if not separator:
        raise AssertionError(f"backend-tests.yml has no {job!r} job")
    return remainder.partition(f"\n  {next_job}:\n")[0]


class BackendTestsWorkflowContractTest(unittest.TestCase):
    def setUp(self) -> None:
        self.workflow = WORKFLOW.read_text(encoding="utf-8")
        self.base_image_workflow = BASE_IMAGE_WORKFLOW.read_text(encoding="utf-8")

    def run_tests_script(self) -> str:
        step = step_block(self.workflow, "Run tests")
        marker = "        run: |\n"
        self.assertIn(marker, step)
        raw = step.split(marker, 1)[1]
        lines: list[str] = []
        for line in raw.splitlines():
            if not line.strip():
                lines.append("")
                continue
            if not line.startswith("          "):
                break
            lines.append(line[10:])
        while lines and not lines[-1].strip():
            lines.pop()
        return "\n".join(lines) + "\n"

    def storeconformance_validator(self) -> str:
        script = self.run_tests_script()
        marker = "<<'PY_STORECONFORMANCE'\n"
        self.assertIn(marker, script)
        remainder = script.split(marker, 1)[1]
        closing = "\nPY_STORECONFORMANCE"
        self.assertIn(closing, remainder)
        return remainder.split(closing, 1)[0]

    def storeconformance_events(self) -> list[dict]:
        tag = json.loads(
            (STORECONFORMANCE_UPGRADES / "v0.93.0" / "manifest.json").read_text(encoding="utf-8")
        )["tag"]
        events: list[dict] = []

        def event(action: str, test: str | None = None, **extra: object) -> dict:
            entry = {"Action": action, "Package": STORECONFORMANCE_PACKAGE, **extra}
            if test is not None:
                entry["Test"] = test
            return entry

        events.append(event("start"))
        for test in REQUIRED_STORECONFORMANCE_TESTS:
            events.append(event("run", test))
            events.append(event("pass", test, Elapsed=0.1))
        children = [
            "TestStoreConformance/harness/sqlite3",
            "TestStoreConformance/harness/sqlite3/engine-behavior",
            *(f"TestStoreConformance/sqlite3/{store}" for store in REQUIRED_SQLITE_STORES),
            *(
                f"TestStoreConformance/sqlite3/{store}/{scenario}"
                for store in REQUIRED_SQLITE_STORES
                for scenario in (
                    *REQUIRED_SQLITE_BASE_SCENARIOS,
                    *REQUIRED_SQLITE_CAPABILITIES[store],
                )
            ),
            "TestStoreConformance/harness/pgx",
            "TestStoreConformance/pgx/task",
            f"TestPreviousStableUpgrade/sqlite3/{tag}",
            "TestPreviousStableUpgrade/pgx/" + tag,
        ]
        for child in children:
            events.append(event("run", child))
            if "/pgx" in child:
                events.append(event("skip", child))
            else:
                events.append(event("pass", child))
        events.append(event("pass"))
        return events

    def run_storeconformance_validator(
        self, events: list[dict], raw_suffix: str = ""
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory(prefix="storeconformance-evidence-") as directory:
            results = Path(directory) / "evidence.jsonl"
            contents = "".join(f"{json.dumps(entry)}\n" for entry in events) + raw_suffix
            results.write_text(contents, encoding="utf-8")
            return subprocess.run(
                [sys.executable, "-", str(STORECONFORMANCE_UPGRADES), str(results)],
                input=self.storeconformance_validator(),
                capture_output=True,
                text=True,
                timeout=60,
            )

    def retention_validator(self) -> str:
        script = self.run_tests_script()
        marker = "<<'PY_RETENTION'\n"
        self.assertIn(marker, script)
        remainder = script.split(marker, 1)[1]
        closing = "\nPY_RETENTION"
        self.assertIn(closing, remainder)
        return remainder.split(closing, 1)[0]

    def retention_events(self) -> list[dict]:
        return [
            {"Action": "start", "Package": DURABLE_RETENTION_PACKAGE},
            {
                "Action": "run",
                "Package": DURABLE_RETENTION_PACKAGE,
                "Test": DURABLE_RETENTION_TEST,
            },
            {
                "Action": "pass",
                "Package": DURABLE_RETENTION_PACKAGE,
                "Test": DURABLE_RETENTION_TEST,
                "Elapsed": 82.15,
            },
            {"Action": "pass", "Package": DURABLE_RETENTION_PACKAGE},
        ]

    def run_retention_validator(
        self, events: list[dict], raw_suffix: str = ""
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory(prefix="retention-evidence-") as directory:
            results = Path(directory) / "evidence.jsonl"
            contents = "".join(f"{json.dumps(entry)}\n" for entry in events) + raw_suffix
            results.write_text(contents, encoding="utf-8")
            return subprocess.run(
                [sys.executable, "-", str(results)],
                input=self.retention_validator(),
                capture_output=True,
                text=True,
                timeout=60,
            )

    def go_catalog_expectations(self) -> dict[str, tuple[str, ...]]:
        source = REQUIRED_STORE_CATALOG.read_text(encoding="utf-8")
        constants = dict(
            re.findall(r'^\s*(\w+)(?:\s+\w+)?\s*=\s*"([^"]+)"', source, re.M)
        )

        def resolve(token: str) -> str:
            token = token.strip()
            if token.startswith('"') and token.endswith('"'):
                return token[1:-1]
            self.assertIn(token, constants, token)
            return constants[token]

        marker = "var catalog = []Descriptor{\n"
        self.assertIn(marker, source)
        block = source.split(marker, 1)[1].split("\n}\n", 1)[0]
        stores: dict[str, tuple[str, ...]] = {}
        for line in block.splitlines():
            stripped = line.strip()
            if not stripped.startswith("{ID:"):
                continue
            match = re.match(r"\{ID:\s*([^,]+),", stripped)
            self.assertIsNotNone(match, stripped)
            store = resolve(match.group(1))
            self.assertNotIn(store, stores)
            capabilities = re.search(r"Capabilities:\s*\[\]Capability\{([^}]*)\}", stripped)
            raw = capabilities.group(1).strip() if capabilities else ""
            stores[store] = tuple(sorted(resolve(item) for item in raw.split(",") if item.strip()))
        self.assertTrue(stores)
        return stores

    def workflow_sqlite_expectations(self) -> dict[str, object]:
        tree = ast.parse(self.storeconformance_validator())
        wanted = {
            "REQUIRED_SQLITE_STORES",
            "REQUIRED_SQLITE_CAPABILITIES",
            "REQUIRED_SQLITE_BASE_SCENARIOS",
        }
        values: dict[str, object] = {}
        for node in tree.body:
            if (
                isinstance(node, ast.Assign)
                and len(node.targets) == 1
                and isinstance(node.targets[0], ast.Name)
                and node.targets[0].id in wanted
            ):
                values[node.targets[0].id] = ast.literal_eval(node.value)
        self.assertEqual(set(values), wanted)
        return values

    def test_linux_go_caches_use_shared_families_and_main_only_publication(self) -> None:
        jobs = (
            ("static_checks", "test_shards", "static", "all"),
            ("test_shards", "repository_tests", "test-${{ matrix.shard }}", "build"),
            ("repository_tests", "test_ambient_env", "repository-${{ matrix.shard }}", "build"),
            ("test_ambient_env", "test", "ambient", "build"),
            ("postgres-boot", "sidebar-resources", "postgres-${{ matrix.cohort }}", "build"),
        )
        publisher = (
            "${{ github.event_name == 'push' && github.ref == 'refs/heads/main' "
            "&& '%s' || 'none' }}"
        )
        for name, next_job, family, mode in jobs:
            with self.subTest(job=name):
                block = job_block(self.workflow, name, next_job)
                self.assertIn("uses: ./.github/actions/cache-go", block)
                self.assertIn(f"family: {family}", block)
                self.assertIn(f"save-mode: {publisher % mode}", block)
                self.assertNotIn("uses: actions/cache@", block)

        static = job_block(self.workflow, "static_checks", "test_shards")
        self.assertIn("GOLANGCI_LINT_CACHE: /root/.cache/golangci-lint", static)
        detect = job_block(self.workflow, "changes", "static_checks")
        self.assertIn(".github/actions/cache-go/**", detect)
        self.assertIn(".github/scripts/go-cache-identity.*", detect)

    def test_windows_vet_checks_the_whole_module_in_one_invocation(self) -> None:
        step = step_block(self.workflow, "Vet")
        self.assertIn("if: matrix.suite == 'compile'", step)
        self.assertIn("shell: bash", step)
        self.assertIn("GOTMPDIR: ${{ runner.temp }}", step)
        self.assertIn('GOGC: "50"', step)
        self.assertIn("ci-windows-vet-sample.ps1", step)
        self.assertIn("ci-go-action-timings.py", step)
        script = textwrap.dedent(step.split("        run: |\n", 1)[1])
        packages = "".join(f"example.org/pkg{i:02}\r\n" for i in range(53))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fakes = {
                "go": (
                    "#!/usr/bin/env python3\n"
                    "import json, os, sys\n"
                    "args = sys.argv[1:]\n"
                    "if args == ['list', './...']:\n"
                    "    if os.environ['VET_MODE'] == 'list-error':\n"
                    "        sys.exit(7)\n"
                    "    sys.stdout.write(os.environ['VET_PACKAGES'])\n"
                    "else:\n"
                    "    print(json.dumps(args))\n"
                    "    sys.exit(int(os.environ['VET_STATUS']))\n"
                ),
                # A healthy sampler runs until the step stops it.
                "pwsh": (
                    "#!/usr/bin/env bash\n"
                    '[[ "$DIAGNOSTICS_STATUS" == 0 ]] || exit "$DIAGNOSTICS_STATUS"\n'
                    "exec sleep 60\n"
                ),
                "python": '#!/usr/bin/env bash\nexit "$DIAGNOSTICS_STATUS"\n',
            }
            for name, body in fakes.items():
                (root / name).write_text(body)
                (root / name).chmod(0o755)
            cases = (
                ("success", 0, 0, 0),
                ("success", 0, 3, 0),
                ("vet-error", 9, 0, 9),
                ("vet-error", 9, 3, 9),
                ("list-error", 0, 0, 7),
                ("empty", 0, 0, 1),
            )
            for mode, vet_status, diagnostics_status, expected in cases:
                with self.subTest(mode=mode, diagnostics_status=diagnostics_status):
                    result = subprocess.run(
                        ["bash", "-c", script],
                        env={
                            **os.environ,
                            "PATH": f"{root}{os.pathsep}{os.environ['PATH']}",
                            "GITHUB_WORKSPACE": str(REPO_ROOT),
                            "RUNNER_TEMP": str(root),
                            "VET_MODE": mode,
                            "VET_STATUS": str(vet_status),
                            "VET_PACKAGES": "" if mode == "empty" else packages,
                            "DIAGNOSTICS_STATUS": str(diagnostics_status),
                        },
                        capture_output=True, text=True, timeout=10,
                    )
                    self.assertEqual(expected, result.returncode, result.stderr)
                    calls = [
                        json.loads(line)
                        for line in result.stdout.splitlines()
                        if line.startswith("[")
                    ]
                    if mode in ("empty", "list-error"):
                        self.assertEqual([], calls)
                        continue
                    self.assertEqual(
                        [[
                            "vet",
                            "-p=2",
                            "-gcflags=github.com/kandev/kandev/...=-N -l -dwarf=false",
                            f"-debug-actiongraph={root}/vet-actions.json",
                            "./...",
                        ]],
                        calls,
                    )

    def test_windows_build_cache_refreshes_by_suite_without_cohort_duplication(self) -> None:
        discover = step_block(self.workflow, "Resolve Windows Go build cache")
        self.assertIn("go env GOCACHE", discover)
        self.assertIn("go env GOVERSION", discover)
        self.assertIn("go env GOMODCACHE", discover)
        self.assertIn("[DateTime]::UtcNow", discover)
        self.assertIn("yyyy-MM-dd", discover)
        setup = step_block(self.workflow, "Set up Go")
        self.assertIn("cache: false", setup)
        self.assertNotIn("cache-dependency-path", setup)
        cache = step_block(self.workflow, "Cache Windows compiled packages")
        self.assertIn("path: ${{ steps.windows_go_cache.outputs.path }}", cache)
        self.assertIn("${{ matrix.suite }}", cache)
        self.assertNotIn("${{ github.sha }}", cache)
        self.assertIn("${{ steps.windows_go_cache.outputs.day }}", cache)
        self.assertIn("${{ steps.windows_go_cache.outputs.version }}", cache)
        self.assertNotIn("matrix.cohort", cache)
        self.assertIn("restore-keys:", cache)
        self.assertIn("uses: actions/cache/restore@", cache)
        self.assertIn("continue-on-error: true", cache)
        modules = step_block(self.workflow, "Cache Windows Go modules")
        self.assertIn("path: ${{ steps.windows_go_cache.outputs.modulePath }}", modules)
        self.assertNotIn("outputs.path", modules)
        self.assertNotIn("github.sha", modules)
        self.assertNotIn("matrix.suite", modules)
        self.assertIn("continue-on-error: true", modules)
        build_save = step_block(self.workflow, "Save Windows compiled packages")
        self.assertIn("success()", build_save)
        self.assertIn("outputs.cache-hit != 'true'", build_save)
        self.assertIn("matrix.suite != 'process' || matrix.cohort == 1", build_save)
        self.assertIn("steps.windows_build_cache.outputs.cache-primary-key", build_save)
        self.assertIn("continue-on-error: true", build_save)
        module_save = step_block(self.workflow, "Save Windows Go modules")
        self.assertIn("success()", module_save)
        self.assertIn("matrix.suite == 'compile'", module_save)
        self.assertIn("outputs.cache-hit != 'true'", module_save)
        self.assertIn("steps.windows_module_cache.outputs.cache-primary-key", module_save)
        self.assertIn("continue-on-error: true", module_save)

    def test_postgres_16_uses_fixed_catalog_commands(self) -> None:
        self.assertNotIn("PostgresDSNFromEnv", self.workflow)
        self.assertNotIn("mapfile -t postgres_packages", self.workflow)
        persistence_gate = step_block(self.workflow, "Run fixed PostgreSQL 16 persistence gates")
        postgres_job = job_block(self.workflow, "postgres-boot", "sidebar-resources")
        self.assertIn(
            "    env:\n"
            "      KANDEV_TEST_POSTGRES_DSN: host=postgres port=5432 user=kandev "
            "password=kandev dbname=kandev_admin sslmode=disable",
            postgres_job,
        )
        self.assertIn("./internal/utility/store", persistence_gate)
        self.assertIn('ordinary_packages+=("${package}")', persistence_gate)
        self.assertIn('go run ./cmd/pgtestselect "${POSTGRES_PACKAGES[@]}" ./internal/testutil/...',
                      persistence_gate)
        self.assertIn('go test -v -race -p 2 -timeout 90m -run "^(${names})\\$" "${ordinary_packages[@]}"',
                      persistence_gate)
        backstop = job_block(self.workflow, "postgres-selection", "sidebar-resources")
        self.assertIn("needs: [changes, test_shards, repository_tests, postgres-boot]", backstop)
        self.assertIn("postgres-selection-check.py", backstop)
        self.assertIn("POSTGRES_SELECTION_RESULT: ${{ needs['postgres-selection'].result }}", self.workflow)
        self.assertIn("./internal/coordinator", persistence_gate)
        self.assertIn("./internal/coordinator/ledger", persistence_gate)
        self.assertIn("./internal/persistence/storeconformance ./internal/backendapp", self.workflow)
        for test_name in (
            "TestStoreCatalogCompleteness",
            "TestStoreConformance",
            "TestPreviousStableUpgrade",
            "TestPostgresBootInitializesRepositories",
        ):
            self.assertIn(test_name, self.workflow)

    def test_postgres_16_scale_service_has_parallel_query_shared_memory(self) -> None:
        job = self.workflow.partition("  postgres-boot:\n")[2].partition("  sidebar-resources:\n")[0]
        self.assertIn("--shm-size=256m", job.partition("    defaults:\n")[0])

    def test_sql_guard_and_local_conformance_are_explicit(self) -> None:
        static = job_block(self.workflow, "static_checks", "test_shards")
        self.assertIn("go run ./cmd/sqlguard ./internal", static)
        self.assertNotIn("Run catalog and SQLite conformance gates", self.workflow)
        self.assertNotIn("./internal/persistence/storeconformance", static)
        step = step_block(self.workflow, "Run tests")
        self.assertIn(STORECONFORMANCE_PACKAGE, step)
        self.assertIn("storeconformance_owner", step)
        self.assertIn("PY_STORECONFORMANCE", step)
        self.assertIn(DURABLE_RETENTION_PACKAGE, step)
        self.assertIn("retention_owner", step)
        self.assertIn("PY_RETENTION", step)
        self.assertIn(DURABLE_RETENTION_TEST, self.retention_validator())
        validator = self.storeconformance_validator()
        for name in REQUIRED_STORECONFORMANCE_TESTS:
            self.assertIn(name, validator)
        self.assertIn("TestStoreConformance/harness/sqlite3", validator)
        self.assertIn("TestStoreConformance/harness/sqlite3/engine-behavior", validator)
        self.assertIn("TestPreviousStableUpgrade/sqlite3/{tag}", validator)

        valid = self.storeconformance_events()
        passed = self.run_storeconformance_validator(valid)
        self.assertEqual(passed.returncode, 0, passed.stderr + passed.stdout)

        child = "TestStoreConformance/sqlite3/task"
        missing = [entry for entry in valid if entry.get("Test") != child]
        missing_result = self.run_storeconformance_validator(missing)
        self.assertNotEqual(missing_result.returncode, 0)
        self.assertIn(child, missing_result.stderr)

        for descendant in (
            "TestStoreConformance/sqlite3/task/crud",
            "TestStoreConformance/sqlite3/task/boolean",
            "TestStoreConformance/harness/sqlite3/engine-behavior",
        ):
            with self.subTest(missing_descendant=descendant):
                omitted = [entry for entry in valid if entry.get("Test") != descendant]
                omitted_result = self.run_storeconformance_validator(omitted)
                self.assertNotEqual(omitted_result.returncode, 0)
                self.assertIn(descendant, omitted_result.stderr)

                skipped_descendant = [
                    {**entry, "Action": "skip"}
                    if entry.get("Test") == descendant and entry.get("Action") == "pass"
                    else entry
                    for entry in valid
                ]
                skipped_descendant_result = self.run_storeconformance_validator(
                    skipped_descendant
                )
                self.assertNotEqual(skipped_descendant_result.returncode, 0)
                self.assertIn("skipped", skipped_descendant_result.stderr)

        skipped = [
            {**entry, "Action": "skip"}
            if entry.get("Test") == child and entry.get("Action") == "pass"
            else entry
            for entry in valid
        ]
        skipped_result = self.run_storeconformance_validator(skipped)
        self.assertNotEqual(skipped_result.returncode, 0)
        self.assertIn("skipped", skipped_result.stderr)

        absent_package = self.run_storeconformance_validator(
            [{"Action": "pass", "Package": "example.com/unrelated"}]
        )
        self.assertNotEqual(absent_package.returncode, 0)
        self.assertIn("owning package", absent_package.stderr)

        tagged = "TestPreviousStableUpgrade/sqlite3/v0.93.0"
        missing_tag = [entry for entry in valid if entry.get("Test") != tagged]
        self.assertNotEqual(
            self.run_storeconformance_validator(missing_tag).returncode, 0
        )

        duplicate_owner = valid + [
            entry
            for entry in valid
            if entry.get("Action") == "pass" and "Test" not in entry
        ]
        duplicate_owner_result = self.run_storeconformance_validator(duplicate_owner)
        self.assertNotEqual(duplicate_owner_result.returncode, 0)
        self.assertIn("owning package", duplicate_owner_result.stderr)

        duplicate_child = valid + [
            entry
            for entry in valid
            if entry.get("Test") == child and entry.get("Action") == "pass"
        ]
        self.assertNotEqual(
            self.run_storeconformance_validator(duplicate_child).returncode, 0
        )

        failed = [*valid, {"Action": "fail", "Package": STORECONFORMANCE_PACKAGE}]
        self.assertNotEqual(self.run_storeconformance_validator(failed).returncode, 0)

        malformed = self.run_storeconformance_validator(valid, raw_suffix="{not json}\n")
        self.assertNotEqual(malformed.returncode, 0)
        self.assertIn("malformed JSON", malformed.stderr)

    def test_normal_shard_requires_durable_retention_pass(self) -> None:
        valid = self.retention_events()
        passed = self.run_retention_validator(valid)
        self.assertEqual(passed.returncode, 0, passed.stderr + passed.stdout)

        missing = [entry for entry in valid if entry.get("Test") != DURABLE_RETENTION_TEST]
        missing_result = self.run_retention_validator(missing)
        self.assertNotEqual(missing_result.returncode, 0)
        self.assertIn(DURABLE_RETENTION_TEST, missing_result.stderr)

        skipped = [
            {**entry, "Action": "skip"}
            if entry.get("Test") == DURABLE_RETENTION_TEST and entry.get("Action") == "pass"
            else entry
            for entry in valid
        ]
        skipped_result = self.run_retention_validator(skipped)
        self.assertNotEqual(skipped_result.returncode, 0)
        self.assertIn("skipped", skipped_result.stderr)

        absent_package = self.run_retention_validator(
            [{"Action": "pass", "Package": "example.com/unrelated"}]
        )
        self.assertNotEqual(absent_package.returncode, 0)
        self.assertIn("owning package", absent_package.stderr)

        duplicate = valid + [
            entry
            for entry in valid
            if entry.get("Test") == DURABLE_RETENTION_TEST
            and entry.get("Action") == "pass"
        ]
        self.assertNotEqual(self.run_retention_validator(duplicate).returncode, 0)

        malformed = self.run_retention_validator(valid, raw_suffix="{not json}\n")
        self.assertNotEqual(malformed.returncode, 0)
        self.assertIn("malformed JSON", malformed.stderr)

    def test_required_sqlite_expectations_match_go_catalog(self) -> None:
        catalog = self.go_catalog_expectations()
        self.assertEqual(len(catalog), len(REQUIRED_SQLITE_STORES))
        self.assertEqual(set(catalog), set(REQUIRED_SQLITE_STORES))
        self.assertEqual(REQUIRED_SQLITE_CAPABILITIES, catalog)
        workflow = self.workflow_sqlite_expectations()
        self.assertEqual(workflow["REQUIRED_SQLITE_STORES"], REQUIRED_SQLITE_STORES)
        self.assertEqual(workflow["REQUIRED_SQLITE_CAPABILITIES"], catalog)
        self.assertEqual(
            workflow["REQUIRED_SQLITE_BASE_SCENARIOS"], REQUIRED_SQLITE_BASE_SCENARIOS
        )

    def test_postgres_scale_filter_preserves_other_sqlite_and_all_postgres_cases(self) -> None:
        gate = step_block(self.workflow, "Run fixed PostgreSQL 16 persistence gates")
        skip = "^TestDeliveryRetentionStorage(ProtectedGap)?$/SQLite$"
        self.assertIn("--mode postgres", gate)
        helper = (REPO_ROOT / ".github/scripts/repository-test-shard.py").read_text()
        self.assertIn('SCALE_SKIP = "' + skip + '"', helper)
        with tempfile.TemporaryDirectory(prefix="backend-workflow-contract-") as directory:
            root = Path(directory)
            (root / "go.mod").write_text("module workflowcontract\n\ngo 1.20\n")
            source = 'package workflowcontract\nimport "testing"\n'
            for name in ("Storage", "StorageProtectedGap", "StorageAccounting", "StorageQueryPlan"):
                source += f'func TestDeliveryRetention{name}(t *testing.T) {{\n'
                source += 'for _, engine := range []string{"SQLite", "Postgres"} { t.Run(engine, func(t *testing.T) {}) }\n}\n'
            (root / "filter_test.go").write_text(source)
            result = subprocess.run(
                ["go", "test", "-json", "-count=1", "-skip", skip, "./"],
                cwd=root, capture_output=True, text=True, timeout=60,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            passed = {
                event["Test"] for line in result.stdout.splitlines()
                if (event := json.loads(line)).get("Action") == "pass" and "Test" in event
            }
        for name in ("Storage", "StorageProtectedGap"):
            self.assertNotIn(f"TestDeliveryRetention{name}/SQLite", passed)
            self.assertIn(f"TestDeliveryRetention{name}/Postgres", passed)
        for name in ("StorageAccounting", "StorageQueryPlan"):
            for engine in ("SQLite", "Postgres"):
                self.assertIn(f"TestDeliveryRetention{name}/{engine}", passed)

    def test_windows_warmup_compiles_exact_targeted_package_unions_without_tests(self) -> None:
        for suite in ("settings", "persistence"):
            warmup = step_block(self.workflow, "Compile Windows " + suite + " test packages")
            self.assertIn("if: matrix.suite == '" + suite + "'", warmup)
            compile_budget = 20 if suite == "persistence" else 10
            self.assertIn(f"timeout-minutes: {compile_budget}", warmup)
            self.assertIn("GOMAXPROCS: '2'", warmup)
            self.assertIn("GOMEMLIMIT: 2GiB", warmup)
            self.assertIn("go test -trimpath -tags fts5 -race -p=2 -run '^$' -count=1 -timeout=30s", warmup)
            selected = set()
            for step in self.workflow.split("      - name: ")[1:]:
                if not step.startswith("Test Windows ") or "if: matrix.suite == '" + suite + "'" not in step:
                    continue
                selected.update(re.findall(r"\./internal/[\w/.-]+", step))
            self.assertTrue(selected)
            self.assertEqual(set(re.findall(r"\./internal/[\w/.-]+", warmup)), selected)
            self.assertNotIn("continue-on-error", warmup)

    def planned_instances(self, name):
        families = json.loads(self.workflow.split("families: >-", 1)[1].split("burst:", 1)[0])
        return next(family["instances"] for family in families if family["name"] == name)

    def test_four_ordinary_shards_cover_native_packages_once_except_repository(self) -> None:
        instances = self.planned_instances("test_shards")
        self.assertEqual(instances, [{"shard": n + 1, "index": n} for n in range(4)])
        script = self.run_tests_script()
        script = script.split("# Keep complete JSON", 1)[0]
        script += "\nprintf '%s\\n' \"${shard_packages[@]}\"\n"
        packages = ["github.com/kandev/kandev/internal/future/part" + str(n) for n in range(40)]
        heavy = ["github.com/kandev/kandev/internal/" + name for name in
                 ("backendapp", "agentctl/server/adapter/transport/acp", "coordinator")]
        packages.extend(heavy)
        packages.append(STORECONFORMANCE_PACKAGE)
        packages.append(DURABLE_RETENTION_PACKAGE)
        repository = "github.com/kandev/kandev/internal/task/repository/sqlite"
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            go = root / "go"
            go.write_text("#!/usr/bin/env bash\n[[ \"$*\" == 'list ./...' ]] || exit 9\nprintf '%s\\n' \"$NATIVE_PACKAGES\"\n")
            go.chmod(0o755)
            selected = []
            owners = []
            retention_owners = []
            for index in range(4):
                result = subprocess.run(["bash", "-c", script], capture_output=True, text=True, check=True,
                                        env={**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                                             "NATIVE_PACKAGES": "\n".join(packages + [repository]),
                                             "SHARD_INDEX": str(index), "SHARD_NUMBER": str(index + 1)})
                assigned = [line for line in result.stdout.splitlines() if line.startswith("github.com/")]
                self.assertEqual(set(assigned) & set(heavy), set(heavy) if index == 2 else set())
                if STORECONFORMANCE_PACKAGE in assigned:
                    owners.append(index)
                if DURABLE_RETENTION_PACKAGE in assigned:
                    retention_owners.append(index)
                selected.extend(assigned)
            self.assertCountEqual(selected, packages)
            self.assertEqual(owners, [0])
            self.assertEqual(retention_owners, [1])

    def test_duplicate_storeconformance_owner_is_rejected(self) -> None:
        script = self.run_tests_script()
        script = script.split("# Keep complete JSON", 1)[0]
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            go = root / "go"
            go.write_text(
                "#!/usr/bin/env bash\n"
                "[[ \"$*\" == 'list ./...' ]] || exit 9\n"
                f"printf '%s\\n' {STORECONFORMANCE_PACKAGE} {STORECONFORMANCE_PACKAGE}\n"
            )
            go.chmod(0o755)
            result = subprocess.run(
                ["bash", "-c", script],
                capture_output=True,
                text=True,
                env={**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                     "SHARD_INDEX": "0", "SHARD_NUMBER": "1"},
            )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("inventory", result.stderr)
        self.assertIn("times", result.stderr)

    def test_missing_storeconformance_package_fails_every_shard(self) -> None:
        script = self.run_tests_script()
        script = script.split("# Keep complete JSON", 1)[0]
        with tempfile.TemporaryDirectory(prefix="missing-storeconformance-") as directory:
            root = Path(directory)
            go = root / "go"
            go.write_text(
                "#!/usr/bin/env bash\n"
                "[[ \"$*\" == 'list ./...' ]] || exit 9\n"
                "for index in {1..25}; do\n"
                "  printf 'github.com/kandev/kandev/internal/future/part%s\\n' \"$index\"\n"
                "done\n"
            )
            go.chmod(0o755)
            for index in range(4):
                with self.subTest(shard=index + 1):
                    result = subprocess.run(
                        ["bash", "-c", script],
                        capture_output=True,
                        text=True,
                        env={**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                             "SHARD_INDEX": str(index), "SHARD_NUMBER": str(index + 1)},
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("Complete package inventory is missing", result.stderr)
                    self.assertIn(STORECONFORMANCE_PACKAGE, result.stderr)

    def test_missing_durable_retention_package_fails_every_shard(self) -> None:
        script = self.run_tests_script()
        script = script.split("# Keep complete JSON", 1)[0]
        with tempfile.TemporaryDirectory(prefix="missing-retention-") as directory:
            root = Path(directory)
            go = root / "go"
            go.write_text(
                "#!/usr/bin/env bash\n"
                "[[ \"$*\" == 'list ./...' ]] || exit 9\n"
                f"printf '%s\\n' {STORECONFORMANCE_PACKAGE}\n"
                "for index in {1..25}; do\n"
                "  printf 'github.com/kandev/kandev/internal/future/part%s\\n' \"$index\"\n"
                "done\n"
            )
            go.chmod(0o755)
            for index in range(4):
                with self.subTest(shard=index + 1):
                    result = subprocess.run(
                        ["bash", "-c", script],
                        capture_output=True,
                        text=True,
                        env={**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                             "SHARD_INDEX": str(index), "SHARD_NUMBER": str(index + 1)},
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("Complete package inventory is missing", result.stderr)
                    self.assertIn(DURABLE_RETENTION_PACKAGE, result.stderr)

    def test_ordinary_shard_preserves_pipeline_failures_and_validates_evidence(self) -> None:
        script = self.run_tests_script()
        events = self.storeconformance_events()
        fixture = "".join(f"{json.dumps(event)}\n" for event in events)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            upgrades = root / "internal/persistence/storeconformance/testdata/upgrades/v0.93.0"
            upgrades.mkdir(parents=True)
            (upgrades / "manifest.json").write_text('{"tag": "v0.93.0"}\n', encoding="utf-8")
            fixture_path = root / "events.jsonl"
            fixture_path.write_text(fixture, encoding="utf-8")
            bin_dir = root / "bin"
            bin_dir.mkdir()
            go = bin_dir / "go"
            go.write_text(
                "#!/usr/bin/env bash\n"
                "if [[ \"$1\" == 'list' ]]; then\n"
                f"  printf '%s\\n' {STORECONFORMANCE_PACKAGE} {DURABLE_RETENTION_PACKAGE}\n"
                "  exit 0\n"
                "fi\n"
                "if [[ -n \"${FAKE_GO_STDERR:-}\" ]]; then\n"
                "  printf '%s\\n' \"${FAKE_GO_STDERR}\" >&2\n"
                "fi\n"
                "cat \"${FAKE_GO_FIXTURE}\"\n"
                "exit \"${FAKE_GO_EXIT:-0}\"\n"
            )
            go.chmod(0o755)
            jq = bin_dir / "jq"
            jq.write_text("#!/usr/bin/env bash\ncat >/dev/null\nexit 0\n")
            jq.chmod(0o755)

            retention_fixture = root / "retention.jsonl"
            retention_fixture.write_text(
                "".join(f"{json.dumps(event)}\n" for event in self.retention_events()),
                encoding="utf-8",
            )

            def run(
                exit_code: str,
                packages: list[str] | None = None,
                stderr_noise: str = "",
                fixture_file: Path = fixture_path,
                shard_index: str = "0",
            ) -> subprocess.CompletedProcess[str]:
                env = {
                    **os.environ,
                    "PATH": f"{bin_dir}{os.pathsep}{os.environ['PATH']}",
                    "SHARD_INDEX": shard_index,
                    "SHARD_NUMBER": str(int(shard_index) + 1),
                    "FAKE_GO_FIXTURE": str(fixture_file),
                    "FAKE_GO_EXIT": exit_code,
                    "FAKE_GO_STDERR": stderr_noise,
                }
                if packages is not None:
                    list_go = bin_dir / "go"
                    package_lines = "".join(f"  printf '%s\\n' {package}\n" for package in packages)
                    list_go.write_text(
                        "#!/usr/bin/env bash\n"
                        "if [[ \"$1\" == 'list' ]]; then\n"
                        f"{package_lines}"
                        "  exit 0\n"
                        "fi\n"
                        "if [[ -n \"${FAKE_GO_STDERR:-}\" ]]; then\n"
                        "  printf '%s\\n' \"${FAKE_GO_STDERR}\" >&2\n"
                        "fi\n"
                        "cat \"${FAKE_GO_FIXTURE}\"\n"
                        "exit \"${FAKE_GO_EXIT:-0}\"\n"
                    )
                    list_go.chmod(0o755)
                return subprocess.run(
                    ["bash", "-c", script], cwd=root, env=env,
                    capture_output=True, text=True, timeout=60,
                )

            passed = run("0")
            self.assertEqual(passed.returncode, 0, passed.stdout + passed.stderr)
            self.assertEqual((root / "test-stderr-1.log").read_text(encoding="utf-8"), "")
            diagnostic = "go: downloading example.com/test-only v1.0.0"
            stderr_run = run("0", stderr_noise=diagnostic)
            self.assertEqual(
                stderr_run.returncode, 0, stderr_run.stdout + stderr_run.stderr
            )
            self.assertIn(diagnostic, stderr_run.stderr)
            self.assertIn(
                diagnostic, (root / "test-stderr-1.log").read_text(encoding="utf-8")
            )
            evidence_text = (root / "test-results-1.json").read_text(encoding="utf-8")
            self.assertNotIn(diagnostic, evidence_text)
            evidence = [
                json.loads(line) for line in evidence_text.splitlines() if line.strip()
            ]
            self.assertEqual(len(evidence), len(events))
            retention_packages = [STORECONFORMANCE_PACKAGE, DURABLE_RETENTION_PACKAGE]
            retention_passed = run(
                "0",
                packages=retention_packages,
                fixture_file=retention_fixture,
                shard_index="1",
            )
            self.assertEqual(
                retention_passed.returncode,
                0,
                retention_passed.stdout + retention_passed.stderr,
            )
            missing_retention_fixture = root / "missing-retention.jsonl"
            missing_retention_fixture.write_text(
                "".join(
                    f"{json.dumps(event)}\n"
                    for event in self.retention_events()
                    if event.get("Test") != DURABLE_RETENTION_TEST
                ),
                encoding="utf-8",
            )
            missing_retention = run(
                "0",
                packages=retention_packages,
                fixture_file=missing_retention_fixture,
                shard_index="1",
            )
            self.assertNotEqual(missing_retention.returncode, 0)
            self.assertIn("retention evidence", missing_retention.stderr)
            self.assertIn(DURABLE_RETENTION_TEST, missing_retention.stderr)
            failed = run("7", stderr_noise="failure diagnostic")
            self.assertEqual(failed.returncode, 7, failed.stdout + failed.stderr)
            self.assertIn("Test pipeline failed with statuses", failed.stderr)
            self.assertIn("failure diagnostic", failed.stderr)
            duplicate = run(
                "0",
                [STORECONFORMANCE_PACKAGE, STORECONFORMANCE_PACKAGE, DURABLE_RETENTION_PACKAGE],
            )
            self.assertNotEqual(duplicate.returncode, 0)
            self.assertIn("times", duplicate.stderr)

    def test_poisoned_gitlab_job_excludes_only_durable_retention_stress_case(self) -> None:
        step = step_block(self.workflow, "Run GitLab-facing packages under a poisoned host environment")
        self.assertIn("KANDEV_GITLAB_HOST: https://gitlab.ambient-ci.invalid", step)
        self.assertIn("GITLAB_HOST: https://gitlab.ambient-ci.invalid", step)
        self.assertIn("GITLAB_TOKEN: glpat-ambient-ci-not-a-real-token", step)
        run_line = step.split("run: ", 1)[1].splitlines()[0]
        command = shlex.split(run_line)
        self.assertEqual(command[:2], ["go", "test"])
        self.assertIn("-race", command)
        self.assertEqual(command[command.index("-timeout") + 1], "25m")
        self.assertNotIn("-run", command)
        skip = command[command.index("-skip") + 1]
        self.assertEqual(skip, "^TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit$")
        self.assertEqual(
            [argument for argument in command if argument.startswith("./")],
            ["./internal/gitlab/...", "./internal/agentctl/server/process/..."],
        )
        normal = step_block(self.workflow, "Run tests")
        self.assertIn(DURABLE_RETENTION_TEST, normal)
        self.assertNotIn("-skip", normal)
        self.assertNotIn("-run", normal)
        self.assertIn('"${shard_packages[@]}"', normal)
        gate = self.workflow.split("  test:\n", 1)[1].split("  postgres-boot:\n", 1)[0]
        self.assertIn("- test_shards", gate)
        self.assertIn("- test_ambient_env", gate)
        with tempfile.TemporaryDirectory(prefix="poisoned-contract-") as directory:
            root = Path(directory)
            (root / "go.mod").write_text("module poisonedcontract\n\ngo 1.20\n")
            (root / "contract_test.go").write_text(
                'package poisonedcontract\n'
                'import ("os"; "testing")\n'
                'func TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit(t *testing.T) {}\n'
                'func TestUnrelatedNewProcessCase(t *testing.T) {\n'
                '  if os.Getenv("GITLAB_HOST") != "https://gitlab.ambient-ci.invalid" ||\n'
                '    os.Getenv("GITLAB_TOKEN") != "glpat-ambient-ci-not-a-real-token" {\n'
                '    t.Fatal("missing poisoned environment")\n'
                '  }\n'
                '}\n',
                encoding="utf-8",
            )
            env = {
                **os.environ,
                "KANDEV_GITLAB_HOST": "https://gitlab.ambient-ci.invalid",
                "GITLAB_HOST": "https://gitlab.ambient-ci.invalid",
                "GITLAB_TOKEN": "glpat-ambient-ci-not-a-real-token",
            }
            normal_result = subprocess.run(
                ["go", "test", "-json", "./..."],
                cwd=root, capture_output=True, text=True, timeout=60, env=env,
            )
            self.assertEqual(
                normal_result.returncode, 0, normal_result.stdout + normal_result.stderr
            )
            normal_reached = {
                event["Test"]
                for line in normal_result.stdout.splitlines()
                if (event := json.loads(line)).get("Action") in ("pass", "fail")
                and "Test" in event
            }
            result = subprocess.run(
                ["go", "test", "-json", "-skip", skip, "./..."],
                cwd=root, capture_output=True, text=True, timeout=60, env=env,
            )
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            reached = {
                event["Test"]
                for line in result.stdout.splitlines()
                if (event := json.loads(line)).get("Action") in ("pass", "fail")
                and "Test" in event
            }
        self.assertIn("TestUnrelatedNewProcessCase", normal_reached)
        self.assertIn("TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit", normal_reached)
        self.assertIn("TestUnrelatedNewProcessCase", reached)
        self.assertNotIn("TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit", reached)

    def test_repository_cohorts_are_required_and_excluded_only_from_ordinary_jobs(self) -> None:
        normal = self.workflow.split("  test_shards:\n", 1)[1].split("  test_ambient_env:\n", 1)[0]
        self.assertIn('if [[ "${package}" == github.com/kandev/kandev/internal/task/repository/sqlite ]]; then continue; fi', normal)
        self.assertIn("  repository_tests:\n", self.workflow)
        repository = self.workflow.split("  repository_tests:\n", 1)[1].split("  test_ambient_env:\n", 1)[0]
        self.assertEqual(self.planned_instances("repository_tests"), [{"shard": n} for n in (1, 2, 3)])
        self.assertIn("--mode normal", repository)
        self.assertIn("if-no-files-found: error", repository)
        self.assertIn("fail-fast: false", repository)
        gate = self.workflow.split("  test:\n", 1)[1].split("  postgres-boot:\n", 1)[0]
        self.assertIn("- repository_tests", gate)
        self.assertIn('"repository_tests:${REPOSITORY_TESTS_RESULT}"', gate)
        postgres = self.workflow.split("  postgres-boot:\n", 1)[1].split("  sidebar-resources:\n", 1)[0]
        self.assertIn("cohort: [packages, 1, 2, 3]", postgres)
        self.assertIn("--mode postgres", postgres)
        self.assertIn('[[ "${package}" == ./internal/task/repository/sqlite ]] || ordinary_packages+=("${package}")', postgres)
        self.assertIn('"${ordinary_packages[@]}"', postgres)
        self.assertIn("if-no-files-found: error", postgres)

    def test_sidebar_memory_partitions_preserve_every_leaf_including_future_sort_keys(self) -> None:
        step = step_block(self.workflow, "Measure isolated native memory and pooled retention")
        self.assertIn("SIDEBAR_RESOURCE_MODE: ${{ matrix.mode }}", step)
        script = textwrap.dedent(step.split("        run: |\n", 1)[1])
        with tempfile.TemporaryDirectory(prefix="sidebar-cohorts-") as directory:
            root = Path(directory)
            (root / "go.mod").write_text("module fixture\n\ngo 1.20\n")
            package = root / "internal/task/repository/sqlite"
            package.mkdir(parents=True)
            (package / "fixture_test.go").write_text("""package sqlite
import "testing"
func TestSidebarQueryPreparationMemory(t *testing.T) { t.Run("0",func(t *testing.T){}) }
func TestSidebarQueryMaximumInputMemory(t *testing.T) { t.Run("maximum",func(t *testing.T){}) }
func TestSidebarQueryPoolMemoryPlateau(t *testing.T) {
 for _, key := range []string{"lastActivityAt","runningFirstActivity","state","updatedAt","createdAt","title","custom","futureSort"} {
  t.Run(key+"/none/asc",func(t *testing.T){})
 }
 t.Run("alternating",func(t *testing.T){})
}
""")
            leaves = []
            for mode in ("memory-1", "memory-2", "memory-3"):
                result = subprocess.run(["bash", "-c", script], cwd=root, capture_output=True,
                                        text=True, timeout=60,
                                        env={**os.environ, "SIDEBAR_RESOURCE_MODE": mode})
                self.assertEqual(result.returncode, 0, result.stderr)
                leaves.extend(e["Test"] for line in result.stdout.splitlines()
                              if (e := json.loads(line)).get("Action") == "pass" and "/" in e.get("Test", ""))
            expected = ["TestSidebarQueryPreparationMemory/0", "TestSidebarQueryMaximumInputMemory/maximum",
                        "TestSidebarQueryPoolMemoryPlateau/alternating"]
            expected += ["TestSidebarQueryPoolMemoryPlateau/" + key + "/none/asc" for key in
                         ("lastActivityAt", "runningFirstActivity", "state", "updatedAt", "createdAt", "title", "custom", "futureSort")]
            self.assertCountEqual(leaves, expected)

    def test_postgres_18_is_a_required_pinned_gate(self) -> None:
        self.assertIn("postgres-18:", self.workflow)
        self.assertIn("postgres-18@" + POSTGRES_18_DIGEST, self.workflow)
        self.assertIn("POSTGRES_18_RESULT", self.workflow)
        self.assertIn('"postgres-18:${POSTGRES_18_RESULT}"', self.workflow)
        self.assertIn("TestPreviousStableUpgrade", self.workflow)

    def test_windows_job_has_headroom_for_hosted_runner_variance(self) -> None:
        _, marker, windows_job = self.workflow.partition("  test-windows:\n")
        self.assertTrue(marker)
        timeout = re.search(r"(?m)^\s*timeout-minutes:\s*(\d+)\s*$", windows_job)
        self.assertIsNotNone(timeout)
        self.assertGreaterEqual(int(timeout.group(1)), 90)
        self.assertIn("go test -race -timeout 25m ./cmd/windows-process-tests", windows_job)

    def test_windows_suites_run_independently_without_fail_fast(self) -> None:
        windows_job = self.workflow.partition("  test-windows:\n")[2]
        for value in (f"process, cohort: {n}, label: process {n}/4" for n in range(1, 5)):
            self.assertIn("{suite: " + value + "}", windows_job)
        for value in ("native", "compile", "persistence", "settings"):
            self.assertIn("{suite: " + value + ", label: " + value + "}", windows_job)
        self.assertIn("fail-fast: false", windows_job)
        self.assertIn("name: Backend (windows, ${{ matrix.label }})", windows_job)
        self.assertNotIn("continue-on-error", windows_job.partition("    steps:\n")[0])
        optional_cache_steps = {
            "Cache Windows Go modules", "Cache Windows compiled packages",
            "Save Windows Go modules", "Save Windows compiled packages",
        }
        for step in windows_job.split("\n      - name: ")[1:]:
            name = step.partition("\n")[0]
            if name not in optional_cache_steps:
                self.assertNotIn("continue-on-error", step, name)
        process = step_block(windows_job, "Test Windows process package")
        self.assertIn("if: matrix.suite == 'process'", process)
        self.assertIn("go run ./cmd/windows-process-tests -cohorts 4 -cohort $env:WINDOWS_PROCESS_COHORT", process)
        self.assertIn("WINDOWS_PROCESS_COHORT: ${{ matrix.cohort }}", process)
        helper = step_block(windows_job, "Test Windows process cohort runner")
        self.assertIn("if: matrix.suite == 'process'", helper)
        self.assertIn("go test -race -timeout 25m ./cmd/windows-process-tests", helper)
        native = step_block(windows_job, "Test windows-sensitive packages")
        self.assertNotIn("./internal/agentctl/server/process/", native)
        for package in (
            "./internal/agent/runtime/agentctl/launcher/...",
            "./internal/common/ptyexec/...",
            "./internal/backendapp/ownershiplock/...",
            "./internal/system/storage/workspaces/...",
        ):
            self.assertIn(package, native)

    def test_windows_native_checks_remain_required_in_native_suite(self) -> None:
        windows_job = self.workflow.partition("  test-windows:\n")[2]
        for name in (
            "Test Windows isolated instance safety",
            "Test Windows copy-file glob tokenization",
            "Test windows-sensitive packages",
            "Test Windows helper console behavior",
            "Test Windows Git executable memo",
            "Test Windows Hermes ACP detection",
            "Test Windows managed runtime cache repair",
            "Test Windows port collision handling",
            "Test Windows path semantics",
            "Test Windows SQLite database paths",
            "Test Cursor project slug path normalization",
            "Test Windows agent-survival flag availability",
        ):
            with self.subTest(step=name):
                self.assertIn("if: matrix.suite == 'native'", step_block(windows_job, name))
        gate = self.workflow.partition("  test:\n")[2].partition("  postgres-boot:\n")[0]
        self.assertIn("- test-windows", gate)
        self.assertIn("TEST_WINDOWS_RESULT: ${{ needs['test-windows'].result }}", gate)
        self.assertIn('"test-windows:${TEST_WINDOWS_RESULT}"', gate)

    def test_windows_cold_compilation_has_headroom_without_extending_test_deadlines(self) -> None:
        for name in ("Test Windows document attachment publication", "Test Windows profile enabled omission"):
            step = step_block(self.workflow, name)
            self.assertIn("GOMEMLIMIT = '2GiB'", step)
            self.assertIn("timeout-minutes: 6", step)
            self.assertIn("-timeout=4m", step)
            self.assertIn("GOMAXPROCS = '2'", step)

    def test_windows_expensive_steps_have_one_required_owner(self) -> None:
        windows = self.workflow.split("  test-windows:\n", 1)[1]
        groups = {
            "compile": ("Build", "Vet"),
            "persistence": ("Test Windows document attachment publication",
                            "Test Windows executor profile scripts",
                            "Test Windows workspace settings persistence",
                            "Test Windows repository checkout defaults"),
            "settings": ("Test Windows profile enabled omission",
                         "Test Windows workflow start selection"),
        }
        for group, steps in groups.items():
            for name in steps:
                with self.subTest(step=name):
                    self.assertEqual(windows.count(f"      - name: {name}\n"), 1)
                    block = step_block(windows, name)
                    self.assertIn(f"if: matrix.suite == '{group}'", block)
                    self.assertNotIn("continue-on-error", block)
        self.assertIn("runs-on: windows-latest", windows)

    def test_windows_git_executable_memo_runs_in_native_suite(self) -> None:
        step = step_block(self.workflow, "Test Windows Git executable memo")
        self.assertIn("if: matrix.suite == 'native'", step)
        self.assertNotIn("continue-on-error", step)
        command = shlex.split(step.partition("run: ")[2].splitlines()[0])
        self.assertEqual(command[:2], ["go", "test"])
        self.assertIn("./internal/common/subproc", command)
        self.assertIn("-race", command)
        self.assertEqual(command[command.index("-tags") + 1], "fts5")
        self.assertEqual(command[command.index("-timeout") + 1], "10m")
        selection = command[command.index("-run") + 1]
        source = (REPO_ROOT / "apps/backend/internal/common/subproc/git_command_test.go").read_text()
        tests = re.findall(r"^func (TestNewGitCommand\w+)\(", source, re.MULTILINE)
        self.assertIn("TestNewGitCommandResolvesAgainWhenPathExtChanges", tests)
        for name in tests:
            with self.subTest(test=name):
                self.assertRegex(name, selection)
        makefile = (REPO_ROOT / "apps/backend/Makefile").read_text()
        target = makefile.partition("\ntest-windows:\n")[2].partition("\n## ")[0]
        self.assertIn('./internal/common/subproc -run "^TestNewGitCommand"', target)
        self.assertIn('-tags fts5 -race -v -timeout 10m ./internal/common/subproc', target)

    def test_windows_hermes_detection_executes_bounded_regressions(self) -> None:
        windows_job = self.workflow.partition("  test-windows:\n")[2]
        step = step_block(windows_job, "Test Windows Hermes ACP detection")
        self.assertIn("runs-on: windows-latest", windows_job)
        self.assertIn("if: matrix.suite == 'native'", step)
        self.assertNotIn("continue-on-error", step)
        self.assertIn("timeout-minutes: 10", step)
        command = shlex.split(step.partition("run: ")[2].splitlines()[0])
        self.assertEqual(command[:2], ["go", "test"])
        for flag in ("-race", "-v", "-count=1", "-p=1"):
            self.assertIn(flag, command)
        self.assertEqual(command[command.index("-timeout") + 1], "5m")
        self.assertEqual(command[command.index("-tags") + 1], "fts5")
        self.assertEqual([v for v in command if v.startswith("./")], ["./internal/agent/agents"])
        selection = command[command.index("-run") + 1]
        tests = []
        for filename in ("hermes_acp_test.go", "detect_test.go"):
            source = (REPO_ROOT / "apps/backend/internal/agent/agents" / filename).read_text()
            tests.extend(re.findall(r"^func (Test(?:HermesACP|RunCommandCheck)\w+)\(", source, re.MULTILINE))
        self.assertIn("TestHermesACP_DetectionRequiresACPCheck", tests)
        self.assertIn("TestHermesACP_CallerCancellationDuringRetry", tests)
        self.assertIn("TestRunCommandCheck_SeparatesTimeoutFromFailure", tests)
        self.assertIn("TestRunCommandCheck_NonzeroExitBeforeDeadlineObservation", tests)
        self.assertIn("TestRunCommandCheck_ExpiredBoundBeforeStart", tests)
        self.assertIn("TestRunCommandCheck_SuccessBeforeDeadlineObservation", tests)
        for name in tests:
            with self.subTest(test=name):
                self.assertRegex(name, selection)
        self.assertIsNone(re.search(selection, "TestClaudeACP_Detection"))
        makefile = (REPO_ROOT / "apps/backend/Makefile").read_text()
        target = makefile.partition("\ntest-windows:\n")[2].partition("\n## ")[0]
        lines = [line for line in target.splitlines() if "./internal/agent/agents" in line]
        self.assertEqual(len(lines), 1)
        command = shlex.split(lines[0])
        self.assertEqual(command[command.index("-run") + 1].replace("$$", "$"), selection)
        for flag in ("-race", "-v", "-count=1", "-p=1"):
            self.assertIn(flag, command)
        self.assertEqual(command[command.index("-timeout") + 1], "5m")

    def test_windows_runtime_observation_shims_run_in_native_suite(self) -> None:
        step = step_block(self.workflow, "Test Windows runtime observation command shims")
        self.assertIn("if: matrix.suite == 'native'", step)
        self.assertIn("TestRuntimeObservationRunsWindowsCommandShimWithSpaces", step)

    def test_windows_loopback_listener_coverage_is_required(self) -> None:
        step = step_block(self.workflow, "Test Windows loopback listeners")
        makefile = (REPO_ROOT / "apps" / "backend" / "Makefile").read_text(encoding="utf-8")
        windows_target = makefile.partition("\ntest-windows:\n")[2].partition("\n## ")[0]
        self.assertTrue(windows_target)
        self.assertIn("if: matrix.suite == 'native'", step)
        self.assertIn("shell: bash", step)
        self.assertIn("set -euo pipefail", step)
        self.assertNotIn("continue-on-error", step)
        for package in (
            "./internal/common/portutil",
            "./internal/common/netprobe",
            "./internal/agentctl/server/config",
            "./cmd/plugin-fixture",
            "./internal/gateway/websocket",
            "./internal/launcher",
            "./internal/agentctl/server/api",
        ):
            with self.subTest(package=package):
                self.assertIn(package, step)
                self.assertIn(package, windows_target)
        for test_name in (
            "ConcurrentFailingStarts", "ResolveAndBind", "Tunnel", "TestCanBind",
            "TestWaitForHealthBypassesHTTPProxyForSpecificBind",
            "TestHandleVscodeStatus_AfterStart", "TestVscodeOpenFile_WaitsForRunning_E2E",
        ):
            with self.subTest(test=test_name):
                self.assertIn(test_name, step)
                self.assertIn(test_name, windows_target)

    def test_ordinary_linux_shards_keep_the_ten_minute_package_budget(self) -> None:
        test_step = step_block(self.workflow, "Run tests")
        # The process package can approach the old 10m ceiling under race and
        # coverage after additional delivery-storage tests land.
        self.assertIn("-timeout=15m", test_step)
        self.assertNotIn("-timeout=20m", test_step)
        self.assertNotIn("-timeout=120m", test_step)

    def test_base_image_mirrors_postgres_18_at_the_same_digest(self) -> None:
        self.assertIn("POSTGRES_18_DIGEST: " + POSTGRES_18_DIGEST, self.base_image_workflow)
        self.assertIn("POSTGRES_18_SOURCE: docker.io/library/postgres:18@" + POSTGRES_18_DIGEST, self.base_image_workflow)
        self.assertIn("POSTGRES_18_TARGET: ghcr.io/kdlbs/kandev-ci:postgres-18", self.base_image_workflow)
        self.assertIn("docker buildx imagetools create", self.base_image_workflow)
        self.assertIn('--tag "${POSTGRES_18_TARGET}"', self.base_image_workflow)

    def test_contract_is_registered_in_the_unfiltered_lint_workflow(self) -> None:
        lint_workflow = LINT_WORKFLOW.read_text(encoding="utf-8")
        self.assertIn("python3 .github/scripts/backend-tests-workflow-contract_test.py", lint_workflow)
        self.assertIn("python3 .github/scripts/bounded-step-summary_test.py", lint_workflow)

    def test_generated_report_is_redirected_then_published_with_a_bound(self) -> None:
        checkout = step_block(self.workflow, "Checkout Go test reporter")
        generate = step_block(self.workflow, "Generate test report")
        publish = step_block(self.workflow, "Publish bounded test report summary")

        temporary_summary = "$RUNNER_TEMP/backend-test-summary-${BACKEND_TEST_SHARD}.md"
        self.assertIn("uses: actions/checkout@df4cb1c069e1874edd31b4311f1884172cec0e10", checkout)
        self.assertIn("repository: robherley/go-test-action", checkout)
        self.assertIn("ref: 2f859e0c8769d755d3174eecb9af8f64660827f3", checkout)
        self.assertIn("path: .github/vendor/go-test-action", checkout)
        self.assertIn(f'report_summary="{temporary_summary}"', generate)
        self.assertIn("BACKEND_TEST_SHARD: ${{ matrix.shard }}", generate)
        self.assertNotIn("${{ runner.temp }}", generate)
        self.assertIn(': > "$report_summary"', generate)
        self.assertIn('GITHUB_STEP_SUMMARY="$report_summary"', generate)
        self.assertIn('INPUT_FROMJSONFILE="$GITHUB_WORKSPACE/apps/backend/test-results-${BACKEND_TEST_SHARD}.json"', generate)
        self.assertIn('INPUT_MODULEDIRECTORY="$GITHUB_WORKSPACE/apps/backend"', generate)
        self.assertIn('INPUT_OMIT="successful"', generate)
        self.assertIn('node ".github/vendor/go-test-action/dist/index.js"', generate)
        self.assertNotIn("uses: robherley/go-test-action", generate)
        self.assertIn("if: always()", publish)
        self.assertIn("python3 .github/scripts/bounded-step-summary.py", publish)
        self.assertIn(f'--input "{temporary_summary}"', publish)
        self.assertIn('--output "$GITHUB_STEP_SUMMARY"', publish)
        self.assertIn("--diagnostics-label", publish)
        self.assertIn("backend-test-results-${BACKEND_TEST_SHARD}", publish)
        self.assertIn("$GITHUB_RUN_ID#artifacts", publish)

    def test_full_json_diagnostics_remain_in_the_named_artifact(self) -> None:
        upload = step_block(self.workflow, "Upload test artifacts")
        self.assertIn("if: always()", upload)
        self.assertIn("name: backend-test-results-${{ matrix.shard }}", upload)
        self.assertIn("apps/backend/test-results-${{ matrix.shard }}.json", upload)
        self.assertIn("apps/backend/test-stderr-${{ matrix.shard }}.log", upload)

    def test_summary_writer_changes_run_the_backend_workflow(self) -> None:
        detect = step_block(self.workflow, "Detect relevant changes")
        self.assertIn(".github/scripts/bounded-step-summary.py", detect)

    # @covers AC-CI-QUICK-REUSE-001.1
    # @covers AC-CI-QUICK-REUSE-002.2
    def test_quick_reuse_marker_binds_backend_leaf_inputs_and_keeps_fallback(self) -> None:
        changes = job_block(self.workflow, "changes", "sdk_builder")
        static = job_block(self.workflow, "static_checks", "test_shards")
        consumer = step_block(self.workflow, "Validate admitted quick reuse input")
        self.assertIn("permissions:\n      actions: read\n      contents: read\n      pull-requests: read", changes)
        self.assertIn("github.event_name == 'pull_request'", changes)
        self.assertNotIn("KANDEV_REVIEW_FIRST_CI", changes)
        self.assertIn("GITHUB_TOKEN: ${{ github.token }}", consumer)
        self.assertIn("GITHUB_API_URL: ${{ github.api_url }}", consumer)
        self.assertIn("FULL_REQUIRED: ${{ inputs.full_suite || github.event_name != 'pull_request' }}", consumer)
        self.assertNotIn("KANDEV_REVIEW_FIRST_CI", consumer)
        self.assertIn("quick_reuse_base_sha: ${{ steps.quick-reuse.outputs.base_sha }}", changes)
        self.assertIn("quick_reuse_image_digest: ${{ steps.quick-reuse.outputs.image_digest }}", changes)
        self.assertIn("fromJSON(steps.plan.outputs.plan).static_checks_runner == 'ubuntu-latest'", changes)
        self.assertIn("resolve-image-digest.sh ghcr.io/kdlbs/kandev-ci:build-latest", changes)
        self.assertIn("image_digest=", changes)
        self.assertIn("format('ghcr.io/kdlbs/kandev-ci@{0}'", static)
        self.assertIn("'ghcr.io/kdlbs/kandev-ci:build-latest'", static)
        self.assertIn("name: Verify workflow definition revision ${{ github.workflow_sha }}", static)
        marker = static.partition("- name: Quick reuse inputs v1;kind=backend;")[2].partition("\n      - name: ")[0]
        self.assertTrue(marker, "backend quick reuse input marker is missing")
        self.assertIn("success()", marker)
        self.assertIn("github.event_name == 'pull_request'", marker)
        self.assertNotIn("KANDEV_REVIEW_FIRST_CI", marker)
        self.assertIn("inputs.full_suite != true", marker)
        self.assertIn("needs.changes.outputs.full == 'false'", marker)
        self.assertIn("steps.resolve-base.outputs.sha == needs.changes.outputs.quick_reuse_base_sha", marker)
        self.assertIn("test \"${BASE_SHA}\" = \"${EXPECTED_BASE_SHA}\"", marker)


    def test_windows_runs_provider_replacement_probe(self) -> None:
        self.assertIn("name: Test Windows provider replacement workload probe", self.workflow)
        self.assertIn(
            "go test -trimpath -tags fts5 -race -v -timeout 10m ./internal/agentctl/server/process -run '^TestProviderReplacementWindowsJob$'",
            self.workflow,
        )

    def test_macos_runs_provider_replacement_probe_when_its_sources_change(self) -> None:
        pty_workflow = PTY_WORKFLOW.read_text(encoding="utf-8")
        self.assertIn("apps/backend/internal/agentctl/server/process/provider_workloads*", pty_workflow)
        self.assertIn("apps/backend/internal/agentctl/server/process/probe/provider.go", pty_workflow)
        self.assertIn("TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses", pty_workflow)


if __name__ == "__main__":
    unittest.main()
