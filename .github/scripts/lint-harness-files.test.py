#!/usr/bin/env python3
import importlib.util
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))
from git_fixture import git_fixture_env

SCRIPT = ROOT / ".github" / "scripts" / "lint-harness-files.py"


def load_linter():
    assert SCRIPT.exists(), f"{SCRIPT} does not exist"
    spec = importlib.util.spec_from_file_location("lint_harness_files", SCRIPT)
    assert spec is not None
    assert spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class HarnessLinterTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.workdir = Path(self.tmp.name).resolve()
        self.env = git_fixture_env()

    def write(self, relative: str, content: str) -> Path:
        path = self.workdir / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        return path

    def init_git(self) -> None:
        for args in (["init", "-q"], ["add", "."]):
            subprocess.run(["git", *args], cwd=self.workdir, env=self.env, check=True)

    def run_cli(self, *args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [sys.executable, str(SCRIPT), *args],
            cwd=self.workdir,
            env=self.env,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_classifies_kandev_harness_file_kinds(self) -> None:
        linter = load_linter()

        cases = {
            "AGENTS.md": "agent",
            "nested/CLAUDE.md": "agent",
            "nested/.cursorrules": "agent",
            ".agents/skills/fix/SKILL.md": "skill",
            ".augment/skills/fix/SKILL.md": "skill",
            ".claude/skills/fix/SKILL.md": "skill",
            ".cursor/skills/fix/SKILL.md": "skill",
            ".opencode/skills/fix/SKILL.md": "skill",
            "apps/backend/internal/office/configloader/skills/memory/SKILL.md": "skill",
            ".agents/skills/fix/references/troubleshooting.md": "reference",
            ".claude/skills/fix/references/troubleshooting.md": "reference",
            ".cursor/skills/fix/references/troubleshooting.md": "reference",
            ".opencode/skills/fix/references/troubleshooting.md": "reference",
            "apps/backend/internal/office/configloader/skills/memory/REFERENCE.md": "reference",
            ".agents/agents/qa.md": "role-agent",
            ".opencode/agents/qa.md": "role-agent",
            ".claude/agents/qa.md": "role-agent",
            ".codex/agents/qa.toml": "role-agent",
            ".codex/config.toml": "config",
            ".claude/settings.json": "config",
            ".claude/commands/pr-fixup.md": "command",
            ".claude/rules/review.md": "cursor-rule",
            ".cursor/rules/kandev-harness.mdc": "cursor-rule",
            "README.md": "unknown",
        }

        for relative, expected in cases.items():
            with self.subTest(relative=relative):
                self.assertEqual(linter.classify_path(Path(relative)), expected)

    def test_line_limits_are_strict_and_disable_on_zero(self) -> None:
        linter = load_linter()
        path = self.write("AGENTS.md", "one\n" * 3)

        self.assertEqual(linter.lint_path(path, "agent", {"agent-line-limit": {"limit": 3}}), [])

        violations = linter.lint_path(path, "agent", {"agent-line-limit": {"limit": 2}})
        self.assertEqual([violation.rule for violation in violations], ["agent-line-limit"])
        self.assertIn("file is 3 lines (limit 2, over by 1)", violations[0].msg)

        self.assertEqual(linter.lint_path(path, "agent", {"agent-line-limit": {"limit": 0}}), [])

    def test_skill_and_reference_byte_limits_count_utf8_bytes(self) -> None:
        linter = load_linter()
        for kind, relative in (("skill", ".agents/skills/demo/SKILL.md"),
                               ("reference", ".agents/skills/demo/references/topic.md")):
            with self.subTest(kind=kind):
                rule = f"{kind}-byte-limit"
                path = self.write(relative, "\u00e9" * 5)
                self.assertEqual(linter.lint_path(path, kind, {rule: {"limit": 10}}), [])
                violations = linter.lint_path(path, kind, {rule: {"limit": 9}})
                self.assertEqual([violation.rule for violation in violations], [rule])
                self.assertIn(rule, linter.DEFAULT_RULES_BY_KIND[kind])

    def test_codex_budget_counts_utf8_and_inherited_files(self) -> None:
        linter = load_linter()
        self.write("AGENTS.md", "é" * 5)
        child = self.write("nested/AGENTS.md", "x" * 5)
        self.assertEqual(linter.check_project_instruction_budget(child, self.workdir, 15), [])
        violations = linter.check_project_instruction_budget(child, self.workdir, 14)
        self.assertEqual(violations[0].rule, "project-instruction-byte-limit")
        self.assertIn("15 bytes", violations[0].msg)
        self.write("nested/AGENTS.override.md", "y")
        self.assertEqual(linter.check_project_instruction_budget(child, self.workdir, 11), [])

    def test_codex_budget_checks_descendants_of_changed_root(self) -> None:
        self.write("AGENTS.md", "x" * 20000)
        self.write("nested/AGENTS.md", "x" * 10000)
        self.init_git()
        result = self.run_cli("AGENTS.md")
        self.assertEqual(result.returncode, 1)
        self.assertIn("project-instruction-byte-limit", result.stdout)

    def test_codex_budget_ignores_untracked_and_ignored_checkouts(self) -> None:
        self.write("AGENTS.md", "x" * 20000)
        self.write(".gitignore", ".worktrees/\n")
        self.init_git()
        self.write(".worktrees/other/AGENTS.md", "x" * 10000)
        for target in ("--all", "AGENTS.md"):
            with self.subTest(target=target):
                result = self.run_cli(target)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_codex_budget_checks_deleted_override_and_new_explicit_file(self) -> None:
        self.write("AGENTS.md", "x" * 20000)
        self.write("nested/AGENTS.md", "x" * 10000)
        override = self.write("nested/AGENTS.override.md", "small")
        self.init_git()
        override.unlink()
        result = self.run_cli("nested/AGENTS.override.md")
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("project-instruction-byte-limit", result.stdout)

        new_file = self.write("new/AGENTS.md", "x" * 10000)
        result = self.run_cli(str(new_file))
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("project-instruction-byte-limit", result.stdout)

    def test_config_line_limit_is_wired(self) -> None:
        linter = load_linter()
        path = self.write(".codex/config.toml", "model = \"gpt-5\"\n" * 301)

        violations = linter.lint_path(path, "config", linter.DEFAULT_RULES_BY_KIND["config"])

        self.assertEqual([violation.rule for violation in violations], ["config-line-limit"])
        self.assertIn("file is 301 lines (limit 300, over by 1)", violations[0].msg)
        self.assertIn("agent config files are read", violations[0].msg)

    def test_skill_description_counts_characters_not_words_or_bytes(self) -> None:
        linter = load_linter()
        for size in (250, 251):
            path = self.write(".agents/skills/demo/SKILL.md", f"---\ndescription: >-\n  {'é' * size}\n---\n")
            rules = [v.rule for v in linter.lint_path(path)]
            self.assertEqual(rules, [] if size == 250 else ["description-char-limit"])

        folded = self.write(
            ".agents/skills/folded/SKILL.md",
            f"---\ndescription: >-\n  {'a' * 125}\n\n  {'b' * 125}\n---\n",
        )
        violations = linter.lint_path(folded)
        self.assertEqual([v.rule for v in violations], ["description-char-limit"])
        self.assertIn("description is 251 characters", violations[0].msg)

        indented = self.write(
            ".agents/skills/indented/SKILL.md",
            f"---\ndescription: >-2\n    {'a' * 125}\n      {'b' * 125}\n---\n",
        )
        violations = linter.lint_path(indented)
        self.assertEqual([v.rule for v in violations], ["description-char-limit"])
        self.assertIn("description is 255 characters", violations[0].msg)

    def test_skill_budget_counts_block_scalar_after_internal_blank_line(self) -> None:
        for i in range(20):
            self.write(
                f".agents/skills/{i}/SKILL.md",
                f"---\nname: demo{i:02}\ndescription: >-\n  {'a' * 97}\n\n  {'b' * 97}\n---\n",
            )
        self.init_git()

        result = self.run_cli("--all")

        self.assertEqual(result.returncode, 1)
        self.assertIn("skills-total-char-budget", result.stdout)
        self.assertIn("4020 characters", result.stdout)

    def test_skill_budget_includes_tracked_siblings_and_explicit_new_skill(self) -> None:
        for i in range(20):
            self.write(f".agents/skills/{i}/SKILL.md", f"---\nname: demo{i:02}\ndescription: {'x' * 194}\n---\n")
        self.write("apps/backend/internal/office/configloader/skills/demo/SKILL.md", "---\nname: office\n---\n")
        self.init_git()
        new = self.write(".agents/skills/new/SKILL.md", "---\nname: 'new'\ndescription: >-\n  a\n  b\n---\n")
        self.assertEqual(self.run_cli("--all").returncode, 0)
        result = self.run_cli(str(new))
        self.assertEqual(result.returncode, 1)
        self.assertIn("skills-total-char-budget", result.stdout)
        self.assertIn("4006 characters", result.stdout)
        self.assertEqual(self.run_cli("--disable", "skills-total-char-budget", str(new)).returncode, 0)
        self.init_git()
        self.assertIn("skills-total-char-budget", self.run_cli("--all").stdout)

    def test_description_word_limit_supports_yaml_frontmatter(self) -> None:
        linter = load_linter()
        path = self.write(
            ".agents/skills/demo/SKILL.md",
            "---\n"
            "name: demo\n"
            "description: one two\n"
            "  three four\n"
            "---\n"
            "\n"
            "# Demo\n",
        )

        violations = linter.lint_path(path, "skill", {"description-word-limit": {"limit": 3}})

        self.assertEqual(len(violations), 1)
        self.assertEqual(violations[0].rule, "description-word-limit")
        self.assertEqual(violations[0].line, 1)
        self.assertIn("description is 4 words", violations[0].msg)

    def test_description_word_limit_ignores_yaml_block_scalar_markers(self) -> None:
        linter = load_linter()
        path = self.write(
            ".agents/skills/demo/SKILL.md",
            "---\n"
            "name: demo\n"
            "description: >\n"
            "  one two three four\n"
            "---\n",
        )

        violations = linter.lint_path(path, "skill", {"description-word-limit": {"limit": 3}})

        self.assertEqual(len(violations), 1)
        self.assertIn("description is 4 words", violations[0].msg)

    def test_description_word_limit_is_silent_when_metadata_missing_or_disabled(self) -> None:
        linter = load_linter()
        missing = self.write(".agents/skills/missing/SKILL.md", "# Missing\n")
        unclosed = self.write(".agents/skills/unclosed/SKILL.md", "---\ndescription: one two three\n")

        for path in (missing, unclosed):
            with self.subTest(path=path):
                self.assertEqual(linter.lint_path(path, "skill", {"description-word-limit": {"limit": 1}}), [])
                self.assertEqual(linter.lint_path(path, "skill", {"description-word-limit": {"limit": 0}}), [])

    def test_description_word_limit_supports_codex_toml_descriptions(self) -> None:
        linter = load_linter()
        path = self.write(
            ".codex/agents/qa.toml",
            'name = "qa"\n'
            'description = "Use when the user says \\"test it\\" before PRs."\n',
        )

        violations = linter.lint_path(path, "role-agent", {"description-word-limit": {"limit": 5}})

        self.assertEqual(len(violations), 1)
        self.assertEqual(violations[0].rule, "description-word-limit")
        self.assertIn("description is 9 words", violations[0].msg)

    def test_opt_in_line_scanners_report_expected_columns(self) -> None:
        linter = load_linter()
        path = self.write(
            "AGENTS.md",
            "ok\n"
            "bad \U0001f600 marker\n"
            "plain \u2014 dash\n"
            "\u8def see @./SKILL.md\n",
        )
        config = {
            "no-emoji": {},
            "no-em-dash": {},
            "no-at-dot-slash": {},
        }

        violations = linter.lint_path(path, "agent", config)

        self.assertEqual([violation.rule for violation in violations], ["no-emoji", "no-em-dash", "no-at-dot-slash"])
        self.assertIn('emoji "', violations[0].msg)
        self.assertIn("column 5", violations[0].msg)
        self.assertIn("column 7", violations[1].msg)
        self.assertIn("column 7", violations[2].msg)

    def test_description_when_supports_yaml_frontmatter_failures(self) -> None:
        linter = load_linter()
        missing_frontmatter = self.write(".agents/skills/a/SKILL.md", "# Missing\n")
        unclosed = self.write(".agents/skills/b/SKILL.md", "---\ndescription: Use when testing.\n")
        missing_description = self.write(".agents/skills/c/SKILL.md", "---\nname: c\n---\n")
        weak_description = self.write(".agents/skills/d/SKILL.md", "---\ndescription: General helper.\n---\n")

        cases = [
            (missing_frontmatter, "missing YAML frontmatter"),
            (unclosed, "frontmatter opens"),
            (missing_description, "has no `description:` field"),
            (weak_description, "lacks a routing phrase"),
        ]

        for path, expected in cases:
            with self.subTest(path=path):
                violations = linter.lint_path(path, "skill", {"description-when": {}})
                self.assertEqual(len(violations), 1)
                self.assertIn(expected, violations[0].msg)

    def test_description_when_supports_yaml_block_scalar_descriptions(self) -> None:
        linter = load_linter()
        valid = self.write(
            ".agents/skills/block/SKILL.md",
            "---\n"
            "name: block\n"
            "description: >\n"
            "  Use when testing. Do this.\n"
            "---\n",
        )
        empty = self.write(
            ".agents/skills/empty/SKILL.md",
            "---\n"
            "name: empty\n"
            "description: >\n"
            "---\n",
        )

        self.assertEqual(linter.lint_path(valid, "skill", {"description-when": {}}), [])

        violations = linter.lint_path(empty, "skill", {"description-when": {}})
        self.assertEqual(len(violations), 1)
        self.assertIn("empty `description:` field", violations[0].msg)

    def test_description_when_supports_toml_failures(self) -> None:
        linter = load_linter()
        missing = self.write(".codex/agents/missing.toml", 'name = "missing"\n')
        weak = self.write(".codex/agents/weak.toml", 'description = "General helper."\n')
        quoted = self.write(".codex/agents/quoted.toml", 'description = "Use when the user says \\"fix it\\"."\n')

        missing_violations = linter.lint_path(missing, "role-agent", {"description-when": {}})
        weak_violations = linter.lint_path(weak, "role-agent", {"description-when": {}})
        quoted_violations = linter.lint_path(quoted, "role-agent", {"description-when": {}})

        self.assertEqual(len(missing_violations), 1)
        self.assertIn('has no `description = "..."` field', missing_violations[0].msg)
        self.assertEqual(len(weak_violations), 1)
        self.assertIn("lacks a routing phrase", weak_violations[0].msg)
        self.assertEqual(quoted_violations, [])

    def test_toml_description_requires_parser(self) -> None:
        linter = load_linter()
        path = self.write(".codex/agents/qa.toml", 'description = "Use when testing."\n')
        original = linter.tomllib
        linter.tomllib = None
        try:
            with self.assertRaisesRegex(RuntimeError, "Python 3.11\\+ or the 'tomli' package"):
                linter.lint_path(path, "role-agent", {"description-word-limit": {"limit": 600}})
        finally:
            linter.tomllib = original

    def test_toml_description_rejects_malformed_toml(self) -> None:
        linter = load_linter()
        path = self.write(".codex/agents/broken.toml", 'description = "Use when broken.\n')

        with self.assertRaisesRegex(RuntimeError, "invalid TOML in harness file"):
            linter.lint_path(path, "role-agent", {"description-word-limit": {"limit": 600}})

    def test_description_when_uses_explicit_routing_phrases(self) -> None:
        linter = load_linter()
        weak = self.write(
            ".agents/skills/trigger/SKILL.md",
            "---\n"
            "description: This skill dispatches a trigger event to the runtime.\n"
            "---\n",
        )
        strong = self.write(
            ".agents/skills/trigger-on/SKILL.md",
            "---\n"
            "description: Trigger on task review requests. Do review setup.\n"
            "---\n",
        )

        self.assertEqual(len(linter.lint_path(weak, "skill", {"description-when": {}})), 1)
        self.assertEqual(linter.lint_path(strong, "skill", {"description-when": {}}), [])

    def test_codex_config_skips_description_when(self) -> None:
        linter = load_linter()
        config = self.write(".codex/config.toml", 'model = "gpt-5"\n')

        self.assertEqual(linter.lint_path(config, "config", {"description-when": {}}), [])

    def test_cli_all_uses_tracked_files_and_skips_untracked(self) -> None:
        self.write("AGENTS.md", "ok\n")
        self.write(".agents/skills/demo/SKILL.md", "line\n" * 501)
        self.init_git()
        self.write(".agents/skills/untracked/SKILL.md", "line\n" * 501)

        result = self.run_cli("--all")

        self.assertEqual(result.returncode, 1)
        self.assertIn(".agents/skills/demo/SKILL.md", result.stdout)
        self.assertNotIn("untracked", result.stdout)

    def test_cli_explicit_targets_disable_rules_and_recurse_without_symlink_dirs(self) -> None:
        self.write(".agents/skills/demo/SKILL.md", "line\n" * 501)
        linked_target = self.write("target/AGENTS.md", "line\n" * 301)
        link_dir = self.workdir / "mirror"
        try:
            os.symlink(linked_target.parent, link_dir)
        except OSError:
            link_dir = None

        disabled = self.run_cli("--disable", "skill-line-limit", ".agents/skills/demo/SKILL.md")
        self.assertEqual(disabled.returncode, 0, disabled.stdout + disabled.stderr)

        recursive = self.run_cli(".")
        self.assertEqual(recursive.returncode, 1)
        if link_dir is not None:
            self.assertNotIn("mirror/AGENTS.md", recursive.stdout)

    def test_cli_explicit_targets_can_enable_opt_in_rules(self) -> None:
        self.write("AGENTS.md", "plain \u2014 dash\n")

        default = self.run_cli("AGENTS.md")
        enabled = self.run_cli("--enable", "no-em-dash", "AGENTS.md")
        unknown = self.run_cli("--enable", "not-a-rule", "AGENTS.md")

        self.assertEqual(default.returncode, 0, default.stdout + default.stderr)
        self.assertEqual(enabled.returncode, 1)
        self.assertIn("no-em-dash", enabled.stdout)
        self.assertEqual(unknown.returncode, 2)
        self.assertIn("unknown opt-in rule", unknown.stderr)

    def test_cli_reports_github_annotations(self) -> None:
        self.write("AGENTS.md", "line\n" * 301)
        env = {**self.env, "GITHUB_ACTIONS": "true"}
        result = subprocess.run(
            [sys.executable, str(SCRIPT), "AGENTS.md"],
            cwd=self.workdir,
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )

        self.assertEqual(result.returncode, 1)
        self.assertIn("::error file=AGENTS.md::", result.stdout)


class GitIsolationTest(unittest.TestCase):
    def test_lint_fixtures_leave_caller_untouched(self):
        cases = [
            [
                str(ROOT / ".github" / "scripts" / "lint-harness-files.test.py"),
                "HarnessLinterTest.test_cli_all_uses_tracked_files_and_skips_untracked",
            ],
            [
                "lint-spec-files.test.py",
                "SpecLinterTest.test_loads_the_previous_ceiling_from_git_history_and_flags_a_raise",
            ],
            ["-m", "unittest", "architecture_lint_tests.test_cli.CliTest"],
        ]
        for case in cases:
            for mode in ("checkout", "config"):
                with self.subTest(case=case, mode=mode), tempfile.TemporaryDirectory() as tmp:
                    self.check_caller(Path(tmp).resolve(), case, mode)

    def check_caller(self, root, case, mode):
        # Keep setup and readback independent of the helper under test.
        clean = {k: v for k, v in os.environ.items() if not k.upper().startswith("GIT_")}
        clean.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")

        def git(*args):
            return subprocess.check_output(["git", *args], cwd=root, env=clean)

        git("init", "-q")
        tracked = root / "caller.txt"
        tracked.write_text("base")
        git("add", ".")
        git("-c", "user.name=Caller", "-c", "user.email=caller@example.invalid", "commit", "-qm", "base")
        tracked.write_text("staged")
        git("add", ".")
        tracked.write_text("unstaged")
        metadata = root / ".git"

        def snapshot():
            return {
                "config": (metadata / "config").read_bytes(),
                "index": (metadata / "index").read_bytes(),
                "refs": git("show-ref", "--head"),
                "files": {p.name: p.read_bytes() for p in root.iterdir() if p != metadata},
                "root": git("rev-parse", "--show-toplevel"),
            }

        before = snapshot()
        with tempfile.TemporaryDirectory() as checkout:
            env = dict(clean, PYTHONPATH=str(ROOT / "scripts/architecture_lint_tests"))
            if mode == "checkout":
                env.update(GIT_DIR=str(metadata), GIT_WORK_TREE=checkout, GIT_INDEX_FILE=str(metadata / "index"))
            else:
                env.update(GIT_CONFIG_COUNT="1", GIT_CONFIG_KEY_0="core.worktree", GIT_CONFIG_VALUE_0=checkout)
            run = subprocess.run(
                [sys.executable, *case], cwd=ROOT / "scripts", env=env, capture_output=True, text=True
            )
        after = snapshot()
        self.assertEqual([key for key in before if before[key] != after[key]], [], run.stderr)
        self.assertEqual(run.returncode, 0, run.stderr)


if __name__ == "__main__":
    unittest.main()
