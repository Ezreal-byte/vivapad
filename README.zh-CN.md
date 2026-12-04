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
| **超大文件引擎与叠加搜索** | 200 MiB+ 日志与 >1 GiB 稀疏文件毫秒级首帧打开，支持已编辑叠加层流式搜索、流式另存为、日志过滤工作台、Windows `FILE_SHARE_READ\|WRITE\|DELETE` 实时监控与 `\\?\` 长路径。 |
| **智能草稿纸与选区即时解码** | 无标题草稿自动识别 JSON/XML/YAML/SQL/Markdown/Shell，提供非侵入式场景动作胶囊（压缩 JSON 一键格式化、CSV 对齐/去重、GBK 疑难编码重开、Markdown 预览等），并在选中 Base64 / URL / JWT / 时间戳 / `#Hex` 颜色时弹出即时解码卡片。 |
| **多光标与列块编辑** | 支持 `Primary+Shift+D` 逐个选中同词、`Primary+Shift+L` 全选同词、`Primary+Shift+J` 跳过、`Alt+点击` 增删副光标、`Alt+拖动` 列块选择、按行分发粘贴及单步原子撤销/重做。 |
| **结构化数据工作台与对比** | 内置 JSON/XML 结构大纲树与 `JSONPath`/`XPath` 一键复制、Markdown 原生分屏预览、Rainbow CSV 列着色与列对齐/行去重、`.editorconfig` 每文件自动适配，以及 **增强版左右对比**（忽略空白/大小写/换行、逐块 `←/→` 合并并支持单步撤销、剪贴板对比、标签页右键对比）。 |
| **多编码、扩展生态与三端集成** | 完整编码转换与带 Dry-run 预览的批量转换；外置进程扩展管理器内置零依赖 SQL/Cron/cURL 示例工具并支持导入/移除与运行日志；支持自定义等宽字体、**macOS 系统顶部原生菜单栏** 及 **Windows 资源管理器右键「Edit with VivaPad」**。 |
| **多主题、配色定制与 UDL** | 内置经典浅色、现代深色、Monokai 与跟随系统主题；支持 **配色与样式配置器**；内置 8 套开箱即用 **用户自定义语言（UDL）**（`Nginx`、`Dockerfile`、`Log`、`GraphQL`、`Prisma`、`Protobuf`、`Makefile`、`Env`）与 v1 JSON 导入/导出。 |
| **现代导航与工作流** | 全局双语 **命令面板（`Primary+Shift+P`）**、**快速切文件/标签（`Primary+P`）**、可搜索的 **快捷键管理**、项目面板、文件夹工作区、函数列表、文档缩略图、宏录制、分屏与外部文件变动提醒。 |
| **多基线签名增量升级** | 基于 `viva/update` 实现 Ed25519 验签与 bsdiff 多基线增量补丁自动更新，自动回退全量包，升级重启前安全保护未保存标签页。 |

## 常用快捷键

> `Primary` 在 macOS 为 `⌘`（Command），在 Windows / Linux 为 `Ctrl`。所有快捷键均可在 **设置 → 快捷键管理…** 中自由修改。

| 功能 | 快捷键 |
| :--- | :--- |
| 全局命令面板 | `Primary + Shift + P` |
| 快速切换标签 / 文件 | `Primary + P` |
| 偏好设置 | `Primary + ,` |
| 查找 / 替换 / 目录中查找 | `Primary + F` / `Primary + H` / `Primary + Shift + F` |
| 选中下一个 / 全选 / 跳过同词 | `Primary + Shift + D` / `Primary + Shift + L` / `Primary + Shift + J` |
| 添加 / 移除独立光标 | `Alt + 点击` |
| 退出多光标模式 | `Esc` |
| 快速切换第 1–9 个标签页 | `Primary + 1..9` |

## 安装与首次打开（未签名版本）

当前预编译安装包暂未购买 Apple 公证或 Windows 代码签名证书，首次打开如遇系统拦截可按以下方式放行：

- **macOS**：将 `VivaPad.app` 拖入「应用程序（`/Applications`）」后，如提示“已损坏，无法打开”或“无法验证开发者”，在终端执行以下快捷命令移除隔离属性即可正常打开：
  ```sh
  xattr -dr com.apple.quarantine /Applications/VivaPad.app
  open /Applications/VivaPad.app
  ```
- **Windows**：若 SmartScreen 弹出保护提示，点击 **更多信息** → **仍要运行**（也可直接解压使用便携版 `.zip`）。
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

GitHub Actions 流水线原生构建三端安装包：**macOS**（`.app` / `.zip`）、**Windows**（NSIS `.exe` 安装程序与便携 `.zip`）与 **Linux**（`.deb` / `.tar.gz`）。

每次发布都要在 `release-notes/<版本>.md` 写明实际更新内容（例如 `0.1.0-beta.5.md` 或 `v0.1.1.md`），中文在前、英文在后，按功能、优化、修复等适用类别分组；发布工作流会检查文件并用作 GitHub Release 说明。

## 开源协议

VivaPad 采用 **[Apache License 2.0](LICENSE)** 开源协议。

所依赖的第三方开源库与资源（包括 [Viva](https://github.com/vivaui/viva) 及 `go.mod` 中声明的 Go 生态依赖）均遵循其各自的开源许可协议。
