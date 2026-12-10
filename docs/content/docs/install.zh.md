---
title: "安装 Secure Chat"
description: "根据操作系统和处理器选择安装包，校验文件后再安装。"
weight: 10
---

从 [GitHub Releases](https://github.com/Donnywork/SecureChat/releases) 下载同一版本的安装包和对应的 `.sha256` 文件。想试用开发版，可以在成功的 [Desktop CI 运行记录](https://github.com/Donnywork/SecureChat/actions/workflows/desktop.yml) 中下载对应平台的 artifact，解压后即可找到这两个文件。

| 系统 | 选择安装包 | 安装方法 |
| --- | --- | --- |
| macOS 13 及以上 | 在“苹果菜单 → 关于本机”中查看芯片。Apple 芯片选 `arm64.dmg`，Intel 选 `x86_64.dmg`。 | 打开 DMG，把 **Secure Chat** 拖入“应用程序”。CI 生成的应用使用临时签名。 |
| Ubuntu | 运行 `dpkg --print-architecture`，选后缀对应的 `amd64.deb` 或 `arm64.deb`。 | 在下载目录运行 `sudo apt install ./<文件名>.deb`，替换为实际文件名。离线使用前请备好 GTK3 和 WebKitGTK 4.1 运行库。 |
| Windows | 在“设置 → 系统 → 系统信息”查看系统类型。Intel/AMD 选 `x64.exe`，Arm 选 `arm64.exe`。 | 运行安装程序，从开始菜单打开 **Secure Chat**。若设备缺少 Evergreen WebView2 Runtime，请在离线前安装。 |

## 校验下载文件

在下载目录执行对应命令，将示例文件名替换成你下载的版本。Windows 用户需要将输出的 SHA-256 与校验文件的第一列进行比对。

```sh {tab="macOS" group="platform" value="macos"}
shasum -a 256 -c SecureChat-macos-arm64.dmg.sha256
```

```sh {tab="Ubuntu" value="linux"}
sha256sum -c secure-chat_VERSION_amd64.deb.sha256
```

```powershell {tab="Windows" value="windows"}
Get-FileHash .\SecureChat-windows-x64.exe -Algorithm SHA256
Get-Content .\SecureChat-windows-x64.exe.sha256
```

安装后可以[收发第一条消息](getting-started.md)。自行编译和打包请参考[从源码构建](development/build.md)。
