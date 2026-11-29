#!/usr/bin/env bash
# gtmux one-line installer.
#
# Usage:
#   curl -fsSL https://ccy.dev/gtmux/install | bash
#
# Pin a version:
#   curl -fsSL https://ccy.dev/gtmux/install | GTMUX_VERSION=vX.Y.Z bash
#   Replace vX.Y.Z with the release tag to install. Pass installer options to bash.
#
# CN networks: if even fetching THIS script fails (raw.githubusercontent.com is
#   blocked), bootstrap from a mirror — the script then mirror-falls-back its own
#   downloads automatically:
#   curl -fsSL https://cdn.jsdelivr.net/gh/chenchaoyi/gtmux@main/install.sh | bash
#   (Already have gtmux? `gtmux update` installs assets without executing this script.)
#
# CN networks (GitHub asset downloads often stall on objects.githubusercontent.com):
#   the installer is GitHub-first and AUTO-falls back to a mirror chain. Force a mode:
#   GTMUX_INSTALL_MIRROR=ghproxy            # skip the GitHub-first attempt, go to mirrors
#   GTMUX_INSTALL_MIRROR=https://my.proxy/  # a custom <prefix><github-url> proxy
#   GTMUX_INSTALL_MIRROR=github             # GitHub only, no mirrors
#
# What it does:
#   1. Confirms host is macOS/Linux arm64 / x86_64
#   2. Resolves the release version (default: latest tag)
#   3. Downloads the matching tarball + SHASUMS256.txt, verifies SHA256
#   4. Installs the CLI binary to ~/.local/bin/gtmux (atomic swap)
#   5. Installs/updates the native menu-bar app (~/Applications/Gtmux.app) and
#      launches it — skip with GTMUX_NO_APP=1, start-at-login with GTMUX_APP_LOGIN=1
#   6. Prints a PATH hint if ~/.local/bin isn't on PATH
#
# Trust: SHASUMS256.txt is tried GitHub-direct first, then mirrors. If the checksum
# also comes from a mirror, verification trusts that mirror; the completion notice
# names the source. macOS ships bash 3.2 — this script stays 3.2-compatible.

set -euo pipefail

REPO_SLUG="${GTMUX_REPO:-chenchaoyi/gtmux}"
BIN_DIR="${GTMUX_BIN_DIR:-${HOME}/.local/bin}"
TMP_DIR=""

