#!/bin/bash
# The unsigned gate checks ARM64 on every host. The signed UI test app must run locally.
set -euo pipefail
export GTMUX_IOS_LOCAL_START="$(date -u +%FT%TZ)"
: "${RUNNER_TEMP:?Set RUNNER_TEMP to a dedicated build directory}"
python3 scripts/device_journeys.py ios --profile "${IOS_PROFILE:-full}" --preflight
cd mobileapp
unset APPIUM_HOME
node_modules/.bin/tsc --noEmit -p e2e/tsconfig.json
driver_version=$(node -p "require('./package-lock.json').packages['node_modules/appium-xcuitest-driver'].version")
node_modules/.bin/appium driver list --installed --json |
  jq -e --arg v "$driver_version" '.xcuitest | .installed and .version == $v'
dd="$RUNNER_TEMP/gtmux-ios-ci"
arch=$(uname -m)
case "$arch" in
  arm64|x86_64) ;;
  *) echo "Unsupported simulator host: $arch" >&2; exit 1 ;;
esac
xcodebuild -workspace ios/GtmuxMobile.xcworkspace -scheme GtmuxMobile \
  -configuration Release -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' -jobs 3 \
  -derivedDataPath "$dd" ARCHS="$arch" ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- build
app="$dd/Build/Products/Release-iphonesimulator/gtmux.app"
executable=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$app/Info.plist")
lipo "$app/$executable" -verify_arch "$arch"
cd ..
python3 scripts/device_journeys.py ios --profile "${IOS_PROFILE:-full}" --output "$RUNNER_TEMP/journeys" \
  --app "$app"
