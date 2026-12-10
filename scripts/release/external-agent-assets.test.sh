#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
packager="$root/scripts/release/external-agent-assets.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source="$work/source"
mkdir -p "$source/skills/kandev-external/references" "$source/apps/backend/internal/externalagent/apiv1"
printf '# Skill\n' > "$source/skills/kandev-external/SKILL.md"
printf '# API\n' > "$source/skills/kandev-external/references/api.md"
printf 'openapi: 3.0.3\n' > "$source/apps/backend/internal/externalagent/apiv1/openapi.yaml"

out="$work/out"
bash "$packager" stage --source "$source" --output "$out" >/dev/null
for file in kandev-external-skill.zip kandev-external-skill.zip.sha256 \
  kandev-external-openapi.yaml kandev-external-openapi.yaml.sha256; do
  [ -s "$out/$file" ] || { echo "missing staged asset: $file" >&2; exit 1; }
done
(cd "$out" && sha256sum -c kandev-external-skill.zip.sha256 >/dev/null)
(cd "$out" && sha256sum -c kandev-external-openapi.yaml.sha256 >/dev/null)
bash "$packager" verify --source "$source" --assets-dir "$out" >/dev/null

# Regeneration is byte-identical.
out2="$work/out2"
bash "$packager" stage --source "$source" --output "$out2" >/dev/null
cmp -s "$out/kandev-external-skill.zip" "$out2/kandev-external-skill.zip" || {
  echo "skill archive is not deterministic" >&2
  exit 1
}
cmp -s "$out/kandev-external-openapi.yaml" "$out2/kandev-external-openapi.yaml" || {
  echo "standalone schema changed" >&2
  exit 1
}

# An incomplete pair is rejected.
partial="$work/partial"
mkdir -p "$partial/apps/backend/internal/externalagent/apiv1"
cp "$source/apps/backend/internal/externalagent/apiv1/openapi.yaml" \
  "$partial/apps/backend/internal/externalagent/apiv1/openapi.yaml"
if bash "$packager" stage --source "$partial" --output "$work/partial-out" >/dev/null 2>&1; then
  echo "incomplete external agent input must fail" >&2
  exit 1
fi

# A historical tag without either input is accepted.
historic="$work/historic"
mkdir -p "$historic"
bash "$packager" stage --source "$historic" --output "$work/historic-out" >/dev/null
[ ! -e "$work/historic-out/kandev-external-skill.zip" ] || {
  echo "historical tag must not stage external assets" >&2
  exit 1
}
bash "$packager" verify --source "$historic" --assets-dir "$work/historic-out" >/dev/null

# Tampered published contents fail verification.
tampered="$work/tampered"
cp -r "$out" "$tampered"
printf 'tampered\n' >> "$tampered/kandev-external-openapi.yaml"
(cd "$tampered" && sha256sum kandev-external-openapi.yaml > kandev-external-openapi.yaml.sha256)
if bash "$packager" verify --source "$source" --assets-dir "$tampered" >/dev/null 2>&1; then
  echo "tampered published schema must fail" >&2
  exit 1
fi

echo "external-agent-assets: ok"