# BEGIN GENERATED SIGNED RELEASE FEED
# Shared by the generated bootstrap and install.sh. Bash 3.2 compatible.
_feed_origins='https://downloads.ccy.dev
https://downloads.ccy.pub'
_feed_fetch() {
  local version="${1#v}" path origin compact payload signature result
  FEED_PAYLOAD=""
  command -v openssl >/dev/null 2>&1 || return 1
  path=stable.json
  if [ -n "$version" ]; then
    printf '%s\n' "$version" | LC_ALL=C grep -Eq '^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$' || return 1
    path="v${version}/manifest.json"
  fi
  cat > "$TMP_DIR/release-public.pem" <<'PUBLIC_KEY'
-----BEGIN PUBLIC KEY-----
MIIBojANBgkqhkiG9w0BAQEFAAOCAY8AMIIBigKCAYEA0cpoBjr42cKxTZtJOnUO
kIxyDITclBdsN6fxu5Q2h0FcSYw/EQJrbHVnbwsxcP8mq8pLXNgJJmygq0JoHXr+
KDX9R+7AJ/0ZdArqrcZ/gAe0Hyhdk9d3AuWVFyeePXUUkzUP3DVJ3dNyg/Y5IGnT
C+oYR0AThX2N5ZcZONNS6KyUPMpMLfmdAW6+dcU8W4Iz7Hx6rtnqT/X0U5udil3/
xAWEmAKBT4Hnfi4ZvZLut1eLn2awzVPBHrMWHqtGHiAPdPEwy22KYpY5PORw8E8H
5traGGIeBpCJESX8S65dh58ikAzLMaaNOfD2dcszfkvDm5ZE2XsO+xqQauCKlbO7
7u251f32T6Yh1zNRh8WDKEJKq5rmy6Xf2cPNt2F2BvM3JupFmIiLnWdisrhaCOcX
aq/ehII3wXcw0kb8JZU0gzi4CL8uaroWK4p5qsVaojIBLBT06u43+2EsFGUv/4Zr
uc9kZPR78VpJVleFRyrDptD0Lr6AYz+dVXklIRvIFFfrAgMBAAE=
-----END PUBLIC KEY-----
PUBLIC_KEY
  while IFS= read -r origin; do
    if curl --proto '=https' --max-time 12 --max-filesize 65536 -fsS "$origin/gtmux/$path" -o "$TMP_DIR/feed.json" 2>/dev/null; then :; else
      result=$?
      [ "$result" != 63 ] || return 2
      continue
    fi
    [ "$(wc -c < "$TMP_DIR/feed.json" | tr -d ' ')" -le 65536 ] || return 2
    compact="$(tr -d '\r\n' < "$TMP_DIR/feed.json")"
    payload="$(printf '%s' "$compact" | sed -nE 's/^\{"payload":"([A-Za-z0-9+/]+={0,2})","signature":"[A-Za-z0-9+/]+={0,2}"\}$/\1/p')"
    signature="$(printf '%s' "$compact" | sed -nE 's/^\{"payload":"[A-Za-z0-9+/]+={0,2}","signature":"([A-Za-z0-9+/]+={0,2})"\}$/\1/p')"
    [ -n "$payload" ] && [ -n "$signature" ] || return 2
    printf '%s' "$payload" | openssl base64 -d -A > "$TMP_DIR/feed-payload.json" 2>/dev/null || return 2
    printf '%s' "$signature" | openssl base64 -d -A > "$TMP_DIR/feed-signature" 2>/dev/null || return 2
    openssl dgst -sha256 -verify "$TMP_DIR/release-public.pem" -signature "$TMP_DIR/feed-signature" "$TMP_DIR/feed-payload.json" >/dev/null 2>&1 || return 2
    FEED_VERSION="$(awk -F'"' '$2=="version" {print $4;exit}' "$TMP_DIR/feed-payload.json")"
    printf '%s\n' "$FEED_VERSION" | LC_ALL=C grep -Eq '^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$' || return 2
    [ -z "$version" ] || [ "$FEED_VERSION" = "$version" ] || return 2
    FEED_PAYLOAD="$TMP_DIR/feed-payload.json"
    return 0
  done <<ORIGINS
$_feed_origins
ORIGINS
  return 1
}
_feed_meta() {
  [ -n "${FEED_PAYLOAD:-}" ] || return 1
  awk -F'"' -v n="$1" '$2==n {found=1;next} found&&$2=="sha256" {sha=$4} found&&$2=="size" {gsub(/[^0-9]/,"",$3);print sha" "$3;exit}' "$FEED_PAYLOAD"
}
_feed_check_file() {
  local file="$1" name="$2" sha size actual
  read -r sha size <<META
$(_feed_meta "$name")
META
  printf '%s\n' "$sha" | LC_ALL=C grep -Eq '^[0-9a-f]{64}$' || return 1
  case "$size" in ''|*[!0-9]*) return 1 ;; esac
  [ "${#size}" -le 9 ] && [ "$size" -gt 0 ] && [ "$size" -le 268435456 ] || return 1
  [ "$(wc -c < "$file" | tr -d ' ')" = "$size" ] || return 1
  actual="$(openssl dgst -sha256 -r "$file" | awk '{print $1}')" || return 1
  [ "$actual" = "$sha" ]
}
_feed_download() {
  local name="$1" dest="$2" origin sha size
  read -r sha size <<META
$(_feed_meta "$name")
META
  case "$size" in ''|*[!0-9]*) return 1 ;; esac
  [ "${#size}" -le 9 ] && [ "$size" -gt 0 ] && [ "$size" -le 268435456 ] || return 1
  while IFS= read -r origin; do
    if curl --proto '=https' --max-time 30 --max-filesize "$size" -fsS "$origin/gtmux/v$FEED_VERSION/$name" -o "$dest" 2>/dev/null && _feed_check_file "$dest" "$name"; then return 0; fi
  done <<ORIGINS
