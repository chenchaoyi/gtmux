#!/usr/bin/env bash
# A broken download should fail or recover before we start the emulator.
set -euo pipefail
install_image=(sdkmanager --install 'system-images;android-36;google_apis;x86_64' --channel=0)
if message=$("${install_image[@]}" 2>&1); then
  exit 0
else
  status=$?
fi
printf '%s\n' "$message" >&2
if [[ "$message" != *'Error on ZipFile unknown archive'* ]]; then
  exit "$status"
fi
echo 'Invalid Android system image archive. Retrying the download once.' >&2
exec "${install_image[@]}"
