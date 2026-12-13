@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem Never reuse an existing profile or modify the usual one.
if not defined TEMP exit /b 1
set "profileDir=%TEMP%\route-kit-chrome-%RANDOM%-%RANDOM%-%RANDOM%"
mkdir "%profileDir%" || exit /b 1
mkdir "%profileDir%\Default" || exit /b 1
> "%profileDir%\Default\Preferences" echo {"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}
if errorlevel 1 exit /b 1
echo "%profileDir%"
if "%~1"=="--prepare-only" exit /b 0
set "chrome=%ProgramFiles%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" set "chrome=%LOCALAPPDATA%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" exit /b 1
start "" "%chrome%" --no-first-run "--user-data-dir=%profileDir%"
