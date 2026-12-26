#!/usr/bin/env python3
"""Post one Claude review only while its prepared PR head is still current."""

from __future__ import annotations

import json
import os
from pathlib import PurePosixPath
import re
import subprocess
import sys
from typing import Any, Callable


MAX_BODY_LENGTH = 65_000
MAX_COMMENTS = 50


def required_identity(env: dict[str, str]) -> tuple[str, int, str]:
    repository = env.get("GITHUB_REPOSITORY", "")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository):
        raise ValueError("GITHUB_REPOSITORY is invalid")
    pull_number = env.get("CLAUDE_REVIEW_PR_NUMBER", "")
    if not re.fullmatch(r"[1-9][0-9]*", pull_number):
        raise ValueError("CLAUDE_REVIEW_PR_NUMBER is invalid")
    expected_head = env.get("CLAUDE_REVIEW_HEAD_SHA", "")
    if not re.fullmatch(r"[0-9a-f]{40}", expected_head):
        raise ValueError("CLAUDE_REVIEW_HEAD_SHA is invalid")
    return repository, int(pull_number), expected_head


def safe_path(value: Any) -> bool:
    if not isinstance(value, str) or not value or "\0" in value or "\\" in value or value.startswith("/"):
        return False
    path = PurePosixPath(value)
    return value == path.as_posix() and all(part not in ("", ".", "..") for part in path.parts)


def validate_review(value: Any) -> dict[str, Any]:
    if not isinstance(value, dict) or set(value) != {"body", "comments"}:
        raise ValueError("review payload requires only body and comments")
    body = value["body"]
    comments = value["comments"]
    if not isinstance(body, str) or not body.strip() or len(body) > MAX_BODY_LENGTH:
        raise ValueError("review body must be non-empty and within the size limit")
    if not isinstance(comments, list) or len(comments) > MAX_COMMENTS:
        raise ValueError("review comments must be a list within the size limit")
    checked_comments = []
    for comment in comments:
        if not isinstance(comment, dict) or set(comment) != {"path", "line", "side", "body"}:
            raise ValueError("each review comment requires path, line, side and body")
        if not safe_path(comment["path"]):
            raise ValueError("review comment path is unsafe")
        if not isinstance(comment["line"], int) or isinstance(comment["line"], bool) or comment["line"] < 1:
            raise ValueError("review comment line is invalid")
        if comment["side"] not in ("LEFT", "RIGHT"):
            raise ValueError("review comment side is invalid")
        if not isinstance(comment["body"], str) or not comment["body"].strip() or len(comment["body"]) > MAX_BODY_LENGTH:
            raise ValueError("review comment body must be non-empty and within the size limit")
        checked_comments.append({
            "path": comment["path"],
            "line": comment["line"],
            "side": comment["side"],
            "body": comment["body"],
        })
    return {"body": body, "comments": checked_comments}


def post_review(
    review: dict[str, Any],
    env: dict[str, str],
    run: Callable[..., Any] = subprocess.run,
) -> tuple[bool, str]:
    repository, pull_number, expected_head = required_identity(env)
    checked = validate_review(review)
    endpoint = f"repos/{repository}/pulls/{pull_number}"
    try:
        current = run(
            ["gh", "api", endpoint, "--jq", ".head.sha"],
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=30,
            check=True,
            env=env,
        ).stdout.strip()
    except (OSError, subprocess.SubprocessError) as error:
        raise ValueError("unable to verify the current PR head; no review was posted") from error
    if not re.fullmatch(r"[0-9a-f]{40}", current):
        raise ValueError("GitHub returned an invalid current PR head; no review was posted")
    if current != expected_head:
        return False, current

    payload = {
        "commit_id": expected_head,
        "event": "COMMENT",
        "body": checked["body"],
        "comments": checked["comments"],
    }
    try:
        run(
            ["gh", "api", "--method", "POST", f"{endpoint}/reviews", "--input", "-"],
            input=json.dumps(payload, ensure_ascii=False),
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=30,
            check=True,
            env=env,
        )
    except (OSError, subprocess.SubprocessError) as error:
        raise ValueError("GitHub could not post the review") from error
    return True, current


def main(
    stdin=sys.stdin,
    stdout=sys.stdout,
    stderr=sys.stderr,
    env=os.environ,
    run: Callable[..., Any] = subprocess.run,
) -> int:
    try:
        review = json.load(stdin)
        posted, current = post_review(review, dict(env), run)
        if not posted:
            _, pull_number, expected_head = required_identity(dict(env))
            message = f"PR #{pull_number} review for {expected_head} was superseded by {current}; no review was posted."
            stdout.write(f"::notice::{message}\n")
            summary_path = env.get("GITHUB_STEP_SUMMARY")
            if summary_path:
                with open(summary_path, "a", encoding="utf-8") as summary:
                    summary.write(f"## Review superseded\n\n{message}\n")
            return 0
        stdout.write("Review posted on the verified current PR head.\n")
        return 0
    except (json.JSONDecodeError, ValueError) as error:
        stderr.write(f"{error}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
