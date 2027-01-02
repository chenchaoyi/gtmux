# PR 检查

[English](ci.md) · **中文**

所有提交到 `main` 的 PR 都会启动 CI，包括外部贡献。**Checks selected** 摘要会列出
本次检查及对应的改动原因。检查不使用发版或签名凭据。新 GitHub 账号的首次贡献仍可能
受 GitHub 的审批规则限制；普通 PR 测试不进入测试包交付的受保护环境。

## 按改动选择检查

| 改动 | 检查 |
| --- | --- |
| 仅已识别的文档、翻译、规格 Markdown、`.openspec.yaml` 元数据、OpenSpec 技能或纯规范门禁脚本 | 规范与文档检查 |
| 菜单栏 Swift 源码或测试 | 规范与文档 + Swift 构建与测试 |
| 内嵌 Web 资源或浏览器测试 | 规范与文档 + 完整 Go + Web 逻辑与浏览器测试 |
| 已由完整 Metro 配置摘要证明不进入产品包的 `mobileapp/src/**/*.test.ts(x)` | 规范与文档 + RN 类型/lint/全量 Jest；证明缺失则保留原生检查 |
| 经不可变 Git 差异证明仅含移动端发版元数据（`version.ts`、生成的 `releaseNotes.ts`、仅改 `MARKETING_VERSION` 的 `project.pbxproj`、`android.json`、`.srchash`、`.txt` 说明） | 规范与文档 + RN 类型/lint/全量 Jest；任何未通过证明或非版本号 Xcode 改动均回退全量原生与模拟器检查 |
| 与 Web 共享的移动端模型/展示源码（`WEB_SHARED_MOBILE_PATHS` 及非测试 `mobileapp/src/trace/*`） | 规范与文档 + RN 类型、lint、Jest + Web + iOS 无签名构建 + Android QA/原生 + 手机/平板模拟器 |
| 其他手机/iPad JS/TS 源码或测试 | 规范与文档 + RN 类型、lint、Jest + iOS 无签名构建 + Android QA/原生 + 手机/平板模拟器 |
| iOS Swift/Objective-C 源码 | 规范与文档 + RN + iOS 无签名构建 |
| 推送中继 TS 源码或测试 | 规范与文档 + 中继 + 完整 Go + RN + Android QA/原生 + 手机/平板模拟器 |
| 仅 Go 测试文件或与 Go 耦合的设计/安全检查脚本 | 规范与文档 + 完整 Go |
| 非 HTTP 层的 Go CLI/核心包、HQ playbook 与 `testdata/` | 规范与文档 + 完整 Go + `CGO_ENABLED=0` 跨平台构建 |
| Go 推送中继参考实现（`relay/`、`internal/relay/`） | 规范与文档 + 完整 Go + 跨平台构建 + 推送中继 Worker |
| Go 会话文档存储（`internal/artifact/`） | 规范与文档 + 完整 Go + 跨平台构建 + Swift 菜单栏 + Web |
| Go HTTP/SSE 服务端（`internal/server/*.go`） | 规范与文档 + 完整 Go + 跨平台构建 + Web + RN + Swift 菜单栏 |
| 共享 HTTP 契约（`api/contract.md`、`tests/contracts/`）、共享资源、依赖、构建/工作流配置、`scripts/ci.py`、隧道 Worker、未知路径 | 全部检查 |

明确的路径规则位于 `scripts/ci.py`。混合改动取并集；出现未知路径则全部检查。
重命名同时检查新旧路径，删除仍按原路径判断。版本信息缺失、差异读取失败或过大、
符号链接变化时也全部检查。不使用工作流级别的路径过滤。
在 GitHub 的 **ci → Run workflow** 手动启动时，全部检查都会运行。

每次都会检查所有工作流、范围判断/结果汇总/扫描失败的回归用例、严格规格、中英文配对、
源码设计规则、由真实代码生成的文档示例，以及使用模拟凭据的交付脚本。
`check-design.sh --source-only` 不编译 CLI、不解析传递依赖；对应约束由完整 Go 和平台
门禁验证。这些检查只能验证有机器依据的内容，不能替代文档语义审查。

