#!/usr/bin/env bash
# Build Gtmux.app — the native macOS menu-bar app — from Swift source, bundling
# the cgo-free gtmux CLI alongside it (version-matched, no $PATH reliance).
#
#   ./build.sh                 # native-arch build → build/Gtmux.app
#   GTMUX_UNIVERSAL=1 ./build.sh   # universal (arm64 + x86_64) — used by CI
#   GTMUX_VERSION=v1.2.3 ./build.sh
#
# Requires: Xcode 15+ and the Go toolchain (for the bundled CLI).
set -euo pipefail
cd "$(dirname "$0")"
REPO_ROOT="$(cd .. && pwd)"
python3 "$REPO_ROOT/scripts/check_go_security.py"

BUNDLE="build/Gtmux.app"
APP_BIN="GtmuxBar"
VERSION="${GTMUX_VERSION:-$(cd "$REPO_ROOT" && git describe --tags --always --dirty 2>/dev/null || echo dev)}"
# GTMUX_TUNNEL_REG bakes the hosted-tunnel gate into the BUNDLED CLI too, so the
# menu-bar "remote access" toggle can drive hosted `gtmux tunnel` (empty → off).
# (Direct's server config is NOT baked — it's delivered by the Worker on a valid
# access code; see internal/app/tunnelself.go.)
P=github.com/chenchaoyi/gtmux/internal/app
LDFLAGS="-s -w -X ${P}.Version=${VERSION} -X ${P}.TunnelRegSecret=${GTMUX_TUNNEL_REG:-} -X ${P}.RelayToken=${GTMUX_RELAY_TOKEN:-}"

echo "==> go build gtmux CLI (cgo-free) to bundle"
mkdir -p build
if [ "${GTMUX_UNIVERSAL:-}" = "1" ]; then
  ( cd "$REPO_ROOT"
    CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$LDFLAGS" -o "macapp/build/gtmux-arm64" ./cmd/gtmux
    CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "$LDFLAGS" -o "macapp/build/gtmux-amd64" ./cmd/gtmux )
  lipo -create -output build/gtmux build/gtmux-arm64 build/gtmux-amd64
  rm -f build/gtmux-arm64 build/gtmux-amd64
else
  ( cd "$REPO_ROOT" && CGO_ENABLED=0 go build -ldflags "$LDFLAGS" -o "macapp/build/gtmux" ./cmd/gtmux )
fi

# Resolve signing identity once so widget team derivation and bundle signing match.
# Outside CI, auto-detect a local Developer ID Application certificate so reinstalling
# Gtmux.app keeps macOS TCC grants intact; pass GTMUX_ALLOW_ADHOC=1 (or GTMUX_SIGN_ID=-)
# for a disposable ad-hoc build.
IFS=$'\t' read -r SIGN_SOURCE SIGN_ID < <(python3 resolve_sign_id.py --describe)
if [ "$SIGN_SOURCE" = "auto" ] && [ -n "$SIGN_ID" ]; then
  echo "==> auto-detected signing identity: $SIGN_ID (set GTMUX_ALLOW_ADHOC=1 for ad-hoc)"
fi

# Derive the Mac-only group from a real signature, never a personal team constant.
WIDGET_TEAM=""
WIDGET_GROUP=""
if [ -n "$SIGN_ID" ]; then
  codesign --force --options runtime --entitlements Gtmux.entitlements --timestamp --sign "$SIGN_ID" build/gtmux
  WIDGET_TEAM="$(codesign -dv --verbose=4 build/gtmux 2>&1 | awk -F= '/^TeamIdentifier=/{print $2}')"
  [[ "$WIDGET_TEAM" =~ ^[A-Z0-9]{10}$ ]] || { echo "Cannot derive widget signing team" >&2; exit 1; }
  WIDGET_GROUP="${WIDGET_TEAM}.com.gtmux.menubar.usage"
