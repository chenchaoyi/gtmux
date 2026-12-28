# 统一模型与推理强度路由设计（`internal/routing`）

[English](model-effort-routing.md) · **中文**

本文说明 gtmux 在 `gtmux route`、`gtmux spawn`（含 `--oneshot`）、`gtmux hq`（巡航启动与进程级换挡轮换）以及 `gtmux knowledge dream` 中统一调度模型、推理强度（`effort`）与命名预设的架构设计与权衡。

---

## 1. 设计原则：为什么不做 HTTP 代理劫持路由器？

业界的 LLM Router 大致分为两类：无状态 HTTP API 网关代理，以及有状态的 Agent 编排中枢。gtmux 面向的是**订阅制原生 CLI**（`claude`、`codex`、`agy`、`kimi`、`opencode`、`dsh`），因此坚持在**任务级 / 阶段级 / 会话档位级**路由：

1. **不做 MITM 代理包装**：Agent 直接在真实 tmux 窗格里运行，保留原生登录认证、原生工具链与人类随时接管终端的能力。
2. **保护 Prompt Cache**：在同一个长会话里逐轮频繁切换模型会直接击穿前缀缓存（Prefix Cache），反而让首字延迟和真实 token 消耗变高。
3. **二维调节（`Model × Effort`）**：现代推理模型在简单查询与日常巡检中容易触发过度思考（Overthinking）。保持主力模型同时调低 `effort`（`low`/`medium`），往往比换弱模型开高推理更稳、更快、返工更少。
4. **HQ 天然是有状态路由中枢（Agent-as-a-Router）**：HQ 本身就握有态势板、项目边界、知识库经验、实时订阅配额（`gtmux limits`）以及软件工程自带的零成本确定性验收器（编译、单测、CI），无需引入重型外挂小分类器去盲猜难度。

---

## 2. 两层解耦抽象：零配置命名预设 + 正交原子覆盖

单一的一维数字档位（如 `L1/L2/L3`）无法表达各 CLI 的正交控制参数（例如 Codex 的 `-p <profile>` 与 `-c service_tier="fast"`、Claude 的 `--fallback-model`、Kimi 的 `--agent <profile>`）；但反过来，如果要求用户先手写 JSON 才能用，又会劝退绝大多数用户。

gtmux 用两层解耦设计同时解决这两个问题：

### 第一层：零配置内置命名预设（声明式配方）

开箱自带 4 个默认预设，**无需任何 `config.json` 配置**，且**不硬编码容易过时的具体模型版本号**（省略 `model` 时自动沿用对应 CLI 自身的主力模型）：

| 内置预设 | 适用场景 | 默认 `effort` | 配额紧张时自动降挡 |
|---|---|---|---|
| `cruise` | HQ 日常巡航、状态对账、常规推进 | `medium` | `low` |
| `fast` | 查状态、写文案、轻量巡检、机械修改 | `low` | — |
| `standard` | 日常功能开发、修 bug、补单测 | `medium` | `low` |
| `deep` | 架构设计、疑难排查、跨仓仲裁、独立严格审查 | `high` | `medium` |

进阶用户（或让 HQ 按你的偏好代写）可在 `config.json` 的 `"routing"` 字段中覆盖任意内置预设或新增自定义预设，配置按优先级排列的候选链（`candidates`）、`provider_profile` 和任意透传参数 `extra_args`。

### 第二层：正交原子覆盖

任意预设都支持在命令行用 `--agent`、`--model`、`--effort` 叠加覆盖（如 `gtmux spawn --preset standard --effort high`、`gtmux hq --rotate --effort high --temporary`）。显式传入的原子参数永远优先，且显式 `--effort` 绝不会被静默降级。

---

## 3. 单一事实来源：各 Agent 能力与参数方言表

`internal/routing` 是独立叶包（仅依赖注册表、配额和配置叶包，绝不反向依赖 `app`、`hq`、`radar`、`dispatchbridge`、`knowledge` 或 `mine`），由 `gtmux route`、`gtmux spawn`、`gtmux oneshot-run`、`internal/driver`、`gtmux hq` 和 `internal/hq/dreamexec.go` 共同消费。

| Agent | 模型参数 | 推理强度参数与合法值 | 原生 Profile 参数 | 优雅退出指令 |
|---|---|---|---|---|
| `claude` | `--model <m>` | `--effort <low\|medium\|high\|max>` | 不支持 | `/exit` |
| `codex` | `-m <m>` | `--effort <level>` / `--profile gtmux-effort-<level>` | `-p <name>` | `/exit` |
| `agy` | `--model <m>` | `--effort <low\|medium\|high\|xhigh\|max>` | 不支持 | `/exit` |
| `kimi` | `--model <m>` | 不支持 | `--agent <name>` | `/exit` |
| `opencode` | `--model <m>` | 不支持 | 不支持 | — |
| `dsh` | 不支持（在 `dst` 内选择） | 不支持 | 不支持 | — |

