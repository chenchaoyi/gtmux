# Codex Desktop 与 CLI 的会话生命周期

[English](codex-client-lifecycle.md) · **中文**

**方案待实施；调研日期 2026-10-12，核对版本 Codex 0.162.1。** 本文不是已上线功能说明。
现状见 [Desktop 跟进](desktop-follow.zh.md)、[对话阅读](desktop-conversation.zh.md) 和能力规格。
实施待办位于 `openspec/changes/codex-client-lifecycle/`。

## 1. 结论与证据

| 证据 | 可以确认 | 不能据此确认 |
|---|---|---|
| 活跃 tmux CLI 对话在 Desktop 提示被另一个应用打开 | 同一对话可以在 Desktop 看见，同时仍由 CLI 使用 | 截图不说明后台进程是谁，也不证明存在接管接口 |
| 已回收 HQ 任务仍在 Desktop 历史，输入框可用 | 回收 tmux 资源不等于删除对话 | 输入框可用不代表有回合运行，也不证明新 writer 已创建 |
| 任务先产生无 pane 的 SessionStart，后确认绑定 tmux，完成后回收；旧 native 记录未更新 | 临时记录被隐藏，pane 消失后重新出现 | 这是 gtmux 生命周期缺陷，与 Desktop 保留历史不同 |
| 本机 schema 将 originator 定义为创建来源 | 它不能可靠判断当前控制端 | cwd、标题、rollout source 也不能替代 |
| WriterLockCoordinator 拒绝同一 Codex home 的第二个进程 writer | 存在跨进程存储写入互斥 | 锁文件存在不等于被锁，也不说明前台是谁 |
| resume_running_thread 允许客户端加入已加载线程 | 共享后台重新加入与另一个进程取得 writer 不同 | 不能凭存储锁保证前台只有一个输入者 |
| 当前 CLI 使用 alternate screen；普通历史停止增长，当前屏幕 48 行 | 终端画面与持久对话历史不同 | 不能把旧普通缓冲区拼成完整终端历史 |