fi
WIDGET_VERSION="${VERSION#v}"
[[ "$WIDGET_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || WIDGET_VERSION="0.0.0"
python3 Widget/prepare_signing.py --team "$WIDGET_TEAM" --output build/widget-signing
GTMUX_VERSION="$VERSION" GTMUX_WIDGET_VERSION="$WIDGET_VERSION" GTMUX_WIDGET_TEAM="$WIDGET_TEAM" GTMUX_WIDGET_GROUP="$WIDGET_GROUP" bash Widget/build-extension.sh

echo "==> assembling $BUNDLE"
rm -rf "$BUNDLE"
ditto build/widget/Build/Products/Release/Gtmux.app "$BUNDLE"
cp build/gtmux "$BUNDLE/Contents/MacOS/gtmux"
chmod +x "$BUNDLE/Contents/MacOS/"*
# Xcode embeds the extension, shared resource bundle and App Intents metadata.
# Keep the resources in Contents/Resources/GtmuxUsageWidgets_GtmuxUsageWidgets.bundle.
# App icon (the gtmux pane-grid logo) — Info.plist points CFBundleIconFile at it.
if [ -f AppIcon.icns ]; then
  mkdir -p "$BUNDLE/Contents/Resources"
  cp AppIcon.icns "$BUNDLE/Contents/Resources/AppIcon.icns"
fi

# Code signing. Set GTMUX_SIGN_ID to a "Developer ID Application: …" identity
# for a STABLE signature (TCC permissions then persist across updates instead of
# re-prompting every reinstall — the ad-hoc fallback changes identity each build)
# and Hardened Runtime (required for notarization). Falls back to ad-hoc.
# Sign nested code (the bundled CLI) BEFORE the outer bundle; avoid --deep.
# Entitlements: the Hardened Runtime BLOCKS Apple Events unless the app carries
# com.apple.security.automation.apple-events — without it `gtmux focus` can't raise
# the terminal tab (tccd: "requires entitlement … but it is missing"). Sign the app
# binary (the responsible process) AND the bundled CLI with it. build.sh runs from
# macapp/, so the path is relative.
ENT="Gtmux.entitlements"
SIGN_ID="${SIGN_ID:-${GTMUX_SIGN_ID:-}}"
PARENT_ENT="build/widget-signing/parent.entitlements"
WIDGET_ENT="build/widget-signing/widget.entitlements"
if [ -n "$SIGN_ID" ]; then
  echo "==> code signing (Developer ID, hardened runtime, automation entitlement)"
  codesign --force --options runtime --entitlements "$ENT" --timestamp --sign "$SIGN_ID" "$BUNDLE/Contents/MacOS/gtmux"
  codesign --force --options runtime --entitlements "$WIDGET_ENT" --timestamp --sign "$SIGN_ID" "$BUNDLE/Contents/PlugIns/GtmuxUsageWidget.appex"
  codesign --force --options runtime --entitlements "$PARENT_ENT" --timestamp --sign "$SIGN_ID" "$BUNDLE/Contents/MacOS/${APP_BIN}"
  codesign --force --options runtime --entitlements "$PARENT_ENT" --timestamp --sign "$SIGN_ID" "$BUNDLE"
  codesign --verify --strict "$BUNDLE/Contents/PlugIns/GtmuxUsageWidget.appex"
  codesign --verify --strict --verbose=2 "$BUNDLE" || { echo "codesign verify failed" >&2; exit 1; }
  echo "   signed."
  # Notarize + staple when notary credentials are present, so the app opens on OTHER
  # Macs without Gatekeeper friction (no `xattr`/right-click dance). Two credential
  # styles: a keychain profile (local dev) or an App Store Connect API key (CI).
  NOTARY_ARGS=""
  if [ -n "${GTMUX_NOTARY_PROFILE:-}" ]; then
    NOTARY_ARGS="--keychain-profile ${GTMUX_NOTARY_PROFILE}"
  elif [ -n "${GTMUX_NOTARY_KEY:-}" ] && [ -n "${GTMUX_NOTARY_KEY_ID:-}" ] && [ -n "${GTMUX_NOTARY_ISSUER:-}" ]; then
    NOTARY_ARGS="--key ${GTMUX_NOTARY_KEY} --key-id ${GTMUX_NOTARY_KEY_ID} --issuer ${GTMUX_NOTARY_ISSUER}"
  fi
  if [ -z "$NOTARY_ARGS" ] && [ "${GTMUX_REQUIRE_NOTARIZE:-0}" = 1 ]; then
    echo "GTMUX_REQUIRE_NOTARIZE=1 but the notary credentials are incomplete (need GTMUX_NOTARY_PROFILE, or all of GTMUX_NOTARY_KEY/_KEY_ID/_ISSUER); refusing to build an app that would ship un-notarized" >&2
    exit 1
  fi
  if [ -n "$NOTARY_ARGS" ]; then
    echo "==> notarizing (submit + wait, then staple)…"
    ditto -c -k --keepParent "$BUNDLE" Gtmux-notarize.zip
    python3 "$REPO_ROOT/macapp/notarize.py" --archive Gtmux-notarize.zip --bundle "$BUNDLE"
    rm -f Gtmux-notarize.zip
    echo "   notarized + stapled."
  else
    echo "   NOT notarized — set GTMUX_NOTARY_PROFILE, or GTMUX_NOTARY_KEY/_ID/_ISSUER, to notarize."
  fi
else
  if [ "${GTMUX_REQUIRE_NOTARIZE:-0}" = 1 ]; then
    echo "GTMUX_REQUIRE_NOTARIZE=1 but no GTMUX_SIGN_ID: an ad-hoc app cannot be notarized" >&2
    exit 1
  fi
  echo "==> ad-hoc code signing (set GTMUX_SIGN_ID='Developer ID Application: …' for a stable signature)"
  # Ad-hoc isn't hardened, so Apple Events aren't blocked — but carry the same
  # entitlement so a local `make app` behaves identically to the shipped build.
  codesign --force --entitlements "$ENT" --sign - "$BUNDLE/Contents/MacOS/gtmux"
  codesign --force --entitlements "$WIDGET_ENT" --sign - "$BUNDLE/Contents/PlugIns/GtmuxUsageWidget.appex"
  codesign --force --entitlements "$PARENT_ENT" --sign - "$BUNDLE"
  codesign --verify --strict "$BUNDLE/Contents/PlugIns/GtmuxUsageWidget.appex"
  codesign --verify --strict "$BUNDLE"
fi

echo
echo "Built $(pwd)/$BUNDLE (version ${VERSION})"
