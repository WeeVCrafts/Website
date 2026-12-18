@echo off
setlocal
cd /d "%~dp0" || exit /b 1

if not exist "node_modules\.bin\expo.cmd" (
  echo Install the project's dependencies with npm ci, then open this launcher again.
  pause
  exit /b 1
)

set "EXPO_PUBLIC_API_URL=https://weevcrafts.com"
echo Opening the WeevCrafts catalog preview with its live public API.
echo Scan the Expo QR code from a phone on the same Wi-Fi network.
call npm.cmd run start -- --go --lan
set "PREVIEW_EXIT=%ERRORLEVEL%"
if not "%PREVIEW_EXIT%"=="0" pause
exit /b %PREVIEW_EXIT%
