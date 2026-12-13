@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem Never reuse an existing profile or modify the usual one.
if not defined TEMP exit /b 1
set "prepareOnly="
set "proxyArg="
if "%~1"=="--prepare-only" (
  set "prepareOnly=1"
  shift
)
rem Preserve quotes when checking presence so an explicit empty argument is rejected.
if "%1"=="" goto launch
if not "%~1"=="--proxy-port" goto usage
if not "%3"=="" goto usage
set "port=%~2"
if not defined port goto usage
setlocal EnableDelayedExpansion
set "rest=!port!"
rem Once all digits are removed, cmd treats the variable as undefined.
for %%D in (0 1 2 3 4 5 6 7 8 9) do if defined rest set "rest=!rest:%%D=!"
if defined rest goto usage
if "!port:~0,1!"=="0" goto usage
if not "!port:~5!"=="" goto usage
if !port! GTR 65535 goto usage
endlocal
set "proxyArg=--proxy-server=http://127.0.0.1:%port%"
:launch
if defined prepareOnly goto prepare
set "chrome="
if defined ProgramFiles set "chrome=%ProgramFiles%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" if defined LOCALAPPDATA set "chrome=%LOCALAPPDATA%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" if not "%ProgramFiles(x86)%"=="" set "chrome=%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe"
if not exist "%chrome%" (
  echo Chrome not found. Install Google Chrome or check the installation path. 1>&2
  exit /b 1
)
:prepare
rem Rapid cmd launches can generate the same random sequence. Never reuse a profile.
set /a attempts=0
:newProfile
set /a attempts+=1
if %attempts% GTR 10 exit /b 1
set "profileDir=%TEMP%\route-kit-chrome-%RANDOM%-%RANDOM%-%RANDOM%"
mkdir "%profileDir%" 2>nul || (
  if not exist "%profileDir%" exit /b 1
  goto newProfile
)
mkdir "%profileDir%\Default" || exit /b 1
> "%profileDir%\Default\Preferences" echo {"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}
if errorlevel 1 exit /b 1
echo "%profileDir%"
if defined prepareOnly (
  if defined proxyArg echo %proxyArg%
  exit /b 0
)
start "" "%chrome%" --no-first-run "--user-data-dir=%profileDir%" %proxyArg%
exit /b %errorlevel%
:usage
echo Usage: chrome-webrtc.cmd [--proxy-port 1-65535] 1>&2
exit /b 2
