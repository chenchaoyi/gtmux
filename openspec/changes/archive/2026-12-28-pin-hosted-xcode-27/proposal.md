## Why
Local verification uses Xcode 27.3, but hosted Apple jobs used different compiler and simulator toolchains.

## What Changes
Verify the same Xcode build before native CI, signing and capture. Keep retries on compatible hosts.

## Capabilities
### Modified Capabilities
- ci-checks — require a matching Apple toolchain.
- ios-test-delivery — use the same build for signed packages and store captures.

## Surfaces
The terminal release tools, menubar builds, phone and iPad tests and deliveries. Web and Android retain existing checks.