$_feed_origins
ORIGINS
  return 1
}
# END GENERATED SIGNED RELEASE FEED

# ---- color (TTY only) ----
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != "dumb" ]; then
  GREEN="$(printf '\033[32m')"; RED="$(printf '\033[31m')"
  DIM="$(printf '\033[2m')"; BOLD="$(printf '\033[1m')"; RESET="$(printf '\033[0m')"
else
  GREEN="" RED="" DIM="" BOLD="" RESET=""
fi

die()  { echo "${RED}gtmux install: error:${RESET} $*" >&2; exit 1; }
note() { echo "gtmux install: $*"; }
step() { printf '%s[%s/%s]%s %-9s %s %s✓%s\n' "$DIM" "$1" "$STEPS" "$RESET" "$2" "$3" "$GREEN" "$RESET"; }
# Numbered steps: 5 with the menu-bar app, 4 when GTMUX_NO_APP skips it.
STEPS=5; [ -n "${GTMUX_NO_APP:-}" ] && STEPS=4

cleanup() { [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ] && rm -rf "$TMP_DIR"; }
trap cleanup EXIT

# detect_locale — `zh` if macOS-preferred language starts with zh, else `en`.
detect_locale() {
  local pref
  pref="$(defaults read -g AppleLanguages 2>/dev/null | tr -d '(),"' | awk 'NF{print $1; exit}')"
  case "${GTMUX_LANG:-${LC_ALL:-${LANG:-$pref}}}" in zh*) echo zh ;; *) echo en ;; esac
}
LOCALE="$(detect_locale)"

# ---- mirror resolution ----
# auto    — GitHub first, then walk the proxy chain on failure (default)
# github  — GitHub only
# ghproxy — skip GitHub-first for the tarball, go straight to the proxy chain
# <url>   — a custom http(s):// proxy prefix used as <prefix><github-url>
# SHASUMS is always tried GitHub-direct first; mirror fallback remains possible.
_MIRROR_PROXY_CHAIN='https://ghfast.top/
https://gh-proxy.com/
https://ghproxy.net/'

case "${GTMUX_INSTALL_MIRROR:-auto}" in
  auto)    MIRROR=auto;   MIRROR_PROXIES="$_MIRROR_PROXY_CHAIN" ;;
  github)  MIRROR=github; MIRROR_PROXIES="" ;;
  ghproxy) MIRROR=ghproxy; MIRROR_PROXIES="$_MIRROR_PROXY_CHAIN" ;;
  http://*|https://*)
    MIRROR=custom; MIRROR_PROXIES="${GTMUX_INSTALL_MIRROR%/}/" ;;
  *)
    die "unknown GTMUX_INSTALL_MIRROR: ${GTMUX_INSTALL_MIRROR} (expected auto|github|ghproxy|<http(s)://proxy/>)" ;;
esac

_mirror_host() { local h="${1#http://}"; h="${h#https://}"; echo "${h%%/*}"; }

