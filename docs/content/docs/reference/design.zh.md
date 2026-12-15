---
title: "设计决策"
description: "理解逐条消息签名、联系人密钥固定、保险库密钥管理和备份恢复的取舍。"
weight: 15
---

## 用文件传递消息

Bob 离线时，Alice 也可以把消息加入对话。此时她的保险库里已经有一份发给 Bob 的加密消息，其中包含 Alice 的签名。导出时，应用把选中的消息写入文件，再记录导出时间。**Exported** 表示 Alice 已保存副本。只有 Bob 导入文件后，他的对话中才会出现这条消息。[消息创建](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/messages.go#L143) · [导出逻辑](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/export.go#L13)

批量文件中的每条消息都保留自己的签名。导入程序先检查整个批次的文件边界，再逐条验证。某条消息无效时，可以报告它的位置并继续处理其他消息。重复导入或乱序导入也可以处理。保险库用发送方和消息 ID 定位记录，再比对签名内容的 SHA-256 指纹，区分重复与冲突。整个批次的分组和顺序没有单独的签名。[批量导入](https://github.com/Donnywork/SecureChat/blob/main/batch.go#L83) · [交换文件格式](formats.md)

## 联系人信任绑定两枚公钥

有效签名证明签名者掌握对应的私钥。为了确认密钥属于 Alice，Bob 先接受她的公开身份，再通过独立渠道与她核对签名指纹和加密指纹。联系人上的 **Verified** 记录 Bob 在自己保险库中的核验决定，消息上的 **Signature valid** 记录该消息的密码学验证结果。同一身份 ID 的任意一枚公钥发生变化时，应用保留原密钥，将联系人标记为 **Key changed**，并暂停向该联系人发送消息。[联系人信任策略](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go#L217) · [路由与密钥变更测试](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/routing_test.go)

## 用密码保护长期使用的保险库主密钥

每个保险库都会生成随机主密钥，再为 SQLCipher 数据库、身份私钥和附件分别派生密钥。修改密码时，应用只需替换封装主密钥的小文件 `bootstrap`，耗时与历史记录的大小无关。如果有人留存了旧版 `bootstrap`，仍可以用旧密码解开同一枚主密钥。[保险库密钥管理](https://github.com/Donnywork/SecureChat/blob/main/internal/vault/vault.go#L91)

应用先写入加密附件文件，再通过数据库事务提交文件引用。如果写入过程中应用退出，磁盘上可能留下无引用的文件。下次解锁时，应用会将文件目录与消息、草稿中的引用进行比对，清理这些文件。[文件清理](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go#L173)

## 备份保留身份，历史记录按需选择

每份备份都保存所有者的身份和私钥，恢复后的保险库仍能解密发给原身份的新消息。如果 Bob 备份对话时排除附件，快照也会移除含这些附件的已缓存发出消息包。恢复后仍可阅读正文。重新导入原来收到的消息可以修复缺失或损坏的附件，时间线上只保留一条记录。[备份内容选择](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/backup.go#L108) · [备份恢复测试](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/backup_test.go)

恢复时，应用先构建一个加密的临时保险库。验证完整个备份流后才显示摘要，用户确认后才将临时保险库移到尚未使用的目标位置。此时原配置与恢复出的配置拥有相同身份，此后各自保存新的聊天记录。[恢复流程](https://github.com/Donnywork/SecureChat/blob/main/desktop.go#L368) · [恢复操作指南](../backup.md)

## 导出操作归属于打开对话框的会话

Alice 打开系统保存对话框后，可能在选定路径前锁定保险库或切换联系人。Go 桌面服务会记住打开导出对话框时的保险库会话和当前联系人，并在对话框返回时再次核对。如果状态已变，便取消这次选择，避免把为一个联系人选的文件写到另一个联系人的对话中。[保存对话框](https://github.com/Donnywork/SecureChat/blob/main/files.go#L29) · [系统架构](architecture.md)
