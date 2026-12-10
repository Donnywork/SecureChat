---
title: "交换文件格式"
description: "身份文件、单条加密消息和多消息包的编码、大小限制与重复判定。"
weight: 20
---

## 公开身份 · `.pqidentity`

身份是 CMS SignedData，内容为 UTF-8 JSON。字段为 `version`（1）、`id`（UUIDv4）、`name`、`created_at`（UTC RFC3339）、`sign_cert` 和 `kem_cert`（base64 编码的 DER 证书）。应用对证书的 DER SubjectPublicKeyInfo 求 SHA-256，得到两枚十六进制指纹。已接受的同一身份出现新密钥时，需要重新确认信任。

ML-DSA-65 签名证书为自签名 CA，路径长度为零，只给该身份的 ML-KEM-768 终端证书签名。应用核验签名、证书用途和相互关系。CMS 签名者必须与包中的签名证书一致。

## 单条消息 · `.pqmsg`

最外层是 DER 编码的 CMS AuthEnvelopedData，里面是含签名证书的 CMS SignedData。签名采用 ML-DSA-65 与 SHA-512 摘要。唯一收件人的 KEMRecipientInfo 使用 ML-KEM-768、HKDF-SHA256、AES-256-Wrap 和 AES-256-GCM（12 字节 IV，16 字节认证标签）。

签名内容是未压缩的 USTAR。首个条目 `message.json` 将发送方、收件人、时间、正文与附件清单绑定。后续附件按清单顺序命名为 `files/0`、`files/1` 等。每条消息最多 64 个附件、1 MiB 正文、合计 1 GiB 附件。

以 `(sender_id, message_id)` 判定消息身份，以签名包的 SHA-256 区分重复与冲突。重新导入完全相同的包可补回选择性恢复时缺失的附件。时间线按签名时间的 UTC 时刻排序，同一时刻再按发送方和消息 ID 排序。外层 20 字节收件人标识可用于关联发往同一人的消息。

## 批量消息 · `.pqbatch`

文件以八字节 ASCII 字符串 `PQBATCH1` 开头，后跟一个字节表示成员数（1–128），再依次排列各条 `.pqmsg`。每条消息有独立签名和收件人。导入时先核对数量、DER 长度和文件结尾，再逐条验证。某一条验证失败会报告位置，其余条目继续处理。旁观者可见数量与大小，分组本身未经签名。

身份和单条消息的文本表示采用 PEM（`PQ IDENTITY` 或 `PQ MESSAGE`）。PEM 让二进制文件可复制粘贴，本身不提供加密。
