# 发版准备与耗时分析

[English](release-process.md) · **中文**

先开 PR，核准最终候选及必过检查。合入后等待实际 main 提交的检查通过，再创建正式附注标签。
CLI、Mac 和需要更新的手机包使用同一份已审源码。签名、公证、安装入口可用和实际安装分别留证。

## 查看发版验收报告

在 **GitHub Releases → Assets** 中找到同一组 `acceptance-<标签>-<运行编号>-<尝试次数>.md`、`.html` 和 `.json`，核对成功发布的运行编号和尝试次数。下载 HTML 后在浏览器打开，按套件、结果或用例名筛选。Markdown 列出检查结果和证据链接，
JSON 可逐条筛选。重跑保留旧报告。例如，查看所有未通过、跳过或待办的用例：

```sh
jq '.ci.cases | to_entries[] | .key as $suite | .value[] | select(.result != "pass") | [$suite,.suite,.test,.result,.id]' acceptance-*.json
```

报告绑定产品提交对应的最新主线推送，列出全部 CI 任务、步骤、此前尝试，以及生成报告时
已经结束的发布任务。Go、Jest、Web 逻辑和浏览器测试、Android QA 单测、Swift 小组件和菜单栏
测试在主线逐条导出，其他检查保留到步骤级。跳过项不计入通过。复用 Go 测试时单列原始运行。
旧版恢复发布可能没有逐条结果。含敏感或动态内容的用例名可能只显示编号。
CI 日志与截图附件有保留期限。设备标识、安装链接、凭据和原始日志不得放入公开附件。

报告上传并核对 GitHub 返回的摘要后，签名下载渠道才能更新。此时 GitHub 上可能已有 CLI 和
Mac 安装包。证据缺失时，先核对同一提交的 CI，补跑对应任务后重试发布。下载渠道状态、
发布后冒烟测试和独立的手机安装仍需单独验收，不能从先生成的报告推断这些步骤已完成。

本地补发 Mac 包时，使用产品标签对应的干净工作树。先核对原发布任务中 CLI 成功、Mac 因执行器不足取消，
再核对已上传 ZIP 的摘要，附上 `acceptance-<标签>-local-<附件编号>` 报告后更新 cask。报告保留原失败记录。

如果 CLI 已经发布而 Mac 构建失败或取消，独立任务会尝试附上 `incomplete-*` 报告。
整个工作流被取消或没有可用执行器时，报告任务也可能无法启动。请以发布任务的实际状态为准。

部分重试可能给已通过的任务分配新编号。若任务在新编号创建前已经完成，报告用同一提交和运行中的执行器、起止时间和完整步骤匹配原任务。只有唯一匹配才读取原轮次的附件。截图包有多个可能来源时，保留附件列表，不在单项测试旁标注。

### 测试范围与覆盖率

HTML 目录与 JSON 的 `ci.review` 均读取产品提交。沿第一父提交与上一稳定版本对比，剔除已退役编号。本版新增的设计在下版原样保留时列为回归候选，内容变化则单列为变更。属性测试横跨多个层级，不能与设计总数相加。

登记项包含历史测试。只有套件和测试标识在两侧都唯一时才关联结果。动态用例、未导出套件和重名项可能无法匹配。展开设计可看计划文件和按编号直接匹配的结果。仅文件匹配不能判定通过。子项与跳过记录见运行明细，其他执行器见任务日志。

Go 语句覆盖率取对应测试尝试且摘要校验通过的文件，按去重后的覆盖块统计至少执行一次的语句数占比。计入命名函数外的闭包，数值可能与函数汇总略有差别。可按未覆盖语句数安排复核，暂不设发布阈值。缺失文件、其他语言和设备旅程均不推算代码覆盖率。

## 在第一轮发版 PR 前完成准备

公开任何任务提交前，先检查实际作者和提交者身份：

```sh
python3 mobileapp/scripts/release-preflight.py --identity-only
```

检查只接受项目公开身份 `gtmux@ccy.dev` 或 GitHub no-reply 身份，不打印配置中的地址。
若仓库继承了工作邮箱，可用 `GIT_AUTHOR_NAME`、`GIT_AUTHOR_EMAIL`、
`GIT_COMMITTER_NAME`、`GIT_COMMITTER_EMAIL` 为本次操作选择公开身份，不暗改共享或
全局 Git 配置。平台预检也包含这一项；它防止新增暴露，不会擦除已经公开的提交元数据。

