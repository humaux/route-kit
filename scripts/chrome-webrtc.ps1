# Use a new profile on every launch. Never open or modify the usual profile.
param([switch]$PrepareOnly)
$ErrorActionPreference = 'Stop'
$profileDir = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ("route-kit-chrome-" + [guid]::NewGuid()))
$defaultDir = New-Item -ItemType Directory -Path (Join-Path $profileDir.FullName 'Default')
[IO.File]::WriteAllText((Join-Path $defaultDir.FullName 'Preferences'), '{"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}')
Write-Output $profileDir.FullName
if ($PrepareOnly) { return }
$chrome = Join-Path $env:ProgramFiles 'Google\Chrome\Application\chrome.exe'
if (-not (Test-Path -LiteralPath $chrome -PathType Leaf)) {
    $chrome = Join-Path $env:LOCALAPPDATA 'Google\Chrome\Application\chrome.exe'
}
& $chrome --no-first-run "--user-data-dir=$($profileDir.FullName)"
