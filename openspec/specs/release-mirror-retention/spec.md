# release-mirror-retention Specification

## Purpose

Bound the public binary cache while preserving the signed release history and GitHub archives.

## Requirements

### Requirement: Bounded public mirror
A scheduled operator Worker SHALL keep the latest 20 complete signed releases at or below stable, protect stable and newer uploads, and delete only known CLI and Mac archives from an older release after validating its published GitHub sizes and digests. It SHALL preserve all manifests, installers, checksums and unrelated objects. Public CI SHALL require no bucket deletion credentials.
#### Scenario: Stable advances
- **WHEN** a 21st complete version reaches stable
- **THEN** a scheduled run can retire the five archived binaries of the oldest release and a repeat leaves the remaining twenty intact
#### Scenario: Unsafe inventory or archive
- **WHEN** evidence is incomplete, the pointer changes, or execution is not explicitly enabled
- **THEN** the affected archives stay in R2
#### Scenario: Archive changes during verification
- **WHEN** GitHub responds after an archive or its manifest has changed
- **THEN** recheck the target metadata and archive identities before deletion, and report incomplete removal if a deleted key is still present
