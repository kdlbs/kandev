import importlib.util
import io
import json
from pathlib import Path
import subprocess
import unittest


SCRIPT = Path(__file__).with_name("claude-post-pr-review.py")
SPEC = importlib.util.spec_from_file_location("claude_post_pr_review", SCRIPT)
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)

HEAD = "a" * 40
HEAD_B = "b" * 40


def environment(head=HEAD):
    return {
        "GITHUB_REPOSITORY": "kdlbs/kandev",
        "CLAUDE_REVIEW_PR_NUMBER": "42",
        "CLAUDE_REVIEW_HEAD_SHA": head,
    }


def review():
    return {
        "body": "Found one issue that should be corrected.",
        "comments": [{
            "path": "apps/backend/example.go",
            "line": 12,
            "side": "RIGHT",
            "body": "This branch leaves the request unresolved.",
        }],
    }


class ClaudeReviewPostingTests(unittest.TestCase):
    def test_posts_one_review_pinned_to_the_verified_head(self):
        calls = []

        def fake_run(command, **kwargs):
            calls.append((command, kwargs))
            if "--method" in command:
                return subprocess.CompletedProcess(command, 0)
            return subprocess.CompletedProcess(command, 0, stdout=f"{HEAD}\n")

        posted, current = MODULE.post_review(review(), environment(), fake_run)

        self.assertTrue(posted)
        self.assertEqual(current, HEAD)
        self.assertEqual(len(calls), 2)
        self.assertEqual(calls[0][0][2], "repos/kdlbs/kandev/pulls/42")
        self.assertEqual(calls[1][0][1:4], ["api", "--method", "POST"])
        payload = json.loads(calls[1][1]["input"])
        self.assertEqual(payload["commit_id"], HEAD)
        self.assertEqual(payload["event"], "COMMENT")
        self.assertEqual(payload["comments"][0]["path"], "apps/backend/example.go")

    def test_head_movement_after_preparation_stops_before_posting(self):
        calls = []

        def fake_run(command, **kwargs):
            calls.append(command)
            return subprocess.CompletedProcess(command, 0, stdout=f"{HEAD_B}\n")

        posted, current = MODULE.post_review(review(), environment(), fake_run)

        self.assertFalse(posted)
        self.assertEqual(current, HEAD_B)
        self.assertEqual(len(calls), 1)
        self.assertNotIn("POST", calls[0])

    def test_cli_reports_a_superseded_review_without_a_post(self):
        calls = []
        summary = io.StringIO()
        stdout = io.StringIO()

        def fake_run(command, **kwargs):
            calls.append(command)
            return subprocess.CompletedProcess(command, 0, stdout=f"{HEAD_B}\n")

        result = MODULE.main(
            io.StringIO(json.dumps(review())),
            stdout=stdout,
            env={**environment(), "GITHUB_STEP_SUMMARY": str(Path("/dev/null"))},
            run=fake_run,
        )

        self.assertEqual(result, 0)
        self.assertIn("was superseded by", stdout.getvalue())
        self.assertEqual(len(calls), 1)

    def test_rejects_unsafe_comment_paths_before_checking_or_posting(self):
        calls = []

        def fake_run(command, **kwargs):
            calls.append(command)
            return subprocess.CompletedProcess(command, 0, stdout=f"{HEAD}\n")

        unsafe = review()
        unsafe["comments"][0]["path"] = "../outside.go"

        with self.assertRaisesRegex(ValueError, "path is unsafe"):
            MODULE.post_review(unsafe, environment(), fake_run)
        self.assertEqual(calls, [])


if __name__ == "__main__":
    unittest.main()
