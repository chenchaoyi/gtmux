# UI 工艺规范 — gtmux 视觉与交互基线

> **Web**、**移动端（iPhone / iPad）** 与 **macOS** 端共享的视觉工艺权威规范。
> 与 `docs/design/DESIGN.zh.md`（架构与状态色板）互补，沉淀所有 UI 改动在交付前必须遵循的基础设计红线；可机器化校验的条目同步接入 `scripts/check-design.sh` 自动门禁。

## 1. 4px 间距网格与对称垂直留白

- 统一使用 **4px 间距体系**（`4 / 8 / 10 / 12 / 16 / 20 / 24px`）。
- 凡是被分隔线（`border-top` / `border-bottom`）包夹的横向条——弹窗标题栏、Tab 栏（`.hq-hub-tabs`）、工具栏、列表分组头（`.pb-session`）——**上下 padding 必须对称**（如 `padding: 10px 20px`），严禁出现 `padding: 0 20px 10px` 贴上缘或 `11px / 5px` 视觉偏移。
- 可点击列表行与分组头默认保持 **`min-height: 44px`**，保证桌面与触屏的舒适节奏。

## 2. 统一矢量图标（禁用微缩 Unicode 控件字符）

- 折叠/展开箭头、关闭、返回、下拉等交互控件**一律使用统一线宽的 SVG 矢量图标**（Web 用 `uiIcon(...)`、macOS 用 SF Symbols、移动端用共享矢量图标），尺寸 **`>= 14px`**（主工具栏与雷达图标仍遵守 `DESIGN.zh.md` 的 `>= 16px` 下限）。
- **严禁**使用裸 Unicode 三角字符（`▸`、`▾`、`▴`、`◂`）充当交互式折叠控件——它们在 macOS/iOS 字体下实际字高往往只有 4px 左右，极易沦为肉眼难辨的小点。
- 折叠箭头通过 `transform: rotate(90deg)` 平滑旋转表达展开/收起（并尊重 `prefers-reduced-motion`）。

## 3. CSS 单点归属（杜绝后文静默覆写）

- 同一组件的样式规则（如 `.pb-session`、`.hq-hub-tabs`、`.cx-slash-popover`）**必须集中在 `internal/server/web/style.css` 的同一区块内定义**。
- **严禁**在文件上千行之后追加更高优先级的重置选择器（如 `button.pb-session { border: 0; background: transparent; }`），静默抹掉前置规则的 `border-bottom`、`background` 或 `padding`。
- 为无障碍把 `<div>` 改为 `<button>` 时，直接更新该组件原有的主样式块。

## 4. 吸顶不透字与清晰层级

- 所有 `position: sticky` 吸顶头（`.pb-session`、`.trace-detail-modes`、`.kb-ws-reader-bar`）**必须具备不透明 `background`（`var(--bg)` 或 `var(--surface)`）和明确底边（`border-bottom: 1px solid var(--divider)`）**，滚过下方内容时绝不透字。

## 5. 宽屏阅读宽度与零裁切容器

- 独立列表/浏览页（如 `All panes`、知识库阅读页）在宽屏桌面端**必须设置居中最大阅读宽度**（如 `max-width: 960px; margin: 0 auto`），避免左侧标题与右侧状态徽章被扯开上千像素。
- 浮窗或弹窗内的指标网格与工具栏（如 HQ Hub Machine KPI 卡片、分组操作头）**必须使用 `minmax(min(Xpx, 100%), 1fr)`、`min-width: 0` 与 `flex-wrap: wrap`**，缩放或窄窗下绝不出现右边缘裁切。
- 以阅读栏为基准居中显示智能体回复。左侧留白计入头像点击区，右侧留白计入对话概览栏。用相同宽度检查展开和收起的回复、工具详情及操作栏是否对齐。

## 6. 清晰的交互可点击态

- 所有可点行、Tab、过滤胶囊、按钮**必须具备明确的 `:hover`、`:focus-visible` 与选中态**。
- 可交互控件在静默态下必须一眼可辨，不做“长得像静态灰字的按钮”（例如输入 `/` 时直接展开可过滤/可键盘选择的就地补全浮层，而非孤零零一个灰框提示）。

## 7. 清晰字阶与紧凑等宽标识符胶囊

- 主标题（`13.5–16px`、`var(--fg)`、`600–700`）与次级说明（`12px`、`var(--fg2)`）、辅助元信息（`11–11.5px`、`var(--fg3)`）须拉开明确层次。
- 等宽系统标识（`@1`、`%15`）使用低饱和度紧凑胶囊（`font-size: 11px`、柔和表面底色 + 细边框、`padding: 1px 6px`），**不得**在紧凑副标题行内继承 `min-height: var(--control-size)` 导致行高畸变。

## 8. 交付前多视口真渲染自检

每次涉及 UI 改动，交付前必须执行闭环核验：
1. 运行 `./scripts/check-design.sh`（自动执行 UI Craft 门禁与架构守卫）。
2. 在 **桌面宽屏（`1440px`）、中屏/浮窗（`800–960px`）、手机（`390px`）** 与 **深浅双主题** 下逐项核验：每条分隔线上下留白是否对称、折叠箭头/图标是否清晰、吸顶滚动是否透字、卡片/按钮是否裁切、悬停与焦点态是否明确。
3. 评审中发现的任何共性视觉缺陷，**必须反向沉淀回本规范，并尽可能补成 `scripts/check-design.sh` 的机器门禁**，持续演进。
