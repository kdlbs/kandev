#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
OVERLAY_DIR="$BACKEND_DIR/.build/controlled-sprites-upload"
OUTPUT_BINARY="${1:-$BACKEND_DIR/bin/kandev-e2e-controlled-sprites-upload}"

mkdir -p "$OVERLAY_DIR" "$(dirname "$OUTPUT_BINARY")"
python3 "$SCRIPT_DIR/generate-e2e-controlled-sprites-upload-overlay.py" --output-dir "$OVERLAY_DIR"

cd "$BACKEND_DIR"
go build \
  -p 1 \
  -trimpath \
  -tags fts5 \
  -overlay="$OVERLAY_DIR/overlay.json" \
  -o "$OUTPUT_BINARY" \
  ./cmd/kandev

printf 'backend_binary=%s\n' "$OUTPUT_BINARY"
printf 'go_overlay=%s\n' "$OVERLAY_DIR/overlay.json"