官方 [app-server 文档](https://learn.chatgpt.com/docs/app-server) 区分读取、运行状态、恢复、分叉、
取消订阅、归档和删除。[Desktop 命令](https://learn.chatgpt.com/docs/app/commands) 提供
`codex://threads/<thread-id>` 打开本地对话。这些不等于 gtmux 已有安全接管能力。
本次没有恢复真实对话、发送输入、分叉、取得锁、归档、删除或关闭真实客户端。

核对官方源码版本 `rust-v0.162.1`：

- `codex-rs/rollout/src/writer_lock.rs`、`writer_lock_tests.rs`：竞争、释放及残留的未锁文件。
- `codex-rs/thread-store/src/local/live_writer.rs`：创建/恢复取得 writer；关闭时完成写盘并移除运行记录。
- `codex-rs/app-server/src/request_processors/thread_processor.rs`：thread_resume_inner 与
  resume_running_thread；已有观察者时，冲突恢复参数不能随意重建线程。
- `codex-rs/app-server/tests/suite/v2/thread_resume.rs`：另一进程占用时拒绝，原进程关闭后恢复，
  覆盖 legacy 与 paginated 历史。
- `codex-rs/tui/src/app/tests/external_writer_fork_tests.rs`：分叉生成不同 ID，保留草稿，原 writer 不变。
- `codex-rs/tui/src/daemon_startup.rs`：共享 daemon 与内嵌后台的启动条件、兼容检查及例外。
  共用存储不代表共用后台。

只阅读测试，未运行 Rust 测试。本机静态 schema 导出成功：
`codex app-server generate-json-schema --experimental --out <私有目录>`。
真实 ID、提示词、日志和截图不进入公开仓库。

## 2. 拆开几种身份

对话唯一键采用 `(gtmux server 身份, Codex home 身份, thread.id)`。home 使用本机不透明标识，
不向访客暴露路径。后台身份属于运行连接；daemon 重启不生成第二份历史。
`thread.sessionId` 是会话树根，分叉可能共用它；去重必须用 thread.id。
gtmux 现有 session_id 经明确兼容层保持“已核实 thread ID”语义，不能悄悄换成树根。

| 对象 | 表示什么 | 不代表什么 |
|---|---|---|
| 对话 | 持久 ID、标题、父子/分叉关系、历史版本 | 客户端还活着 |
| 创建来源 | 最初 originator/source | 当前控制端或权限 |
| 客户端连接 | 后台、已知前台、精确进程身份、pane、观察时间 | 永久对话身份 |
| 存储 writer | 持有写入锁的后台 | 唯一前台或正在运行的任务 |
| 控制端 | 核实的输入通道与权限 | 根据创建来源猜出的客户端 |
| 回合 | turn ID、工作/等待/完成/失败 | writer 或进程是否存活 |
| HQ 任务 | 派发 ID、资源归属、角色、授权范围 | 对话永远属于 HQ |
| 跟进设置 | 观察、通知、知识采集许可 | 输入或接管许可 |

writer 空闲也可能存活；已加载线程可能只是缓存；保存的对话可能两者都没有。
缺证据显示“未确认”，不能显示“已完成”。canAcceptDirectInput 是后台能力，含子 agent 限制，
不证明 gtmux 有输入控制权。进程核对须区分前后台并防 PID 复用。

## 3. 应有的生命周期

| 场景 | 雷达与操作 | 历史与 HQ |
|---|---|---|
| CLI 在 tmux 运行，也在 Desktop 查看 | 一条对话，指向核实的 pane；跳转和输入沿用该 pane | Desktop 外部应用占用正常；查看不转移控制权 |
| tmux 外的终端 CLI | 有可信存活证据才计入；迁移另验控制权 | 有日志只证明可阅读，不能无限延长存活时间 |
| CLI 创建后由 Desktop 继续 | 有证据显示 Desktop，否则控制端未确认；不提供不安全迁移 | 新活动遵循 Desktop 许可；创建来源仍为 CLI |
| HQ 排查任务回收成功 | 结束任务资源连接，只清理失效临时 native 记录 | 保留对话，不自动归档/删除 |
| 用户之后在 Desktop 继续排查对话 | 新可信活动/连接可重新进入 Desktop 分组 | 不复活旧任务、HQ 角色、授权、推送或知识采集 |
| 两个真实连接冲突 | 同一对话明确显示冲突，pane 浏览器保留两个窗格 | 不静默选 owner，不按标题拼输出 |
| 分叉与原对话同名同树根 | 两条对话，注明关系 | 不按标题、cwd 或树根去重 |
| 后台断开/版本不支持 | 保留内容，提示观察不可用，禁用未确认操作 | 不伪造工作→完成，不发完成通知 |

回收成功以自有资源确已关闭为准。共享 daemon 中，前台退出不能证明后台 writer 或回合结束，
须分别记录，没有证据不声称 writer 释放。
有派活记录时，资源边界仍是 spawn 创建的会话。没有派活记录的活 pane 则记录 tmux server、
pane 进程与 cwd，通过 worktree 安全闸后重查，只关闭该 pane。若其他 pane 仍在使用
linked worktree，就拒绝删除。审计回执中的 Codex binding 取样不能代替关闭前的 tmux 身份核对。

## 4. 展示与操作设计

标题为主，一行简短副标题，沿用状态图标。如 `Codex · tmux %N`、`Codex · ChatGPT 桌面版`、
`Codex · 外部会话`，有启动宿主观察时显示宿主名。创建来源放详情，不当作当前客户端标签。纯历史不计入活跃数量。
HQ 标记只来自当前已核实 HQ 绑定。不默认将所有 Desktop 历史加入雷达。

| 操作 | 条件与行为 |
|---|---|
| 查看对话 | 核实 thread，限 owner/配对设备；不自动跟进、不产生输入副作用 |
| 跳转窗格 | 核实当前 pane，沿用 focus |
| 输入/批准 | 已授权 pane 通道，发送前再核实，不悄悄改投 |
| 在 Desktop 打开 | 本机 thread、URL handler、对应 home 已核实；仅 Mac 本机。打开不等于交接 |
| 跟进设置 | 观察/通知/知识分别授权；Desktop 或控制端未确认时不自动继承 CLI 监督范围 |
| 在 tmux 中继续 | 后续独立交接，不能用普通 spawn/第二个 resume 代替；未验证前不提供 |
| 分叉 | 后续明确的新对话操作，标明来源，不称为迁移 |

五端消费 Go core 证据与能力。菜单栏跳转本机 pane 或打开 Desktop。
手机/iPad 经配对 Mac 读取及请求既有授权 pane 操作，不在 iOS 打开 Mac URI。
Web 顺序和能力判断一致；访客仅访问授权窗格，不读任意持久对话。CLI 提供结构化证据/回执。
能力不存在就不显示操作，各 UI 不猜测。真机布局及 VoiceOver 仍需设备验收。

Chat 展示公开持久对话和中间回复。Terminal 展示真实输出：alternate 可能只有当前屏幕，
inline 从之后输出积累历史。在受限状态简短解释并提供 Chat，不能用 transcript 伪造 ANSI 历史。
已有客户端切模式需另行核实同 ID 重启方案并获用户同意。/tui 是下次启动设置；
本轮尚未证明 /raw 可安全退出 alternate screen。

## 5. Core 适配与证据

新增分版本 Go 底层模块，保持 cgo-free。优先使用已运行可信本地后台的核实能力。
不能为了填列表启动后台或恢复对话。核对版本/schema，限制时长、数据量、分页和取消。
只读通道仅允许元数据/历史，禁止 resume、turn、队列修改、配置、shell、归档和删除。
thread/read 不订阅；实时更新须用核实的只读观察或有界读取，不能拿 resume 冒充订阅。
用支持的 turns/items 分页，必要时回退现有有界 rollout 读取，并说明省略范围。

本轮 schema 无通用“当前前台 owner/转移控制权”接口。锁文件、loaded 列表、direct-input 能力、
resume 成功都填不上缺口。某个后台 notLoaded 也不证明另一进程无 writer。
不修改 Codex 锁或 SQLite 强行接管。控制权未确认时保留阅读、禁用接管。

按连接代次、turn ID 对齐证据，不只比时间。精确 tmux 绑定后的临时记录清理须条件更新，
保护后来的独立 native 活动。保存有界清理回执，支持旧记录核实及崩溃恢复。
继承 pane 环境不算 owner 证据。记录损坏/写盘失败须可诊断、可重试，不能静默成功。
reap 回执带核实的 thread、派发及已关闭资源身份，不记录消息正文。

诊断关联 server/home/backend、thread、连接代次、已核实 pane/进程、turn、dispatch，
以及来源/原因、前后状态、证据时间、结果/错误。串起绑定→清理→回收→Desktop 新活动，
不采集凭据、整套环境或提示词。通知按 thread/turn/结果去重；换客户端不是新一次完成。
发送时复核跟进和 server 推送许可；知识采集沿用授权时段与候选台账。

## 6. 分批实施与验收

| 批次 | 交付 | 验收条件 |
|---|---|---|
| A：生命周期 | 精确清理临时记录、reap 关联、有界核实旧案例 | 启动→绑定→完成→回收无幽灵；新 native 活动保留；缺证据不盲删 |
| B：身份/权限 | 拆开创建/当前控制，兼容字段/能力，统一标签菜单 | Desktop 续聊不继承 HQ/输入/知识许可；分叉/机器独立；旧端安全降级 |
| C：阅读 | 只读适配、有界历史/更新、诚实终端限制 | 查看不恢复、不占权、不输入、不改许可；迟到/错误响应不影响别的线程 |
| D：可选交接 | 同 thread 交接及现有 CLI 原位 inline 恢复 | 能证明独占控制才开放，否则明确不可用及原因 |

D 先隔离验证：自然空闲，无排队/未提交草稿，精确 thread/pane/进程；保留 model/effort/provider、
approval/sandbox/workspace、instructions 和非敏感启动设置。旧 owner 确认释放后才启动替代者，
绝不终止共享后台。恢复后比对有效设置、唯一控制端；inline 核实 alternate_on=0 和后续历史增长。
超时/冲突/部分失败保留恢复记录；回滚不启动副本、不扩大权限、不发送排队输入。
真实切换等操作可审阅后再由用户明确决定。

回归覆盖两类历史、两个后台进程、共享后台重新加入、分叉/树根、同标题同 cwd、不同机器/home、
继承 pane、乱序回合、PID 复用、绑定/清理写盘中断、重复回收、新 native 与 reap 竞争、
观察断开、旧 schema、分页省略、许可撤销和通知去重。新增测试须破坏实现确认能报红。
隔离测试不碰真实 Codex home/HQ。UI 验收含短标签、禁用操作、稳定计数、安全区、键盘及真机 VoiceOver。

## 7. 取舍与尚未核实项

先 A，再 B/C。D 独立调研并由用户审阅操作；公开协议还不足以承诺安全通用接管。
不默认归档回收任务的对话。未来自动归档须单独审阅对子线程与用户历史的影响。

未核实：Desktop 前台控制机制、已安装后台安全只读订阅、不同 home/旧版本兼容、
Desktop 专属工具和环境在 CLI 的恢复，以及真实跨端交接。截图/静态源码不代表这些已验收。
更新后 doctor 体验在独立开发分支的 `openspec/changes/archive/2026-10-12-post-update-environment-check/` 跟踪；
本方案不包含自动修复或已有客户端重启。

## 8. A 批实现

Go core 只清理精确核实的无 PID 启动临时记录：原子写入、每次唯一代次、写锁最多等待一秒。
私有回执使用绑定见证的散列标识，先写回执再按原记录清理。Live 可完成有回执的中断清理，
保留后来的真实活动。缺证据旧案例仍沿用宽限期；本批尚不判断 Desktop 当前控制端。

reap 回执区分资源关闭和部分失败，只在绑定、进程及 pane 仍一致时附带对话关联。
失败保留任务台账；资源关闭失败不继续删 worktree/分支。前台关闭不代表共享后台 writer 释放。
最近历史回执缓存最多 256 份；仍在磁盘的观察记录保留恢复回执。

测试：internal/native/binding_test.go 覆盖跨进程同秒更新、条件清理、锁超时、中断/损坏回执、
缓存上限与身份；internal/resume/codexbinding_test.go、internal/hook/codexbinding_test.go 覆盖
绑定回执失败后重试，不误造 native 回合；internal/events/reap_result_test.go 和
internal/app/reap_receipt_test.go 覆盖资源关闭、失败台账及关联。
实际破坏了四处实现，测试均按行为断言报红：固定写入代次、跳过清理、关闭失败继续删除、
失败时提前删台账。未停止或恢复真实 Codex/HQ 客户端。B/C 的已实现范围与剩余限制见第 9 节；D 尚未实施。

## 9. 身份、授权与只读查看实现

Native Codex 新增 `creation_client`（同时保留旧 `client`）、
`current_client:"unconfirmed"`、不包含目录原文的 `home_id` 和
`can_read_conversation`。Originator 只描述创建来源。现有公开协议无法确认共享后台由哪个
前台控制；行上显示历史宿主名或「外部会话」，详情保留「当前输入客户端未确认」及宿主记录时间。
提取边界见[agent 接入说明](../guides/agent-integrations.zh.md#外部对话从哪里启动)。Native Codex 不会因工作目录相同而获得 HQ 身份。
「外部 Codex」默认仅显示状态；HQ 跟进、通知和后续知识整理均需按会话授权。
实际外部回合活动会留下持久的授权边界，native 记录移除后仍然有效，防止 CLI 创建的对话
后来在桌面端继续时绕过授权。tmux 中的输入仍发往明确的物理窗格。

Native 记录、绑定回执、恢复记录、跟进设置和事件元数据均记录 Codex 配置目录身份。
符号链接指向同一目录时身份一致；不同目录中的相同 thread ID 不共享授权、列表行、
历史更新标识或通知归并键。旧跟进许可只在默认目录兼容读取，旧无目录标识的记录不会
分配给其他配置目录。只读查看使用服务器当前配置的 Codex 目录；其他目录的行不能借用
当前目录的同名对话。HTTP 可传 `home_id`，CLI 可传 `--home-id`；旧的仅 ID 请求在记录
存在目录歧义时拒绝。现代 `session_meta.id` 为 thread ID，树根 `sessionId` 不会合并分叉。
本批尚未提供谱系树或前台冲突界面。

已核实身份的 CLI 来源会话也能使用有上限的公开历史查看器。Mac、iPhone 和 iPad 串行
更新，并丢弃其他服务器、目录或会话的迟到响应。CLI 读取相同数据；浏览器对话与轨迹使用同一 session/home 范围。
尚未验证安全的现有后台订阅入口，因此继续使用落盘历史，不会为了查看而 resume、启动
后台、取得控制权或更改授权。Terminal 仍只显示真实捕获输出；本次改动无法补回已被
备用屏幕覆盖的旧帧。

在能确认独占交接前，暂不支持 Codex 转入 tmux。`SessionEnd` 本身不能删除 Codex
观察记录，因为共享后台 PID 不代表某个前台。仍可依据精确绑定回执、确认进程退出或
既有宽限期回收。其他 agent 保持原有转移与生命周期行为。通用转移及原位切换为行内模式
仍未开放（D 批）。本轮未切换真实客户端、发版、安装，也未完成真机布局或 VoiceOver 验收。

## 共享后台终端适配

[终端会话归属](codex-terminal-identity.zh.md) 实现经核实的客户端根会话归属、精确输入和工具／HQ 身份，补充只读生命周期模型；通用 Desktop 接管仍不可用。

## 已结束会话与共享后台观察

HQ worker 的 tmux 资源回收后，延迟的 Stop、Resumed 回调仍可能带着共享 Codex app-server 的 PID。
后台还活着，不代表它曾服务的每个前端仍然存在。对于已空闲、未主动跟进的记录，只有精确核实
PID、命令和进程出生时间对应受管共享后台，才将它从活动外部列表中移出。参数仅作有界临时检查；
配置／文本有歧义、检查失败或 PID 已复用时，不认定后台角色。一次列表采集只在同一进程身份内复用结果。

这里只调整活动列表，不删除原生观察、对话文件或授权，也不归档、重绑或终止后台。
新出现的工作／等待、用户主动跟进的历史，以及旧架构中仍活着的独立 CLI 前端，保留原有展示规则。
同一后台的其他线程不受影响。CLI、菜单栏、iPhone、iPad 与 Web 共用这项 core 判断，
不把历史记录重新标为活动 HQ 窗格，也不按 originator 猜当前归属。

迟到的 `Resumed` 可能比它所属轮次的完成记录还晚。只有原生观察与经核实的前端绑定中保存的
完整观察代次一致、home／会话／后台进程身份一致、前端进程明确退出，且最新轮次已完成或中断、
无歧义也无冲突的明确 turn ID 时，core 才将其归回空闲历史。退出探测后重新读取观察与绑定；
若该 PID 已被复用，且当前进程明确在绑定发布之后启动、超过既有时间容差，也可证明原前端已经退出；
不能因新进程复用了 PID 而让旧会话重新出现。
即使同一秒发生更新，也以新代次为准。新提交／新一轮／等待、仍存活或无法检查的前端、缺失回执
及不明确的后台角色保留原有行为。未来或有歧义的完成记录不能把工作中的原生会话改成空闲。
用户明确跟进的历史仍显示为空闲，不因此增加输入、知识采集等权限。