1. 对照上一正式版本和用户要求核范围。iOS 使用 `mobileapp/scripts/delivery-scope.py`，
   Android 独立核对实际输入变化。只有 CLI/Mac 改动时不重建手机包。
2. 为选定的平台写双语说明。Apple 元数据与 `mobileapp/release-notes/android.json`
   是独立历史，不能自动互相复制。
3. 直接填写计划版本，不再为准备源码创建临时标签：

   ```sh
   bash mobileapp/scripts/set-version.sh --version X.Y.Z
   python3 mobileapp/scripts/release-preflight.py --version X.Y.Z --platform ios --platform android
   ```

   只选择实际交付的平台；CLI/Mac 专属版本使用 `--platform none`。预检读取版本、原生
   marketing version、双语说明、Apple 生成历史及源码指纹；不修改文件、不创建标签，
   也不替代设计检查、CI、签名和交付范围判断。
4. 填版本后再跑正常检查，将说明和生成文件一起提交，再开 PR。合入并等待 `main` 推送检查全绿后，
   创建正式附注标签前须重新核远端版本占用与活动流水线，并用
   `python3 scripts/macos_release_source.py --check-notes <说明文件>` 校验附注标签正文同时包含非空且连续的
   `user:` 与 `user-zh:` 更新内容段落（`release.yml` 首步门禁会直接拒绝缺少任一段落或未通过 `main` CI 的标签）。

## 构建一次，分别验证

Android CI 只构建、lint 和测试一次 QA APK。手机与平板各自分两片并行，四项
模拟器任务都使用同一个经核验的包。`Android phone emulator flows` 和 `Android tablet emulator flows`
分别确认本设备全部用例恰好通过一次，且对应同一份原生构建回执。一片失败后，其他分片
仍继续并留存证据。仅重跑失败任务时，按实际执行轮次取回手机和平板分片证据，并复用原成功构建的
APK。Android 交付门禁继续接受旧版完整的合并检查，或同时通过原生、手机和平板三项检查。

Mac 签名、公证和手机签名要求保持。Mac 构建与 CLI 检查、构建并行；独立上传任务等待
两边成功，核对构建任务传下来的 ZIP、源码、ref、run、原构建 attempt 和 SHA256 后，
才上传 App、更新 cask。官网发行镜像再等上传任务成功。仅重跑失败上传时，使用原成功
构建的产物 ID 和 attempt，不借用别次构建的 ZIP。

Mac 公证工具先确认 Apple 返回的 JSON 状态为 `Accepted`，再下载票据。已实测的
CloudKit 连接中断（`stapler` 返回 68 且包含 `NSURLErrorDomain Code=-1005`）只重试
同一个包的票据查询，最多三次，间隔两秒、五秒；不重试签名或公证提交，永久错误
立即停止。最后仍必须通过票据验证，避免为短暂下载故障重建整个 App，也不会放行
被拒绝或未附票据的包。

获准推送正式附注标签后，立即同时启动实际需要的 iOS 和 Android 交付。iOS 可先对
精确且 main 检查通过的源码构建，原有受保护环境审核保持；上传安装包前再次核正式
发行、远端附注标签、最新 main CI 及同源码最新 CLI 任务成功。若 CLI 尚未完成，
只读等待最多十五分钟；失败不上传，包和诊断继续加密保存。此改造本身不授权新标签、
发版、手机出包或 Store 提交。
所有 Apple 任务都使用标准 ARM64 镜像 `xcode-27`，包括重试、签名交付和商店素材生成。
每个任务会打印实际 Xcode 版本，只有 27.3（27C47）才能继续。无签名 iOS CI 还会核对
App 和两个扩展的 ARM64 模拟器二进制文件。

## 恢复未获分配的 CI 任务

默认分支的监听任务仅处理同仓主线和开放 PR 的 CI 失败。Apple 任务必须处于取消状态、
未分配执行器、没有执行步骤，且平台明确报告资源分配失败，汇总检查也必须失败。
重试前核对最新运行、尝试次数与当前提交，仅重跑失败项及其下游。包括人工重跑在内
达到三次后，应先检查任务注释。GitHub 可能抑制后续事件，未重试时必检仍保持失败。
账单问题、人工取消、测试失败、外部分支仓库、手动触发、发布和签名交付交由人工处理。
监听任务仅运行默认分支的可信脚本，不检出候选代码或下载候选产物。

