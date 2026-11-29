# gtmux push relay

A tiny, **stateless, dumb forwarder** that turns gtmux's agent alerts into
lock-screen push notifications on your phone.

> ⚠️ **This Go relay is the SELF-HOST reference impl.** The project's LIVE relay at
> `gtmux-relay.ccy.dev` is the Cloudflare Worker in `../relay-worker/` (TS), deployed
> with `cd relay-worker && npx wrangler deploy`. **Keep the two payload builders in
> sync** (`relay/apns.go` ↔ `relay-worker/src/index.ts`) and redeploy the Worker —
> editing only this Go file changes nothing live. Shared fixtures in
> `api/testdata/apns-contract.json` check both implementations. See `AGENTS.md` → "Deploy".

[中文](README.zh.md)

## Why it exists

iOS won't let an app run in the background to watch your Mac, so the only way to
light up the lock screen when the app is closed is **APNs** (Apple Push
Notification service). APNs auth is tied to the **app's** Apple Developer
account (its bundle id), not the user's — so something holding that key must do
the actual push. That's this relay.

```
gtmux serve (your Mac)  --HTTPS-->  relay (holds APNs key)  --HTTP/2-->  APNs  -->  phone
```

The relay forwards notifications to APNs without maintaining a device roster or
notification-history database. Its payload is not limited to a generic status:
`title` can include a task and pane identifier, `body` can contain the agent's
visible choices, and `subtitle` identifies the Mac. These fields may include work
content such as commands or paths. The hosted Worker also forwards Live Activity
state and silent badge updates. Self-hosting requires APNs credentials
for the app's bundle identifier; it still delivers through Apple.

> Push is delivered by Apple over any network, so it reaches the phone even when
> it's **off the VPN**. Opening the live view/control separately needs a reachable Mac: LAN, a VPN, or a tunnel.

Both implementations handle alert, silent badge and Live Activity update/end
requests. Per-token `env` selects the APNs endpoint; `APNS_ENV` is the fallback
for older requests without that field. APNs rejection status is preserved in a
structured error so serve can retire a dead token. Shared fixtures verify these
wire shapes, not live Apple delivery.

## Run

```sh
go build -o ./bin/gtmux-relay ./relay  # from the repo root
PORT=8080 \
GTMUX_RELAY_TOKEN=<shared-secret> \
APNS_KEY_PATH=/secrets/AuthKey_XXXX.p8 \
APNS_KEY_ID=XXXXXXXXXX \
APNS_TEAM_ID=YYYYYYYYYY \
APNS_TOPIC=com.gtmux.app \
APNS_ENV=production \
./bin/gtmux-relay
```

Replace the credential placeholders before running. Then point the Mac at it: `gtmux serve --relay-url https://<relay-host>/push
--relay-token <shared-secret>`.

**Secrets come from the environment only — never commit the `.p8` or ids.**

### Environment

| var | meaning |
|---|---|
| `PORT` | listen port (default `8080`) |
| `GTMUX_RELAY_TOKEN` | required bearer the calling Mac must present on `/push` |
| `APNS_KEY_PATH` | path to the Apple AuthKey `.p8` (PKCS#8 EC P-256) |
| `APNS_KEY_ID` | the key's Key ID |
| `APNS_TEAM_ID` | your Apple Developer Team ID |
| `APNS_TOPIC` | the app's bundle id (`apns-topic`) |
| `APNS_ENV` | fallback when request `env` is absent: `sandbox` → dev endpoint; anything else → production |
| `FCM_SERVICE_ACCOUNT_PATH` | optional path to Firebase HTTP v1 service account JSON (`0600`) for Android pushes |

With the `APNS_*` / `FCM_*` vars unset the relay still starts (so you can deploy first):
`/health` works, `/push` for `android` returns `503`, and `/push` for `ios` returns `unsupported platform` until
credentials are added (and the required relay bearer is configured).

## HTTP contract

### `GET /health`
```
200 {"service":"gtmux-relay","status":"ok"}
```

### `POST /push` (and `POST /`)
Auth: `Authorization: Bearer <GTMUX_RELAY_TOKEN>` is required (compared in constant time over SHA-256 digests). Without configured relay credentials, `/` and `/push` return 503 and `/health` remains available.
```
body: {"token","platform","title","body","pane","kind"}   // platform defaults to ios
optional: {"subtitle","options","silent","badge","collapseId","env","liveActivity","event","contentState","staleDate"}
200 {"status":"ok"}
400 {"error":"invalid request"}            // missing device token / bad body
400 {"error":"bad token"}                  // APNs token outside /^[0-9a-fA-F]{32,512}$/ or invalid FCM token
400 {"error":"Live Activity is iOS-only"}  // client FCM validation failure (or >4096B FCM payload)
400 {"error":"unsupported platform: …"}    // unknown platform
401 {"error":"unauthorized"}               // bad/absent caller bearer
413 {"error":"request too large"}          // JSON body exceeds 64 KiB
503 {"error":"relay unavailable"}          // relay token is not configured
503 {"error":"android push is not configured"} // Android FCM service account is not configured
502 {"error":"apns","status":410,"detail":"…"} // APNs rejected it; preserve its status
502 {"error":"fcm","status":404,"code":"UNREGISTERED"} // FCM rejected it
502 {"error":"push failed: …"}             // transport/other gateway failure
```

Incoming push JSON must be one object of at most 64 KiB, including whitespace. Both implementations count actual bytes before provider work; a missing or misleading `Content-Length` cannot bypass the cap. The Go listener also bounds header/body reads and provider requests. Malformed or multiple JSON values return 400.

## Multi-platform

`ios` → APNs today. Android (`fcm`) and HarmonyOS (`hms`) plug in as additional
`Pusher` implementations behind the same `/push` contract — one relay, many
platforms.
