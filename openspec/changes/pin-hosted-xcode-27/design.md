## Context
Only the standard xcode-27 image offers this build. The default compiler on that image is older.

## Decisions
Resolve the named developer directory, verify Xcode 27.3 and build 27C47 at runtime and log the selection. The release pipeline consumes only a verified main revision. Preserve universal Mac output, ARM64 simulator checks, isolated signing and the bounded retry policy.

## Risks
Image changes can remove the requested build. Fail early and review the toolchain explicitly. No fallback to an older Intel image.
