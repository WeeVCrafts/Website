#!/bin/bash
# macOS, with dependencies already installed from the mobile lockfile.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
repo="$PWD"
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
export NODE_ENV=production EXPO_NO_TELEMETRY=1 EXPO_OFFLINE=1 EXPO_NO_DOTENV=1
export EXPO_PUBLIC_API_URL=https://weevcrafts.com SENTRY_DISABLE_AUTO_UPLOAD=true
unset SENTRY_AUTH_TOKEN EXPO_PUBLIC_SENTRY_MOBILE_DSN EXPO_PUBLIC_SENTRY_ENVIRONMENT
node --test scripts/android-qa/diagnostics.test.mjs
root=$(mktemp -d "$HOME/Library/Caches/WeevQA.XXXXXXXX")
echo "Disposable build $root"
mkdir "$root/app"
for entry in package.json package-lock.json node_modules withNotificationColor.js app.json google-services.json GoogleService-Info.plist tsconfig.json assets src; do
  cp -cR "weevcrafts_mobile/$entry" "$root/app/"
done
cd "$root/app"
./node_modules/.bin/expo prebuild --platform android --no-install
python3 "$repo/scripts/android-qa/prepare.py" "$root"
cd android
./gradlew :app:assembleRelease -Pandroid.kotlinVersion=2.3.20 -PreactNativeArchitectures=arm64-v8a --no-daemon --max-workers=2 -Pkotlin.compiler.execution.strategy=in-process
"$repo/scripts/android-qa/package.sh" "$root"
