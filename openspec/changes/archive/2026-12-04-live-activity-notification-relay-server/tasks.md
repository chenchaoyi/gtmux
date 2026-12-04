# Tasks: Harden Live Activity & Notification Relay and Server

- [x] Seal test design plan in `docs/test/designs/live-activity-notification-relay-server.json`
- [x] Update `relay-worker/src/{index,fcm}.ts`, `relay/{relay,apns_contract,apns,fcm}.go`, and `api/testdata/apns-contract.json` with full parity tests
- [x] Update `internal/prompt/prompt.go`, `internal/server/{events,push,server}.go`, `internal/app/{serve,doctor}.go`, and `api/contract.md`
- [x] Add unit tests in `relay-worker/src/{index,fcm}.test.ts`, `relay/{apns_contract,fcm}_test.go`, `internal/server/push_test.go`, `internal/app/serve_test.go`, and `internal/prompt/prompt_test.go`
- [x] Archive OpenSpec change, refresh test catalogue, run full verification (`relay-worker` tests, Go tests, `check-design.sh`, `--pr-history`)
