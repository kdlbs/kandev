#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_ROOT="$(cd "$BACKEND_DIR/../.." && pwd)"
EVIDENCE_DIR="$REPO_ROOT/docs/plans/remote-executor-experience/evidence/task-02-controlled-sprites-upload-overlay-build"
OUTPUT_BINARY="${1:-$BACKEND_DIR/bin/kandev-e2e-controlled-sprites-upload}"

mkdir -p "$EVIDENCE_DIR" "$(dirname "$OUTPUT_BINARY")"
python3 "$SCRIPT_DIR/generate-e2e-controlled-sprites-upload-overlay.py" --output-dir "$EVIDENCE_DIR"

GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50 go build \
  -p 1 \
  -trimpath \
  -tags fts5 \
  -overlay="$EVIDENCE_DIR/overlay.json" \
  -o "$OUTPUT_BINARY" \
  ./cmd/kandev

printf 'backend_binary=%s\n' "$OUTPUT_BINARY"
printf 'go_overlay=%s\n' "$EVIDENCE_DIR/overlay.json"
