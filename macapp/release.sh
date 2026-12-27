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
PROFILE="${GTMUX_NOTARY_PROFILE:-gtmux-notary}"

# Auto-derive the signing identity (no need to set GTMUX_SIGN_ID).
SIGN_ID="${GTMUX_SIGN_ID:-$(security find-identity -v -p codesigning | grep -o '"Developer ID Application:[^"]*"' | head -1 | tr -d '"')}"
[ -n "$SIGN_ID" ] || { echo "no 'Developer ID Application' identity in your keychain — see docs/release-signing.md" >&2; exit 1; }

# Bake the hosted-tunnel + push-relay secrets into the BUNDLED CLI (build.sh reads
# them from the env). They're soft anti-abuse gates that NECESSARILY ship in the
# binary — kept out of git, in macapp/.release.env (gitignored). Without the reg,
# the shipped app's Anywhere is DEAD for anyone who installs only the cask: their
# app has no ~/.local/bin/gtmux to prefer, so it falls back to the empty-reg bundled
# CLI. So we hard-require it here — a local release must never silently ship broken.
if [ -f macapp/.release.env ]; then
  set -a; . macapp/.release.env; set +a
fi
[ -n "${GTMUX_TUNNEL_REG:-}" ] || {
  echo "GTMUX_TUNNEL_REG is empty — the shipped app's Anywhere would be dead for teammates who" >&2
  echo "install only the cask. Put it in macapp/.release.env (gitignored) or export it, then re-run." >&2
  echo "See docs/release-signing.md → 'Baking the tunnel/relay secrets'." >&2
  exit 1
}
[ -n "${GTMUX_RELAY_TOKEN:-}" ] || echo "WARNING: GTMUX_RELAY_TOKEN empty — push notifications will be OFF in this build." >&2

# Notary credentials: prefer an App Store Connect API key (GTMUX_NOTARY_KEY/_ID/
# _ISSUER) when set — it works in a NON-INTERACTIVE shell. A keychain profile needs
# an unlocked login keychain (notarytool prompts → "User interaction is not allowed"
# under a headless/agent shell), so it's the fallback. Export so build.sh inherits
# them (an array-expansion env prefix isn't treated as assignments by bash).
if [ -n "${GTMUX_NOTARY_KEY:-}" ] && [ -n "${GTMUX_NOTARY_KEY_ID:-}" ] && [ -n "${GTMUX_NOTARY_ISSUER:-}" ]; then
  export GTMUX_NOTARY_KEY GTMUX_NOTARY_KEY_ID GTMUX_NOTARY_ISSUER
  unset GTMUX_NOTARY_PROFILE
  NOTARY_DESC="API key ${GTMUX_NOTARY_KEY_ID}"
else
  export GTMUX_NOTARY_PROFILE="$PROFILE"
  NOTARY_DESC="keychain profile $PROFILE"
fi

echo "==> releasing $TAG"
echo "    identity: $SIGN_ID"
echo "    notary: $NOTARY_DESC"
echo "    tunnel reg: baked (${#GTMUX_TUNNEL_REG} chars)"
gh release view "$TAG" >/dev/null 2>&1 || { echo "release $TAG not found — push the tag first (git push origin $TAG)" >&2; exit 1; }

python3 scripts/release_acceptance.py --local "$TAG"

# 1. Build (Developer ID sign + notarize + staple, via build.sh). The reg/relay +
#    notary env exported above flows into build.sh (ldflags + notarytool).
GTMUX_UNIVERSAL=1 GTMUX_VERSION="$TAG" GTMUX_SIGN_ID="$SIGN_ID" \
  GTMUX_TUNNEL_REG="$GTMUX_TUNNEL_REG" GTMUX_RELAY_TOKEN="${GTMUX_RELAY_TOKEN:-}" macapp/build.sh

# 2. Zip the stapled bundle.
ZIP="Gtmux-${VERSION}-macos.zip"
rm -f "$ZIP"
ditto -c -k --keepParent macapp/build/Gtmux.app "$ZIP"
SHA="$(shasum -a 256 "$ZIP" | awk '{print $1}')"
echo "==> $ZIP  sha256=$SHA"

# 3. Upload to the release (clobber any ad-hoc build CI may have attached).
gh release upload "$TAG" "$ZIP" --clobber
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
rm -rf "$TAP" "$ZIP"
echo "DONE — teammates: brew install --cask chenchaoyi/tap/gtmux-app  (opens directly, notarized)"