mirror_fallback_notice() {
  local host; host="$(_mirror_host "$1")"
  case "$LOCALE" in
    zh) echo "GitHub 下载失败(网络可能受限);切换到 ${host} 镜像重试..." ;;
    *)  echo "GitHub download failed (likely CN network); retrying via ${host} mirror..." ;;
  esac
}
mirror_completion_notice() {
  local tsrc="$1" ssrc="$2" thost shost
  thost="$(_mirror_host "$tsrc")"; shost="$(_mirror_host "$ssrc")"
  if [ "$ssrc" = github ]; then
    case "$LOCALE" in
      zh) echo "tarball 经 ${thost} 镜像;SHASUMS 从 GitHub 直连,信任锚定 GitHub" ;;
      *)  echo "tarball via ${thost} mirror; SHASUMS direct from GitHub — trust anchored on GitHub" ;;
    esac
  else
    case "$LOCALE" in
      zh) echo "SHASUMS 经 ${shost} 镜像;信任锚定该镜像(SHA256 仍校验)" ;;
      *)  echo "SHASUMS via ${shost} mirror; trust anchored on that mirror (SHA256 still verified)" ;;
    esac
  fi
}

# validate_download — guard against a proxy that 200s an HTML landing page.
validate_download() {
  local file="$1" kind="$2"
  [ -s "$file" ] || return 1
  case "$kind" in
    shasums) awk -v n="$TARBALL_NAME" '$2 ~ n && $1 ~ /^[0-9a-fA-F]{64}$/ {ok=1} END{exit ok?0:1}' "$file" ;;
    tarball) gzip -t "$file" 2>/dev/null ;;
    zip)     unzip -tqq "$file" >/dev/null 2>&1 ;; # rejects an HTML landing page
    *) return 0 ;;
  esac
}

# build_candidates — emit "src url" lines in priority order for the mode.
build_candidates() {
  local url="$1" force_gh="$2" p
  if [ -n "${FEED_PAYLOAD:-}" ]; then
    while IFS= read -r p; do
      printf '%s %s/gtmux/v%s/%s\n' "$p" "$p" "$FEED_VERSION" "${url##*/}"
    done <<OFFICIAL
$_feed_origins
OFFICIAL
  fi
  if [ "$MIRROR" = github ] || [ "$MIRROR" = auto ] || [ "$MIRROR" = custom ] || [ "$force_gh" = 1 ]; then
    printf 'github %s\n' "$url"
  fi
  if [ "$MIRROR" != github ]; then
    printf '%s\n' "$MIRROR_PROXIES" | while IFS= read -r p; do
      [ -z "$p" ] && continue
      printf '%s %s%s\n' "${p%/}" "$p" "$url"
    done
  fi
}

# download_with_fallback <url> <dest> <used_var> [kind] [force_gh]
# Walks the candidate chain; accepts the first attempt that transfers AND passes
# the content check. Writes the winning src into the named global (bash 3.2 eval).
download_with_fallback() {
  local url="$1" dest="$2" used_var="$3" kind="${4:-plain}" force_gh="${5:-0}"
  local src curl_url
  while IFS=' ' read -r src curl_url; do
    [ -z "$curl_url" ] && continue
    [ "$src" != github ] && note "$(mirror_fallback_notice "$src")"
    if curl --max-time 20 -fsSL --output "$dest" "$curl_url" 2>/dev/null && validate_download "$dest" "$kind" && { [ -z "${FEED_PAYLOAD:-}" ] || _feed_check_file "$dest" "${url##*/}"; }; then
      eval "${used_var}=\"\$src\""
      return 0
    fi
    rm -f "$dest"
  done <<EOF
$(build_candidates "$url" "$force_gh")
EOF
  return 1
}

