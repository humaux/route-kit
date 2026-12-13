@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem Never reuse an existing profile or modify the usual one.
if not defined TEMP exit /b 1
if "%~1"=="--prepare-only" goto prepare
set "chrome="
if defined ProgramFiles set "chrome=%ProgramFiles%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" if defined LOCALAPPDATA set "chrome=%LOCALAPPDATA%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" if not "%ProgramFiles(x86)%"=="" set "chrome=%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" (
  echo Chrome not found. Install Google Chrome or check the installation path. 1>&2
  exit /b 1
)
:prepare
set "profileDir=%TEMP%\route-kit-chrome-%RANDOM%-%RANDOM%-%RANDOM%"
mkdir "%profileDir%" || exit /b 1
mkdir "%profileDir%\Default" || exit /b 1
> "%profileDir%\Default\Preferences" echo {"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}
if errorlevel 1 exit /b 1
echo "%profileDir%"
if "%~1"=="--prepare-only" exit /b 0
start "" "%chrome%" --no-first-run "--user-data-dir=%profileDir%"
