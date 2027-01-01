# 助手接入

[English](agent-connections.md) · [命令参考](../cli.zh.md#gtmux-context) · [安装与卸载](../install.zh.md#助手接入与卸载)

## 1. 从当前会话开始

助手可以先看有没有任务等人处理，无需读取对话。受管会话里的短提示给出入口，可选的 [gtmux 技能](../../internal/app/skills/gtmux/SKILL.md) 说明如何查状态、报进度、取回复。HQ 继续使用自己的章程。安装技能不会增加权限。

| 想知道什么 | 本地工具 | 返回内容 |
| --- | --- | --- |
| 我在这里是什么角色？ | `gtmux_context` | 角色、HQ 窗格、通信权限、是否有未读、下一步 |
| 有任务在等我吗？ | `gtmux_overview` | 等待输入、工作中、空闲、运行中的数量 |
| 怎样汇报阶段进展？ | `gtmux_hq_report` | 请求 ID 和状态 |
| 遇到阻塞怎么问 HQ？ | `gtmux_hq_ask` | 已保存的问题 ID 和状态 |
| HQ 回复了吗？ | `gtmux_hq_inbox` | 当前会话最近 20 条回复的 ID |
| HQ 说了什么？ | `gtmux_hq_read` | 本会话指定请求的状态和回复 |

### 接入本地助手

先用只读模式。客户端如果用 `mcpServers` 管理工具，把下面的 `gtmux` 项加到已有列表中。

```json
{
  "mcpServers": {
    "gtmux": { "command": "gtmux", "args": ["mcp"] }
  }
}
```

试着问“现在有几个助手在等我输入？”客户端先调用 `gtmux_context`，再读 `gtmux_overview` 的 `waiting`。这一步不用装技能，也不用开通 HQ 通信。客户端找不到命令时，运行 `command -v gtmux`，把返回的绝对路径填入 `command`。

如果每个会话都启动独立进程，可把参数改成 `["mcp", "--hq"]` 后重新连接。先查 `can_relay`，值为 `false` 时无法判断收件箱有没有新消息。多个会话共用进程时保持只读。

用户允许汇报进度后，给 `gtmux_hq_report` 传入 `{"id":"build-17-complete","body":"编译通过，设备测试待执行。"}`。回执中的 `pending` 只说明消息已保存。用同一个 ID 调用 `gtmux_hq_read` 查看回复。新消息要换 ID，原样重试才复用 ID。

## 2. 本地进程的权限边界

MCP 通过标准输入输出通信，默认只开放前两个工具。明确传入 `--hq` 且能识别来源的助手才可使用后四个。消息直接传正文，不接受文件路径或身份参数。CLI 和 MCP 共用一份请求记录。重试时沿用同一 ID 和内容，只有首次保存阻塞问题才会唤醒 HQ。读取回复先核对来源，再登记已读。需要用户同意的操作仍须由用户决定。

每个会话独享一个进程，每次通信都复核初始身份。Codex 按配置目录和线程识别，其他客户端受[窗格生命周期](hq-agent-relay.zh.md)限制。同一窗格内更换助手时，共享进程无法辨别上游对话，应保持只读。空闲连接不会一直占用存储锁。

## 3. 能查清装了什么，也能选择保留什么

`install status` 查看已登记的 hook、应用路径是否存在、服务配置和技能安装凭据。仅发现助手可执行文件时不会删除配置。`uninstall --dry-run` 预览 `uninstall all` 的范围。技能单独安装、单独卸载。凭据保存内容摘要，遇到链接、缺少凭据或用户修改时保留原件，卸载也保留同目录其他文件。

在 macOS「设置 → 通用 → 助手集成」中展开「管理集成」。可以单独安装技能，也可以勾选要移除的钩子、托管技能和远程访问。移除远程访问会停止后台服务和隧道，已连接的设备会断开。确认时会重新核对清单，执行后再验证结果。若未能核实，请刷新。应用、CLI、历史记录和设备配对都会保留。

## 4. 接入远程助手

本机助手用上面的标准输入输出方式即可。远程 MCP 客户端需要独立的 HTTPS 地址和 OAuth 授权服务。安装技能或开启手机访问都不会启动远程助手接口。

1. 在授权服务中配置客户端注册、用户同意和 PKCE。按[客户端接入要求](https://developers.openai.com/apps-sdk/build/auth/)核对回调地址和注册方式。授权服务须支持 HTTPS 令牌自省及客户端密钥 Basic 认证。分别注册资源服务和助手。
2. 在仓库外创建仅本人可读写的文件（权限 `0600`），按下例填入实际配置。`grants` 里填助手的客户端 ID 和授权服务返回的用户标识。`resource` 填以 `/mcp` 结尾的公网 HTTPS 地址。
3. 运行 `gtmux mcp --remote-config /绝对路径/policy.json`。HTTPS 反向代理只转发 `POST /mcp` 和 `GET /.well-known/oauth-protected-resource/mcp`（也支持去掉末尾的 `/mcp`）。上游地址和 Host 均设为 `127.0.0.1:9080`。保留 Authorization，拒绝浏览器来源，配置限流，关闭请求头和正文日志。不要转发手机服务或提供所有者令牌。
4. 在客户端连接 `resource` 地址，试问「几个助手在等我回复？」用 `gtmux_context` 查看实际权限。按需在本地授权表和授权服务两边添加权限。删掉授权项后，下次请求即被拒绝。修改端点或自省凭据需要重启。此进程与 `gtmux serve` 分开停止。

客户端只能发现当前授权中包含的权限。撤销全部授权后，服务会停止校验令牌。配置文件丢失、无效，或认证地址、凭据发生变化时，服务会拒绝请求，不再联系原认证服务。

```json
{
  "port": 9080,
  "resource": "https://assistant.example.org/mcp",
  "issuer": "https://login.example.org",
  "introspection_endpoint": "https://login.example.org/introspect",
  "introspection_client_id": "resource-server",
  "introspection_client_secret": "REPLACE_LOCALLY",
  "grants": [
    { "id": "personal", "client_id": "registered-client", "sub": "account-id", "scopes": ["gtmux.read"] }
  ]
}
```

| 权限 | 工具 | 范围 |
| --- | --- | --- |
| `gtmux.read`（必需） | `gtmux_context`、`gtmux_overview` | 权限和各状态数量 |
| `gtmux.report` | `gtmux_hq_report` | 汇报已获准发送的进展 |
| `gtmux.ask` | `gtmux_hq_ask` | 提交阻塞问题，可唤醒 HQ |
| `gtmux.inbox` | `gtmux_hq_inbox`、`gtmux_hq_read` | 只读当前会话的回复，须有可信会话标识 |

每次请求都核验令牌是否有效、`exp`、可选的 `nbf`、`iss`、`aud`、`client_id`、`sub` 和以空格分隔的 `scope`。授权服务须能识别专供此接口使用的访问令牌。只有授权服务能将 `gtmux_conversation` 绑定到唯一会话时才开收件箱。提问前先看 `can_read_replies`。请求头和工具参数都不能指定会话。每次汇报或提问生成一个随机 ID（3 到 40 个英文字母、数字、连字符或下划线），重试保持 ID 和内容不变。摘要最多 4096 字节，不要粘贴私人对话。HQ 保存摘要和回复，`act.mcp` 操作日志记录授权项 ID、工具和结果。来自助手和 HQ 的信息仅供协作，不能代替用户授权。