# resolve_latest_version — GitHub API fast path, else follow the
# releases/latest redirect through the candidate chain (proxies relay it).
resolve_latest_version() {
  local v src curl_url final
  v="$(curl --max-time 10 -fsSL "https://api.github.com/repos/${REPO_SLUG}/releases/latest" 2>/dev/null \
        | awk -F'"' '/"tag_name"/ {print $4; exit}')" || true
  if [ -n "$v" ]; then printf '%s\n' "$v"; return 0; fi
  while IFS=' ' read -r src curl_url; do
    [ -z "$curl_url" ] && continue
    [ "$src" != github ] && note "$(mirror_fallback_notice "$src")" >&2
    final="$(curl --max-time 20 -fsSL -o /dev/null -w '%{url_effective}' "$curl_url" 2>/dev/null)" || continue
    case "$final" in
      */tag/*)
        v="${final##*/tag/}"
        case "$v" in v[0-9]*|[0-9]*) printf '%s\n' "$v"; return 0 ;; esac ;;
    esac
  done <<EOF
$(build_candidates "https://github.com/${REPO_SLUG}/releases/latest" 0)
EOF
  return 1
}

# ---- platform check ----
OS="$(uname -s)"; ARCH_RAW="$(uname -m)"
case "$OS" in
  Darwin) PLATFORM=darwin ;;
  Linux) PLATFORM=linux; GTMUX_NO_APP=1; STEPS=4 ;;
  *) die "unsupported operating system: $OS (supported: macOS and Linux)" ;;
esac
# `uname -m` reports the arch of the PROCESS, not the machine. Under Rosetta it says
# x86_64 on Apple Silicon — so an installer run from a translated shell (or from an
# x86 gtmux calling `gtmux update`) fetched the amd64 build onto an M-series Mac, and
# the result perpetuated itself: the x86 binary it just installed runs translated, so
# the NEXT update sees x86_64 again. sysctl.proc_translated=1 is the definitive
# "you are being translated, the hardware is arm64" signal.
if [ "$PLATFORM" = darwin ] && [ "$ARCH_RAW" = "x86_64" ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = "1" ]; then
  ARCH_RAW="arm64"
fi
case "$ARCH_RAW" in
  arm64|aarch64) ARCH="arm64" ;;
  x86_64|amd64)  ARCH="amd64" ;;
  *) die "unsupported arch: $ARCH_RAW (gtmux ships arm64 + amd64 builds)" ;;
esac

printf '\n  %sgtmux%s installer\n\n' "$BOLD" "$RESET"
step 1 "Host" "${PLATFORM}-${ARCH}"

# Resolve authenticated metadata before any version or asset lookup. A bad signature
# is an error, never a reason to weaken trust through another source.
TMP_DIR="$(mktemp -d -t gtmux-install.XXXXXX)"
FEED_PAYLOAD=""
if [ "$REPO_SLUG" = chenchaoyi/gtmux ] && [ "$MIRROR" = auto ]; then
  if _feed_fetch "${GTMUX_VERSION:-}"; then
    GTMUX_VERSION="v$FEED_VERSION"
    note "release metadata verified with the embedded signing key"
  else
    feed_result=$?
    [ "$feed_result" != 2 ] || die "invalid official release signature or metadata; stopped"
    note "official mirrors unavailable; trying the existing GitHub channel"
  fi
fi

# ---- resolve version ----
if [ -n "${GTMUX_VERSION:-}" ]; then
  VERSION="v${GTMUX_VERSION#v}"
else
  VERSION="$(resolve_latest_version)" || true
  [ -n "$VERSION" ] || die "could not resolve latest release (GitHub API + mirror chain all failed); pin one with GTMUX_VERSION=vX.Y.Z, or see GTMUX_INSTALL_MIRROR options"
fi
step 2 "Release" "$VERSION"

NUM_VERSION="${VERSION#v}"
TARBALL_NAME="gtmux-${NUM_VERSION}-${PLATFORM}-${ARCH}.tar.gz"
TARBALL_URL="https://github.com/${REPO_SLUG}/releases/download/${VERSION}/${TARBALL_NAME}"
SHASUMS_URL="https://github.com/${REPO_SLUG}/releases/download/${VERSION}/SHASUMS256.txt"

