## 1. Implementation

- [x] 1.1 Add `--name` support to `gtmux serve`, forward explicit `--name` from `gtmux tunnel` (foreground and service install), and strip `.localdomain` in `serverDisplayName`.
- [x] 1.2 Add optional `ServerName` to `server.Config` and include `serverName` in `POST /api/enroll` `200` responses while leaving `GET /api/health` unchanged.
- [x] 1.3 Read `serverName` in `mobileapp/src/pairing/qr.ts` (`enrollRedeem`, `enrollAndSave`, `redeemShareCodeAndSave`) and update `api/contract.md` and `docs/cli.{md,zh.md}`.
- [x] 1.4 Cancel pending `saveTimer` in `DiagBuffer.clear()`, clear `Diag` in `ChatAppearancePreference.test.tsx`, and widen cold-boot wait in `mobileapp/e2e/android/run.cjs` case 18.
