# The Windows half of setup.sh, which sends it over SSH with
# $tasks (task name to XML) and $idleScript in front.
$env:WSL_UTF8 = 1
if ((wsl.exe -l -q) -notcontains 'Ubuntu') { 'Ubuntu is missing: run "wsl --install -d Ubuntu" on the desktop'; exit 1 }

# Wake-on-LAN. The firmware must allow it too, which can't be set from here. On ASUS boards that is
# Advanced > APM Configuration: Power On By PCI-E enabled, ErP disabled.
# Windows doesn't wake from a fast-startup shutdown, so that goes off.
$power = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power'
if ((Get-ItemProperty $power).HiberbootEnabled -ne 0) { Set-ItemProperty $power HiberbootEnabled 0; 'fast startup: turned off' }
$nic = Get-NetAdapter -Physical | Where-Object { $_.Status -eq 'Up' -and $_.MediaType -eq '802.3' } | Select-Object -First 1
$wake = if ($nic) { Get-NetAdapterAdvancedProperty -Name $nic.Name -RegistryKeyword '*WakeOnMagicPacket' -ErrorAction SilentlyContinue }
if (-not $wake) { 'wake-on-LAN: no wired card that supports it' }
elseif ($wake.RegistryValue -ne 1) {
  # The change restarts the card and ends this SSH session, so it runs outside the session, a little later.
  $set = "Start-Sleep 20; Set-NetAdapterAdvancedProperty -Name '$($nic.Name)' -RegistryKeyword '*WakeOnMagicPacket' -RegistryValue 1"
  $null = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{ CommandLine = "powershell -NoProfile -Command `"$set`"" }
  'wake-on-LAN: turning on; the network drops for a few seconds in 20 s, so run this again after that'
}

# A full build of the mtg engine used all of WSL's default, half of the machine's 31 GB.
$config = "$env:USERPROFILE\.wslconfig"
if (-not (Test-Path $config)) {
  Set-Content $config -Encoding ascii -Value '[wsl2]', 'memory=20GB', 'swap=8GB'
  '.wslconfig: written; applies after "wsl --shutdown", which stops everything running in WSL'
}

# Windows sets WSL's clock. With Ubuntu's own time sync also on and Windows 12 s off, the clock jumped
# back and forth every few seconds, and cargo rebuilt crates it had just finished.
if ((wsl.exe -d Ubuntu -u root -- systemctl is-enabled systemd-timesyncd) -eq 'enabled') {
  wsl.exe -d Ubuntu -u root -- systemctl disable --now --quiet systemd-timesyncd
  "Ubuntu's own time sync: turned off"
}

# What shuts the machine down after an agent woke it.
$script = "$env:LOCALAPPDATA\Stationary\idle-off.ps1"
$null = New-Item -ItemType Directory -Force (Split-Path $script)
if (-not (Test-Path $script) -or (Get-Content $script -Raw).TrimEnd() -ne $idleScript) {
  Set-Content $script -Encoding ascii -Value $idleScript
  'idle-off.ps1: written'
}

foreach ($task in $tasks.Keys) {
  $want = ([xml]$tasks[$task]).Task.Actions.Exec.Arguments
  $have = Get-ScheduledTask $task -ErrorAction SilentlyContinue
  if (-not $have -or $have.Actions[0].Arguments -ne $want) {
    $null = Register-ScheduledTask -TaskName $task -Xml $tasks[$task] -User "$env:COMPUTERNAME\$env:USERNAME" -Force
    "${task}: registered"
  }
}
$keep = 'WSL-Ubuntu-Keepalive'
if ((Get-ScheduledTask $keep).State -ne 'Running') { Start-ScheduledTask $keep; "${keep}: started" }
'done'
