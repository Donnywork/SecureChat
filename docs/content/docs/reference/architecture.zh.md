---
title: "系统架构"
description: "从桌面窗口追踪一条消息，找到负责收发、验证和存储的代码。"
weight: 10
---

双方各自解锁自己的配置，通过选定的渠道交换身份文件或消息文件。公开身份和单条加密消息也支持以文本形式导入。Alice 和 Bob 可以在同一台电脑上使用同一份应用和两个独立配置，体验完整的收发流程。

## 一个配置里有哪些组件

```mermaid
flowchart TD
    accTitle: Secure Chat 单个配置的组件
    accDescr: React 窗口通过 Wails 调用 Go 桌面服务。聊天会话调用 OpenSSL 保护消息，并通过保险库保存记录和文件。
    UI["React 窗口"] -->|Wails 调用| Desktop["Go 桌面服务"]
    Desktop --> Chat["聊天会话"]
    Chat --> Crypto["通过 cgo 调用 OpenSSL"]
    Chat --> Vault["本地保险库"]
    Vault --> DB[("SQLCipher 历史库")]
    Vault --> Files["加密文件"]
    Desktop <-->|导入与导出| Exchange["交换文件"]
```

| 组件 | 职责 | 对应代码 |
| --- | --- | --- |
| 桌面窗口 | 展示对话和草稿，通过 Go 接口执行添加消息、导出等操作。发布版把前端资源嵌入可执行文件。 | [前端绑定](https://github.com/Donnywork/SecureChat/blob/main/frontend/src/api.ts) · [应用启动](https://github.com/Donnywork/SecureChat/blob/main/main.go) |
| 桌面服务 | 管理已解锁的会话、文件选择器、拖放和身份审批。每个配置有独立的进程锁。 | [会话生命周期](https://github.com/Donnywork/SecureChat/blob/main/desktop.go) · [文件操作](https://github.com/Donnywork/SecureChat/blob/main/files.go) · [配置锁](https://github.com/Donnywork/SecureChat/tree/main/internal/profilelock) |
| 聊天会话 | 应用联系人信任规则，准备发出的消息，检查收到的内容，决定新增、拒绝或补回缺失附件。 | [消息处理](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/messages.go) · [联系人信任](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go) |
| 密码模块 | 检查消息格式，为发出的内容签名并加密，为收到的内容解密并验签。 | [Go 密码接口](https://github.com/Donnywork/SecureChat/blob/main/internal/crypto/crypto.go) · [OpenSSL 桥接代码](https://github.com/Donnywork/SecureChat/blob/main/internal/crypto/bridge.c) |
| 保险库与存储 | 打开加密数据库，读写加密文件；消息记录通过随机 ID 引用对应文件。 | [保险库](https://github.com/Donnywork/SecureChat/blob/main/internal/vault/vault.go) · [SQLCipher 连接](https://github.com/Donnywork/SecureChat/blob/main/internal/storage/db.go) |

## 保险库访问和备份审核

会话解锁期间，应用会在保险库目录中持有一把独占锁。即使其中一个配置通过符号链接访问同一目录，两个配置也共用这把锁。锁定会话时，应用会先关闭数据库，再释放保险库锁。

审核备份时，应用会记录数据库的版本，其中既包含当前连接的写入，也反映其他连接提交的更改。保存时，应用会在事务内再次检查版本。如果版本有变，就需要重新审核所选内容才能保存。

## 一条消息如何出现在对方的时间线里

1. **添加到对话。** 聊天会话打包正文和附件，签名后用联系人的公钥加密。应用把加密消息保存在发送方的保险库中，并在同一事务内写入消息记录、清除草稿。
2. **导出。** 桌面服务询问保存位置。选一条就将已加密的消息写为 `.pqmsg`，选多条则将它们放在一个 `.pqbatch` 中。文件写好后应用才记录导出状态。用户自行选择传递渠道。
3. **导入。** 接收方解密、验签、检查指定收件人，并核对本地保存的联系人指纹。首次遇到的发送者需要审核身份。用户接受后，应用重新检查暂存的消息，再写入历史库。
4. **再次导入。** 发送者 ID 与消息 ID 共同定位原记录。内容摘要相同就保留一条记录，必要时补回缺失附件。同一 ID 下出现不同内容则拒绝导入。

可以继续看[一条消息是怎样加密的](encryption.md)或[交换文件格式](formats.md)。[路由测试](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/routing_test.go)涵盖打开其他对话时导入消息的情形。
