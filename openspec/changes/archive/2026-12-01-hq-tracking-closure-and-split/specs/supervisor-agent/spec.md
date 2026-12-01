## ADDED Requirements

### Requirement: Playbook closure discipline for delivered, release-superseded, and stale external-hold matters

The shipped HQ playbook (`workspace` runbook, version >= 73, in both English and Chinese) MUST define clear closure boundaries so delivered work, release-superseded historical matters, and unchanged external holds do not accumulate indefinitely in the active queue.

#### Scenario: Playbook v73 teaches delivery completion, superseding-release closure, and external-hold cap
- **WHEN** the shipped HQ `workspace` runbook is inspected in `en` and `zh`
- **THEN** `hqPlaybookVersion >= 73` and both runbooks instruct HQ that delivered engineering/release goals close as `completed` unless personal acceptance was explicitly requested, historical tasks covered by a newer release close citing the covering release, and unchanged `hold=external` matters must not be silently extended past 2 rechecks or 7 days (`closure_audit`) without closing or asking the user to batch-archive
