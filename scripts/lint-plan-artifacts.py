"""Keep new plan evidence small and textual, without reading working copies."""

import argparse
import os
import re
import subprocess
import sys

LIMIT = 1024 * 1024
ARTIFACTS = set("""
    png apng jpg jpeg gif webp svg svgz avif heic heif bmp tiff tif ico jxl
    mp4 m4v mov webm mkv avi mpg mpeg ogv wmv flv
    mp3 wav ogg opus m4a aac flac
    zip tar gz tgz bz2 tbz2 xz txz zst 7z rar jar
""".split())
SIGNATURES = (b"GIF87a", b"GIF89a", b"OggS", b"fLaC", b"PK\x03\x04",
              b"\x1f\x8b", b"\x89PNG", b"\xff\xd8\xff", b"\x1aE\xdf\xa3")
XML_HEADER = re.compile(r"\s*(?:<\?.*?\?>|<!--.*?-->|<!DOCTYPE\s+svg[^>]*>)", re.IGNORECASE | re.DOTALL)
SVG = re.compile(r"\s*<(?:[\w.-]+:)?svg(?=[\s/>])", re.IGNORECASE)


def git(*args):
    return subprocess.check_output(["git", *args])


def violation(path, mode, oid):
    if mode not in (b"100644", b"100755"):
        return "not a regular file"
    _, dot, suffix = os.path.basename(path).rpartition(".")
    if dot and suffix.lower() in ARTIFACTS:
        return "media or archive"
    size = int(git("cat-file", "-s", oid))
    if size > LIMIT:
        return f"{size} bytes exceeds {LIMIT}-byte limit"
    data = git("cat-file", "blob", oid)
    if data.startswith(SIGNATURES) or (data.startswith(b"RIFF") and data[8:12] in (b"WEBP", b"WAVE", b"AVI ")):
        return "media or archive content"
    try:
        text = data.decode("utf-8-sig")
    except UnicodeDecodeError:
        return "not UTF-8 text"
    if "\0" in text:
        return "binary content"
    start = 0
    while header := XML_HEADER.match(text, start):
        start = header.end()
    if SVG.match(text, start):
        return "SVG image"
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--staged", action="store_true", help="inspect the Git index")
    source.add_argument("--base", help="compare HEAD to this full base commit ID")
    args = parser.parse_args()
    if not args.staged and not re.fullmatch(r"[0-9a-f]{40}(?:[0-9a-f]{24})?", args.base):
        parser.error("--base requires a full commit SHA")
    revisions = ["--cached"] if args.staged else [args.base + "^{commit}", "HEAD"]
    raw = git("diff", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=none", "--diff-filter=d",
              "--no-ext-diff", "-z", *revisions, "--", ":(top)docs/plans/")
    fields = iter(raw.split(b"\0")[:-1])
    failed = False
    for header in fields:
        _, mode, _, oid, _ = header.split()
        path = os.fsdecode(next(fields))
        reason = violation(path, mode, oid)
        if reason:
            print(f"{path!r}: {reason}", file=sys.stderr)
            failed = True
    if failed:
        print("Unstage or remove plan artifacts. Keep summaries in docs/plans/ and use "
              "apps/web/.pr-assets/ for PR attachments.", file=sys.stderr)
    return int(failed)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except subprocess.CalledProcessError as error:
        sys.exit(f"Cannot inspect plan artifacts: {error}")