## 私有信息拦截规则

要拦截的具体姓名、设备标识，不能写进公开的检查器源码。
`check_private_source.py` 从 Actions secret `GTMUX_PRIVATE_TERMS` 读取 JSON 列表，
本地也可用 `GTMUX_PRIVATE_TERMS_FILE` 指向已忽略或仓库外的私有文件。
它检查所有已跟踪文本，包括检查器和测试样例，只输出命中的路径与行号，
不打印规则值或命中内容。配置错误、文件读取失败都会使检查失败；
设计检查脚本调用完它后，会移除规则环境变量，再运行其他辅助程序。

仓库自身的 PR、main 推送和手动运行要求提供规则。Fork PR 不接收私有规则，
CI 会明确显示已跳过具体词条的检查；合入外部贡献前，维护者要在该版本上用私有规则检查。
这只是针对当前源码的定向拦截，不代替通用凭据扫描、图片检查或 Git 历史清理。
GitHub 的凭据扫描仍独立保留。

## 怎样看结果

`ci-required` 是固定汇总检查。范围判断、规范检查和所有被选中的任务都必须成功；
缺失、失败、取消或跳过必跑任务都会使汇总失败。明确不受影响的任务可以跳过。
覆盖率保留七天；浏览器和原生构建失败时保留排查材料。PR 更新后，旧检查会取消。
手动检查单独分组，不会取消测试包交付依赖的主分支检查。

选中 Android 时，手机与平板各自分两个分片并行运行（`Android phone emulator shard <number>` 与 `Android tablet emulator shard <number>`）。四项模拟器分片任务使用同一份经
核验的 QA APK。`Android phone emulator flows` 与 `Android tablet emulator flows` 分别对照原生构建回执，核实本设备的每项登记用例恰好通过一次。两项汇总都
按分片的实际执行轮次取回回执，仅重跑失败任务时可以复用本次运行里较早通过的分片。回执缺失或冲突、
用例不齐或分片未成功时，检查失败。

Android 系统镜像压缩包损坏时，CI 在启动模拟器前重试下载一次。其他安装错误直接报错。打开会话时只点一次，弹出长按菜单或未进入聊天都算失败。

### 在本机对照 Android 分片

托管分片排队时，本机可以先跑。**CI 仍以托管结果为准。** 本机只给新分配且完整通过的测试签名，再逐项对照托管结果。脚本不会向 GitHub 上传文件。

使用两个工作区。一个运行核验脚本，需要 Python 3.11 及以上版本、Node、OpenSSH 和已登录的只读 GitHub CLI。另一个检出本仓主线推送的准确提交，保持干净，按锁文件装好移动端依赖，准备 Android SDK、Appium 和 UiAutomator2。不要在开发机上运行未经审核的代码。

启动名称以 `gtmux-qa-` 开头的临时 Android 36 模拟器。手机选 `pixel_7`，平板选 `pixel_tablet`。导出 `ANDROID_AVD_HOME`、`ANDROID_SERIAL` 和 `ANDROID_HOME`。测试会清空 QA 包的数据。若连接探测失败，检查模拟器是否继承了 HTTP 代理。

在仓库外准备专用 Ed25519 密钥，核验端独立指定可信公钥。运行编号、轮次和提交取自同一次主线推送。任务台账和每次新建的输出目录分开保存。QA 包上传完成即可执行。

```bash
args=(--run "$RUN" --attempt "$ATTEMPT" --source "$SHA" --checkout "$CHECKOUT"
      --device tablet --shard 2 --output "$FRESH_DIR" --ledger "$PRIVATE_LEDGER")
python3 scripts/android_shadow.py run "${args[@]}" --signing-key "$SIGNING_KEY"
python3 scripts/android_shadow.py compare "${args[@]}" --public-key "$TRUSTED_PUBKEY"
```

