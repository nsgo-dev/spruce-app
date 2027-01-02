<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/zh-light.webp">
    <img alt="Spruce — 先看清，再清理。" src="../../.github/banner/zh-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong> |
  <a href="README.zh-TW.md">繁體中文</a> |
  <a href="README.ja.md">日本語</a> |
  <a href="README.ko.md">한국어</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml"><img alt="发布" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml/badge.svg"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/releases"><img alt="最新版本" src="https://img.shields.io/github/v/release/nsgo-dev/spruce-app?sort=semver"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/github/license/nsgo-dev/spruce-app"></a>
  <a href="#支持的平台"><img alt="平台" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey"></a>
</p>

<p align="center">
  面向 macOS 和 Windows 的桌面磁盘清理与系统维护工具，使用 Go 和 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 编写。官网：<a href="https://spruce.yldm.ai/zh-CN/">spruce.yldm.ai</a>。
</p>

<p align="center">
  <img src="../../docs/assets/overview-ready.png" alt="Spruce 概览：显示可释放空间和清理建议卡片">
</p>

应用和命令行支持英文、简体中文、繁体中文、日文和韩文，默认跟随系统语言，也可以在「设置 → 通用」里选择。下方引用的名称与简体中文界面一致。

## 功能

- **概览与清理建议。** 启动时和后台自动检查系统垃圾、开发者文件与安装包，直接给出带原因和后果的建议卡片，而非冗长的复选框列表。
- **撤销与操作历史（macOS）。** 移到废纸篓后可在提示条里立即撤销，或在「操作历史」中整批或逐项放回 30 天内仍在废纸篓的项目，不会覆盖原位置已有文件。
- **空间透视与增长追踪。** 用树状图与最大文件列表查看任意文件夹占用，并每天记录主要位置快照（保留 90 天），查看 24 小时、7 天和 30 天的空间变化。装有 [Claude Code](https://claude.com/claude-code)、[Codex](https://github.com/openai/codex) 或 Antigravity CLI 时，可以询问不认识的文件夹是什么。按下按钮时会发送界面上显示的路径、类型、大小和日期，不会发送文件里的内容。
- **开发者清理。** 识别闲置项目的构建产物（Node、Rust、Maven、Gradle、Python、.NET、SwiftPM、Flutter 等）并核查 Git 状态；工具缓存（Xcode、Homebrew、npm、Cargo 等）优先调用工具自带命令清理。
- **系统垃圾与应用卸载。** 清理应用与浏览器缓存、日志和崩溃报告，不触碰 Cookie 与登录信息。卸载应用时可选移除残留文件，macOS 上应用正在运行时可先让它退出（macOS 移至废纸篓；Windows 先调用自带卸载程序，再清理残留到回收站）。
- **系统维护与健康监测。** 执行平台维护任务（刷新 DNS、重建图标/缩略图缓存、检查 Spotlight 或 Windows 搜索），并在实时硬件页面中监测 CPU、内存、GPU、磁盘、网络、电池、温度和进程。可搜索进程、按应用分组，查看历史与连接，确认后可退出或强制退出自己的单个进程。
- **菜单栏（macOS）。** CPU 以实时柱状图显示，内存以圆环显示，点按可查看最近四分钟的变化和占用最高的应用。可添加 GPU、磁盘、网络、温度和电池，也可开启 Spruce 图标，查看全部项目的总览、可用空间，并打开检查和自动清理。
- **自动清理（macOS）。** 四条默认关闭的后台规则仅将旧缓存、已安装的安装包、闲置且 Git 干净的构建产物及未完成的下载移到废纸篓。
- **命令行。** 同一个可执行文件支持扫描、建议列表、试运行或确认清理、历史记录和恢复，见[命令行](#命令行)。

## 安全

- **后台检查只读取。** 后台检查绝不删除文件、不运行命令、不弹出权限请求，在电源、温度和 CPU 限制下运行，可在「设置」中关闭。
- **动手前标明后果。** 直接删除、运行工具命令和清空废纸篓一律先确认，并在卡片上标明无法撤销。
- **清理前再次校验。** 移除前会重新检查每一项；期间发生变化、正在使用或新增了未提交改动的项目会被跳过。
- **严格限定范围与受保护路径。** 绝不跟随符号链接越界，遵守排除规则；系统目录、钥匙串、云盘、邮件、信息、`~/.ssh`、桌面、文稿和图片内的项目绝不直接删除，只能移到废纸篓。
- **数据留在本地。** 无需账号，所有设置、历史与快照均以仅当前用户可读的权限保存在本地（见 [ARCHITECTURE.md](../../ARCHITECTURE.md#data-and-state)）。

## 支持的平台

Spruce 支持 macOS（Apple 芯片和 Intel）与 Windows（x64 和 arm64）。Linux x64 和 arm64 仅提供监控界面，可用 `make build TARGET=linux_x64` 或 `linux_arm64` 从源码构建。可用指标取决于驱动和权限。支持的 Mac 还可查看应用能耗和网速、连接流量与延迟。仅在手动查询主机名时才将地址交给系统 DNS 解析。

受限于 Windows 平台对无人值守与可撤销流程的支持，Windows 版暂缺以下 macOS 功能：

- 关闭窗口即退出 Spruce，后台检查和空间不足提醒随之停止，除非在设置中开启关闭窗口后继续在通知区域运行；
- 移到回收站前需确认，不支持应用内撤销或 `spruce restore`；
- 没有自动清理规则和每周汇总。

## 安装

从 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) 或 [spruce.yldm.ai](https://spruce.yldm.ai/zh-CN/) 下载安装包：

- **macOS：** Apple 芯片选 `spruce-<version>-macos-arm64.dmg`，Intel 选 `spruce-<version>-macos-x64.dmg`（已使用 Developer ID 签名并经 Apple 公证），拖入「应用程序」即可。
- **Windows：** 选 `spruce-<version>-windows-x64-setup.exe` 或 `spruce-<version>-windows-arm64-setup.exe`（仅当前用户安装，已代码签名；新版本仍可能触发 SmartScreen 提示，请选「更多信息 → 仍要运行」）。
- **Linux** 从 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) 下载 x64 或 arm64 的监控版，可选 AppImage、Debian 包（`.deb`）或 Arch 包（`.pkg.tar.gz`）。

也可以使用发布附带的安装脚本（自动校验 `.sha256` 后安装）。macOS：

```sh
curl -fsSL https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.ps1 | iex
```

每个版本均提供 `checksums.txt`。Spruce 每天检查一次更新，可在「设置 → 关于」关闭，只在你确认后安装；也可重新运行安装脚本或下载新版。检查时只向 GitHub 查询最新版本，不发送任何磁盘信息。macOS 的完全磁盘访问权限为可选项，仅在优化 Safari/邮件/信息数据库、读取废纸篓、查找部分应用残留及统计容器大小快照时需要。

## 命令行

直接运行同一可执行文件：macOS 为 `Spruce.app/Contents/MacOS/Spruce <命令>`，Windows 为 `Spruce.com <命令>`（它会在控制台中等待 `Spruce.exe` 完成）。只有 `clean --yes` 和 `restore --yes` 会改动文件。

| 命令 | 作用 |
| --- | --- |
| `scan [--source system-junk\|dev-junk\|installers]... [--json]` | 检查指定来源并列出各类别的大小与项目数 |
| `recommendations [--json]`（或 `list`） | 列出建议卡片的 ID、标题、大小、操作与原因 |
| `clean [<id>...] [--category <src:cat>]... [--source <id>]... [--older-than 12h\|30d\|2w] [--yes \| --dry-run] [--json]` | 打印清理计划；仅在传入 `--yes` 时执行删除 |
| `projects [--json]` | 列出扫描到的开发者项目、构建产物大小与 Git 状态 |
| `history [--limit 20] [--json]` | 列出近期记录及是否可放回原处 |
| `restore <run-id> [--yes] [--json]` | 仅限 macOS：查看或放回该次运行移入废纸篓的项目（`--yes` 执行） |
| `help [<command>]`、`version` | 查看帮助或版本 |

除 `help` 外均支持 `--json`，标准输出为单个 JSON 对象，日志输出到标准错误。退出码：`0` 成功，`1` 失败，`2` 用法错误，`3` 部分完成，`4` 忙（另有清理在运行），`130` 被中断。

命令行与应用共用清理锁，收到 Ctrl+C/SIGTERM/SIGHUP 时会在完成当前项后安全退出，且 macOS 下拒绝以 root 身份运行。macOS 终端需授予完全磁盘访问权限才能完整扫描；Windows 下 PowerShell 管道输出前请先将控制台编码设为 UTF-8。

## 开发

需要 Go 1.27.5 或更高版本（`nsgo` 作为 Go 工具依赖声明在 `apps/spruce/go.mod` 中）。

```sh
git clone https://github.com/nsgo-dev/spruce-app.git
cd spruce-app
make dev    # 运行应用并在改动后自动重建重启
make test   # go test ./apps/spruce/...
make build  # 为当前平台构建（可用 TARGET=windows_x64 等交叉编译）
make check  # 运行全部 CI 验收检查（apps/spruce/scripts/check.sh）
```

在没有 `make` 的 Windows 环境下，可在仓库根目录运行 `go tool nsgo build -target windows_x64 apps/spruce`。代码结构、架构边界与验证方式见 [ARCHITECTURE.md](../../ARCHITECTURE.md)，贡献与 Agent 协作规则见 [AGENTS.md](../../AGENTS.md)。发布历史见 [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases)。

## 许可证

[MIT](../../LICENSE)。内置 Inter 字体采用 SIL Open Font License 1.1（[Inter-LICENSE.txt](../../apps/spruce/resources/fonts/Inter-LICENSE.txt)）。第三方库许可证与声明可在应用内「设置 → 关于 → 开源许可」查看，并随安装包附带于 `THIRD_PARTY_NOTICES.txt`。
