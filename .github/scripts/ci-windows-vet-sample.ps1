# Prints runner resources once, then one sample per interval until stopped.
# Sampling never fails the caller.
param([int]$IntervalSeconds = 60)

$ErrorActionPreference = 'Stop'

function Get-FreeSpace {
    $drives = [System.IO.DriveInfo]::GetDrives() |
        Where-Object { $_.DriveType -eq 'Fixed' -and $_.IsReady }
    ($drives | ForEach-Object { '{0}{1:N1}GiB' -f $_.Name, ($_.AvailableFreeSpace / 1GB) }) -join ' '
}

# Go moves long compiler argument lists into a response file, one per line.
function Get-CompiledPackage([int]$ProcessId) {
    $line = (Get-CimInstance Win32_Process -Filter "ProcessId=$ProcessId").CommandLine
    if ($line -match '\s-p\s+(\S+)') { return $Matches[1] }
    if ($line -match '@"?([^"]+)"?\s*$') {
        $arguments = @(Get-Content -LiteralPath $Matches[1])
        $index = [array]::IndexOf($arguments, '-p')
        if ($index -ge 0) { return $arguments[$index + 1] }
    }
    'unknown'
}

try {
    $system = Get-CimInstance Win32_OperatingSystem
    Write-Output ('vet-resources: cpus={0} memory={1:N1}GiB disk-free={2}' -f
        [Environment]::ProcessorCount, ($system.TotalVisibleMemorySize / 1MB), (Get-FreeSpace))
} catch {
    Write-Output "::warning::Vet resource line failed: $_"
}

while ($true) {
    try {
        $system = Get-CimInstance Win32_OperatingSystem
        $pageFiles = @(Get-CimInstance Win32_PageFileUsage)
        $used = ($pageFiles | Measure-Object -Property CurrentUsage -Sum).Sum
        $size = ($pageFiles | Measure-Object -Property AllocatedBaseSize -Sum).Sum
        $sample = 'vet-sample: {0:HH:mm:ss} free-memory={1:N1}GiB page-file-used={2:N1}GiB page-file-size={3:N1}GiB disk-free={4}' -f
            [DateTime]::UtcNow, ($system.FreePhysicalMemory / 1MB), ($used / 1KB), ($size / 1KB), (Get-FreeSpace)
        $compiler = Get-Process -Name compile -ErrorAction SilentlyContinue |
            Sort-Object -Property WorkingSet64 -Descending |
            Select-Object -First 1
        if ($compiler) {
            $sample += ' largest-compile={0:N1}GiB {1}' -f
                ($compiler.WorkingSet64 / 1GB), (Get-CompiledPackage $compiler.Id)
        }
        Write-Output $sample
    } catch {
        Write-Output "::warning::Vet sample failed: $_"
    }
    Start-Sleep -Seconds $IntervalSeconds
}
