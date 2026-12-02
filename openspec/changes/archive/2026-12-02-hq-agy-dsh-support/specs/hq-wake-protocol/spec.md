## ADDED Requirements

### Requirement: HQ wake delivery supports verified DeepSeek Harness terminal bridges
`hqnudge` SHALL identify, guard, and deliver wakes and bound rotation briefings to a live `dsh` (`dst`) HQ pane through its verified `agentclient` native bridge rather than falling back to raw tmux paste or failing identity checks.

#### Scenario: Live wake identity and frame normalization for dsh HQ
- **WHEN** the HQ pane is driven by `dsh` (`dst`) with a verified `agentclient.ForPane` attachment
- **THEN** `liveWakeIdentity` derives a stable target identity from the verified attachment, `foreground` and `receipt` resolve the `"dsh"` driver, and empty-composer checks normalize `dst` chrome via `agentclient.NormalizeFrame`.

#### Scenario: Native wake and rotation-brief delivery for dsh HQ
- **WHEN** a wake batch or bound `RotationBrief` drains into a live `dsh` HQ pane
- **THEN** `prepareNativeWakeFor` delivers through `agentclient.WrapIO` (`/gtmux-send <request_id>` with durable receipt verification) rather than raw tmux paste.