Android 专属源码及自动化路径保留移动端与 Android 测试，Apple 目标元数据保留移动端
与 iOS 检查，混合变更取并集，未知输入跑全量。Gradle 按任务输入复用可缓存的产物，
Go 交叉编译使用独立缓存键，Chromium 下载按 Web 锁文件缓存且仍运行安装校验。
CI 的 CocoaPods 下载按主机架构隔离。签名输入和模拟器产物不得从 CI 复制到发布任务。

## 预期收益与剩余耗时

171 的 CLI 用时 6分07秒，之后 Mac 用时 7分54秒，镜像 39秒，合计 14分47秒。
并行后桌面路径预计减少约六分钟，再扣除产物传递和上传任务启动开销。iOS 在标签
推送后 6分32秒启动，用时 15分43秒；提前构建可以覆盖其中大部分初始等待。两项
收益互相重叠，不能相加宣称整体快十二分钟。这是调度估算，不是新签名发行的实测。

171 的 iOS 归档、导出仍用 10分28秒，Android 正式构建用 7分33秒，手机和平板的
完整自动化、runner 容量和环境审核也仍有实际成本。候选和实际 main 的检查保持；
不能把 QA APK 当正式包，也不能跨源码、版本或描述文件复用签名归档。编译缓存要
先明确输入及信任边界，单次缓存命中较快不足以证明等价。

在不削弱任何验证与信任边界的前提下，发版流水线采用三项有明确边界的提速机制：
- **纯发版元数据 CI 范围判定（`scripts/ci.py`）**：除上述发版期间的主线推送外，当不可变 Git 差异与内容校验确认 PR 或 `main` 推送仅包含移动端版本戳与双语发版说明（`version.ts`、生成的 `releaseNotes.ts`、仅改 `MARKETING_VERSION` 的 `project.pbxproj`、`android.json`、`.srchash` 及 `.txt` 说明）时，CI 运行 `scope`、`quality` 与 `mobile`（`tsc`、`eslint` 与全量 Jest），跳过重复的 Android 模拟器与无签名 iOS 编译；任何非元数据文件或非版本号 Xcode 改动均 fail-closed 回退全量检查。
- **已验证 Go 快速发版门禁（`scripts/macos_release_source.py`、`release.yml`）**：正式 `vX.Y.Z` 标签推送时，若某个已通过 `main` push CI `test` 任务的祖先提交到当前标签之间经 `scripts/ci.py` 证明无任何 Go、CLI 或共享契约变更，`goreleaser` 仍完整执行安全、格式、`vet`、`lint`、脚本与设计门禁（`check_go_security.py`、`fmt`、`vet`、`lint`、`publisher-test`、`ci-test`、`test-design`、`design-check`），仅跳过重复的 `go test -race ./...`；任何未测 Go/契约改动、快照触发或校验异常均 fail-closed 执行完整 `make check`。
- **iOS 只读锁文件依赖缓存与多核 Xcode 编译（`ios-test-delivery.yml`、`ci.yml`）**：仅按精确锁文件哈希缓存只读下载目录（npm、Bundler 与 `~/Library/Caches/CocoaPods`，绝不缓存 `DerivedData`、`Pods/` 或签名材料），并将 `xcodebuild -jobs` 按 ARM64 核心数动态设置且上限封顶为 4。

主线从更新版本号起到打正式标签前，每次推送都跑全部测试。最近的稳定标签包含同一版本号后，恢复按改动范围检查。

## 同步官网文档

README、参考文档和指南从 gtmux 源仓维护，官网独有的产品文案在网站仓库审校。
预览时使用准确的候选提交。正式签名发行可用后，从最终标签同步官网正文。
核对来源清单、站内链接及两个域名的实际页面，并沿用各自访问规则。

## 统一取回加密结果

先在任务目录创建空的私有目录（`umask 077; mkdir ...`）。当工作流和交付源码为同一
精确提交，且任务成功时执行：

```sh
python3 mobileapp/scripts/fetch-delivery.py --platform ios \
  --run RUN_ID --attempt ATTEMPT --artifact ARTIFACT_ID \
  --source FULL_COMMIT --output PRIVATE_RESULT_DIR
```

Android 使用 `--platform android`。认证来自既有 `GH_TOKEN` 或 `gh auth token`，
不要将凭据写进参数。命令核最新精确 main CI、工作流/run/attempt、完整成功任务、
产物身份和有效期、官方长度/SHA256，以及 ZIP 中唯一的普通 age 加密文件；只输出
加密数据与 `VERIFIED.json`，不解密、不签名、不上传、不安装、不发链接、不重试写操作。
有意构建不同于工作流 checkout 的历史提交时，需要单独核来源；工具不会猜这种关联。

