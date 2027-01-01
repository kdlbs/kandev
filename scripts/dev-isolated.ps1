#Requires -Version 5.1
<#
.SYNOPSIS
  Launch a parallel, fully isolated kandev instance on Windows for debugging,
  without touching the user's live instance or production data.

.DESCRIPTION
  Windows/PowerShell equivalent of the Unix-only scripts/dev-isolated. It
  auto-picks non-colliding ports (scanning upward from a base and always
  skipping the well-known production ports), creates a throwaway KANDEV_HOME_DIR
  (fresh SQLite DB), builds the backend binaries if needed, launches the backend
  (and optionally the Vite dev frontend) with the `dev` profile + mock providers,
  waits for health, writes a pidfile, and prints the URLs, log paths, and the
  exact teardown command.

  A running kandev instance needs more than the `kandev` binary: the backend
  spawns `agentctl` to create executions, and the dev/mock profile launches
  `mock-agent`. This script ensures all of those exist before launching.

  Build strategy: when a (re)build is needed we run `make -C apps/backend build`,
  the canonical build path, with the correct flags/ldflags.

.PARAMETER Web
  Also start the Vite dev frontend (default: backend only).

.PARAMETER BackendPort
  Force the backend port (default: auto from base 48429).

.PARAMETER WebPort
  Force the web port (default: auto from base 47429).

.PARAMETER WebHost
  Host interface the Vite dev server binds to (default: 127.0.0.1). Pass a
  different host, such as 0.0.0.0, only when remote access is required. The
  backend proxy uses this host, and the browser still opens the backend URL.

.PARAMETER AgentctlPort
  Force an available agentctl base in the 200-port slot sequence starting at
  49429 (default: first available slot).

.PARAMETER NoBuild
  Do not (re)build; require kandev + agentctl + mock-agent + winjob to already exist.

.PARAMETER Install
  Run `make install` (backend deps + pnpm install + playwright browsers) before
  building/launching, for clean checkouts. Requires Git Bash on Windows.

.PARAMETER CopyDb
  Seed the isolated DB from an existing kandev.db (copied, never the original)
  instead of starting empty.

.PARAMETER Timeout
  Health-wait timeout in seconds (default: 60).

.PARAMETER HomeDir
  Isolated KANDEV_HOME_DIR (default: a unique
  %USERPROFILE%\.kandev-test-<port>-<id> directory). The script
  refuses a value that resolves inside a live Kandev home, through a symbolic
  link or junction, or inside a git workspace. Existing git configuration and
  -CopyDb destination files are never replaced.

.EXAMPLE
  scripts\dev-isolated.ps1

.EXAMPLE
  scripts\dev-isolated.ps1 -Web -Timeout 120

.NOTES
  Teardown (printed again at the end):
    scripts\kandev-kill.ps1 -Pidfile <pidfile> -Yes
