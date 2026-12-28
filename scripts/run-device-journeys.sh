#!/bin/bash
# Reuse CI's checked unsigned ARM64 products and dependencies for simulator signing.
set -euo pipefail
: "${RUNNER_TEMP:?Set RUNNER_TEMP to a dedicated build directory}"
cd mobileapp
unset APPIUM_HOME
node_modules/.bin/tsc --noEmit -p e2e/tsconfig.json
driver_version=$(node -p "require('./package-lock.json').packages['node_modules/appium-xcuitest-driver'].version")
node_modules/.bin/appium driver list --installed --json |
  jq -e --arg v "$driver_version" '.xcuitest | .installed and .version == $v'
dd="$RUNNER_TEMP/gtmux-ios-ci"
xcodebuild -workspace ios/GtmuxMobile.xcworkspace -scheme GtmuxMobile \
  -configuration Release -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' -jobs 3 \
  -derivedDataPath "$dd" ARCHS=arm64 ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- build
cd ..
python3 scripts/device_journeys.py ios --output "$RUNNER_TEMP/journeys" \
  --app "$dd/Build/Products/Release-iphonesimulator/gtmux.app"
