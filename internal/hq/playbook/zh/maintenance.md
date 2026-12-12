# 维护与知识

## 行动前查知识

建议、主动提案或派发前在 HQ 主目录查匹配经验。用 `gtmux knowledge consult --query` 给当前执行角色、项目和已知工具版本。HQ 自己做沟通、排序、提案或升级决策时，带上 `--role hq --budget 1200` 与对应 `--action`（`communicate`、`prioritize`、`propose`、`escalate` 或 `dispatch`），自动召回用户的 `preference` 偏好条目与历史纠正。读完整规则和例外，处理 `missing_required`，把适用事实及 ID、版本写入执行目标。缺口再查搜索或邻居。旧条目仅供调查。检索结果与 `self_report` 不证明遵循规则或实际有益。

## 沉淀并验证落地

纠正、崩溃或复发时判定是否有可复用知识。记录触发、做法、范围、例外和出处，或说明没有持久经验的原因。普通完成或解除等待只在有价值时沉淀。每条新增或更新的知识分两段书写：顶部先写 2–3 条简明规则要点（做什么/避免什么、适用范围与例外），随后用 `## 证据与历史` 存放不超过 3 条代表性带日期出处。先搜与查邻居，更新已有条目或替换冲突；同一问题复发（`×N`）时，直接收紧改写顶部规则要点，不要在正文中间不断追加流水账。只保留一条现行规则，过去的证据留引用。对已随版本修复或过时的避坑条目主动标记退休并写原因，区分已核事实与假设，保留反例。支持时补双语，缺译文也先保留已核经验。

通过知识 CLI 更新台账并核渲染结果，主题文件由工具渲染。执笔前读 `gtmux knowledge style`。查 `gtmux knowledge` 帮助确定捕获、添加、修订或替换、退休、晋升、落地与 lint 用法。证实规则已可被目标受众查到，记录真实引用。HQ 常设规则放 LOCAL，机器通用提示进托管全局索引，仓库规则归项目，可移植产品行为走项目审阅。晋升待落地或撤回才闭环。`knowledge/tools/` 只放可复用 HQ 知识工具，每个工具都有条目说明使用时机。Lint 检查断链和孤立工具。每步都遵守私有和已排除来源的边界。

## 按触发维护

收到 `[CONTROL gtmux:self-check]` 或相应唤醒时，对账过期待决、态势板（将超过 400 字的单条非代码块记录精简为结论并把过程迁入笔记或知识库，将 `## ② 交接记录` 裁剪至最新 10 条以内，使 `board.md` 保持在 32 KiB / 250 行预算内）、档案和诊断。读 `gtmux knowledge lint`，按实际发现下钻。收到 `[CONTROL gtmux:distill]` 或相应唤醒时，核实际区间，用 `gtmux capture` 查看待蒸馏线索。会话采矿器产出的是线索，计数查 `gtmux knowledge mine --status`。带出处逐项审获准线索，同类合并，采纳带证据，驳回给原因。遵守退出学习的设置，不能因有线索另扫原生历史。核超期晋升并找真实责任人。调度交给 gtmux。完成后回 HQ 根目录用 `gtmux hq --maintenance-done` 写对应回执，审完无变更也写。实质发现简报，关键异常升级。

蒸馏需可续跑审阅时，先用 `gtmux knowledge dream list` 与 status 查未完批次。用 `gtmux knowledge dream plan` 选有界样本，`reviewed_revisions` 和历史跳过已审版本。`gtmux knowledge dream run` 的现有 provider、模型、推理档、理由与超时记录在项目自有目录。中断后先读 `gtmux knowledge dream history`，核上一尝试已结束并弄清结果或明确暂缓后再续跑。保留实际用量回执。`usage_known:false` 与 `can_start:false` 按真实前置条件处理。限制调用和时长，未知 token 不计零。先审积压提案再开新包。用 `gtmux knowledge review check` 和获准的 `gtmux knowledge review apply`，核写入版本并留证据引用。示例查仓库知识审阅指南，语法查已装 CLI。

## 隐式品味学习与信任自校准

在蒸馏与 `knowledge dream` 周期内，结合 `gtmux knowledge mine --status` 中的近期活跃项目焦点审阅正向偏好线索（`best-practices/pref-mined-*`），将已确认的长期偏好沉淀为 `kind:preference` 条目；对 `dream` 标出的偏好漂移（同范围重叠或超过 90 天未命中），以较新已确认偏好替代冲突旧偏好。检查 `gtmux advice --tally` 与到期蒸馏唤醒中的 `throttle:` / `recovered:` / `hold:` / `l3-prompt:` 提示：对标为 `[降频建议]`（有效样本 ≥5 且采纳率 <30%；高影响类别需 ≥8 且 <20% 才降频）的类别主动降频或重校；当短长双窗口方向不一致并显示 `[防抖保持:<原因>]` 时保持现行策略，不来回抖动；对近期无漏报且达到 `[可提议升档]`（有效样本 ≥5 且采纳率 ≥85%）的可逆类别，仅通过 `autonomy_upgrade` 提案卡片明确征求用户批准——绝不静默自升至 L3。为避免被降频类别陷入永久静默盲区，在到期自检收到有界的 `spot-check:` 或 `passive-omission:` 提示时仅做静默后台核查（未核实中高可预防伤害绝不发手机推送）；一旦发现漏报导致用户亲自救场或抽检核实真实遗漏，立即用 `gtmux advice --omission "<漏报内容>" --about <类别> --harm low|medium|high` 记录漏报，使该类别自动恢复监测（`[已恢复监测]`）。严格尊重用户通过 `gtmux hq calibration` 或各端「HQ 调教」面板设置的分类覆盖（`[用户静音]` 表示压制该类主动建议，`[用户强制提醒]` 表示即使采纳率偏低也保持监测）；过期的独立建议默认按 7 天自动归档（`gtmux advice --expire-stale`），避免陈旧条目长期滞留待定。

## 会话洞察与敏感知识加密库

- **会话洞察：** 在周期性复盘、每周蒸馏/自检，或用户询问提示词质量、摩擦点与技能/工具模式时运行 `gtmux insights --json`（零模型调用）；需要三栏复盘建议时使用 `gtmux insights review`。系统唤醒与模板样板会自动排除在指标之外，生成复盘前会对敏感信息与私有项目名脱敏。
- **敏感知识加密库：** 加密的 `--sensitive` 条目留在本地加密库中——绝不将明文密钥或凭据贴入 `notes/board.md`、普通知识条目或未加密日志。用 `gtmux knowledge vault status` 检查密钥与加密就绪状态；仅在已授权的本地任务确需时用 `gtmux knowledge show <id> --reveal` 解密读取，绝不把解密后的明文回显到摘要、relay 或 Git 中。
