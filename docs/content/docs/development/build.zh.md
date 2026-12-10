---
title: "从源码构建"
description: "编译桌面应用、执行测试，或单独在本地预览文档。"
weight: 10
---

## 桌面应用构建环境

安装 Go 1.27.5、Node 26.15.0、pnpm 12.28.0、Python 3、C 编译器、Make、Perl、curl、tar、shasum 和 Tcl。可以用 `npm install --global pnpm@12.28.0` 安装指定版本的 pnpm。Go 后端通过 cgo 调用 OpenSSL 处理消息加密与签名，调用 SQLCipher 读写加密数据库。首次构建会下载并校验依赖。

| 系统 | 平台工具 |
| --- | --- |
| macOS | Xcode Command Line Tools |
| Ubuntu | `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev tcl-dev` |
| Windows | x64 使用 MSYS2 UCRT64 和 GCC，Arm 使用 CLANGARM64 和 Clang，打包使用 NSIS。[CI 工具清单](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/desktop.yml) |

在仓库根目录运行以下命令。

```sh
make build
make launch PROFILE=bob
make check
make package verify-package
```

`make build` 将应用写入 `./build/secure-chat`。用 `make run` 编译并打开，用 `make launch` 直接打开现有构建。`make package` 在 `build/packages/` 生成当前平台的安装包和 SHA-256 文件。

## 测试和发布

在有图形会话的开发机上运行 `make fmt-check lint check smoke`，覆盖格式、静态检查、Go 测试、CMS 命令行互操作、C 代码 sanitizer 和原生桌面冒烟测试。实机验证可直接使用[验收清单](acceptance.md)。另可运行 `make openssl-test` 检查 OpenSSL 上游测试。

Desktop CI 分别构建 Linux、macOS、Windows 的 AMD64 和 ARM64 安装包。Release Please 基于 Conventional Commits 建立版本 PR。合并版本 PR 后会创建草稿，六个安装包和校验和全部验证通过后才公开发布。[发布工作流](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/release.yml)

## 本地预览文档

只需 Hugo 0.171.0 和 Go 1.27.5。在仓库根目录运行 `make serve`，打开终端显示的地址并选择 **简体中文**。默认地址为 [localhost:1313/zh/](http://localhost:1313/zh/)。端口被占用时可运行 `make serve DOCS_PORT=1414`。第一次启动会下载 `docs/go.mod` 指定的 Oink 主题。编辑 `docs/content/` 下的 Markdown 即可预览更改，`make docs` 生成用于 GitHub Pages 的 `docs/public/`。

PR 会构建站点以便检查。文档合入 `main` 后，GitHub Actions 自动部署，也可以在 `main` 上手动触发[文档工作流](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/pages.yml)。
