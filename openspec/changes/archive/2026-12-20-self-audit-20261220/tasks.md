## 1. Go Core, HQ Spawn/Wake Reliability & Command Routing

- [x] 1.1 Lazily re-resolve `codexSession` in `dispatchbridge.DispatchIO.Events` (`SAC-001`) and remove redundant `boxEmpty` sleeps inside locked `hqnudge` wake delivery (`SAC-002`)
- [x] 1.2 Escape trailing `;` and pass `--` in `tmux.SendText` (`SAC-003`), reject control characters in `panecommands.ResolveCommandLine`, and route direct single-line Chat `/command` inputs as TUI commands (`SAC-004`)
- [x] 1.3 Wire review-flag auto-clear and `sharedSnapshot` cache invalidation (`SAC-005`), harden boxed/faint command output & restore status (`SAC-006`), and harden UTF-8 clipping, wake stripping, and state hygiene (`SAC-007`)

## 2. Web & Mobile Cross-Platform Hardening

- [x] 2.1 Replace cross-clock/length command receipt retirement with `priorTailTurnKey` (`SAW-001`), clear `curPane` in `startWorkbench()` & splice `composerSyncHooks` on dispose (`SAW-002`), and route direct Chat `/command` inputs + promote `/api/send` `delivery.command` receipts (`SAW-003`)
- [x] 2.2 Add Web Focus `#focus-review-btn` and Workbench tile `.review-toggle-btn` (`SAW-004`), preserve `serverId` in `redeemShareCodeAndSave` and support pasted URLs in `#gate-code-input` (`SAW-005`), and enforce WCAG AA light-theme tokens, `UsageSheet` SVG chevrons, single-definition CSS, ARIA roles, `:focus-visible`, and `44px` coarse targets (`SAW-006`)

## 3. macOS Command Deck, Menu-Bar & Modular Screenshot Hardening

- [x] 3.1 Gate Command Deck waiting option digits on `⌥1..9` (`SAM-001`), fix `HQUsageView` `/m` burn-rate unit (`SAM-002`), and harden Command Deck focus, hover, preview, Notch-safe sizing, and Pinyin matching (`SAM-003`)
- [x] 3.2 Clamp menu-bar keyboard selection and scroll `RestoreSection`/`PairingView` safely (`SAM-004`), and harden `GtmuxCLI` pipes/timeouts/temp permissions and screenshot edge sampling & loupe geometry (`SAM-005`)
