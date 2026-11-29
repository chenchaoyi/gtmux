## 1. Specification & Sealed Test Design

- [x] 1.1 Validate `hq-wake-and-servermode-hardening` OpenSpec artifacts
- [x] 1.2 Seal `docs/test/designs/hq-wake-and-servermode-hardening-20261129.json` before editing test files

## 2. Implementation

- [x] 2.1 Decouple Server Mode fast-tick heartbeat in `internal/servermode` and `internal/app`
- [x] 2.2 Add reboot `st_dev` hardlink tolerance, uncertain wake reconciliation, and busy-HQ stall grace in `internal/hqnudge`
- [x] 2.3 Add `hq-channel.attention` coalescing/withdrawal, `submission-unknown` banner suppression, and `i18n.Tr` localization in `internal/notify`, `internal/hq`, and `macapp`

## 3. Verification & Archive

- [x] 3.1 Pass Go race tests, Swift `macapp` tests, `./scripts/check-design.sh`, and `make test-design`
- [x] 3.2 Archive `hq-wake-and-servermode-hardening` and verify PR test-design commit order
