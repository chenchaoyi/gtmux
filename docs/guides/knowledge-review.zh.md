---
title: 查找和修改知识库里的规则
description: 查找适用的规则，在 Obsidian 改一份副本，再交给 HQ 审阅。
order: 6
category: hq
---

[English](knowledge-review.md) · **中文**

发版前想确认之前定下的访问范围，可以直接问 HQ：

> 帮我查一下这个项目发版时要遵守哪些访问限制。把出处和需要我确认的地方列出来。

## 自己查规则

把 `/path/to/project` 换成项目目录，再运行：

```sh
gtmux knowledge consult --query '发布新版本，沿用访问限制' --action release --repo /path/to/project --budget 1200
```

先读命中的规则和例外情况。如果 `missing_required` 里列出了缺失的规则，请先和 HQ 确认。

## 用 Obsidian 修改副本

1. 在项目目录里运行 `gtmux knowledge review export ./kb-vault`，首次导出请选择新的空目录。
2. 在 Obsidian 里选择「打开文件夹为仓库」，打开 `kb-vault`。修改标题或正文，保留自动生成的属性。
3. 保存后，回到刚才的项目目录运行下面两条命令。

```sh
gtmux knowledge review diff ./kb-vault > ./proposal.json
gtmux knowledge review check ./proposal.json
```

打开 `proposal.json` 核对改动，再请 HQ 应用你认可的修改。检查通过后，原知识库仍保持原样。删除副本里的笔记也不会删除原规则。

## 遇到冲突或中断

如果编辑期间有人改过同一条规则，保留自己的草稿，另选空目录导出最新版，对照两份内容重新提出修改。想撤销一次修改时，可以在最新版上把正文改回去，再交给 HQ 审阅。

如果 HQ 的长时间审阅中断，请它用原任务编号查看进度并继续。需要追加时间或模型额度时，先确认新的上限。