# ---- download + verify ----
TARBALL_MIRROR=""; SHASUMS_MIRROR=""
download_with_fallback "$TARBALL_URL" "${TMP_DIR}/${TARBALL_NAME}" TARBALL_MIRROR tarball 0 \
  || die "tarball download failed — GitHub and every mirror exhausted: $TARBALL_URL"
download_with_fallback "$SHASUMS_URL" "${TMP_DIR}/SHASUMS256.txt" SHASUMS_MIRROR shasums 1 \
  || die "SHASUMS256.txt download failed — GitHub and every mirror exhausted: $SHASUMS_URL"

EXPECTED_SHA="$(awk -v n="$TARBALL_NAME" '$2 == n || $2 == "*" n {print $1}' "${TMP_DIR}/SHASUMS256.txt" | head -1)"
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL_SHA="$(sha256sum "${TMP_DIR}/${TARBALL_NAME}" | awk '{print $1}')"
else
  ACTUAL_SHA="$(shasum -a 256 "${TMP_DIR}/${TARBALL_NAME}" | awk '{print $1}')"
fi
[ "$ACTUAL_SHA" = "$EXPECTED_SHA" ] || die "sha256 mismatch on $TARBALL_NAME (expected $EXPECTED_SHA, got $ACTUAL_SHA)"
step 3 "Verify" "sha256 ${ACTUAL_SHA:0:8}…"
if [ -z "${FEED_PAYLOAD:-}" ] && { [ "$TARBALL_MIRROR" != github ] || [ "$SHASUMS_MIRROR" != github ]; }; then
  note "$(mirror_completion_notice "$TARBALL_MIRROR" "$SHASUMS_MIRROR")"
fi

# ---- install (atomic swap) ----
mkdir -p "$BIN_DIR"
tar -xzf "${TMP_DIR}/${TARBALL_NAME}" -C "$TMP_DIR"
[ -x "${TMP_DIR}/gtmux" ] || die "extracted tarball missing the gtmux binary"
mv "${TMP_DIR}/gtmux" "${BIN_DIR}/gtmux.new"
chmod +x "${BIN_DIR}/gtmux.new"
mv -f "${BIN_DIR}/gtmux.new" "${BIN_DIR}/gtmux"
# curl-delivered files get a quarantine xattr; strip it so first run isn't blocked.
xattr -d com.apple.quarantine "${BIN_DIR}/gtmux" 2>/dev/null || true
step 4 "Install" "${BIN_DIR}/gtmux"

# Upgrade an existing optional client through the newly installed CLI's policy.
# Old pinned gtmux releases lack this target; do not reinterpret their commands.
if command -v cloudflared >/dev/null 2>&1; then
  if "${BIN_DIR}/gtmux" install --help 2>/dev/null | grep -q 'cloudflared \[--yes\]'; then
    "${BIN_DIR}/gtmux" install cloudflared --yes || die "gtmux is installed, but the existing cloudflared security update did not complete; follow the error above"
  else
    note "this pinned gtmux cannot update cloudflared; check its security version through the original installation channel"
  fi
fi

# ---- menu-bar app (~/Applications/Gtmux.app) ----
# A native macOS app (Swift) shipped as a separate universal, Developer ID-signed and notarized
# bundle. Signed metadata authenticates its SHA256 and size when available.
# Legacy releases without signed metadata retain structural ZIP validation. Opt out with
# GTMUX_NO_APP=1; start it at login with GTMUX_APP_LOGIN=1.
APP_DIR="${HOME}/Applications"
# Co-locate with an existing install so the two app channels don't diverge into two
# copies: the Homebrew cask installs to /Applications/Gtmux.app, this installer (and
# `gtmux update`) to ~/Applications. If the app ALREADY lives
# in /Applications (a `brew install --cask gtmux-app`) and NOT in ~/Applications,
# update that bundle in place — otherwise `gtmux update` would leave a second copy in
# ~/Applications while the cask's /Applications one goes stale, which then breaks a
# later `brew upgrade` ("App source '/Applications/Gtmux.app' is not there").
if [ -d "/Applications/Gtmux.app" ] && [ ! -d "${HOME}/Applications/Gtmux.app" ] && [ -w "/Applications" ]; then
  APP_DIR="/Applications"
