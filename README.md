<div align="center">

<img src="assets/vivapad-icon.png" width="96" height="96" alt="VivaPad Logo" />

# VivaPad

**The fastest way to open any text.**  
From a quick scratch note to a 10 GB production log — native on macOS, Windows, and Linux. Zero wait, zero data loss, zero telemetry.

English | [简体中文](README.zh-CN.md)

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#installation)
[![Zero Telemetry](https://img.shields.io/badge/Privacy-Zero%20Telemetry-brightgreen)](#what-it-is-built-for)

</div>

---

## Preview

<p align="center">
  <img src="assets/media/preview-light.png" width="92%" alt="VivaPad Main Window" />
</p>

## Who It Is For / Non-Goals

| Great fit for VivaPad | Better served by VS Code / Zed / IDEs |
| :--- | :--- |
| Paste JSON, SQL, JWT, or stack traces and format/inspect instantly | LSP go-to-definition, step debugging, project refactoring |
| Open multi-hundred-MB to multi-GB logs, CSV, NDJSON, `.gz`/`.zip`/`.tar.gz` instantly | Integrated terminal and multiplayer editing |
| Merge multiple pod/service logs into a single timestamped timeline | — |
| Edit GB18030, UTF-16, and mixed line-ending files losslessly | — |

## What It Is Built For

### 1. Instant Scratchpad (Zero Friction, Zero Loss)
- **Crash-guarded drafts**: Unsaved drafts auto-title and snapshot in ≤ 1 s; top-level panic protection synchronously flushes recovery data and presents a one-click restore & sanitized report banner on relaunch.
- **Smart Paste**: Pasting JSON, escaped log JSON, XML, Base64, JWT, or URL-encoded text offers a non-blocking one-click format/decode action with single-step undo.
- **Global Hotkey & In-Memory Clipboard Ring**: Bring up a scratchpad anytime with a customizable global shortcut; `Primary + Shift + V` keeps clipboard history strictly in RAM.

### 2. Giant Text & Log Workbench
- **One consistent editor at every file size**: Non-blocking async incremental syntax highlighting for 16–64 MiB files, viewport soft-wrap for > 64 MiB files, line-oriented PCRE regex, and a transparent status-bar mode indicator.
- **Multi-core parallel search**: Chunked multi-worker literal & prefiltered regex search across giant files and directories (`.gitignore`-aware, streaming first hits).
- **Log Mode 2.0**: Auto-detects logback/nginx/syslog/k8s JSON; **timeline density histogram** colored by severity; **multi-file timestamp merge** (`vp --merge a.log b.log.gz`) keeping multi-line stack traces attached; shareable JSON filter rule sets.
- **Live Text Pipeline (`Primary + \`)**: Pure-Go `grep | jq | cut | extract | replace | sort | uniq -c | unescape | pretty` with instant preview and single-step undo writeback.
- **Structured Data**: CSV/TSV & **NDJSON table view**, streaming column statistics (count, approximate distinct via HyperLogLog, min/max, null rate), and a **streaming JSON tree outline** for large files.
- **Live stdin follow**: `kubectl logs -f <pod> | vp -` streams live chunks straight into an auto-following read-only tab.

### 3. Smooth Migration & Sharing
- **Streamlined 7 top-level menus**: `File / Edit / Selection / Search / View / Tools / Help` plus an MRU/high-frequency Command Palette.
- **4 keymap presets & VS Code theme import**: Switch between Notepad++, VS Code, Sublime Text, and JetBrains keymaps; import VS Code `.json` themes.
- **Single-file Share Packs**: Export/import themes, log filter rule sets, and snippets as one JSON file for easy sharing.
- **Pure-Go Language Packs & Extensions**: Load Chroma `.xml` lexers and NDJSON out-of-process extensions (commands, menus, decorations, panels).
- **Serverless config sync**: Point the config directory to iCloud, OneDrive, or any Git folder.

## Installation

```sh
# macOS / Linux (verifies SHA-256 and installs `vp`)
curl -fsSL https://github.com/caichangqing1120/vivapad/releases/latest/download/install.sh | sh

# macOS (Homebrew Cask)
brew install --cask https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.rb
```

```powershell
# Windows (PowerShell / Scoop)
irm https://github.com/caichangqing1120/vivapad/releases/latest/download/install.ps1 | iex
scoop install https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.json
```

<details>
<summary><b>First launch on unsigned builds</b></summary>

- **macOS**: Prefer `install.sh` or Homebrew above (clears quarantine automatically). For manual `.zip` installs:
  ```sh
  xattr -dr com.apple.quarantine /Applications/VivaPad.app
  open /Applications/VivaPad.app
  ```
- **Windows**: On SmartScreen, click **More info** → **Run anyway**.

</details>

## CLI (`vp`)

```sh
vp main.go:42:10
vp --diff old.json new.json
vp --merge pod-a.log pod-b.gz
kubectl logs -f api-pod | vp -
vp --json payload.json
```

## Build & Performance Gate

```sh
go run ./cmd/vivapad
go test ./... -count=1
go run ./tools/perfbench -quick -markdown
```

## License

[Apache License 2.0](LICENSE)