仅对暂时性的 GET 错误及 HTTP 429/502/503/504 最多重试三次。正常 TLS 证书和主机名
检查始终开启。若当前证据表明地址族有问题，可用 `--ipv4` 仅修改该进程的解析。
GitHub 凭据不会转发到产物存储地址，不改系统代理、DNS、TLS 或认证配置。

同一目录再次执行会重新核元数据和缓存字节，避免重复下载大文件。残缺或损坏的缓存
会失败并保留，检查后另选私有目录；不要把解密结果混入下载目录。解密、包签名、权限、
源码、原生符号和私有发布回执按原平台文档分别验证后，执行 `python3 mobileapp/scripts/deliver-mobile-package.py` 优先安装到已连接的配对真机，未连接设备时自动上传／复用并返回 `builds.ccy.dev/install/...` 远程安装链接（`--audience user` 直接回复用户，`--audience receipt` 脱敏记录回执）。

### 移动端上传中断后如何重试

保留签名包、验证记录和原私有工作目录，重新执行同一交付命令。继续发布时，上传器复用已有的 `receipt.json`。若发布记录中已有构建 ID 且链接过期，只需重新签发链接。新记录校验失败时保留原记录。

Android 请传入配套的 `VERIFICATION.json`。交付工具在访问设备之前检查 `apk.sha256` 和 `apk.bytes`。校验不通过时，核对签名包和对应源码回执，勿手改摘要或更换签名身份。

## 先分清耗时，再调整流程

分别记录准备返工、PR/main 最长检查路径、runner 排队、受保护环境审核、构建/导出/
公证、下载重试、安装、证据和回收。runner ID 为零、没有任何步骤的任务没有在编译。
API 中的 job started_at 也可能包含审核等待，必须对照审核和真正取得 runner 的时间。

169 这版的实测基线：

| 阶段 | 耗时 | 原因 |
| --- | --- | --- |
| 最终 main CI | 约 31 分钟 | Android 构建 8分19秒，手机 9分58秒、平板 10分51秒串行 |
| 补版本说明后的 CI | 候选约 27 分钟、main 约 31 分钟 | 首次遗漏 Android 独立说明，新的提前预检可拦住这类遗漏 |
| CLI 正式发行 | 6分19秒 | 包含完整发版检查，继续保留 |
| 取得 runner 后的 Mac 签名任务 | 6分17秒 | 此前一次没有取得 runner，等了 15分02秒 |
| 取得 runner 后的 iOS 任务 | 15分56秒 | 此前一次没有取得 runner，审核与排队另计 |
| Android 生产构建 | 9分12秒 | 独立交付任务，不是模拟器测试时间 |

模拟器并行后可去掉一次串行等待，这个样本约十分钟；实际收益还要扣除产物转移、
依赖安装和排队开销。以新候选和实际 main 的实测为准，不承诺解决云端容量或间歇 TLS。

