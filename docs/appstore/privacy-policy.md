# gtmux — Privacy Policy / 隐私政策

_Last updated / 最后更新: 2026-08-03_

Canonical content for the ccy.dev / ccy.pub privacy pages (App Store URLs). Mirror the
rodi setup: one Astro page under `src/pages/projects/gtmux/`, with a `data-i18n="en"`
and a `data-i18n="zh"` article; ccy.dev leads with English, ccy.pub (SITE_TARGET=cn)
with Chinese.

- **Privacy Policy URL (en):** `https://ccy.dev/projects/gtmux/privacy`
- **Privacy Policy URL (zh / CN storefront):** `https://ccy.pub/projects/gtmux/privacy`
- **Support URL:** `https://ccy.dev/projects/gtmux` · `https://ccy.pub/projects/gtmux`
- **Marketing URL:** `https://ccy.dev/projects/gtmux`

---

## English

**gtmux** ("gtmux", "the app", "we") is a companion app for monitoring and steering
your own coding-agent sessions running on **your own Mac or Linux machine**. This policy explains what
the app does and does not do with your data. The short version: **your data stays
between your phone and your own Mac or Linux machine. We run no analytics, no accounts, and no server
that holds your content. The only thing that reaches a gtmux-run service is a push
notification — a short status line plus your device's push token.**

### What stays on your devices

- **Your agents, terminals, and chat history.** The app reads a live view of the
  coding agents running in tmux on your Mac or Linux machine. That data is served by `gtmux serve`
  **on your machine** and travels directly to your phone over your own network (or a
  tunnel you run). It is never sent to us or stored on any gtmux server.
- **The servers you pair.** Each Mac or Linux host you add is stored **on your phone** as an address
  plus an access token. We never receive them.
- **Terminal input you send** (a reply, a keypress) and **photos or files you attach** go
  **to your own Mac or Linux machine** (via its local API) so an agent can act on them. They are not sent
  to us.
- **Camera.** Used to scan a pairing QR code or take a photo or file attachment to send to your own paired machine. Nothing from the camera is sent to us.

### What is transmitted, and to whom

- **Push notifications.** So your phone can alert you when an agent needs you (even
  when the app is closed), your host machine sends the **gtmux push relay** a short message —
  a title and one-line body such as "Claude Code needs you" — together with your
  device's **push token** (a random per-install identifier issued by Apple or Google). The relay
  forwards it to **Apple Push Notification service (APNs)** on Apple devices, or optional **Firebase Cloud Messaging (FCM)** on Android, which delivers it to your
  device. The relay sees **only** the token and that short status line: **no agent
  output, no terminal content, no chat history, no conversation.** It does not retain
  your notifications.
- **Remote access transport.** When you enable "Anywhere" access, the connection
  between your phone and your Mac or Linux machine is carried over an outbound tunnel (Cloudflare, or a
  gtmux-run relay). This is transport only — it moves the same phone↔host traffic
  described above; we do not inspect or store its contents.

### What we do NOT do

- **No analytics or telemetry.** The app contains no analytics SDK. We do not track
  you, profile you, or measure your usage.
- **No accounts.** There is no gtmux sign-in. Pairing is a per-device token you and
  your host machine exchange directly.
- **No advertising, no data sale, no data sharing** for marketing.
- **No central store of your data.** gtmux has no server that holds your agents,
  code, terminals, or messages — that all lives on your own devices.

### Third parties

- **Apple Push Notification service (APNs)** delivers push notifications on iPhone and iPad, per Apple's
  own terms; optional **Firebase Cloud Messaging (FCM)** delivers push notifications on Android when enabled, per Google's terms.
- The **gtmux push relay** and the optional **tunnel** run on infrastructure (Cloudflare
  Workers / a VPS). They carry the transient data described above and store none of it
  persistently.

### Data retention & deletion

Your data lives on your devices; delete the app or remove a paired server to remove it
from the phone. To stop push, disable notifications for the app (or unpair) — your
host machine then stops registering your token with the relay.