用 `--cached-zip FILE` 复用本机压缩包也会核对 GitHub 摘要。托管分片未结束时，核验返回 2，稍后只需再跑 `compare`。一致时记录两端架构、用例名和起止时间，同一任务只接收一次。核验失败返回 1。任务 24 小时后失效，沿用前一轮的成功记录不算重新执行。日志、设备标识、截图和密钥留在本机。签名只能确认签署者，不能证明机器隔离，也不授予放行权限。

### Android CI 工件过期后恢复

手机和平板分片覆盖回执均保留 35 天，覆盖 GitHub 的 30 天重跑窗口。较大的 QA APK 和原始诊断仍
保留七天。保留期适用于此工作流版本生成的回执。

覆盖回执下载失败时，先在同一次运行里核对准确工件名和 `expires_at`。短暂下载错误且
工件仍可用时，重跑对应的手机或平板汇总（`Android phone emulator flows` 或 `Android tablet emulator flows`）。回执缺失或过期、原 QA APK 仍在时，选择重跑产出它的
`Android phone emulator shard <number>` 或 `Android tablet emulator shard <number>` 作业，GitHub 会一并重跑依赖检查。若同组另一个分片
也缺回执，同样重跑对应作业。需要重跑分片而原 QA APK 已缺失或过期时，重跑 `Android QA build and native policies` 及其依赖检查。若当前运行中无法可靠
定位生产作业，重跑整轮。找不到原运行或超过重跑窗口时，为目标提交启动新的 CI。
恢复后仍须核对实际测试源码和构建身份。

[GitHub 重跑规则](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)

维护者可以将 `ci-required` 配置为 GitHub 分支的必过检查。增加这个任务本身**不会**
开启分支保护；仓库权限规则仍单独管理。本次没有新增强制人工评审或部署审批。

## 评审语言

PR 的评审结论、行内评语和复审回复统一使用英文，不随用户对话语言变化。
引用界面文案、用户反馈或日志时可以保留原文，但问题说明使用英文。
文档改动仍须在同一个 PR 中同步中英文版本。这项规则由贡献者和评审者遵守，
CI 不自动判断评语语言。

## 本地验证及覆盖边界

systemd 验收任务会创建专用的临时 Linux 账号。停止其用户管理器后，清理流程
最多等待 15 秒，确认该 UID 的进程退出，再删除账号，避免异步退出与 `userdel`
发生竞态。测试失败或账号删除失败仍会使 CI 失败，不会终止其他用户的进程。

提交前运行 `make check`，它仍执行完整核心检查，并补跑受影响的平台测试。
Web 可运行 `node --test internal/server/web/*.test.cjs`，再进入 `tests/web` 执行
`npm ci && npx playwright install chromium && npm test`。已有兼容 Chromium 时可设置
`GTMUX_TEST_CHROMIUM`，无需重复下载。

浏览器使用仓库真实 HTML/JS/CSS/xterm 和模拟 HTTP 数据，不会向真实窗格发送信息；
另有隔离的真实 Go handler 与两个客户端假服务独立对照，见[契约与执行检查](test/CONTRACTS-EXECUTION.zh.md)。无签名原生构建使用 runner 对应的模拟器架构，包含
App、实时活动及通知扩展，但不验证
APNs、签名、安装或运行时无障碍。Safari、手机/iPad 真机布局、VoiceOver、终端跳转、
tmux-resurrect 仍需另记验收。移动端真实服务契约测试仍需显式配置
`GTMUX_E2E_URL/TOKEN`，跳过不能算通过。Linux Go 测试也不证明 macOS 专属运行行为。

## 测试分层与评审记录

[测试体系](test/TEST-PLAN.zh.md)列出分层、完整用例目录和 PR/main/发版/交付矩阵。[测试设计评审](test/DESIGN-WORKFLOW.zh.md)须早于测试改动；quality 检查源码摘要、评审封印、映射和 PR 提交顺序。原生 iOS CI 在编译 App 前运行生产 HTML/Markdown Foundation 断言，仍与真机 UI 验收分别记录。