#>
[CmdletBinding()]
param(
  [switch]$Web,
  [switch]$NoBuild,
  [switch]$Install,
  [string]$CopyDb,
  [int]$Timeout = 60,
  [int]$BackendPort,
  [int]$WebPort,
  [ValidateNotNullOrEmpty()]
  [ValidateScript({
    $address = $null
    return ([Net.IPAddress]::TryParse($_.Trim('[', ']'), [ref]$address) -or
      [Uri]::CheckHostName($_) -eq [UriHostNameType]::Dns)
  })]
  [string]$WebHost = '127.0.0.1',
  [int]$AgentctlPort,
  [string]$HomeDir
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$WebHost = $WebHost.Trim('[', ']')

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Split-Path -Parent $ScriptDir
Import-Module (Join-Path $ScriptDir 'isolated-instance.psm1') -Force
$ConfiguredProductionHome = $env:KANDEV_HOME_DIR
$BackendDir = Join-Path $RepoRoot 'apps\backend'
$BinDir = Join-Path $BackendDir 'bin'
$BackendBin = Join-Path $BinDir 'kandev.exe'
$AgentctlBin = Join-Path $BinDir 'agentctl.exe'
$MockAgentBin = Join-Path $BinDir 'mock-agent.exe'
$WinjobBin = Join-Path $BinDir 'winjob.exe'
$WebDir = Join-Path $RepoRoot 'apps\web'
$ViteCli = Join-Path $WebDir 'node_modules\vite\bin\vite.js'
$NodeModules = Join-Path $RepoRoot 'apps\node_modules'
$RequiredBins = @($BackendBin, $AgentctlBin, $MockAgentBin, $WinjobBin)

# The supervisor owns a kill-on-close Job Object; only its exact child can be
# adopted. ShellExecute gives the supervisor its own hidden console, while its
# native child writes directly to files rather than inheriting caller pipes.
function Start-IsolatedSupervisor {
  param([string]$Program, [string[]]$Arguments, [System.Collections.IDictionary]$Environment,
    [string]$WorkingDirectory, [string]$IdentityFile, [string]$OutLog, [string]$ErrLog)
  $parts = @('--isolated', $IdentityFile, $OutLog, $ErrLog, $Program) + $Arguments
  # These are file paths, fixed options, or validated host/port tokens. File
  # paths cannot contain quotes, and none of these arguments ends in a slash.
  $commandArguments = ($parts | ForEach-Object { '"' + $_ + '"' }) -join ' '
  return Invoke-WithIsolatedEnvironment -Environment $Environment -Action {
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = $WinjobBin
    $start.Arguments = $commandArguments
    $start.WorkingDirectory = $WorkingDirectory
    $start.UseShellExecute = $true
    $start.WindowStyle = [Diagnostics.ProcessWindowStyle]::Hidden
    [Diagnostics.Process]::Start($start)
  }
}

function Get-IsolatedProcessInfo {
  param($Supervisor, [string]$Program, [string]$IdentityFile)
  if ($Supervisor.HasExited -or -not (Test-Path -LiteralPath $IdentityFile)) { return $null }
  $identity = Get-Content -LiteralPath $IdentityFile -Raw | ConvertFrom-Json
  $info = Get-CimInstance Win32_Process -Filter "ProcessId = $([int]$identity.pid)" -ErrorAction SilentlyContinue
  if ($info -and $info.ParentProcessId -eq $Supervisor.Id -and
    [string]::Equals($info.ExecutablePath, $Program, [StringComparison]::OrdinalIgnoreCase) -and
    $info.CreationDate.ToUniversalTime().Ticks -eq [long]$identity.started_ticks) { return $info }
  return $null
}

function Write-IsolatedLogs {
  param([string]$OutLog, [string]$ErrLog)
  foreach ($log in @($ErrLog, $OutLog)) {
    if (Test-Path -LiteralPath $log) { Get-Content -LiteralPath $log -Tail 30 | Out-Host }
  }
}

function Assert-ControlActive {
  if ($env:KDEV_CONTROL_DIR -and (Test-Path -LiteralPath (Join-Path $env:KDEV_CONTROL_DIR 'cancel'))) {
    throw 'dev-isolated: control startup cancelled.'
  }
}

function Wait-IsolatedListener {
  param($Supervisor, [string]$Program, [string]$IdentityFile, [int]$Port,
    [string]$OutLog, [string]$ErrLog)
  $discoverDeadline = (Get-Date).AddSeconds($Timeout)
  while ((Get-Date) -lt $discoverDeadline) {
    Assert-ControlActive
    if ($Supervisor.HasExited) { break }
    $info = Get-IsolatedProcessInfo -Supervisor $Supervisor -Program $Program -IdentityFile $IdentityFile
    if ($info) {
      foreach ($connection in @(Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue)) {
        if ($connection.OwningProcess -eq $info.ProcessId) { return $info }
      }
    }
    Start-Sleep -Milliseconds 500
  }
  Write-IsolatedLogs -OutLog $OutLog -ErrLog $ErrLog
  throw "dev-isolated: cannot identify this launch's listener on port $Port within ${Timeout}s."
}

function Write-IsolatedMetadata {
  param([string]$Path, [string]$Value, [Text.Encoding]$Encoding = [Text.Encoding]::ASCII)
  # Do not replace, or later remove, a record belonging to another launch.
  $stream = [IO.File]::Open($Path, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::Read)
  $OwnedMetadata.Add($Path)
  try {
    $preamble = $Encoding.GetPreamble()
    $stream.Write($preamble, 0, $preamble.Length)
    $bytes = $Encoding.GetBytes($Value + [Environment]::NewLine)
    $stream.Write($bytes, 0, $bytes.Length)
  } finally { $stream.Dispose() }
}

function Stop-IsolatedSupervisor {
  param($Supervisor)
  if ($Supervisor -and -not $Supervisor.HasExited) {
    Stop-Process -InputObject $Supervisor -Force -ErrorAction SilentlyContinue
    if (-not $Supervisor.WaitForExit(5000)) { throw 'dev-isolated: supervisor did not stop within 5s.' }
  }
}

# Ports we must never reuse (the well-known production ports).
$GuardedPorts = @(38429, 37429, 39429)

# Isolated defaults — deliberately far from production.
$BackendBase = 48429
$WebBase = 47429
$AgentctlBase = 49429

function Test-GuardedPort {
  param([int]$Port)
  return ($GuardedPorts -contains $Port)
}

function Test-PortInUse {
  param([int]$Port)
  $conn = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue
  return ($null -ne $conn)
}

# Find a free port at or above $Base, never returning a guarded production port.
function Select-FreePort {
  param([int]$Base)
  $p = $Base
  while ($true) {
    if (-not (Test-GuardedPort -Port $p) -and -not (Test-PortInUse -Port $p)) {
      return $p
    }
    $p = $p + 1
    if ($p -gt ($Base + 500)) {
      throw "dev-isolated: could not find a free port near $Base"
    }
  }
}

# Reject an explicit port that would collide with the guarded production ports.
function Assert-NotGuarded {
  param([int]$Port, [string]$What)
  if (Test-GuardedPort -Port $Port) {
    throw "dev-isolated: $What port $Port is a guarded production port; refusing to launch an isolated instance on it."
  }
}

if ($BackendPort) { Assert-NotGuarded -Port $BackendPort -What 'backend' }
if ($WebPort) { Assert-NotGuarded -Port $WebPort -What 'web' }

$EffectiveBackendPort = if ($BackendPort) { $BackendPort } else { Select-FreePort -Base $BackendBase }
$EffectiveWebPort = if ($WebPort) { $WebPort } else { Select-FreePort -Base $WebBase }
$occupiedPorts = @(Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | ForEach-Object { [int]$_.LocalPort })
function Test-AgentctlPortBlock {
  param([int]$Base)
  if ($Base + 199 -gt 65535) { return $false }
  foreach ($port in (@($Base) + @(($Base + 100)..($Base + 199)))) {
    if ($GuardedPorts -contains $port -or $occupiedPorts -contains $port -or
      $port -eq $EffectiveBackendPort -or $port -eq $EffectiveWebPort) { return $false }
  }
  return $true
}

# Each agentctl base owns a disjoint 100-port instance range above it.
if ($AgentctlPort) {
  if (($AgentctlPort - $AgentctlBase) % 200 -ne 0 -or -not (Test-AgentctlPortBlock -Base $AgentctlPort)) {
    throw "dev-isolated: agentctl port must be an available 200-port slot starting at $AgentctlBase."
  }
  $EffectiveAgentctlPort = $AgentctlPort
} else {
  $EffectiveAgentctlPort = $AgentctlBase
  while (-not (Test-AgentctlPortBlock -Base $EffectiveAgentctlPort)) {
    $EffectiveAgentctlPort += 200
    if ($EffectiveAgentctlPort -gt ($AgentctlBase + 2000)) {
      throw "dev-isolated: no free agentctl port block near $AgentctlBase"
    }
  }
}
$AgentctlRangeBase = $EffectiveAgentctlPort + 100
$AgentctlRangeMax = $AgentctlRangeBase + 99

# --- Fail closed: the isolated home must not be a live-state boundary ---
$RequestedHome = if ($HomeDir) { $HomeDir } else {
  Join-Path $env:USERPROFILE ('.kandev-test-' + $EffectiveBackendPort + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
}
$LiveHomeRoots = @()
if ($ConfiguredProductionHome) { $LiveHomeRoots += $ConfiguredProductionHome }
$IsolatedHome = Resolve-SafeIsolatedHome -Path $RequestedHome -ProfileRoot $env:USERPROFILE `
  -LiveHomeRoots $LiveHomeRoots

# --- Preflight: prerequisites with actionable errors ---
if (-not $NoBuild) {
  $makeCmd = Get-Command make -ErrorAction SilentlyContinue
  if (-not $makeCmd) {
    throw "dev-isolated: 'make' not found on PATH - install GNU Make (winget install ezwinports.make) before building, or pass -NoBuild if the binaries already exist."
  }
  $goCmd = Get-Command go -ErrorAction SilentlyContinue
  if (-not $goCmd) {
    throw "dev-isolated: 'go' not found on PATH - install Go or activate your toolchain (for example ``mise``) before building, or pass -NoBuild."
  }
}

$pnpmCmd = $null
if ($Install) {
  $pnpmCmd = Get-Command pnpm.exe -ErrorAction SilentlyContinue
  if (-not $pnpmCmd) { $pnpmCmd = Get-Command pnpm.cmd -ErrorAction SilentlyContinue }
  if (-not $pnpmCmd) { throw 'dev-isolated: pnpm is required for -Install.' }
}
$nodeCmd = if ($Web) { Get-Command node.exe -ErrorAction SilentlyContinue } else { $null }
if ($Web -and -not $nodeCmd) { throw 'dev-isolated: node.exe is required for -Web.' }

# --- Optional clean-checkout setup ---
if ($Install) {
  $gitCmd = Get-Command git.exe -ErrorAction SilentlyContinue
  if (-not $gitCmd) { throw 'dev-isolated: -Install requires Git for Windows and Git Bash.' }
  $gitRoot = Split-Path -Parent (Split-Path -Parent $gitCmd.Source)
  $gitBash = Join-Path $gitRoot 'bin\bash.exe'
  if (-not (Test-Path -LiteralPath $gitBash)) { throw 'dev-isolated: -Install requires Git Bash.' }
  Write-Host "dev-isolated: running 'make install' through Git Bash..."
  Push-Location -LiteralPath $RepoRoot
  try {
    & $gitBash -c 'make install'
    if ($LASTEXITCODE -ne 0) { throw "dev-isolated: 'make install' failed (exit $LASTEXITCODE)." }
  } finally {
    Pop-Location
  }
  Write-Host "dev-isolated: install complete."
}

# --- Ensure the backend binaries a live instance needs ---
function Test-RequiredBinsPresent {
  foreach ($bin in $RequiredBins) {
    if (-not (Test-Path -LiteralPath $bin)) { return $false }
  }
  return $true
}

if ($NoBuild) {
  if (-not (Test-RequiredBinsPresent)) {
    $missing = $RequiredBins | Where-Object { -not (Test-Path -LiteralPath $_) }
    $list = $missing -join [Environment]::NewLine
    throw "dev-isolated: -NoBuild set but required binaries are missing:`n$list`nBuild them with 'make -C apps/backend build' (or drop -NoBuild)."
  }
} else {
  $needBuild = $false
  if (-not (Test-RequiredBinsPresent)) {
    $needBuild = $true
  } else {
    # Go source and embedded runtime inputs must match the binary we launch.
    $oldest = ($RequiredBins | ForEach-Object { Get-Item -LiteralPath $_ } | Sort-Object LastWriteTime | Select-Object -First 1).LastWriteTime
    $newer = Get-ChildItem -LiteralPath $BackendDir -Recurse -Filter '*.go' -File -ErrorAction SilentlyContinue |
      Where-Object { $_.LastWriteTime -gt $oldest } |
      Select-Object -First 1
    if (-not $newer) {
      $embeddedInputs = @(
        (Join-Path $RepoRoot 'profiles.yaml'),
        (Join-Path $BackendDir 'go.mod'),
        (Join-Path $BackendDir 'go.sum'),
        (Join-Path $BackendDir 'config\workflows'),
        (Join-Path $BackendDir 'config\utilityagents'),
        (Join-Path $BackendDir 'config\prompts'),
        (Join-Path $BackendDir 'internal\agent\agents\logos'),
        (Join-Path $BackendDir 'internal\agent\agents\managed_npm_runtime_versions.json'),
        (Join-Path $BackendDir 'internal\agent\docker\seccomp'),
        (Join-Path $BackendDir 'internal\agentctl\server\api\scripts'),
        (Join-Path $BackendDir 'internal\agentctl\types\replayfixtures\fixtures'),
        (Join-Path $BackendDir 'internal\editors\discovery\editors.json'),
        (Join-Path $BackendDir 'internal\i18n\locales'),
        (Join-Path $BackendDir 'internal\mcp\canvasskill\files'),
        (Join-Path $BackendDir 'internal\notifications\providers\assets'),
        (Join-Path $BackendDir 'internal\office\configloader\instructions'),
        (Join-Path $BackendDir 'internal\office\configloader\skills'),
        (Join-Path $BackendDir 'internal\profiles\profiles.yaml'),
        (Join-Path $BackendDir 'internal\webapp\embedded')
      )
      foreach ($inputPath in $embeddedInputs) {
        if (-not (Test-Path -LiteralPath $inputPath)) { continue }
        $newer = Get-ChildItem -LiteralPath $inputPath -Recurse -File -ErrorAction SilentlyContinue |
          Where-Object { $_.LastWriteTime -gt $oldest } |
          Select-Object -First 1
        if ($newer) { break }
      }
    }
    if ($newer) { $needBuild = $true }
  }
  if ($needBuild) {
    Write-Host "dev-isolated: building backend binaries (make -C apps/backend build)..."
    # `go build -v` writes package paths to stderr; under $ErrorActionPreference
    # 'Stop' a redirected error stream turns that into a terminating
    # NativeCommandError. Scope Continue to this call; the exit code still decides.
    $previousErrorAction = $ErrorActionPreference
    $buildExit = $null
    try {
      $ErrorActionPreference = 'Continue'
      & make -C $BackendDir build
      $buildExit = $LASTEXITCODE
    } finally {
      $ErrorActionPreference = $previousErrorAction
    }
    if ($buildExit -ne 0) { throw "dev-isolated: build failed (exit $buildExit)." }
    Write-Host "dev-isolated: build complete."
    if (-not (Test-RequiredBinsPresent)) {
      throw "dev-isolated: expected kandev.exe, agentctl.exe, mock-agent.exe and winjob.exe after build, but one is missing."
    }
  }
}

# --- Preflight: web prerequisites ---
if ($Web -and -not (Test-Path -LiteralPath $NodeModules)) {
  throw "dev-isolated: node_modules not found - run 'make install' first, or pass -Install."
}
if ($Web -and -not (Test-Path -LiteralPath $ViteCli)) {
  throw 'dev-isolated: Vite is missing - run pnpm install in apps/ first, or pass -Install.'
}

# --- Refuse to overwrite existing configuration or database files ---
if ($CopyDb -and -not (Test-Path -LiteralPath $CopyDb)) {
  throw "dev-isolated: -CopyDb source not found: $CopyDb"
}
$DataDir = Join-Path $IsolatedHome 'data'
$RoamingAppData = Join-Path $IsolatedHome 'AppData\Roaming'
$LocalAppData = Join-Path $IsolatedHome 'AppData\Local'
$DbPath = Join-Path $DataDir 'kandev.db'
$GitConfigPath = Join-Path $IsolatedHome '.gitconfig'
Assert-SafeIsolatedHomePaths -HomeDir $IsolatedHome `
  -Paths @($DataDir, $RoamingAppData, $LocalAppData, $DbPath, $GitConfigPath)
$GitConfig = @'
[user]
  name = Kandev Debug
  email = debug@kandev.local
[commit]
  gpgsign = false
[tag]
  gpgsign = false
'@
if (Test-Path -LiteralPath $GitConfigPath) {
  $existingGitConfig = (Get-Content -LiteralPath $GitConfigPath -Raw).TrimEnd()
  if ($existingGitConfig -ne $GitConfig.TrimEnd()) {
    throw "dev-isolated: refusing to overwrite existing git configuration in $IsolatedHome"
  }
}
if ($CopyDb) {
  foreach ($target in @($DbPath, "$DbPath-wal", "$DbPath-shm")) {
    if (Test-Path -LiteralPath $target) {
      throw "dev-isolated: refusing to overwrite existing database file: $target"
    }
  }
}
New-Item -ItemType Directory -Path $DataDir, $RoamingAppData, $LocalAppData -Force | Out-Null
if (-not (Test-Path -LiteralPath $GitConfigPath)) {
  Set-Content -LiteralPath $GitConfigPath -Value $GitConfig -Encoding ASCII
}

if ($CopyDb) {
  Copy-Item -LiteralPath $CopyDb -Destination $DbPath -Force
  foreach ($suffix in @('-wal', '-shm')) {
    $sidecar = "$CopyDb$suffix"
    if (Test-Path -LiteralPath $sidecar) {
      Copy-Item -LiteralPath $sidecar -Destination "$DbPath$suffix" -Force
    }
  }
  Write-Host "dev-isolated: seeded isolated DB from $CopyDb"
}

$RunDir = Join-Path $env:TEMP ("kandev-isolated-" + $EffectiveBackendPort + '-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $RunDir -Force | Out-Null
$IsolatedConfigPath = Join-Path $RunDir 'config.yaml'
Set-Content -LiteralPath $IsolatedConfigPath -Value '# Isolated instance: no operator config.' -Encoding ASCII
$BackendOutLog = Join-Path $RunDir 'backend.out.log'
$BackendErrLog = Join-Path $RunDir 'backend.err.log'
$WebOutLog = Join-Path $RunDir 'web.out.log'
$WebErrLog = Join-Path $RunDir 'web.err.log'
$Pidfile = Join-Path $env:TEMP ("kandev-dev-isolated-" + $EffectiveBackendPort + '.pid')
$BackendStartedFile = $Pidfile -replace '\.pid$', '.backend.started'
$HomeFile = $Pidfile -replace '\.pid$', '.home'
$WebPidfile = $Pidfile -replace '\.pid$', '.web.pid'
$WebStartedFile = $Pidfile -replace '\.pid$', '.web.started'

# --- Launch the backend (detached, logs to file) ---
# KANDEV_DEBUG_DEV_MODE=true selects the `dev` profile (mock agent, pprof,
# feature flags) from profiles.yaml. We also force mock providers so the
# isolated instance needs no real GitHub/agents, and bind to loopback to avoid
# Windows Firewall prompts.
$BackendUrl = "http://127.0.0.1:$EffectiveBackendPort"
$WebInternalHost = if ($WebHost -in @('0.0.0.0', '::', '[::]')) { '127.0.0.1' } else { $WebHost }
if ($WebInternalHost.Contains(':') -and -not $WebInternalHost.StartsWith('[')) { $WebInternalHost = "[$WebInternalHost]" }
$WebInternalUrl = if ($Web) { "http://${WebInternalHost}:$EffectiveWebPort" } else { '' }
Write-Host "dev-isolated: starting backend on :$EffectiveBackendPort ..."

$backendOverrides = [ordered]@{
  'HOME'                          = $IsolatedHome
  'USERPROFILE'                   = $IsolatedHome
  'TEMP'                          = $RunDir
  'TMP'                           = $RunDir
  'KANDEV_HOME_DIR'               = $IsolatedHome
  'KANDEV_DATABASE_PATH'          = $DbPath
  'KANDEV_INTERNAL_CONFIG_FILE'   = $IsolatedConfigPath
  'KANDEV_SERVER_HOST'            = '127.0.0.1'
  'KANDEV_SERVER_PORT'            = "$EffectiveBackendPort"
  'KANDEV_WEB_INTERNAL_URL'       = $WebInternalUrl
  'KANDEV_AGENT_STANDALONE_PORT'  = "$EffectiveAgentctlPort"
  'KANDEV_AGENT_STANDALONE_HOST'  = '127.0.0.1'
  'AGENTCTL_LISTEN_HOST'          = '127.0.0.1'
  'AGENTCTL_INSTANCE_PORT_BASE'   = "$AgentctlRangeBase"
  'AGENTCTL_INSTANCE_PORT_MAX'    = "$AgentctlRangeMax"
  'KANDEV_DEBUG_DEV_MODE'         = 'true'
  'KANDEV_MOCK_AGENT'             = 'true'
  'KANDEV_MOCK_GITHUB'            = 'true'
  'KANDEV_MOCK_JIRA'              = 'true'
  'KANDEV_MOCK_LINEAR'            = 'true'
  'KANDEV_LOG_LEVEL'              = $(if ($env:KANDEV_LOG_LEVEL) { $env:KANDEV_LOG_LEVEL } else { 'info' })
}
if ($env:KDEV_CONTROL_FLAG -match '^KANDEV_FEATURES_[A-Z0-9_]+=(true|false)$') {
  $key, $value = $env:KDEV_CONTROL_FLAG.Split('=')
  $backendOverrides[$key] = $value
}
$BackendEnvironment = New-KandevIsolatedChildEnvironment -BinaryDirectory $BinDir `
  -IsolatedHome $IsolatedHome -Overrides $backendOverrides
$OwnedMetadata = New-Object 'System.Collections.Generic.List[string]'
$backendProc = $null
$webProc = $null
$webStarted = $false
try {
  Assert-ControlActive
  $BackendIdentityFile = Join-Path $RunDir 'backend.identity.json'
  $backendProc = Start-IsolatedSupervisor -Program $BackendBin -Arguments @('__backend') `
    -Environment $BackendEnvironment -WorkingDirectory $BackendDir `
    -IdentityFile $BackendIdentityFile -OutLog $BackendOutLog -ErrLog $BackendErrLog
  $backendInfo = Wait-IsolatedListener -Supervisor $backendProc -Program $BackendBin `
    -IdentityFile $BackendIdentityFile -Port $EffectiveBackendPort -OutLog $BackendOutLog -ErrLog $BackendErrLog
  $BackendPid = [int]$backendInfo.ProcessId
  Write-IsolatedMetadata -Path $Pidfile -Value "$BackendPid"
  Write-IsolatedMetadata -Path $BackendStartedFile -Value "$($backendInfo.CreationDate.ToUniversalTime().Ticks)"
  Write-IsolatedMetadata -Path $HomeFile -Value $IsolatedHome -Encoding ([Text.Encoding]::UTF8)

  # Discovery and health each have an independent Timeout window.
  $HealthUrl = "$BackendUrl/api/v1/system/health"
  $deadline = (Get-Date).AddSeconds($Timeout)
  $healthy = $false
  while ((Get-Date) -lt $deadline) {
    Assert-ControlActive
    if (-not (Get-IsolatedProcessInfo -Supervisor $backendProc -Program $BackendBin -IdentityFile $BackendIdentityFile)) { break }
    try {
      $resp = Invoke-WebRequest -Uri $HealthUrl -UseBasicParsing -TimeoutSec 2
      if ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 500 -and
        (Get-IsolatedProcessInfo -Supervisor $backendProc -Program $BackendBin -IdentityFile $BackendIdentityFile)) { $healthy = $true; break }
    } catch {
      # Not ready yet.
    }
    Start-Sleep -Seconds 1
  }
  if (-not $healthy) {
    Write-IsolatedLogs -OutLog $BackendOutLog -ErrLog $BackendErrLog
    throw "dev-isolated: backend exited or did not become healthy within ${Timeout}s."
  }

  if ($Web) {
    Write-Host "dev-isolated: starting web (vite dev) on :$EffectiveWebPort ..."
    $webUrl = $WebInternalUrl
    $webOverrides = [ordered]@{
      'TEMP'                = $RunDir
      'TMP'                 = $RunDir
      'KANDEV_API_BASE_URL' = $BackendUrl
      'PORT'                = "$EffectiveWebPort"
      'VITE_KANDEV_DEBUG'   = 'true'
    }
    $WebEnvironment = New-KandevIsolatedChildEnvironment -BinaryDirectory (Split-Path -Parent $nodeCmd.Source) `
      -IsolatedHome $IsolatedHome -Overrides $webOverrides
    $WebIdentityFile = Join-Path $RunDir 'web.identity.json'
    $webArguments = @($ViteCli, '--host', $WebHost, '--port', "$EffectiveWebPort", '--strictPort')
    $webProc = Start-IsolatedSupervisor -Program $nodeCmd.Source -Arguments $webArguments `
      -Environment $WebEnvironment -WorkingDirectory $WebDir `
      -IdentityFile $WebIdentityFile -OutLog $WebOutLog -ErrLog $WebErrLog
    $webInfo = Wait-IsolatedListener -Supervisor $webProc -Program $nodeCmd.Source `
      -IdentityFile $WebIdentityFile -Port $EffectiveWebPort -OutLog $WebOutLog -ErrLog $WebErrLog
    Write-IsolatedMetadata -Path $WebPidfile -Value "$($webInfo.ProcessId)"
    Write-IsolatedMetadata -Path $WebStartedFile -Value "$($webInfo.CreationDate.ToUniversalTime().Ticks)"
    $webDeadline = (Get-Date).AddSeconds($Timeout)
    while ((Get-Date) -lt $webDeadline) {
      Assert-ControlActive
      if (-not (Get-IsolatedProcessInfo -Supervisor $webProc -Program $nodeCmd.Source -IdentityFile $WebIdentityFile)) { break }
      try {
        $webResp = Invoke-WebRequest -Uri $webUrl -UseBasicParsing -TimeoutSec 2
        if ($webResp.StatusCode -ge 200 -and $webResp.StatusCode -lt 500 -and
          (Get-IsolatedProcessInfo -Supervisor $webProc -Program $nodeCmd.Source -IdentityFile $WebIdentityFile)) { $webStarted = $true; break }
      } catch {
        # Not ready yet.
      }
      Start-Sleep -Seconds 1
    }
    if (-not $webStarted) {
      Write-Host "dev-isolated: WARNING - web did not become ready within ${Timeout}s (backend is fine; see $WebErrLog)." -ForegroundColor Yellow
    }
  }
  Assert-ControlActive
  if ($env:KDEV_CONTROL_DIR) {
    $encoding = [Text.UTF8Encoding]::new($false)
    [IO.File]::WriteAllText((Join-Path $IsolatedHome '.control-owner'), $env:KDEV_CONTROL_OWNER, $encoding)
    [IO.File]::WriteAllLines((Join-Path $env:KDEV_CONTROL_DIR 'instance'), [string[]]@($IsolatedHome,$EffectiveBackendPort,$EffectiveWebPort,$Pidfile,$RunDir), $encoding)
  }
} catch {
  try {
    Stop-IsolatedSupervisor -Supervisor $webProc
  } finally {
    try {
      Stop-IsolatedSupervisor -Supervisor $backendProc
    } finally {
      foreach ($path in $OwnedMetadata) { Remove-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue }
    }
  }
  throw
} finally {
  if ($webProc) { $webProc.Dispose() }
  if ($backendProc) { $backendProc.Dispose() }
}

# --- Summary ---
Write-Host ''
Write-Host '================ kandev dev-isolated: READY ================'
Write-Host "  backend URL : $BackendUrl   (PID $BackendPid)"
if ($webStarted) {
  Write-Host "  browser URL : $BackendUrl"
  Write-Host "  Vite target : $webUrl"
} elseif ($Web) {
  Write-Host "  browser URL : $BackendUrl   (Vite NOT ready - check log)"
} else {
  Write-Host '  browser URL : (not started; pass -Web to launch the frontend)'
}
Write-Host "  agentctl    : http://127.0.0.1:$EffectiveAgentctlPort  (range $AgentctlRangeBase-$AgentctlRangeMax)"
Write-Host "  KANDEV_HOME : $IsolatedHome"
Write-Host "  DB          : $DbPath"
Write-Host "  backend log : $BackendErrLog"
if ($Web) { Write-Host "  web log     : $WebErrLog" }
Write-Host "  pidfile     : $Pidfile"
Write-Host ''
Write-Host "  Teardown    : scripts\kandev-kill.ps1 -Pidfile `"$Pidfile`" -Yes"
Write-Host '==========================================================='