### Children

gtmux is a developer tool and is not directed at children under 13.

### Contact

Questions about this policy: **gtmux@ccy.dev**.

---

## 中文

**gtmux**（“gtmux”、“本应用”、“我们”）是一款配套应用，用于监看并操作**你自己 Mac 或 Linux 机器上**运行的
coding agent 会话。本政策说明本应用如何处理你的数据。简短版本是：**你的数据只在你的手机与你自己的
Mac 或 Linux 机器之间流转。我们不做任何分析统计、不设账号、也没有任何服务器保存你的内容。唯一会到达 gtmux
所运营服务的，只有一条推送通知 —— 一句简短状态文字，加上你设备的推送 token。**

### 哪些数据留在你的设备上

- **你的 agent、终端与对话历史。** 应用读取你 Mac 或 Linux 机器上 tmux 里运行的 coding agent 的实时视图。
  这些数据由你机器上的 `gtmux serve` 提供，通过你自己的网络（或你自建的隧道）**直接**传到你的手机，
  绝不发送给我们、也不存放在任何 gtmux 服务器上。
- **你配对的主机。** 你添加的每台 Mac 或 Linux 服务器，作为“地址 + 访问 token”保存在**你的手机上**，我们收不到。
- **你发送的终端输入**（回复、按键）和**你附加的照片或文件**，是发到**你自己的 Mac 或 Linux 机器**（经其本地接口），
  好让 agent 处理，不会发给我们。
- **相机。** 用于扫描配对二维码，或拍摄照片或文件附件发往你自己已配对的机器；相机内容不会发送给我们。

### 哪些数据会被传输、传给谁

- **推送通知。** 为了在 agent 需要你时（即使应用已关闭）提醒你的设备，你的主机会向 **gtmux 推送中继**
  发送一条简短消息 —— 标题和一行正文，例如“Claude Code 需要你”—— 连同你设备的**推送 token**
  （由 Apple 或 Google 分配的、随安装生成的随机标识）。中继在 Apple 设备上转发给 **Apple 推送服务（APNs）**，在 Android 设备上按需转发给可选的 **Firebase Cloud Messaging（FCM）** 送达你的设备。
  中继**只**看到 token 和那句简短状态：**没有 agent 输出、没有终端内容、没有对话历史。** 它不保留你的通知。
- **远程访问传输。** 当你开启“任意网络”访问时，手机与 Mac 或 Linux 机器之间的连接经由出站隧道（Cloudflare，
  或 gtmux 运营的中继）承载。这只是传输通道，搬运的就是上面所述的手机↔主机流量；我们不查看、不存储其内容。

### 我们不做的事

- **不做任何分析或遥测。** 应用不含任何分析 SDK。我们不追踪你、不给你画像、不统计你的使用。
- **没有账号。** gtmux 没有登录。配对是你和你的主机直接交换的、每设备独立的 token。
- **没有广告、不出售数据、不为营销共享数据。**
- **不集中保存你的数据。** gtmux 没有保存你 agent、代码、终端或消息的服务器 —— 这些都只在你自己的设备上。

### 第三方

- **Apple 推送服务（APNs）** 负责在 iPhone 和 iPad 上送达推送通知，遵循 Apple 自身条款；Android 开启后台通知时由可选的 **Firebase Cloud Messaging（FCM）** 送达，遵循 Google 自身条款。
- **gtmux 推送中继**和可选的**隧道**运行在基础设施上（Cloudflare Workers / 一台 VPS）。它们承载上述
  临时数据，不做持久化存储。

### 数据保留与删除

你的数据存于你的设备；删除应用或移除已配对的服务器即可将其从手机移除。要停止推送，关闭该应用的通知
（或解除配对）—— 你的主机随即停止向中继注册你的 token。

### 儿童

gtmux 是一款开发者工具，不面向 13 岁以下儿童。

### 联系方式

关于本政策的问题：**gtmux@ccy.dev**。
