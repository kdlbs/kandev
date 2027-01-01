package lifecycle

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func newWindowsScriptRunnerInvocations(
	prepareScript string,
	requiredScript string,
	shell string,
	limit time.Duration,
) (scriptRunnerInvocation, scriptRunnerInvocation, error) {
	prepare, err := newWindowsScriptRunnerInvocation(prepareScript, shell, limit)
	if err != nil {
		return scriptRunnerInvocation{}, scriptRunnerInvocation{}, err
	}
	required, err := newWindowsScriptRunnerInvocation(requiredScript, shell, requiredScriptTimeout)
	if err != nil {
		return scriptRunnerInvocation{}, scriptRunnerInvocation{}, err
	}
	return prepare, required, nil
}

func newWindowsScriptRunnerInvocation(script, shell string, limit time.Duration) (scriptRunnerInvocation, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return scriptRunnerInvocation{}, fmt.Errorf("create Windows script runner identity: %w", err)
	}
	name := hex.EncodeToString(id[:])
	rootName := "kandev-script-" + name
	jobName := "Local\\KandevScript-" + name
	limitMillis := limit.Milliseconds()
	if limitMillis <= 0 {
		return scriptRunnerInvocation{}, fmt.Errorf("windows script limit is required")
	}
	encodedScript := base64.StdEncoding.EncodeToString([]byte(script))
	psName := "powershell.exe"
	if strings.EqualFold(windowsShellName(shell), "pwsh") {
		psName = "pwsh.exe"
	}
	runner := `$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
` + windowsScriptJobType + `
'@
$root = Join-Path $env:TEMP '` + rootName + `'
[System.IO.Directory]::CreateDirectory($root) | Out-Null
$statePath = Join-Path $root 'state.txt'
$scriptPath = Join-Path $root 'script.ps1'
$scriptFile = @'
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$OutputEncoding = [System.Text.UTF8Encoding]::new($false)
function Invoke-KandevNative {
  param([Parameter(Mandatory = $true)][scriptblock]$Command)
  $__kPreference = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try { & $Command } finally { $ErrorActionPreference = $__kPreference }
}
$__kScriptText = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + encodedScript + `'))
$__kScript = [ScriptBlock]::Create($__kScriptText + [string][char]10 + '$__kLastOk = $?')
$__kLastOk = $true
try {
  . $__kScript
} catch {
  [Console]::Error.WriteLine($_.Exception.Message)
  exit 1
}
if (-not $__kLastOk) {
  if ($LASTEXITCODE -is [int] -and $LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  exit 1
}
'@
[System.IO.File]::WriteAllText($scriptPath, $scriptFile, [System.Text.UTF8Encoding]::new($true))
$runnerProcess = Get-Process -Id $PID
$runnerTicks = $runnerProcess.StartTime.ToUniversalTime().Ticks
$powerShellPath = Join-Path $PSHOME '` + psName + `'
$exitCode = [KandevScriptJob]::Run('` + jobName + `', $powerShellPath, $scriptPath, ` + fmt.Sprint(limitMillis) + `, $statePath, $PID, $runnerTicks)
if ($exitCode -eq 0) { Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue }
exit $exitCode
`
	confirm := `$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
` + windowsScriptJobType + `
'@
$root = Join-Path $env:TEMP '` + rootName + `'
$statePath = Join-Path $root 'state.txt'
$state = if (Test-Path -LiteralPath $statePath) { [System.IO.File]::ReadAllText($statePath) } else { '' }
$timedOut = $state.EndsWith('|timeout_pending') -or $state.EndsWith('|stopped|timeout')
$confirmed = [KandevScriptJob]::Confirm($statePath, '` + jobName + `')
if ($confirmed) {
  if ($timedOut) { Write-Output 'kandev-script-timeout' }
  Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
  exit 0
}
exit 1
`
	return scriptRunnerInvocation{
		windowsRootName: rootName,
		stateDir:        rootName, runCommand: runner, confirmCommand: confirm,
		runTimeout: limit + scriptRunnerConfirmTimeout,
	}, nil
}

func windowsShellName(shell string) string {
	cleaned := strings.Trim(strings.TrimSpace(shell), `"'`)
	cleaned = strings.ReplaceAll(cleaned, `\`, "/")
	if index := strings.LastIndexByte(cleaned, '/'); index >= 0 {
		cleaned = cleaned[index+1:]
	}
	return strings.TrimSuffix(strings.ToLower(cleaned), ".exe")
}

const windowsScriptJobType = `using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;

public static class KandevScriptJob {
    const uint KillOnClose = 0x2000;
    const uint CreateSuspended = 0x00000004;
    const uint StartfUseStdHandles = 0x00000100;
    const uint JobTerminate = 0x0008;
    const uint JobQuery = 0x0004;
    const uint WaitObject0 = 0;
    const uint WaitTimeout = 258;
    const uint WaitFailed = 0xffffffff;
    const uint Infinite = 0xffffffff;
    const int JobObjectBasicAccountingInformation = 1;
    const int JobObjectExtendedLimitInformation = 9;

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    struct StartupInfo {
        public int cb;
        public string lpReserved;
        public string lpDesktop;
        public string lpTitle;
        public int dwX, dwY, dwXSize, dwYSize, dwXCountChars, dwYCountChars;
        public int dwFillAttribute;
        public int dwFlags;
        public short wShowWindow, cbReserved2;
        public IntPtr lpReserved2, hStdInput, hStdOutput, hStdError;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct ProcessInformation {
        public IntPtr hProcess, hThread;
        public int dwProcessId, dwThreadId;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct BasicLimitInformation {
        public long PerProcessUserTimeLimit, PerJobUserTimeLimit;
        public uint LimitFlags;
        public UIntPtr MinimumWorkingSetSize, MaximumWorkingSetSize;
        public uint ActiveProcessLimit;
        public UIntPtr Affinity;
        public uint PriorityClass, SchedulingClass;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct IoCounters {
        public ulong ReadOperationCount, WriteOperationCount, OtherOperationCount;
        public ulong ReadTransferCount, WriteTransferCount, OtherTransferCount;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct ExtendedLimitInformation {
        public BasicLimitInformation BasicLimitInformation;
        public IoCounters IoInfo;
        public UIntPtr ProcessMemoryLimit, JobMemoryLimit, PeakProcessMemoryUsed, PeakJobMemoryUsed;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct BasicAccountingInformation {
        public long TotalUserTime, TotalKernelTime, ThisPeriodTotalUserTime;
        public uint TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses;
    }

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern IntPtr CreateJobObject(IntPtr attributes, string name);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern IntPtr OpenJobObject(uint access, bool inherit, string name);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool SetInformationJobObject(IntPtr job, int infoClass, ref ExtendedLimitInformation info, uint length);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool QueryInformationJobObject(IntPtr job, int infoClass, out BasicAccountingInformation info, uint length, IntPtr returned);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool TerminateJobObject(IntPtr job, uint exitCode);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern bool CreateProcess(string app, StringBuilder command, IntPtr processAttributes, IntPtr threadAttributes,
        bool inheritHandles, uint flags, IntPtr environment, string currentDirectory, ref StartupInfo startup, out ProcessInformation info);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern uint ResumeThread(IntPtr thread);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern uint WaitForSingleObject(IntPtr handle, uint milliseconds);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool GetExitCodeProcess(IntPtr process, out uint exitCode);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool CloseHandle(IntPtr handle);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern IntPtr GetStdHandle(int standardHandle);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool SetHandleInformation(IntPtr handle, uint mask, uint flags);

    static string Quote(string value) {
        StringBuilder result = new StringBuilder("\"");
        int slashes = 0;
        foreach (char ch in value) {
            if (ch == '\\') { slashes++; continue; }
            if (ch == '"') {
                result.Append('\\', slashes * 2 + 1).Append('"');
                slashes = 0;
                continue;
            }
            result.Append('\\', slashes).Append(ch);
            slashes = 0;
        }
        result.Append('\\', slashes * 2).Append('"');
        return result.ToString();
    }
    static void WriteState(string path, int pid, long ticks, string jobName, string status) {
        File.WriteAllText(path, pid + "|" + ticks + "|" + jobName + "|" + status, new UTF8Encoding(false));
    }
    static bool ConfigureJob(IntPtr job, uint flags) {
        ExtendedLimitInformation info = new ExtendedLimitInformation();
        info.BasicLimitInformation.LimitFlags = flags;
        return SetInformationJobObject(job, JobObjectExtendedLimitInformation, ref info,
            (uint)Marshal.SizeOf(typeof(ExtendedLimitInformation)));
    }
    static bool WaitForEmpty(IntPtr job, int timeoutMilliseconds) {
        int waited = 0;
        while (waited <= timeoutMilliseconds) {
            BasicAccountingInformation info;
            if (!QueryInformationJobObject(job, JobObjectBasicAccountingInformation, out info,
                (uint)Marshal.SizeOf(typeof(BasicAccountingInformation)), IntPtr.Zero)) return false;
            if (info.ActiveProcesses == 0) return true;
            Thread.Sleep(100);
            waited += 100;
        }
        return false;
    }
    public static int Run(string name, string executable, string scriptPath, long limitMilliseconds,
        string statePath, int runnerPid, long runnerTicks) {
        IntPtr job = CreateJobObject(IntPtr.Zero, name);
        if (job == IntPtr.Zero || !ConfigureJob(job, KillOnClose)) return 125;
        StartupInfo startup = new StartupInfo();
        startup.cb = Marshal.SizeOf(typeof(StartupInfo));
        startup.dwFlags = (int)StartfUseStdHandles;
        startup.hStdInput = GetStdHandle(-10);
        startup.hStdOutput = GetStdHandle(-11);
        startup.hStdError = GetStdHandle(-12);
        if (startup.hStdInput != IntPtr.Zero) SetHandleInformation(startup.hStdInput, 1, 1);
        if (startup.hStdOutput != IntPtr.Zero) SetHandleInformation(startup.hStdOutput, 1, 1);
        if (startup.hStdError != IntPtr.Zero) SetHandleInformation(startup.hStdError, 1, 1);
        ProcessInformation process;
        string commandLine = Quote(executable) + " -NoLogo -NonInteractive -ExecutionPolicy Bypass -File " + Quote(scriptPath);
        IntPtr processAttributes = IntPtr.Zero;
        IntPtr threadAttributes = IntPtr.Zero;
        if (!CreateProcess(executable, new StringBuilder(commandLine), processAttributes, threadAttributes, true,
            CreateSuspended, IntPtr.Zero, null, ref startup, out process)) {
            WriteState(statePath, runnerPid, runnerTicks, name, "stopped|exit");
            CloseHandle(job);
            return 125;
        }
        if (!AssignProcessToJobObject(job, process.hProcess)) {
            TerminateProcess(process.hProcess, 125);
            WaitForSingleObject(process.hProcess, Infinite);
            WriteState(statePath, runnerPid, runnerTicks, name, "stopped|exit");
            CloseHandle(process.hThread); CloseHandle(process.hProcess); CloseHandle(job);
            return 125;
        }
        WriteState(statePath, runnerPid, runnerTicks, name, "running");
        ResumeThread(process.hThread);
        uint wait = WaitForSingleObject(process.hProcess, (uint)Math.Min(limitMilliseconds, UInt32.MaxValue - 1));
        if (wait == WaitTimeout) {
            WriteState(statePath, runnerPid, runnerTicks, name, "timeout_pending");
            TerminateJobObject(job, 124);
            bool empty = WaitForEmpty(job, 15000);
            if (empty) WriteState(statePath, runnerPid, runnerTicks, name, "stopped|timeout");
            CloseHandle(process.hThread); CloseHandle(process.hProcess); CloseHandle(job);
            return empty ? 124 : 125;
        }
        uint exitCode;
        if (wait == WaitFailed || !GetExitCodeProcess(process.hProcess, out exitCode)) exitCode = 125;
        bool stopped = exitCode == 0 || (TerminateJobObject(job, exitCode) && WaitForEmpty(job, 15000));
        if (exitCode == 0) {
            ConfigureJob(job, 0);
            WriteState(statePath, runnerPid, runnerTicks, name, "stopped|success");
        } else if (stopped) {
            WriteState(statePath, runnerPid, runnerTicks, name, "stopped|exit");
        }
        CloseHandle(process.hThread); CloseHandle(process.hProcess); CloseHandle(job);
        return stopped ? (int)exitCode : 125;
    }
    static bool SameProcess(int pid, long ticks) {
        try { return Process.GetProcessById(pid).StartTime.ToUniversalTime().Ticks == ticks; }
        catch { return false; }
    }
    public static bool Confirm(string statePath, string expectedJobName) {
        if (!File.Exists(statePath)) return false;
        string[] fields = File.ReadAllText(statePath).Split('|');
        if (fields.Length < 4 || fields[2] != expectedJobName) return false;
        int pid; long ticks;
        if (!Int32.TryParse(fields[0], out pid) || !Int64.TryParse(fields[1], out ticks)) return false;
        if (fields[3].StartsWith("stopped", StringComparison.Ordinal)) return true;
        bool timedOut = fields[3] == "timeout_pending";
        IntPtr job = OpenJobObject(JobTerminate | JobQuery, false, fields[2]);
        if (job == IntPtr.Zero) {
            bool stoppedWithoutJob = !SameProcess(pid, ticks);
            if (stoppedWithoutJob && timedOut) WriteState(statePath, pid, ticks, fields[2], "stopped|timeout");
            return stoppedWithoutJob;
        }
        TerminateJobObject(job, timedOut ? 124u : 125u);
        bool stopped = WaitForEmpty(job, 15000);
        if (stopped) WriteState(statePath, pid, ticks, fields[2], timedOut ? "stopped|timeout" : "stopped|confirmed");
        CloseHandle(job);
        return stopped;
    }

    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool AssignProcessToJobObject(IntPtr job, IntPtr process);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool TerminateProcess(IntPtr process, uint exitCode);
}`
