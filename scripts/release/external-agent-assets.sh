#!/usr/bin/env bash
# Stage or verify the release-matched external agent skill and OpenAPI assets.
#
# Usage:
#   external-agent-assets.sh stage --source DIR --output DIR
#   external-agent-assets.sh verify --source DIR --assets-dir DIR
#
# A source without either external agent input is a historical tag: stage
# succeeds without producing assets, and verify accepts an asset set without
# them. A source with only one of the two inputs is incomplete and fails.
set -euo pipefail

usage() {
  printf '%s\n' \
    "usage: external-agent-assets.sh stage --source DIR --output DIR" \
    "       external-agent-assets.sh verify --source DIR --assets-dir DIR" >&2
  exit 2
}

die() {
  printf 'external-agent-assets: %s\n' "$*" >&2
  exit 1
}

command="${1:-}"
if [ "$command" != "stage" ] && [ "$command" != "verify" ]; then usage; fi
shift
source_dir=""
output_dir=""
assets_dir=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --source) source_dir="${2:-}"; shift 2 ;;
    --output) output_dir="${2:-}"; shift 2 ;;
    --assets-dir) assets_dir="${2:-}"; shift 2 ;;
    *) usage ;;
  esac
done
[ -n "$source_dir" ] || usage
source_dir="$(cd "$source_dir" && pwd)"

skill_dir="$source_dir/skills/kandev-external"
schema_file="$source_dir/apps/backend/internal/externalagent/apiv1/openapi.yaml"
skill_md="$skill_dir/SKILL.md"
api_md="$skill_dir/references/api.md"

has_skill=false
has_schema=false
[ -f "$skill_md" ] && [ -f "$api_md" ] && has_skill=true
[ -f "$schema_file" ] && has_schema=true
if [ "$has_skill" != "$has_schema" ]; then
  die "source has only one external agent input; skill and schema must be added together"
fi

verify_archive() {
  archive="$1"
  root="$2"
  standalone="$3"
  entries="$(unzip -Z1 "$archive" | LC_ALL=C sort)"
  expected="$(printf '%s\n' \
    'kandev-external/' \
    'kandev-external/SKILL.md' \
    'kandev-external/references/' \
    'kandev-external/references/api.md' \
    'kandev-external/references/openapi.yaml')"
  [ "$entries" = "$expected" ] || die "unexpected skill archive layout"
  [ -f "$root/kandev-external/SKILL.md" ] || die "skill archive is missing SKILL.md"
  [ -f "$root/kandev-external/references/api.md" ] || die "skill archive is missing references/api.md"
  [ -f "$root/kandev-external/references/openapi.yaml" ] || die "skill archive is missing references/openapi.yaml"
  cmp -s "$standalone" "$root/kandev-external/references/openapi.yaml" || \
    die "standalone schema differs from the archive schema"
}

if [ "$command" = "stage" ]; then
  [ -n "$output_dir" ] || usage
  mkdir -p "$output_dir"
  rm -f "$output_dir/kandev-external-skill.zip" \
    "$output_dir/kandev-external-skill.zip.sha256" \
    "$output_dir/kandev-external-openapi.yaml" \
    "$output_dir/kandev-external-openapi.yaml.sha256"
  if [ "$has_skill" = false ]; then
    printf 'external-agent-assets: source has no external agent assets; skipping historical tag\n'
    exit 0
  fi
  staging="$(mktemp -d)"
  trap 'rm -rf "$staging"' EXIT
  mkdir -p "$staging/kandev-external/references"
  cp "$skill_md" "$staging/kandev-external/SKILL.md"
  cp "$api_md" "$staging/kandev-external/references/api.md"
  cp "$schema_file" "$staging/kandev-external/references/openapi.yaml"
  python3 - "$staging" "$output_dir/kandev-external-skill.zip" <<'PY'
import os
import sys
import zipfile

root, destination = sys.argv[1:]
entries = [
    ("kandev-external/", None),
    ("kandev-external/SKILL.md", "kandev-external/SKILL.md"),
    ("kandev-external/references/", None),
    ("kandev-external/references/api.md", "kandev-external/references/api.md"),
    ("kandev-external/references/openapi.yaml", "kandev-external/references/openapi.yaml"),
]
with zipfile.ZipFile(destination, "w", zipfile.ZIP_DEFLATED) as archive:
    for name, relative in entries:
        info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.external_attr = (0o40755 if relative is None else 0o100644) << 16
        data = b"" if relative is None else open(os.path.join(root, relative), "rb").read()
        archive.writestr(info, data)
PY
  cp "$schema_file" "$output_dir/kandev-external-openapi.yaml"
  verify_archive "$output_dir/kandev-external-skill.zip" "$staging" "$output_dir/kandev-external-openapi.yaml"
  (cd "$output_dir" && sha256sum kandev-external-skill.zip > kandev-external-skill.zip.sha256)
  (cd "$output_dir" && sha256sum kandev-external-openapi.yaml > kandev-external-openapi.yaml.sha256)
  exit 0
fi

[ -n "$assets_dir" ] || usage
assets_dir="$(cd "$assets_dir" && pwd)"
zip_file="$assets_dir/kandev-external-skill.zip"
yaml_file="$assets_dir/kandev-external-openapi.yaml"
if [ ! -f "$zip_file" ] && [ ! -f "$yaml_file" ]; then
  if [ "$has_skill" = false ]; then
    printf 'external-agent-assets: no published external agent assets; historical tag accepted\n'
    exit 0
  fi
  die "published release is missing external agent assets"
fi
[ -f "$zip_file" ] || die "missing kandev-external-skill.zip"
[ -f "$yaml_file" ] || die "missing kandev-external-openapi.yaml"
[ -f "$zip_file.sha256" ] || die "missing kandev-external-skill.zip.sha256"
[ -f "$yaml_file.sha256" ] || die "missing kandev-external-openapi.yaml.sha256"
(cd "$assets_dir" && sha256sum -c kandev-external-skill.zip.sha256 >/dev/null)
(cd "$assets_dir" && sha256sum -c kandev-external-openapi.yaml.sha256 >/dev/null)

extracted="$(mktemp -d)"
trap 'rm -rf "$extracted"' EXIT
unzip -q "$zip_file" -d "$extracted"
verify_archive "$zip_file" "$extracted" "$yaml_file"
if [ "$has_skill" = true ]; then
  cmp -s "$skill_md" "$extracted/kandev-external/SKILL.md" || die "published SKILL.md differs from tagged source"
  cmp -s "$api_md" "$extracted/kandev-external/references/api.md" || die "published API reference differs from tagged source"
  cmp -s "$schema_file" "$extracted/kandev-external/references/openapi.yaml" || die "published archive schema differs from tagged source"
  cmp -s "$schema_file" "$yaml_file" || die "published standalone schema differs from tagged source"
fi
