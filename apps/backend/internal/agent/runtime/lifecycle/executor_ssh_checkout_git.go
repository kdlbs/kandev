package lifecycle

// The SSH prepare scripts select a repository's Git object format from the
// exact target ref before in-place initialization. A host default can differ
// from the remote: fetching a SHA-256 commit into a SHA-1 repository fails with
// "mismatched algorithms". ls-remote uses the same credential context as the
// fetch, and its output stays inside the remote process.
const sshPOSIXObjectFormatHelpers = `
# ---- Git object format helpers ----
# The exact remote ref selects the repository format before in-place
# initialization. ls-remote output is parsed without a pipeline so its exit
# status stays available under every supported shell.
kandev_probe_object_format() {
  required_object_format=
  kandev_probe_want=$2
  kandev_probe_status=0
  kandev_probe_output=$(git -C "$workspace" ls-remote --exit-code --refs -- "$1" "$2" 2>/dev/null) || kandev_probe_status=$?
  [ "$kandev_probe_status" -eq 0 ] || return "$kandev_probe_status"
  # ls-remote prints one tab-separated pair per matching ref. Patterns match
  # suffixes, so keep only the exact case-sensitive ref and reject malformed
  # rows instead of the whole successful query.
  kandev_probe_oid=
  kandev_probe_matches=0
  kandev_probe_malformed=0
  while IFS= read -r kandev_probe_line; do
    [ -n "$kandev_probe_line" ] || continue
    kandev_probe_row_oid=${kandev_probe_line%%[[:space:]]*}
    kandev_probe_row_ref=${kandev_probe_line#*[[:space:]]}
    case "$kandev_probe_row_oid" in
      *[!0-9a-f]*) kandev_probe_malformed=1; continue ;;
    esac
    case "${#kandev_probe_row_oid}" in
      40|64) ;;
      *) kandev_probe_malformed=1; continue ;;
    esac
    if [ -z "$kandev_probe_row_ref" ] || [ "$kandev_probe_row_ref" = "$kandev_probe_line" ]; then
      kandev_probe_malformed=1
      continue
    fi
    case "$kandev_probe_row_ref" in
      *[[:space:]]*) kandev_probe_malformed=1; continue ;;
    esac
    if [ "$kandev_probe_row_ref" = "$kandev_probe_want" ]; then
      kandev_probe_matches=$((kandev_probe_matches + 1))
      kandev_probe_oid=$kandev_probe_row_oid
    fi
  done <<EOF
$kandev_probe_output
EOF
  [ "$kandev_probe_malformed" -eq 0 ] || return 1
  # A successful query with only suffix rows means the exact ref is missing.
  [ "$kandev_probe_matches" -gt 0 ] || return 2
  [ "$kandev_probe_matches" -eq 1 ] || return 1
  case "${#kandev_probe_oid}" in
    40) required_object_format=sha1 ;;
    64) required_object_format=sha256 ;;
    *) return 1 ;;
  esac
}

kandev_init_repository() {
  case "${1:-}" in
    sha256) git init -q --object-format=sha256 "$workspace" ;;
    *) GIT_DEFAULT_HASH=sha1 git init -q "$workspace" ;;
  esac
}

kandev_report_fetch_failure() {
  if kandev_probe_object_format "$1" "$2"; then
    kandev_local_status=0
    kandev_local_format=$(git -C "$workspace" rev-parse --show-object-format 2>/dev/null) || kandev_local_status=$?
    case "$kandev_local_format" in
      sha1|sha256) ;;
      *) kandev_local_status=1 ;;
    esac
    if [ "$kandev_local_status" -eq 0 ] && [ "$kandev_local_format" != "$required_object_format" ]; then
      if [ "${4:-}" = fresh ]; then
        echo "kandev: retained checkout uses $kandev_local_format but the $3 requires $required_object_format; start a fresh task workspace" >&2
      else
        echo "kandev: retained checkout uses $kandev_local_format but the $3 requires $required_object_format" >&2
      fi
      return 0
    fi
    echo "kandev: $3 is unavailable" >&2
    return 0
  else
    kandev_probe_failure_status=$?
  fi
  if [ "$kandev_probe_failure_status" -eq 2 ]; then
    echo "kandev: $3 is missing" >&2
  else
    echo "kandev: $3 is unavailable" >&2
  fi
}
`