任务未取得 runner 时，先看原始提示，确认上一轮结束后只重跑失败项。参考 GitHub
[失败任务重跑文档](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)。
保留成功产物；重跑沿用原 ref 和 SHA。以后若迁移 runner，应对照官方
[runner 清单](https://github.com/actions/runner-images)，另做原生构建和签名链路验证。

下载运输副本和编译中间产物留在任务存储，只归档独有恢复材料和简明证据。写入正式发行档案前，先做[项目归属和保留预检](design/hq-storage-recovery.zh.md#交付材料)。流程改动不会授权删除旧的受保护档案。

浏览器改动先运行 `node --test internal/server/web/*.test.cjs`，再运行 `npm test --prefix tests/web`。VM 逻辑测试环境必须加载与真实页面相同的共享生成模型；浏览器渲染通过不代表测试环境的依赖完整。`make check` 是核心门禁，不包含这两层独立浏览器检查。

首次打开 PR 前，同时核对当前用户指南与设计文档中的相关操作。只更新设计依据会让官网继续显示旧说明，也容易在实现已经就绪后追加提交、重跑整轮 CI。

## Mac runner 的可用性

Mac 原生 CI 和正式发布使用同一套工具链。CI 为 arm64 和 x86_64 编译 App、
Widget 宿主和扩展，运行原生测试、设计和资源检查。正式发布仍须签名和公证。
主机选择不能保证排队时长；正式发版时分别记录等待、构建及失败试验所耗时间。

## Mac 单项失败后的补发

当前稳定版的 CLI 文件完整、但 Mac 构建失败时，仓库所有者可在已经通过最新主分支
检查的 `main` 上手动运行 `release`，填写 `recovery_tag=vX.Y.Z`。产品标签、CLI 文件和
发行受众保持原样，不为补发重建全部平台。

补发分别核验产品附注标签、产品源码和流程定义各自最新的主分支检查、最近一次同标签
失败发行及其 CLI 成功记录、已发布 CLI 文件摘要。其他仓库、操作者、分支、被新版取代
或已经发布 Mac 包的版本都会被拒绝。补发在独立干净目录构建原产品源码，使用
`xcode-27` / Xcode 27.3 (27C47)，普通发行也使用同一已通过双架构编译检查的主机。
[上游已复现 Intel 主机的票据连接问题](https://github.com/actions/runner-images/issues/14924)，
因此更换主机，仍以本次实际签名、公证和装订成功为交付依据。

签名、Apple 接受、公证票据装订、独立装订校验、源码／流程定义／运行编号／原构建
次序／文件摘要校验、cask 和双站签名镜像仍须成功。若补发再失败，只将已提交的 Mac ZIP
保存在需认证访问、保留两天的诊断产物中，不作为可发布包。发布中断后可复用摘要完全
相同的已有上传，不覆盖不同内容。签名发行索引记录原产品源码，构建回执另记流程定义。

原失败记录继续保留，补发运行与原 CLI 运行分开报告。补发成功不能代替本机实际安装
验证。流程修复可以正常回退，无需重写产品标签。详见 [签名与公证](release-signing.md)。

## 在开发机上跟踪发布

用 `make release-push TAG=vX.Y.Z` 推送已审查的附注标签并在前台跟踪任务。
直接用 Git 推送只会触发托管流程。在干净的标签检出目录运行
`make release-watch TAG=vX.Y.Z` 可恢复跟踪。每 30 秒检查一次，最多 180 次。
排队五分钟后预检本机，不主动取消任务。只有 GitHub 明确因容量不足取消任务、
未分配执行器、未执行任何步骤、CLI 成功且没有其他发布在进行，才会在本机构建。
编译、测试、签名或公证失败需要单独处理。

换机时运行 `make release-check`。至少保留 10 GiB 磁盘空间和 8 GiB 内存，
安装 Xcode 和 Go，按[签名指南](release-signing.md)配置公开提交身份、GitHub
和 tap 写权限、服务参数、Developer ID 及 Apple 公证。镜像使用
GTMUX_RELEASE_HOSTING_DIR（默认 ~/.config/gtmux/release-hosting）下的
signing-private.pem 和 publication-token，或私下配置 GTMUX_RELEASE_SIGNING_KEY_FILE
及 GTMUX_RELEASE_PUBLISH_TOKEN。条件不足时保留托管流程。密钥不得进入仓库或报告。

如果 ZIP 和本机验收附件已发布，在可信签名 Mac 上检出检查通过的最新主线，
保持工作区干净，运行
`python3 scripts/mac_fallback.py mirror vX.Y.Z --archive /path/to/original.zip`。
保留原包用于比对。两个下载域名全部文件回读一致后才更新稳定版。
发布页在原验收报告旁增加 delivery-*.html、.md 和 .json，记录发布时本机程序比对结果。
托管任务无法观察本机安装，移动端私有交付单独记录。

未指定 gtmux 公证参数时，本机发布可复用已导出的 ASC_KEY_PATH、ASC_KEY_ID 和
ASC_ISSUER_ID，三项需同时提供。

### 必验项

展开验收报告中的「必验项」。分母按源码登记项计算，含草稿保护、工作状态和 HQ 投递的四项固定回归。已接入的套件与上一稳定标签比较，版本号更新后，打正式标签前每次主线推送都选中所有测试任务。新标签发布前和本机 Mac 打包前都会核验。缺少基线、核心用例消失、匹配不唯一、实例跳过或缺少通过记录都会阻止交付。旧版恢复沿用原有证据规则。

可按登记编号和任务链接排查。一个登记项可对应多条记录。浏览器固定宽度循环须集齐声明的每个宽度。Jest 按运行器报告的源码行归组，无法证明运行器从未枚举的参数。源码定位标记可能指向辅助函数，新增自动化检查应在映射中填写可执行的完整标题或方法名。基准测试、测试入口和夹具单列。没有导出器的人工和设备专项仍需单独核对。历史回放按当前标准展示缺口，保留当时的执行结果。

**设备结果。** 展开「Android 模拟器实测」可逐组查看手机和平板的结果。报告核对成功任务、附件摘要、源码版本、执行轮次和 APK，并检查各组场景是否完整且无重复。手机结果不能替代平板或 iOS 的验收。无法唯一定位动态 Go 子测试时，父测试记录仅供排查。「源码中未找到声明」表示需要复核测试索引。

### 设备回归与缺口

需要原生 iOS 检查的 PR 会编译未签名的应用和扩展，并执行连接、配对、草稿保护、忙碌发送、照片标注 5 项 iPhone 检查。结果见 `ios-smoke-<attempt>`。主线发版仍需完整的 `acceptance-mobile-e2e-<attempt>`。在 Actions 手动运行 **iPhone Duo (optional)** 可单测 17 项手机场景，结果单列在 `ios-duo-<attempt>`。安装依赖前先检查目标机型。iPad 截图超时只重试截图一次，不重放操作和断言。

本地先运行 `python3 scripts/device_journeys.py ios --profile full --preflight`。安装好依赖、为模拟器预留至少 8 GiB 后，运行 `RUNNER_TEMP="$(mktemp -d)" IOS_PROFILE=full bash scripts/run-device-journeys.sh`。首次编译还需额外空间。个人路径和日志仅留在本机。

想先确认模拟器能否打开应用，可在执行测试的账号下运行 `python3 scripts/device_journeys.py ios --profile duo --probe`。脚本会新建临时设备，打开系统设置，检查完就删除设备。即使能启动，也会保留迁移异常提示。探测不算测试通过，Duo 仍是可选项。 探测和正式测试只清理本次创建的模拟器。关机和删除各限时 60 秒，删除失败不会报通过。

发版前，iPhone 验证错误地址、连接、会话详情、用量、中英文与明暗主题、草稿保护、忙碌提示、通知与切换服务器。iPad 验证分栏、HQ、任务和会话跳转。两个模拟器串行执行。iPhone 还检查编号回答、空列表、长任务、访客权限和空知识库。含照片标注在内的 18 个必验场景都要通过，截图须匹配同一提交、任务轮次和文件摘要。需真实服务器的附加场景单列。未配置夜间全量回归。

在 HTML 报告中展开「历史登记」，可按状态筛选或按编号搜索。一条声明可对应多个参数组合，重复项指向原记录。已下线的标题、准备步骤和未执行的场景不计入通过。原生任务也会运行 Darwin 启动测试、两个文档检查程序和两套 App Store 元数据测试。

声明变更时，按源码和实际输出复核 `scripts/registration.json` 中的规则。定位值取声明行去掉首尾空白后 SHA-256 的前 20 位十六进制字符。执行编号由完整套件名和用例名生成，Jest 核对声明位置和实例数量。不要修改冻结的历史清单，也不要把缺少实例的组算作通过。

HTML 内嵌合成场景截图。与上一稳定版的验收资产比较时，报告显示 Go 包语句覆盖率的百分点变化、重试后通过的任务数，以及同型号同系统的截图变化。截图按 16 × 16 RGB 采样计算平均通道差异，需人工复核。没有可核验的基线就留空。

以 1.0.271 的 636 项历史缺口为上限，按编号、路径和名称绑定。辅助项和已退役声明不计为通过。新增未关联项、未通过的必验项、缺失的手机或平板证据都会阻止发版。

本机补测需独立临时目录、匹配的模拟器包和已安装的 Appium 驱动。macOS 检查只操作指定路径下正在运行的菜单栏应用，需已有辅助功能权限。结果标记为本机补测，不能代替托管门禁。不要上传本地日志或真实界面。

```bash
out=$(mktemp -d)
python3 scripts/device_journeys.py ios --app "$SIM_APP" --output "$out/ios"
ANDROID_SERIAL=emulator-5554 python3 scripts/device_journeys.py android --app "$QA_APK" --output "$out/android"
python3 scripts/device_journeys.py macos --app "$HOME/Applications/Gtmux.app" --output "$out/mac"
```

报告按首个任务开始到最后一个任务结束计算耗时，包含重试间隔，并列出用时最长的任务。并行时间只算一次。设备测试直接校验项目内已安装的驱动与锁文件，报告最多同时下载四份用例归档，逐份核验运行批次。