fi
LSREGISTER="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
APP_UPDATED="" # set to 1 ONLY when the menu-bar app is actually downloaded + swapped —
# NOT just because an old Gtmux.app is present, so a failed app download reports honestly.
HAD_APP=""
if [ -d "${APP_DIR}/Gtmux.app" ] || [ -d "/Applications/Gtmux.app" ]; then
  HAD_APP=1
fi
if [ -z "${GTMUX_NO_APP:-}" ]; then
  APP_ZIP="Gtmux-${NUM_VERSION}-macos.zip"
  APP_URL="https://github.com/${REPO_SLUG}/releases/download/${VERSION}/${APP_ZIP}"
  APP_MIRROR=""
  if download_with_fallback "$APP_URL" "${TMP_DIR}/${APP_ZIP}" APP_MIRROR zip 0 \
     && rm -rf "${TMP_DIR}/app" && mkdir -p "${TMP_DIR}/app" \
     && ditto -x -k "${TMP_DIR}/${APP_ZIP}" "${TMP_DIR}/app" 2>/dev/null \
     && [ -d "${TMP_DIR}/app/Gtmux.app" ]; then
    mkdir -p "$APP_DIR"
    rm -rf "${APP_DIR}/Gtmux.app.new"
    mv "${TMP_DIR}/app/Gtmux.app" "${APP_DIR}/Gtmux.app.new"
    # Stop a running instance (old gtmux-menubar or new GtmuxBar) so the swap +
    # relaunch picks up the new build.
    pkill -f 'Gtmux.app/Contents/MacOS/gtmux-menubar' 2>/dev/null || true
    pkill -f 'Gtmux.app/Contents/MacOS/GtmuxBar' 2>/dev/null || true
    rm -rf "${APP_DIR}/Gtmux.app"
    mv "${APP_DIR}/Gtmux.app.new" "${APP_DIR}/Gtmux.app"   # same-fs rename (atomic)
    xattr -dr com.apple.quarantine "${APP_DIR}/Gtmux.app" 2>/dev/null || true
    "$LSREGISTER" -f "${APP_DIR}/Gtmux.app" 2>/dev/null || true
    # Opt-in login item (LaunchAgent) so it starts on every login.
    if [ -n "${GTMUX_APP_LOGIN:-}" ]; then
      LA_DIR="${HOME}/Library/LaunchAgents"; LA="${LA_DIR}/com.gtmux.menubar.plist"
      mkdir -p "$LA_DIR"
      cat > "$LA" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.gtmux.menubar</string>
  <key>ProgramArguments</key><array><string>${APP_DIR}/Gtmux.app/Contents/MacOS/GtmuxBar</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><false/>
</dict></plist>
PLIST
      launchctl unload "$LA" 2>/dev/null || true
      launchctl load -w "$LA" 2>/dev/null || true
    fi
    # Force a NEW instance (open -n): the pkill above only SENT SIGTERM and returns at
    # once, so the old GtmuxBar may not have exited yet — a bare `open` would then just
    # re-activate the dying old instance instead of launching the freshly-swapped
    # binary, leaving the app stuck on "Updating…". `-n` always starts the swapped
    # bundle; the app's newest-wins single-instance guard terminates any older one.
    #
    # `env -u GTMUX_VERSION`: the installer runs with GTMUX_VERSION pinned (from
    # `gtmux update`, which resolves the target tag in Go), and `open -n` would leak
    # that pin into the long-lived app process's environment. The app's in-menu
    # "click to update" then re-runs `gtmux update` inheriting GTMUX_VERSION=<current>,
    # which Go honors instead of resolving the latest — so the app reinstalls its OWN
    # version forever and the "new version" banner never clears. Strip it here so the
    # app always starts with a clean environment and self-update can reach the latest.
    env -u GTMUX_VERSION open -n "${APP_DIR}/Gtmux.app" 2>/dev/null || true
    step 5 "Menu bar" "${APP_DIR}/Gtmux.app"
    APP_UPDATED=1
  else
    note 'menu-bar app: download/unzip failed — CLI is installed; retry with `gtmux install app` or skip with GTMUX_NO_APP=1'
  fi
