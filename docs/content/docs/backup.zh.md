---
title: "备份、恢复与忘记密码"
description: "选择备份内容和保存位置，在新配置中还原身份，或创建一个全新的身份。"
weight: 30
---

## 保存备份

点击侧边栏底部自己的名字，打开 **Backup**。勾选要保留的对话、联系人、附件、草稿和设置。在 **Save location** 中点击 **Choose location…**，将文件保存到保险库目录以外的位置。点击 **Review selection** 核对数量，输入当前主密码，最后点击 **Save encrypted backup**。面板会显示完整保存路径。

`.pqbackup` 包含自己的身份私钥。每次导出都会生成随机密钥，用 AES-256-GCM 和 HKDF-SHA-256 对备份内容进行流式加密。应用使用 Argon2id 从导出时的主密码派生密钥，再用它加密备份密钥（64 MiB 内存、三轮、并行度四）。请把备份存放在设备丢失后仍能取回的地方。选中的对话会带上所需的联系人密钥。恢复时，被排除的附件会显示 **Omitted from backup**。

## 在新配置中恢复

1. 在 **Backup** 面板或锁定页面选择 **Restore a backup**。输入未使用的配置名（如 `bob-restore`），点击 **Continue to restore** 打开新窗口。首次启动时，可在 **Create your vault** 页面选择 **Restore a backup**，直接恢复到当前空配置。
2. 输入**导出这份备份时使用的密码**，点击 **Select backup and review**。选中 `.pqbackup`，核对摘要。
3. 点击 **Restore into a new vault**，用备份密码解锁，核对指纹、历史记录和附件。恢复后的副本拥有相同身份，各副本的后续操作互相独立，请选用其中一个继续聊天。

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