Codex 交互会话与 `exec` 分别检查命令支持的参数。支持时优先用 `--effort`。仅支持分层配置的交互版本在启动时按需创建 `$CODEX_HOME/gtmux-effort-<level>.config.toml`，只写入本档推理强度。预览不写文件。已有配置、用户指定的 profile 和显式参数保持不变。旧客户端、用户已指定 profile、文件冲突或目录不可写时可能回退到 `-c` 并显示弃用提示。

校验规则：
- 显式传入不支持或非法的 `--effort` 时，在创建任何 tmux 会话或 git worktree 之前直接返回错误（退出码 `2`）。
- 零配置内置预设作用在无 CLI `--effort` 能力的客户端（如 `kimi`、`opencode`）上时，自动省略 `effort` 并在解析结果中附带清晰说明，不会破坏开箱体验。
- 交互式启动命令统一进行 POSIX 安全转义（`ShellQuote`），且不重复拼接用户自定义命令中已经显式存在的参数。

---

## 4. 配额感知候选退避与 `effort` 自动降挡

`routing.Resolve` 会读取缓存的 `limits.Report`（忽略过期窗口），对照 `routing.quotaWarnPct`（默认 `85`）以及 `limits.TierWarn` / `limits.TierFull`：

1. **候选链自动顺延**：未通过 `--agent` 钉死特定客户端时，按优先级扫描本机已安装的候选，优先选择配额 `healthy` 或 `unknown` 的第一顺位；若全部候选均处于紧张/耗尽状态，选择饱和度最低的已安装候选。
2. **`effort` 自动降挡**：当选中 Agent 处于配额紧张或耗尽状态、且当前档位来自带 `fallbackEffort` 的预设（且未显式强制 `--effort`）时，自动降一档（`high → medium`、`medium → low`），并在输出中标明 `quota_fallback: true` 及原因。
3. **透明可检**：`gtmux route resolve [--preset ...] [--agent ...] [--model ...] [--effort ...] [--for spawn|hq] [--json]` 走同一套纯解析逻辑，不启动任何进程即可预览最终启动命令与配额依据。

---

## 5. HQ 双层自主调节与进程级安全换挡

HQ 结合两种互补手段，既让 90% 的日常巡检轻快省配额，又保证 10% 的重度决策拥有足够推理深度：

1. **巡航默认档 + `--oneshot` 专项外包**：
   - 首次或常规启动 `gtmux hq` 默认落到 `cruise`（主力模型 + 适中 `medium` effort，配额紧时自动降到 `low`）。
   - 遇到独立的深度分析、方案对比或严格审查，HQ 优先用 `gtmux spawn --oneshot --preset deep` 外包执行，不撑大自己的常驻主上下文。
2. **受控进程级换挡轮换（`gtmux hq --rotate`）**：
   - 不带档位参数且当前非临时升挡时，`gtmux hq --rotate` 沿用现有的 `/new` 或 `/clear` 快速清上下文路径。
   - 携带 `--preset`、`--model` 或 `--effort` 时，绝不盲目向 TUI 敲可能弹交互菜单的 `/model` 命令，而是排队一条持久的 `mode: "relaunch"` 换挡请求，由常驻 `serve` 按严格门禁推进：
     1. 确认当前回合结束、`TargetStamp`（`#{pid}:#{session_created}:#{pane_pid}`）一致，且 `dispatch.BoxEmpty` 证实输入框无用户草稿；
     2. 先落盘 `SentAt`，再仅发送一次 `/exit` + 回车；
     3. 轮询直到同一窗格前台退回交互式 shell（`isShellCommand`）且 `TargetStamp` 不变；
     4. 先落盘 `RelaunchedAt` 再拉起新命令（防崩溃重复启动）；
     5. 新进程就绪后投递受保护的交接简报，确认新会话 ID 接棒后写入 `hq-gear-state.json` 并移除 `rotate-pending.json`。
   - **临时升挡自动回落**：带 `--temporary` 临时切到重档处理完阶段性重决策后，下一次常规 `gtmux hq --rotate` 会自动把 HQ 轮换回默认巡航档（也可随时显式执行 `gtmux hq --rotate --reset-default`）。

---

## 6. 级联升级（Cascade Escalation）与可观测闭环

- **级联升级**：HQ 手册明确要求关注客观验收信号（编译、lint、单测、CI）。当 `fast` 或 `standard` worker 在同一类报错上连续卡壳或陷入架构死循环时，HQ 打包失败现场与 diff 升级给 `deep` 执行者或独立审查者破局，避免低档原地烧配额。
- **全端面闭环观测**：`dispatch.Task` 与 `gtmux spawn --json` 记录下发的 `preset`、`model`、`effort`；`internal/agentprofile` 则从会话日志独立回读真实生效的 `model` 与 `effort`，并在终端、菜单栏、手机、iPad 和 Web 端如实展示。