fi

# ---- PATH hint ----
printf '\n  %sInstalled.%s  %sgtmux %s%s\n' "$BOLD" "$RESET" "$DIM" "$VERSION" "$RESET"
if [ -z "${GTMUX_NO_APP:-}" ]; then
  if [ -n "$APP_UPDATED" ]; then
    case "$LOCALE" in
      zh) printf '  菜单栏 app 已启动 — 看右上角的 gtmux 标记(有状态时着色，左键点开)\n' ;;
      *)  printf '  menu-bar app launched — look for the gtmux mark up top (it tints when agents need you; left-click it)\n' ;;
    esac
  elif [ -n "$HAD_APP" ]; then
    # The CLI updated but the app download/unzip failed — the OLD app is still running, so
    # say so plainly instead of implying the app is now current (the reported confusion).
    case "$LOCALE" in
      zh) printf '  菜单栏 app 未更新(下载失败) — 仍是旧版本；联网后跑 `gtmux install app` 或 `gtmux update` 重试(CN 网络可走代理，如 HTTPS_PROXY=…)，或 GTMUX_NO_APP=1 只更新 CLI\n' ;;
      *)  printf '  menu-bar app NOT updated (download failed) — still the previous version; retry with `gtmux install app` or `gtmux update` when reachable (behind a proxy on a CN network, e.g. HTTPS_PROXY=…), or GTMUX_NO_APP=1 for CLI-only\n' ;;
    esac
  else
    case "$LOCALE" in
      zh) printf '  菜单栏 app 未安装(下载失败) — 联网后跑 `gtmux install app` 安装(CN 网络可走代理，如 HTTPS_PROXY=…)，或 GTMUX_NO_APP=1 只装 CLI\n' ;;
      *)  printf '  menu-bar app not installed (download failed) — run `gtmux install app` when reachable (behind a proxy on a CN network, e.g. HTTPS_PROXY=…), or GTMUX_NO_APP=1 for CLI-only\n' ;;
    esac
  fi
fi
case ":$PATH:" in
  *":${BIN_DIR}:"*)
    case "$LOCALE" in
      zh) printf '  下一步: 运行 %sgtmux%s 看用法\n\n' "$BOLD" "$RESET" ;;
      *)  printf '  next: run %sgtmux%s for usage\n\n' "$BOLD" "$RESET" ;;
    esac ;;
  *)
    SHELL_NAME="$(basename "${SHELL:-/bin/zsh}")"
    case "$SHELL_NAME" in
      zsh)  RC="~/.zshrc";  LINE="export PATH=\"\$HOME/.local/bin:\$PATH\"" ;;
      bash) RC="~/.bashrc"; LINE="export PATH=\"\$HOME/.local/bin:\$PATH\"" ;;
      fish) RC="~/.config/fish/config.fish"; LINE="fish_add_path \$HOME/.local/bin" ;;
      *)    RC=""; LINE="" ;;
    esac
    if [ -n "$RC" ]; then
      case "$LOCALE" in
        zh) printf '  下一步: 把这行加到 %s:\n    %s\n\n' "$RC" "$LINE" ;;
        *)  printf '  next: add to %s:\n    %s\n\n' "$RC" "$LINE" ;;
      esac
    else
      printf '  next: add %s to your PATH (shell: %s)\n\n' "$BIN_DIR" "$SHELL_NAME"
    fi ;;
esac
