#Requires -Version 5.1
<#
.SYNOPSIS
Install TailDesk and register a logon task.

.DESCRIPTION
Downloads a TailDesk Windows release, installs the binary, and optionally creates
a logon task that starts `taildesk ui`. It checks/installs Tailscale and RustDesk
with winget if missing. It does NOT set the RustDesk password or choose a default
target; use the TailDesk UI/CLI for that.

.NOTES
Does not bundle or modify Tailscale/RustDesk. Use official channels for them.
#>
[CmdletBinding()]
param(
  [string]$Repo = "DGameking/taildesk",
  [string]$Version = "latest",
  [string]$InstallDir = "$env:LOCALAPPDATA\Programs\TailDesk",
  [switch]$NoTask,
  [switch]$Start
)

$ErrorActionPreference = "Stop"
$TaskName = "TailDesk"

function Info($msg) { Write-Host $msg }
function Die($msg) { Write-Error $msg; exit 1 }

if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
  Write-Warning "winget not found; install Tailscale/RustDesk manually."
}

if (-not (Get-Command tailscale.exe -ErrorAction SilentlyContinue)) {
  Info "Installing Tailscale..."
  winget install --id Tailscale.Tailscale -e --accept-package-agreements --accept-source-agreements
}
if (-not (Get-Command rustdesk.exe -ErrorAction SilentlyContinue)) {
  Info "Installing RustDesk..."
  winget install --id RustDesk.RustDesk -e --accept-package-agreements --accept-source-agreements
}

$arch = if ([Environment]::Is64BitOperatingSystem) { "amd64" } else { "arm64" }
# Windows releases in this workflow are amd64; fail clearly on non-amd64.
if ($arch -ne "amd64") { Die "This release currently ships windows/amd64 only (detected $arch)." }

$tag = if ($Version -eq "latest") { "latest" } else { $Version }
if ($tag -ne "latest" -and -not $tag.StartsWith("v")) { $tag = "v$tag" }
$archiveName = "taildesk-windows-amd64.zip"
if ($tag -eq "latest") {
  $url = "https://github.com/$Repo/releases/latest/download/$archiveName"
} else {
  $url = "https://github.com/$Repo/releases/download/$tag/$archiveName"
}

$tmp = Join-Path $env:TEMP ("taildesk-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp -Force | Out-Null
try {
  Info "Downloading $url"
  $zip = Join-Path $tmp $archiveName
  Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing
  Expand-Archive -Path $zip -DestinationPath $tmp -Force

  $exe = Join-Path $tmp "taildesk.exe"
  if (-not (Test-Path $exe)) { Die "zip does not contain taildesk.exe" }

  if (-not (Test-Path $InstallDir)) { New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null }
  Copy-Item $exe (Join-Path $InstallDir "taildesk.exe") -Force
  $installer = Join-Path $tmp "install.ps1"
  if (Test-Path $installer) { Copy-Item $installer (Join-Path $InstallDir "install.ps1") -Force }

  if (-not $NoTask) {
    $action = New-ScheduledTaskAction -Execute (Join-Path $InstallDir "taildesk.exe") -Argument "ui"
    $trigger = New-ScheduledTaskTrigger -AtLogOn
    $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew
    Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Settings $settings -Description "TailDesk Tailscale/RustDesk connector" -Force | Out-Null
  }

  if ($Start) {
    Start-ScheduledTask -TaskName $TaskName
  }

  Info "Installed to $InstallDir\taildesk.exe"
  Info "Next: open http://127.0.0.1:7777 (or start TailDesk), set the RustDesk permanent password, choose one default target."
  Info "Auto-connect only affects the configured default target."
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}