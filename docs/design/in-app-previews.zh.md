# 本机网页预览连接

[English](in-app-previews.md) · **中文** · [操作指南](../guides/in-app-previews.zh.md)

## 为什么现代前端框架能直接工作

点击对话里的本机地址后，App 会弹出独立的原生预览窗口，无需跳出 gtmux：

1. App 先在原生网络层携带配对凭证调用主机的 `POST /api/preview/sessions`，确认目标端口正在监听并签发一个短期、隔离的预览会话。
2. `gtmux serve` 通过你已有的局域网或隧道连接，将预览 WebView 的请求反向代理到本机开发服务器，不需要额外暴露任何端口。
3. 代理层自动处理根路径资源、重写 `Host`/`Origin` 与本机重定向、隔离应用 Cookie，并透传 WebSocket 升级连接——因此 **Astro**（`/_astro/...`）、**Vite**（`/@vite/client` 与 HMR 热更新）、**Next.js**（`/_next/...`）、**React** 以及项目自带的 `/api/...` 接口都能直接正常工作。

## 本地服务预览的安全边界

- **仅限拥有者设备**：`POST /api/preview/sessions` 会以 `403` 拒绝所有访客分享链接；一旦在主机上撤销某台已配对设备，该设备创建的活动预览会话也会立即失效。
- **严格限制回环地址，防止 SSRF**：仅允许 `127.0.0.1`、`localhost`、`[::1]` 的 `http://` 且带明确端口的目标；局域网 IP、云元数据地址、外部域名以及 `gtmux serve` 自身监听端口均会被拒绝。
- **零凭证暴露**：gtmux 的 Bearer Token 始终留在 WebView 外部的原生请求中，绝不会传给被预览的网页。iOS 使用 `WKWebsiteDataStore.nonPersistent()` 非持久化存储，Android 在关闭时清理预览 Cookie；两者均不向页面暴露任何 App JS 桥接接口。
- **过期不回退到 gtmux 控制台**：会话被关闭或过期后，携带该 Cookie 的请求会直接返回 `410` 并清除 Cookie，绝不会意外落入 gtmux 自己的 Web 界面。
- **外链独立打开**：在被预览站点中点击外部 `https://` 链接时，会转交系统内嵌 Safari（iOS）或系统浏览器（Android）打开；摄像头、麦克风、定位与下载权限默认全部拒绝。

## 常见问题排查

- **提示“本机 xxx 当前未响应”**：确认开发服务器后台任务仍在运行，且确实监听在提示的 `127.0.0.1` / `localhost` 端口上。
- **提示“请升级主机上的 gtmux”**：主机运行的是尚未包含 `/api/preview/sessions` 的旧版本 `gtmux serve`，在主机执行 `gtmux update` 即可。
- **浏览器 Web 控制台说明**：由于浏览器标签页与 gtmux Web UI 共享同一个域名源，根路径 Cookie 代理目前仅用于相互隔离的原生移动端 WebView；在主机本机使用浏览器时，直接在新标签页打开 `127.0.0.1` 地址即可。
