# Shuts the Windows desktop down again after an agent woke it and the work is over. Runs as the
# scheduled task Stationary-Idle-Off, which has no trigger: only `stationary wake` starts it, and only
# when it turned the machine on. So a boot by hand never gets here.
#
# It gives up for good as soon as someone uses the machine (keyboard, mouse or a full-screen app), and
# shuts down after $QuietMinutes in a row without an agent or other load in WSL (wsl.sh installs
# stationary-busy). A check that fails counts as busy.
param([int]$QuietMinutes = 20, [switch]$DryRun)

$log = Join-Path $PSScriptRoot 'idle-off.log'
function Write-Log($text) { Add-Content $log "$(Get-Date -Format 's') $text" }

Add-Type -Namespace Stationary -Name Native -MemberDefinition @"
[StructLayout(LayoutKind.Sequential)] public struct LASTINPUTINFO { public uint cbSize; public uint dwTime; }
[DllImport("user32.dll")] static extern bool GetLastInputInfo(ref LASTINPUTINFO info);
[DllImport("shell32.dll")] static extern int SHQueryUserNotificationState(out int state);
public static uint LastInput() { var i = new LASTINPUTINFO(); i.cbSize = 8; return GetLastInputInfo(ref i) ? i.dwTime : 0; }
public static int UserState() { int s; return SHQueryUserNotificationState(out s) == 0 ? s : 0; }
"@

# Programs that start at sign-in send input of their own (seen 13 s after it), so let them finish first.
Start-Sleep 120
$first = [Stationary.Native]::LastInput()
# 2 busy, 3 full-screen Direct3D, 4 presentation: a game played with a controller gives no input.
function Test-InUse { [Stationary.Native]::LastInput() -ne $first -or [Stationary.Native]::UserState() -in 2, 3, 4 }
function Get-Use { "last input $([Stationary.Native]::LastInput()) ms after boot, user state $([Stationary.Native]::UserState())" }
function Test-Idle { (wsl.exe -d Ubuntu -- '~/.local/bin/stationary-busy') -eq 'idle' }

Write-Log "watching; $(Get-Use)"
$quiet = 0
while ($quiet -lt $QuietMinutes) {
  Start-Sleep 60
  if (Test-InUse) { Write-Log "someone is using it, leaving it on; $(Get-Use)"; exit }
  if (Test-Idle) { $quiet++ } else { $quiet = 0 }
}
if ($DryRun) { Write-Log "quiet for $quiet min: would shut down"; exit }

Write-Log "quiet for $quiet min: shutting down in 2 min"
shutdown.exe /s /t 120 /c 'The agents that woke this PC are done. Move the mouse to keep it on.'
for ($i = 0; $i -lt 110; $i++) {
  Start-Sleep 1
  if (Test-InUse) { shutdown.exe /a; Write-Log "kept on; $(Get-Use)"; exit }
}
