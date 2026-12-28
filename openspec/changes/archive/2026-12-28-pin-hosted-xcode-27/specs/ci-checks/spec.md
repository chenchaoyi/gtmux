## ADDED Requirements

### Requirement: Verify the hosted Apple toolchain
Native CI and release jobs SHALL use the standard ARM64 xcode-27 image, verify Xcode 27.3 build 27C47 before building and preserve all product architecture checks. Capacity retries SHALL stay on the same qualified image.

#### Scenario: A runner selects a different toolchain
- **WHEN** the selected Xcode version or build differs
- **THEN** preflight fails before compilation or signing
