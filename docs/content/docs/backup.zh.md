---
title: "备份、恢复与忘记密码"
description: "选择备份内容和保存位置，在新配置中还原身份，或创建一个全新的身份。"
weight: 30
---

## 保存备份

点击侧边栏底部自己的名字，打开 **Backup**。勾选要保留的对话、联系人、附件、草稿和设置。在 **Save location** 中点击 **Choose location…**，将文件保存到保险库目录以外的位置。点击 **Review selection** 核对数量，输入当前主密码，最后点击 **Save encrypted backup**。面板会显示完整保存路径。

如果文件已经存在，应用会显示完整路径、大小和修改时间。确认要覆盖的文件后再点击 **Replace**。要保留旧备份，请点击 **Cancel** 并选择新文件名。

如果核对后保险库内容有变化，请再次点击 **Review selection**。应用会保留已选的保存位置。如果保存前目标位置出现了同名文件或原文件已被修改，请点击 **Change location…**，改用新文件名或重新确认要替换的文件。

`.pqbackup` 包含自己的身份私钥。请把备份存放在设备丢失后仍能取回的地方。选中的对话会带上所需的联系人密钥。恢复时，被排除的附件会显示 **Omitted from backup**。

## 在新配置中恢复

1. 按[双窗口示例](getting-started.md)启动一个从未使用过的配置名，例如 `bob-restore`。
2. 在 **Create your vault** 页面选择 **Restore a backup**，输入**导出这份备份时使用的密码**，点击 **Select backup and review**。选中 `.pqbackup`，核对摘要。
3. 点击 **Restore into a new vault**，用备份密码解锁，核对指纹、历史记录和附件。恢复后的副本拥有相同身份，各副本的后续操作互相独立，请选用其中一个继续聊天。

如果恢复意外中断，下次打开此配置时，应用会清理带有应用标记的临时恢复目录。旧版应用留下的 `.restore-` 目录可能包含能用原备份密码解锁的保险库。看到提醒时，请先退出应用并核对配置目录，在确认已经有可用的副本前保留旧目录。

## 忘记密码或想重新开始

> [!IMPORTANT]
> 主密码无法找回。如果记得某份备份的密码，仍可用它恢复原身份。修改当前保险库的密码后，旧备份仍使用导出时的密码。

想创建新身份，最简单的是用一个未使用过的配置名启动应用。如需沿用原配置名，先**完全退出该配置的窗口**，把它的整个 `vault` 目录改为未使用的名字（例如 `vault-old`），再用原配置名启动并创建保险库。保留旧目录，以便想起密码后取回数据。联系人需要重新接受并核验新身份。

| 系统 | 应用数据目录 |
| --- | --- |
| macOS | `~/Library/Application Support/SecureChat/` |
| Linux | `$XDG_CONFIG_HOME/SecureChat/`，默认是 `~/.config/SecureChat/` |
| Windows | `%APPDATA%\SecureChat\` |

默认保险库位于上述目录的 `vault/`。使用 `--profile bob` 时，路径为 `profiles/profile-bob/vault/`。里面的 `bootstrap` 保存受密码保护的保险库密钥。移动时请保留整个目录，让密钥、加密数据库和附件待在一起。