// sshWindowsObjectFormatHelpers is the PowerShell form of the same contract.
// It keeps native Git output inside the remote process and restores any
// GIT_DEFAULT_HASH value after a SHA-1 initialization.
const sshWindowsObjectFormatHelpers = `# ---- Git object format helpers ----
function Get-KandevRemoteObjectFormat {
  param([string]$Workspace, [string]$Remote, [string]$Ref)
  $script:__kProbeStatus = 0
  $script:__kProbeWorkspace = $Workspace
  $script:__kProbeRemote = $Remote
  $script:__kProbeRef = $Ref
  $output = @(Invoke-KandevNative { & git -C $script:__kProbeWorkspace ls-remote --exit-code --refs -- $script:__kProbeRemote $script:__kProbeRef 2>$null })
  $script:__kProbeStatus = $LASTEXITCODE
  if ($script:__kProbeStatus -ne 0) { return '' }
  $exactMatches = 0
  $oid = ''
  $malformed = $false
  foreach ($raw in $output) {
    $line = ([string]$raw).Trim()
    if (-not $line) { continue }
    $tab = $line.IndexOf([char]9)
    if ($tab -lt 1) { $malformed = $true; continue }
    $rowOid = $line.Substring(0, $tab)
    $rowRef = $line.Substring($tab + 1)
    if (($rowOid -cnotmatch '^[0-9a-f]{40}$') -and ($rowOid -cnotmatch '^[0-9a-f]{64}$')) {
      $malformed = $true
      continue
    }
    if (-not $rowRef -or ($rowRef.IndexOf([char]9) -ge 0) -or ($rowRef.IndexOf(' ') -ge 0)) {
      $malformed = $true
      continue
    }
    if ($rowRef -ceq $Ref) {
      $exactMatches++
      $oid = $rowOid
    }
  }
  if ($malformed) { $script:__kProbeStatus = 1; return '' }
  if ($exactMatches -eq 0) { $script:__kProbeStatus = 2; return '' }
  if ($exactMatches -ne 1) { $script:__kProbeStatus = 1; return '' }
  if ($oid.Length -eq 40) { return 'sha1' }
  return 'sha256'
}

function Initialize-KandevRepository {
  param([string]$Workspace, [string]$Format)
  if ($Format -eq 'sha256') {
    & git init -q --object-format=sha256 $Workspace
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    return
  }
  $__kPreviousDefaultHash = $env:GIT_DEFAULT_HASH
  $env:GIT_DEFAULT_HASH = 'sha1'
  try {
    & git init -q $Workspace
  } finally {
    if ($null -eq $__kPreviousDefaultHash) {
      Remove-Item Env:GIT_DEFAULT_HASH -ErrorAction SilentlyContinue
    } else {
      $env:GIT_DEFAULT_HASH = $__kPreviousDefaultHash
    }
  }
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

function Write-KandevFetchFailure {
  param([string]$Workspace, [string]$Remote, [string]$Ref, [string]$Label, [switch]$NoFreshWorkspace)
  $required = Get-KandevRemoteObjectFormat -Workspace $Workspace -Remote $Remote -Ref $Ref
  if ($script:__kProbeStatus -eq 0) {
    $script:__kProbeWorkspace = $Workspace
    $local = (Invoke-KandevNative { & git -C $script:__kProbeWorkspace rev-parse --show-object-format 2>$null } | Out-String).Trim()
    $localValid = (($LASTEXITCODE -eq 0) -and (($local -ceq 'sha1') -or ($local -ceq 'sha256')))
    if ($localValid -and ($local -cne $required)) {
      $message = "kandev: retained checkout uses $local but the $Label requires $required"
      if (-not $NoFreshWorkspace) { $message += '; start a fresh task workspace' }
      throw $message
    }
    throw "kandev: $Label is unavailable"
  }
  if ($script:__kProbeStatus -eq 2) {
    throw "kandev: $Label is missing"
  }
  throw "kandev: $Label is unavailable"
}
`
