#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
root="$1"
[[ "$root" == "$HOME"/Library/Caches/WeevQA.* ]]
apk="$root/app/android/app/build/outputs/apk/release/app-release.apk"
sdk="${ANDROID_HOME:-$HOME/Library/Android/sdk}/build-tools/37.0.0"
"$sdk/apksigner" verify --verbose "$apk"
"$sdk/aapt" dump badging "$apk" > "$root/badging"
grep -F "package: name='com.weevcrafts.mobile.qa'" "$root/badging"
grep -F "native-code: 'arm64-v8a'" "$root/badging"
grep -F "application-label:'WeevCrafts QA'" "$root/badging"
unzip -tq "$apk"
unzip -p "$apk" assets/index.android.bundle > "$root/bundle"
grep -aFq 'https://weevcrafts.com' "$root/bundle"
grep -aFq 'qa-events.txt' "$root/bundle"
if grep -aFq 'http://127.0.0.1:19080' "$root/bundle"; then
  echo 'Unexpected Docker origin in standalone APK' >&2
  exit 1
fi
# Keep diagnostics maps outside the handoff folder. Never share these with the APK.
private=".tmp/phase0/android-symbols/${root##*.}"
mkdir -p -m 700 "$private"
cp "$root/app/android/app/build/generated/sourcemaps/react/release/index.android.bundle.map" "$private/"
cp "$root/app/android/app/build/outputs/mapping/release/mapping.txt" "$private/"
shasum -a 256 "$apk" | cut -d ' ' -f1 > "$private/apk.sha256"
out=".tmp/phase0/android/${root##*.}"
mkdir -p "$out"
cp "$apk" "$out/WeevCrafts-QA-arm64.apk"
cp docs/android-qa-checklist.md "$out/"
(cd "$out" && shasum -a 256 WeevCrafts-QA-arm64.apk > SHA256.txt && shasum -a 256 -c SHA256.txt)
echo "$PWD/$out"
