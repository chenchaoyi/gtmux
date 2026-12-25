# mobile-package-handoff Specification

## Purpose

Verify signed mobile packages and preserve upload receipts during private delivery.

## Requirements

### Requirement: Verified mobile package handoff
The handoff tool SHALL verify supplied package evidence and preserve retry information.

#### Scenario: Interrupted publication
- **WHEN** publishing again with an existing uploader receipt
- **THEN** the uploader receives the same receipt path

#### Scenario: Wrong package
- **WHEN** an APK differs from its nested verifier digest or size
- **THEN** delivery stops before device or upload operations

#### Scenario: Invalid replacement
- **WHEN** a new publication fails package validation
- **THEN** the previous publication remains intact
