# HQ 决策与提醒校准

[English](hq-supervisor.md) · **中文** · [使用指南](../guides/hq-supervisor.zh.md)

## 三个核心概念：待你拍板、态势板、知识与调教

在终端、macOS 工作台、Web、iPhone 与 iPad 上，HQ 将日常协作收敛为三个互不重叠的视图，不必在多种后台队列里来回翻找（[设计详情](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)）：

1. **待你拍板（阻塞待决 + HQ 建议）**：按紧急程度严格分层的统一决策收件箱。
   - **阻塞待决（Blocking）**——卡住等待你回复或批准的会话与事项——永远排在最顶部。
   - **HQ 建议（HQ Suggestions）**——非阻塞主动提案，按可预防伤害降序紧随其后。每张卡片支持一键**批准**、**稍后**、**忽略**（可顺手填一句简短原因），或对可逆 L1/L2 动作选**以后自动允许**。
2. **态势板（Situation Board）**：全局舰队快照（活跃会话、跟进事项、主机资源、交接日志），仅以紧凑数字汇总待拍板总数，不再另设一套相互打架的待办队列。
3. **知识与调教（Knowledge & HQ Calibration）**：同一入口下并列**知识库**（长期复用的规则与偏好）和 **HQ 调教**子视图，用来直接校准 HQ 的主动程度：
   - **查看判断成绩单**：浏览近 30 天采纳率、漏报数，以及 `neglect`、`momentum`、`hygiene`、`autonomy_upgrade` 等各类别的当前生效模式。
   - **调节分类主动度**：按类别随时切换 **自动（Auto）**（交由 SilentEvo 双窗口伤害加权校准）、**保持提醒（Active）**（即使历史采纳率偏低也继续提醒）或 **静音（Quiet）**（主动静默该类建议）。
   - **上报漏报（Omission）**：把 HQ 该提醒却没提醒的事直接记下来（可选 `low` / `medium` / `high` 影响级别），让被自动降频的类别立刻恢复监测并阻断过早自动升级。
   - **把反馈沉淀进知识库**：在近期反馈列表里，一键将反复出现的忽略原因或漏报转为长期知识库偏好。

终端里可以通过 `gtmux hq calibration` 完成完全相同的操作：

```sh
gtmux hq calibration status
gtmux hq calibration override --about hygiene --mode quiet --reason "周末不提醒清理"
gtmux hq calibration omission --what "磁盘超过 95% 未提前告警" --about hygiene --harm high
```

## 主动式 HQ：节律、提案卡片、动态推送与自校准

在被动响应唤醒之外，HQ 已具备完整的主动式个人管家闭环（详见[主动式 HQ 架构](PROACTIVE-HQ.zh.md)与[统一决策与调教设计](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)）：

- **机器强制节律与窗格外只读探针**：在 `~/.config/gtmux/config.json` 中配置 `hqSchedule`（`quietStart`、`quietEnd`、`morningBrief`、`eodBrief`、`weekendQuiet`）与 `hqProactive`（`gitWatch` 默认开启、`prWatch` 显式开启），参考 [CLI 配置段](../cli.zh.md#hqschedule免打扰时段与简报节律)。
- **统一待你拍板与 HQ 建议（`gtmux hq proposals`）**：全端统一将阻塞待决（`Needs Input`）置于非阻塞 HQ 建议上方。提案携带可预防伤害等级（`--harm low|medium|high`），高影响条目置顶并带「高影响」标签；一键**批准 / 稍后 / 忽略（支持内联简短原因）/ 同类自动允许（仅限可逆 L1/L2）**自动回流 `advice.jsonl` 与 KB `kind: preference`。过期提案与超过 7 天的未决独立建议自动归档为 `moot`。
- **HQ 动态总结手机推送（`gtmux hq notify`）**：发送 1–2 句动态摘要（`hq-highlight`），经过静默时段、`deep_focus` 抑制、VoI 聚焦跳过（目标窗格 `<60s` 空闲直接跳过且不耗配额）、每小时上限（为高影响预留最后一条槽位）与 2 小时去重门控。
- **L0–L4 分级自治与 Yield-to-Commander 礼让**：自主执行可逆 L2 动作（`gtmux send --l2`、`gtmux reap --l2`）前自动校验更新的用户指令、窗格忙态、草稿、活跃焦点与仓库/分支动作锁，冲突即零副作用中止并写 `gtmux:audit:yielded`。
- **信任自校准、分类覆盖与漏报审计（`gtmux hq calibration` / `gtmux advice`）**：按可预防伤害加权与 7 天/长窗双窗口防抖（`[防抖保持:<原因>]`）评估采纳率，支持显式 L2→L3 升档提议（`[可提议升档]`）、到期自检的有界静默 `spot-check:` / `passive-omission:` 提示、持久化的用户分类覆盖（`auto` / `normal` / `quiet`），以及核实漏报自动恢复监测（`gtmux hq calibration omission` / `gtmux advice --omission ... --harm high` → `[已恢复监测]`）。
