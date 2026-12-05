<div align="center">

<img src="assets/vivapad-icon.png" width="96" height="96" alt="VivaPad Logo" />

# VivaPad

**基于 Go 与 Viva 打造的极速、原生、跨平台 Notepad++ 现代替代品。**

[English](README.md) | 简体中文

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#构建与打包)
[![Zero WebView](https://img.shields.io/badge/Runtime-原生%20GPU%20渲染%20%28无%20WebView%29-brightgreen)](#核心亮点)

</div>

---

VivaPad 是一款采用 **Go 1.26** 与 **[Viva](https://github.com/vivaui/viva)** 原生编写的本地优先桌面文本与代码编辑器。不依赖 Electron 或 WebView、无遥测、冷启动极快、内存占用极低，在 **macOS、Windows 和 Linux** 上提供媲美并超越经典 Notepad++ 的高频工程编辑体验。

## 界面预览

<p align="center">
  <img src="assets/media/preview-light.png" width="92%" alt="VivaPad 主界面" />
</p>

<details open>
<summary><b>全局命令面板 & 现代偏好设置页</b></summary>
<p align="center">
  <img src="assets/media/preview-palette.png" width="48%" alt="VivaPad 命令面板" />
  <img src="assets/media/preview-settings.png" width="48%" alt="VivaPad 偏好设置" />
</p>
</details>

## 核心亮点

| 模块 | 能力介绍 |
| :--- | :--- |
| **超大文件引擎与归档直开** | 200 MiB+ 日志与 >1 GiB 稀疏文件毫秒级首帧秒开（`512.0 MiB · 1.2 ms`），完整支持 **大文件视口语法高亮与彩虹 CSV**、**跨多屏视口字节级选区与流式复制**、**`.gz` / `.zip` / `.tar.gz` 零解压直开（2 GiB 上限与多条目切换）**、**大文件多色词标记栏**、**按时间窗截取日志**、中文输入法候选框校准及 **覆盖层另存为** 导出。 |
| **分屏直操、现代语法与 Git** | 支持 **左右分屏与上下水平分屏**、**拖拽标签至边缘半透明分屏热区** 与连续关标签防漂移宽度锁定；内置有状态 **全语言跨行高亮引擎** 与可搜索语言菜单（原生支持 `Dockerfile`、`TSX`、`Vue`、`Kotlin`、`Proto`、`Terraform`）；状态栏常驻 **Git 分支与一键对比 `HEAD`**、命令面板（`Primary+Shift+P`）与快切器（`Primary+P`）。 |
| **零摩擦草稿本、剪贴板环与片段** | **未保存草稿智能标题推导**、**最近关闭草稿回收站**（保留 7 天一键恢复）、无遮罩光标锚定 **进程内存剪贴板历史环**（`Primary+Shift+V`，绝不落盘防泄密）、**`触发词 + Tab` 代码片段展开**、本地历史内联 Diff 及选区即时解码（含 `\uXXXX` Unicode 转义解码）。 |
| **流式文本管道、对比 2.0 与脏数据抢救** | 内置交互式 **流式文本变换管道**（`Primary+\`：纯 Go `grep \| jq \| cut \| sort \| uniq -c \| pretty` 实时预览与单步撤销写回）；支持 **转义日志与非标脏 JSON 一键容错修复美化**；双栏对比升级 **26px 中央差异连接桥与行内一键采纳胶囊**；重构 **中日英逐字折行富排版 Markdown 预览 2.0** 与底部无损多面板切换栏。 |
| **多光标与列块编辑** | 支持 `Primary+Shift+D` 逐个选中同词、`Primary+Shift+L` 全选同词、`Primary+Shift+J` 跳过、`Alt+点击` 增删副光标、`Alt+拖动` 列块选择、按行分发粘贴及单步原子撤销/重做。 |
| **`vp` 命令行与单实例路由** | 偏好设置一键安装 **`vp` CLI** 并跨平台自动配置用户 `PATH`（macOS / Linux / Windows），支持跨平台单实例 IPC 路由：`vp file:line[:col]`、`vp --diff a b`、`vp --json`、`vp --new-window` 及标准输入管道 `cmd \| vp -`。 |
| **检索历史、主题与全量中文化** | 查找替换支持历史记录回溯与正则预设；内置经典浅色、现代深色、Monokai 与跟随系统四套主题及样式配置器、8 套内置 UDL 扩展语言包；完整简体中文界面与反馈提示（含 macOS 原生打印与文件选择对话框中文本地化）。 |
| **多编码、扩展与签名增量升级** | 完整编码转换与带预览批量转换；外置进程扩展管理器与运行日志；自定义等宽字体、macOS 顶部原生菜单栏及 Windows 资源管理器右键集成；基于 `viva/update` 实现 Ed25519 验签与 bsdiff 增量自动升级。 |

## 常用快捷键

> `Primary` 在 macOS 为 `⌘`（Command），在 Windows / Linux 为 `Ctrl`。所有快捷键均可在 **设置 → 快捷键管理…** 中自由修改。

| 功能 | 快捷键 |
| :--- | :--- |
| 全局命令面板 | `Primary + Shift + P` |
| 快速切换标签 / 文件 | `Primary + P` |
| 内存剪贴板历史环 | `Primary + Shift + V` |
| 交互式流式文本管道 | `Primary + \` |
| 偏好设置 | `Primary + ,` |
| 查找 / 替换 / 目录中查找 | `Primary + F` / `Primary + H` / `Primary + Shift + F` |
| 选中下一个 / 全选 / 跳过同词 | `Primary + Shift + D` / `Primary + Shift + L` / `Primary + Shift + J` |
| 添加 / 移除独立光标 | `Alt + 点击` |
| 退出多光标模式 | `Esc` |
| 快速切换第 1–9 个标签页 | `Primary + 1..9` |

## 安装与首次打开（未签名版本）

当前预编译安装包暂未购买 Apple 公证或 Windows 代码签名证书，首次打开如遇系统拦截可按以下方式放行：

- **macOS / Linux（推荐一行脚本安装，自动校验 SHA-256、清理 Gatekeeper 隔离属性并链接 `vp`）**：
  ```sh
  curl -fsSL https://github.com/caichangqing1120/vivapad/releases/latest/download/install.sh | sh
  ```
- **macOS（Homebrew Cask 一行安装）**：
  ```sh
  brew install --cask https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.rb
  ```
  若手动下载 `.zip` 拖入「应用程序（`/Applications`）」后遇到系统拦截，在终端执行以下命令即可放行：
  ```sh
  xattr -dr com.apple.quarantine /Applications/VivaPad.app
  open /Applications/VivaPad.app
  ```
- **Windows（推荐 PowerShell 一行脚本或 Scoop 安装，免 SmartScreen 弹窗且自动注册 `vivapad` / `vp` 命令）**：
  ```powershell
  irm https://github.com/caichangqing1120/vivapad/releases/latest/download/install.ps1 | iex
  # 或使用 Scoop：
  scoop install https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.json
  ```
  若直接运行 `-setup.exe` 安装包弹出 SmartScreen 保护提示，点击 **更多信息** → **仍要运行**。
- **Linux**：使用以下命令安装 `.deb` 包：
  ```sh
  sudo apt install ./vivapad_*.deb
  ```

**无扩展名文件**（如 `hosts`）：macOS 安装包会将 VivaPad 注册为 `public.data` 的候选编辑器；在 Finder 的“显示简介 → 打开方式 → VivaPad → 全部更改”中手动选为默认。该类型也包含其他未识别文件（包括二进制文件），设置前请确认要接管这一大类。Windows 上先启动一次 VivaPad，注册当前用户的“打开方式”候选程序，再对文件右键选择“打开方式 → 选择其他应用 → VivaPad → 始终使用”。注册不会自动覆盖已有默认程序；移动便携版后需重新启动一次以刷新路径。

## 构建与打包

需要 **Go 1.26+** 及 Viva 所需的平台基础环境。

```sh
# 从源码运行
go run ./cmd/vivapad
go run ./cmd/vivapad path/to/file.txt

# 运行测试
go test ./... -count=1

# 打包 macOS 本地应用（未签名）
go tool viva package --no-sign
go run ./tools/macfiletypes -app build/VivaPad.app # 签名前执行
```

```sh
# 在「设置 → 通用 → 安装 vp」一键安装并自动配置用户 PATH
vp main.go:42:10         # 在运行中的实例跳转到指定文件的第 42 行第 10 列
vp --diff old.json new.json
git status | vp -        # 从终端管道读取内容并在新标签打开
vp --json payload.json   # 结构化预览/打开 JSON 文件
```

GitHub Actions 流水线通过 `ci.yml` 执行分片竞态测试、三端原生测试与无头 UI 预览自动截图验收（`VIVAPAD_UI_PREVIEW_DIR`），并由 `package-check.yml` 与 `release.yml` 原生构建三端安装包：**macOS**（`.app` / `.zip`）、**Windows**（NSIS `.exe` 安装程序与便携 `.zip`）与 **Linux**（`.deb` / `.tar.gz`）。

每次发布都要在 `release-notes/<版本>.md` 写明实际更新内容（例如 `0.1.0-beta.5.md` 或 `v0.1.1.md`），中文在前、英文在后，按功能、优化、修复等适用类别分组；发布工作流会检查文件并用作 GitHub Release 说明。

## 开源协议

VivaPad 采用 **[Apache License 2.0](LICENSE)** 开源协议。

所依赖的第三方开源库与资源（包括 [Viva](https://github.com/vivaui/viva) 及 `go.mod` 中声明的 Go 生态依赖）均遵循其各自的开源许可协议。
