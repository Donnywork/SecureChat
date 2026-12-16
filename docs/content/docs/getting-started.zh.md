---
title: "收发第一条消息"
description: "用 Alice 和 Bob 在一台电脑上试一次完整对话。两个人在各自设备上操作时，收发步骤相同。"
weight: 20
---

## 打开两个独立窗口

[安装应用](install.md)后，按平台运行以下命令。在 Linux 上请使用两个终端。如果使用源码构建，可在两个终端分别运行 `make launch PROFILE=alice` 和 `make launch PROFILE=bob`。

```sh {tab="macOS" group="platform" value="macos"}
open -n -a '/Applications/Secure Chat.app' --args --profile alice
open -n -a '/Applications/Secure Chat.app' --args --profile bob
```

```sh {tab="Linux" value="linux"}
secure-chat --profile alice
secure-chat --profile bob
```

```powershell {tab="Windows" value="windows"}
$app = "$env:LOCALAPPDATA\Programs\Secure Chat\secure-chat.exe"
Start-Process -FilePath $app -ArgumentList '--profile','alice'
Start-Process -FilePath $app -ArgumentList '--profile','bob'
```

确认窗口标题分别显示 Alice 和 Bob 的配置名。在两个窗口分别填写显示名，设置各自的主密码（至少 10 个字符），点击 **Create encrypted vault**。请保存好两套密码。两人在不同设备上使用时，各自正常启动应用并创建自己的保险库即可。

如需打开已有保险库，在锁定或初始设置页面点击 **Open another vault…**，选择目标保险库目录中的 `bootstrap` 文件，在新窗口输入主密码。移动保险库时请将 `bootstrap`、`history` 和 `files/` 放在一起。

如果锁定窗口后断开了存储设备，请重新连接设备并恢复原路径。如果移动了保险库，请先退出原窗口以释放锁，再启动 Secure Chat，点击 **Open another vault…** 选择新位置的 `bootstrap` 文件。

新保险库默认跟随系统外观。在 **Settings → Appearance** 中可选择浅色（**Light**）、深色（**Dark**）或跟随系统（**Follow system**）。

## 交换并核验身份

1. 点击侧边栏底部自己的名字，打开 **My identity**。用 **Browse…** 选目录，点击 **Save identity file**，把公开的 `.pqidentity` 文件交给对方。
2. 将对方的文件拖入自己的窗口，点击 **Accept identity**。如果传输渠道只支持文本，发送方可用 **Copy as text**，接收方选择 **Import → Paste text → Import text**。
3. 打开 **Contacts**，点击对方的信任状态。通过电话等独立渠道，与对方 **My identity → Compare public key fingerprints** 中的**签名指纹和加密指纹**逐一核对。两项一致后点击 **Mark verified**。双方都要核对。

## 导出、接收和回复

1. Alice 在侧边栏选 Bob，输入消息。需要时用 **Attach files…** 加附件，再按 **Enter** 或点击 **Add to chat**。用 **Shift+Enter** 可以换行。再添加第二条消息。
2. 打开 **Export messages…**，应用会预选未导出的消息。保存所选内容，把文件交给 Bob。只选一条时生成 `.pqmsg`，多条合并成一个 `.pqbatch`。
3. Bob 把文件拖入自己的窗口。每条消息分别出现在与 Alice 的对话中，并显示 **Signature valid**。在附件上点击 **Save → Choose destination** 可以另存明文副本。
4. Bob 添加并导出回复，Alice 将回复文件拖进自己的窗口。重复导入同一文件，时间线中只保留一份。

拖入多个文件时，请等导入完成并核对附件，再点击 **Add to chat**。如果收到的附件丢失或损坏，可以重新导入原消息来修复它。保存附件或导出消息时，如果目标文件已存在，应用会请你确认是否替换。

| 导出按钮 | 操作结果 |
| --- | --- |
| **Select unexported** | 勾选尚未导出的发出消息。 |
| **Select all** | 勾选自己的发出消息，包括已经导出过的消息。 |
| **Clear selection** | 清空所有勾选，便于逐条选择。 |

每个导出文件最多包含 128 条消息。超出时，按钮会显示 **Select first 128** 或 **Select first 128 unexported**。取消保存会保留本次勾选。交换 `.pqbatch` 时双方都需要支持批量导入的版本。

> [!TIP]
> 要**阅读**收到的消息，请把文件拖进窗口。用 **Attach files…** 选择这个文件，会把它当作新消息的附件发送。

接下来可以[备份 Bob 的保险库，再试一次恢复](backup.md)。
