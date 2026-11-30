---
title: 从任意电脑接回会话
description: 通过局域网或隧道连接 Mac 上的 tmux 会话，断开客户端后会话继续运行。
order: 3
category: remote
---

[English](attach-from-anywhere.md) · **中文**

`gtmux attach` 将另一台电脑的终端连接到 Mac 上已有的 tmux 会话。连接后可以操作其中的程序，断开客户端不会结束远端会话。

<a id="在-mac-上开个口子"></a>

## 在 Mac 上开启连接

```sh
gtmux serve                # 另一台电脑和 Mac 在同一个局域网
gtmux tunnel               # 公网 HTTPS 地址，给其他允许访问它的网络用
```

同一个网络里 `serve` 就够。跨网络用 `tunnel`，它经出站隧道给 Mac 一个 `https://…` 地址，不用开路由端口，也不用 VPN；不过你所在的网络仍得允许访问这个地址。隧道有哪几种，见[远程访问参考](../phone.zh.md#连接方式)。

## 在另一台电脑上装 gtmux

另一台电脑也用[官方安装器](../install.zh.md)，只需 CLI 时设置 `GTMUX_NO_APP=1`。安装器会按系统选择 macOS 或 Linux 发行包。

要在交互式终端里用：Ghostty、iTerm2、Terminal，或者你 Linux 桌面上的终端都行。

## 给那个终端配一次对

在 Mac 上运行 `gtmux pair`，把其中的 `gtmux attach '…/#c=<code>'` 命令复制到另一台电脑的终端执行。配对码只能用一次，5 分钟过期，所以每次配对都要新的。

终端会保存凭据，下次连接用：

```sh
gtmux attach <host> %7
```

`%7` 是 pane ID。不写的话，gtmux 从雷达上的 pane 里挑（tmux 里的 agent，加上你主动 watch 的普通 pane）：只有一个就直接接；不止一个就给你一个带编号的列表，一个 pane 一行，所以同一会话里的两个 agent 是两行。不在交互式终端里时，它只打印列表然后退出。不想配对、想自己提供凭据，就明确写出来，并替换掉所有占位符：

```sh
gtmux attach <host> --token <token> %7
```

## 连上之后

连接后，使用的是 Mac 上的 tmux 会话及其配置，可以操作全屏程序。客户端连接到所选 pane 所在的整个会话，因此需要 owner 权限，仅你自己和已配对的设备可用。

分享链接是给浏览器和手机用的，不能用于 `gtmux attach`：分享链接，或用 `--code` 给的分享码，gtmux 在兑换之前就会拒绝；Mac 上的 `gtmux serve` 也不给访客终端权限。分享链接给的是 pane，不是会话；只想把一个 pane 给别人，见[把一个 pane 开给协作者](phone-and-web.zh.md#把一个-pane-开给协作者)。

两个值得知道的选项：`--read-only` 只看不输入；`--predict`（实验性）在慢网络上让你打的字立刻显示出来。

<a id="干完就走"></a>

## 断开连接

按 tmux 的 `前缀键 d`（默认是 `Ctrl-b d`）或 `Ctrl-]` 断开。会话在 Mac 上继续运行。**别在 pane 里敲 `exit`**，那会关掉里面的 shell。

---

相关指南：[用手机和网页远程管理](phone-and-web.zh.md) · 全部参数：[`gtmux attach`](../cli.zh.md#gtmux-attach在另一台机器的终端里进远端会话)
