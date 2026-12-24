# storage-lifecycle Specification

## Purpose

Inspect local storage growth, reclaim abandoned writes and preserve readable HQ and Relay history across maintenance.

## Requirements

### Requirement: Local storage lifecycle
The CLI SHALL expose read-only status, verification and cleanup preview and SHALL limit cleanup to proven disposable private files.
#### Scenario: Protected files survive maintenance
- **WHEN** stale scratch coexists with profile data, notes, active work and symlinks
- **THEN** cleanup preview changes nothing and applying cleanup preserves all protected files

### Requirement: Recoverable history
Explicit compaction SHALL keep monthly history readable, preserve late arrivals and permit expansion before downgrade. Workspace archive retries SHALL not multiply identical records.
#### Scenario: Interrupted or corrupt month
- **WHEN** a closed month cannot be decoded and verified
- **THEN** the original survives and the operation reports failure

### Requirement: Conversation continuity
Optional packed storage SHALL retain completed conversations with the snapshot and preserve active and uncertain deliveries.
#### Scenario: Read after restore
- **WHEN** a packed snapshot is read or restored
- **THEN** history and identities remain available through the existing database view and corrupt packed content is rejected
