#!/usr/bin/env bash
# Release the macOS app from your Mac: build a Developer ID-signed + NOTARIZED
# Gtmux.app, upload it to the GitHub release for the tag, and update the Homebrew
# cask. For the "notarize locally" path (no GitHub signing secrets) — the notary
# credentials live in a keychain profile. One-time setup + how-to: docs/release-signing.md.
#
#   make app-release                 # uses the latest tag
#   macapp/release.sh v0.12.40       # or an explicit tag
#
# Prereqs: a "Developer ID Application" cert in your keychain, a notarytool keychain
# profile (default name `gtmux-notary`, override with GTMUX_NOTARY_PROFILE), `gh`
# logged in, and the tag already pushed (so goreleaser created the release).
set -euo pipefail
cd "$(dirname "$0")/.."   # repo root

TAG="${1:-$(git describe --tags --abbrev=0)}"
VERSION="${TAG#v}"
if [ -f macapp/.release.env ]; then
  set -a; . macapp/.release.env; set +a
fi
export GTMUX_REQUIRE_NOTARIZE=1
if [ -z "${GTMUX_NOTARY_PROFILE:-}${GTMUX_NOTARY_KEY:-}${GTMUX_NOTARY_KEY_ID:-}${GTMUX_NOTARY_ISSUER:-}" ] &&
   [ -n "${ASC_KEY_PATH:-}" ] && [ -n "${ASC_KEY_ID:-}" ] && [ -n "${ASC_ISSUER_ID:-}" ]; then
  export GTMUX_NOTARY_KEY="$ASC_KEY_PATH" GTMUX_NOTARY_KEY_ID="$ASC_KEY_ID" GTMUX_NOTARY_ISSUER="$ASC_ISSUER_ID"
fi
if [ -n "${GTMUX_NOTARY_KEY:-}" ] && [ -n "${GTMUX_NOTARY_KEY_ID:-}" ] && [ -n "${GTMUX_NOTARY_ISSUER:-}" ]; then
  unset GTMUX_NOTARY_PROFILE
else
  export GTMUX_NOTARY_PROFILE="${GTMUX_NOTARY_PROFILE:-gtmux-notary}"
fi

python3 scripts/mac_fallback.py guard "$TAG"
export GTMUX_MAC_DECISION="$(date -u +%FT%TZ)"
python3 scripts/mac_fallback.py check
SIGN_ID="$(python3 -c 'import sys; sys.path.insert(0, "scripts"); import mac_fallback; print(mac_fallback.signing_identity())')"
echo "==> releasing $TAG"
python3 scripts/release_acceptance.py --local "$TAG"

# 1. Build (Developer ID sign + notarize + staple, via build.sh). The reg/relay +
#    notary env exported above flows into build.sh (ldflags + notarytool).
export GTMUX_MAC_BUILD_START="$(date -u +%FT%TZ)"
GTMUX_UNIVERSAL=1 GTMUX_VERSION="$TAG" GTMUX_SIGN_ID="$SIGN_ID" \
  GTMUX_TUNNEL_REG="$GTMUX_TUNNEL_REG" GTMUX_RELAY_TOKEN="${GTMUX_RELAY_TOKEN:-}" macapp/build.sh

# 2. Zip the stapled bundle.
STAGE="$(mktemp -d)"
ZIP="$STAGE/Gtmux-${VERSION}-macos.zip"
echo "Recovery archive: $ZIP"
ditto -c -k --keepParent macapp/build/Gtmux.app "$ZIP"
SHA="$(shasum -a 256 "$ZIP" | awk '{print $1}')"
echo "==> $ZIP  sha256=$SHA"

# 3. Verify the final ZIP and check for a competing publisher again.
python3 scripts/mac_fallback.py verify "$TAG" --archive "$ZIP"
export GTMUX_MAC_BUILD_END="$(date -u +%FT%TZ)"
python3 scripts/mac_fallback.py guard "$TAG"
gh release upload "$TAG" "$ZIP" --repo chenchaoyi/gtmux
echo "==> uploaded to release $TAG"
python3 scripts/release_acceptance.py --local "$TAG" "$SHA"

# 4. Update the Homebrew cask (gtmux-app) in the tap.
TAP="$(mktemp -d)"
gh repo clone chenchaoyi/homebrew-tap "$TAP" -- --depth 1 >/dev/null 2>&1
mkdir -p "$TAP/Casks"
cat > "$TAP/Casks/gtmux-app.rb" <<CASK
# Published by gtmux's release flow. DO NOT EDIT.
cask "gtmux-app" do
  version "${VERSION}"
  sha256 "${SHA}"

  url "https://github.com/chenchaoyi/gtmux/releases/download/v#{version}/Gtmux-#{version}-macos.zip"
  name "Gtmux"
  desc "Menu-bar companion for the gtmux session overview"
  homepage "https://github.com/chenchaoyi/gtmux"

  depends_on macos: :ventura

  app "Gtmux.app"

  zap trash: [
    "~/Library/Preferences/com.gtmux.menubar.plist",
  ]
end
CASK
(
  cd "$TAP"
  git add Casks/gtmux-app.rb
  if git diff --cached --quiet; then
    echo "==> cask already at ${VERSION}"
  else
    git commit -q -m "gtmux-app ${VERSION}"
    git push -q
    echo "==> cask gtmux-app → ${VERSION}"
  fi
)
rm -rf "$TAP"
python3 scripts/mac_fallback.py mirror "$TAG" --archive "$ZIP"
echo "DONE — teammates: brew install --cask chenchaoyi/tap/gtmux-app  (opens directly, notarized)"
