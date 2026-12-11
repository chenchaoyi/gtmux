#!/usr/bin/env bash
# Resolve the pinned Xcode DEVELOPER_DIR on GitHub macOS runners.
# Prefer the exact pinned DEVELOPER_DIR; if a runner image rolls a point release
# (e.g. Xcode_26.6.1.app replacing Xcode_26.6.app), fall back to the newest matching
# major.minor app bundle, emit a GitHub Actions ::warning::, and export DEVELOPER_DIR
# to the current shell and GITHUB_ENV. Fail closed if no matching minor exists.
#
# Usage (source inside workflow steps so DEVELOPER_DIR updates in-place):
#   source scripts/resolve-xcode.sh
# Or execute directly:
#   bash scripts/resolve-xcode.sh [/Applications/Xcode_26.6.app/Contents/Developer]

_gtmux_resolve_xcode() {
  local preferred="${1:-${DEVELOPER_DIR:-}}"
  local apps_dir="${GTMUX_XCODE_APPS_DIR:-/Applications}"
  if [ -z "$preferred" ]; then
    echo "resolve-xcode: DEVELOPER_DIR is empty" >&2
    return 1
  fi
  if [ -d "$preferred" ]; then
    export DEVELOPER_DIR="$preferred"
    if [ -n "${GITHUB_ENV:-}" ]; then
      printf 'DEVELOPER_DIR=%s\n' "$DEVELOPER_DIR" >> "$GITHUB_ENV"
    fi
    return 0
  fi

  # Extract major.minor from .../Xcode_<major>.<minor>[.<patch>].app/Contents/Developer
  local minor=""
  if [[ "$preferred" =~ Xcode_([0-9]+\.[0-9]+)(\.[0-9]+)?\.app/Contents/Developer$ ]]; then
    minor="${BASH_REMATCH[1]}"
  else
    echo "resolve-xcode: preferred path is missing and not a versioned Xcode bundle: $preferred" >&2
    return 1
  fi

  local best=""
  local candidate=""
  while IFS= read -r candidate; do
    [ -n "$candidate" ] || continue
    if [ -d "$candidate/Contents/Developer" ]; then
      best="$candidate/Contents/Developer"
      break
    fi
  done < <(
    for p in "$apps_dir"/Xcode_"$minor".app "$apps_dir"/Xcode_"$minor".*.app; do
      [ -d "$p/Contents/Developer" ] && printf '%s\n' "$p"
    done | sort -Vr
  )

  if [ -z "$best" ]; then
    echo "resolve-xcode: no Xcode matching ${minor}.x found under ${apps_dir} (preferred: ${preferred})" >&2
    ls -d "$apps_dir"/Xcode*.app 2>/dev/null >&2 || true
    return 1
  fi

  echo "::warning::Preferred Xcode (${preferred}) not found; falling back to ${best}"
  export DEVELOPER_DIR="$best"
  if [ -n "${GITHUB_ENV:-}" ]; then
    printf 'DEVELOPER_DIR=%s\n' "$DEVELOPER_DIR" >> "$GITHUB_ENV"
  fi
  return 0
}

_gtmux_resolve_xcode "${1:-}"
_gtmux_rc=$?
unset -f _gtmux_resolve_xcode
if [ "${BASH_SOURCE[0]}" != "$0" ]; then
  return "$_gtmux_rc"
fi
if [ "$_gtmux_rc" -ne 0 ]; then
  exit "$_gtmux_rc"
fi
if [ "${GTMUX_SKIP_XCODEBUILD:-0}" != "1" ]; then
  xcodebuild -version
fi
