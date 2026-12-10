# gtmux 推送 relay

一个轻量、**无状态、只做转发**的服务，把 gtmux 的 agent 提醒转换成手机锁屏推送通知。

> ⚠️ **此 Go relay 是供自建的参考实现。** 项目线上 `gtmux-relay.ccy.dev` 运行的是
> `../relay-worker/` 中的 Cloudflare Worker（TS），通过 `cd relay-worker && npx wrangler deploy` 部署。
> **请保持两份载荷构建器同步**（`relay/apns.go` ↔ `relay-worker/src/index.ts`）并重新部署 Worker ——
> 仅修改此 Go 文件不会影响线上服务。两份实现共用 `api/testdata/apns-contract.json` 校验格式。详见 `AGENTS.md` → "Deploy"。

[English](README.md) · **中文**

## 为什么需要它

iOS 不允许应用在后台持续轮询 Mac，应用关闭后点亮锁屏的唯一方式是 **APNs**（Apple Push
Notification service）。APNs 鉴权绑定在应用的 Apple Developer 账号（bundle id）而非终端用户，
因此需要持有该密钥的中继服务代为推送。

```
gtmux serve (your Mac)  --HTTPS-->  relay (holds APNs key)  --HTTP/2-->  APNs  -->  phone
```

relay 不维护设备名册或通知历史数据库，只负责将通知转发给 APNs。载荷内容不限于抽象状态：
`title` 可包含任务和 pane 标识，`body` 可包含 agent 可见选项，`subtitle` 标识 Mac；这些字段可能
包含命令或路径等工作内容。托管 Worker 同样转发 Live Activity 状态和静默角标更新。自建仍需应用
bundle id 对应的 APNs 凭据，并经由 Apple 投递。

> 推送由 Apple 跨任意网络投递，因此即使手机**不在 VPN 内**也能收到。打开实时会话或控制界面则另需
> Mac 可达：局域网、VPN 或隧道。

Go 与 Worker 实现均处理普通通知、静默角标与 Live Activity update/end 请求。请求中的 `env` 优先
选择 APNs 端点，缺省时回退到 `APNS_ENV`。APNs 拒绝状态会以结构化错误原样返回，以便 serve 停用
失效 token。共享测试样例校验报文格式，不验证 Apple 实际投递。

## 运行

```sh
go build -o ./bin/gtmux-relay ./relay  # 在仓库根目录执行
PORT=8080 \
GTMUX_RELAY_TOKEN=<shared-secret> \
APNS_KEY_PATH=/secrets/AuthKey_XXXX.p8 \
APNS_KEY_ID=XXXXXXXXXX \
APNS_TEAM_ID=YYYYYYYYYY \
APNS_TOPIC=com.gtmux.app \
APNS_ENV=production \
./bin/gtmux-relay
```

运行前请将占位符替换为真实凭据，再让 Mac 指向该地址：`gtmux serve --relay-url https://<relay-host>/push
--relay-token <shared-secret>`。

**密钥只从环境变量或环境指定路径读取 —— 切勿提交 `.p8` 或真实标识。**

### 环境变量

| 变量 | 含义 |
|---|---|
| `PORT` | 监听端口（默认 `8080`） |
| `GTMUX_RELAY_TOKEN` | 必填；调用方 Mac 在 `/push` 上必须携带的 bearer |
| `APNS_KEY_PATH` | Apple AuthKey `.p8` 文件路径（PKCS#8 EC P-256） |
| `APNS_KEY_ID` | Apple 密钥 Key ID |
| `APNS_TEAM_ID` | Apple Developer Team ID |
| `APNS_TOPIC` | 应用 bundle id（`apns-topic`） |
| `APNS_ENV` | 请求未带 `env` 时的回退值：`sandbox` → 开发环境，其余 → 生产环境 |
| `FCM_SERVICE_ACCOUNT_PATH` | 可选；用于 Android 推送的 Firebase HTTP v1 服务账号 JSON 文件路径（`0600`） |

未设置 `APNS_*` / `FCM_*` 时 relay 仍可启动（便于先部署后补凭据）：`/health` 正常返回，已配置
relay bearer 时，未配 FCM 的 `android` 请求返回 `503`，尚无 APNs 凭据的 `ios` 请求返回
`unsupported platform`。

## HTTP 合同

### `GET /health`
```
200 {"service":"gtmux-relay","status":"ok"}
```

### `POST /push`（及 `POST /`）
鉴权：必须提供 `Authorization: Bearer <GTMUX_RELAY_TOKEN>`（基于 SHA-256 摘要做常量时间比对）。未配置 relay 凭据时，`/` 与 `/push` 返回 `503`，`/health` 仍可用。
```
body: {"token","platform","title","body","pane","kind"}   // platform 默认为 ios
optional: {"subtitle","options","silent","badge","collapseId","env","liveActivity","event","contentState","staleDate"}
200 {"status":"ok"}
400 {"error":"invalid request"}            // 缺少设备 token 或请求体无效
400 {"error":"bad token"}                  // APNs token 不符合 /^[0-9a-fA-F]{32,512}$/ 或非法 FCM token
400 {"error":"Live Activity is iOS-only"}  // 客户端 FCM 校验失败（或 FCM 载荷超过 4096B）
400 {"error":"unsupported platform: …"}    // 未知平台
401 {"error":"unauthorized"}               // 缺少或错误的调用方 bearer
413 {"error":"request too large"}          // JSON 正文超过 64 KiB
503 {"error":"relay unavailable"}          // 未配置 relay token
503 {"error":"android push is not configured"} // 未配置 Android FCM 服务账号
502 {"error":"apns","status":410,"detail":"…"} // APNs 拒绝；原样保留其状态码
502 {"error":"fcm","status":404,"code":"UNREGISTERED"} // FCM 拒绝
502 {"error":"push failed: …"}             // 传输或其他网关失败
```

传入的推送 JSON 必须是单个对象，总大小不超过 64 KiB（含空白）。两份实现都在调用上游通道前统计实际字节数；缺失或误导性的 `Content-Length` 无法绕过上限。Go 服务同时对请求头、正文读取和上游请求施加超时上限。格式错误或多个 JSON 值返回 `400`。

## 多平台支持

当前支持 `ios` → APNs 与 `android` → FCM。更多平台可通过实现 `Pusher` 接口接入同一套 `/push` 合同 —— 一个 relay，多个平台。
