package lifecycle

// The physical root is resolved by a directory handle, including junctions in
// parent segments. Resolve-Path alone retains junction aliases on Windows.
const sshWorkspaceWindowsPhysicalPath = `
Add-Type -TypeDefinition @'
using System;
using System.Text;
using System.ComponentModel;
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;
public static class KandevWorkspacePath {
 [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)]
 static extern SafeFileHandle CreateFile(string path, uint access, uint share, IntPtr security, uint creation, uint flags, IntPtr template);
 [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)]
 static extern uint GetFinalPathNameByHandle(SafeFileHandle handle, StringBuilder path, uint size, uint flags);
 public static string Resolve(string path) {
  using (var handle = CreateFile(path, 0, 7, IntPtr.Zero, 3, 0x02000000, IntPtr.Zero)) {
   if (handle.IsInvalid) throw new Win32Exception(Marshal.GetLastWin32Error());
   var buffer = new StringBuilder(32768);
   uint size = GetFinalPathNameByHandle(handle, buffer, (uint)buffer.Capacity, 0);
   if (size == 0 || size >= buffer.Capacity) throw new Win32Exception(Marshal.GetLastWin32Error());
   string resolved = buffer.ToString();
   if (resolved.StartsWith(@"\\?\UNC\")) return @"\\" + resolved.Substring(8);
   return resolved.StartsWith(@"\\?\") ? resolved.Substring(4) : resolved;
  }
 }
}
'@
`

func sshWorkspaceWindowsInventory(root string) string {
	return `$ErrorActionPreference = 'Stop'
` + sshWorkspaceWindowsPhysicalPath + `
$root = ` + powerShellQuote(root) + `
if ($root -eq '~') { $root = $HOME }
elseif ($root.StartsWith('~/') -or $root.StartsWith('~\')) { $root = Join-Path $HOME $root.Substring(2) }
$physical = [KandevWorkspacePath]::Resolve($root)
if (-not (Get-Item -LiteralPath $physical -Force).PSIsContainer) { throw 'Root is not a directory' }
$tasks = Join-Path $physical 'tasks'
$entries = @()
if (Test-Path -LiteralPath $tasks) {
 $item = Get-Item -LiteralPath $tasks -Force
 if (-not $item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw 'Invalid tasks directory' }
 $entries = @(Get-ChildItem -LiteralPath $tasks -Force -Directory | Where-Object {
  -not ($_.Attributes -band [IO.FileAttributes]::ReparsePoint)
 } | ForEach-Object {
  @{ name = $_.Name; modified_at = $_.LastWriteTimeUtc.ToString('o') }
 })
}
@{ root = $physical; entries = $entries } | ConvertTo-Json -Depth 4 -Compress`
}

func sshWorkspaceWindowsSize(directory string) string {
	return `$ErrorActionPreference = 'Stop'
$pending = New-Object 'System.Collections.Generic.Stack[string]'
$pending.Push(` + powerShellQuote(directory) + `)
$total = [long]0
while ($pending.Count -gt 0) {
 $directory = Get-Item -LiteralPath $pending.Pop() -Force
 if ($directory.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Directory changed to a link' }
 foreach ($entry in Get-ChildItem -LiteralPath $directory.FullName -Force) {
  if ($entry.Attributes -band [IO.FileAttributes]::ReparsePoint) { continue }
  if ($entry.PSIsContainer) { $pending.Push($entry.FullName) }
  else { $total += $entry.Length }
 }
}
[Console]::Write($total.ToString([Globalization.CultureInfo]::InvariantCulture))`
}
