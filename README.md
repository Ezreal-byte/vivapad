<div align="center">

<img src="assets/vivapad-icon.png" width="96" height="96" alt="VivaPad Logo" />

# VivaPad

**A fast, native, cross-platform Notepad++ alternative built with Go & Viva.**

English | [简体中文](README.zh-CN.md)

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#build--package)
[![Zero WebView](https://img.shields.io/badge/Runtime-Native%20GPU%20%28No%20WebView%29-brightgreen)](#highlights)

</div>

---

VivaPad is a lightweight, local-first desktop text & code editor crafted in **Go 1.26** and **[Viva](https://github.com/vivaui/viva)**. No Electron, no WebView, no telemetry — just instant startup, low memory footprint, and the everyday engineering power of Notepad++ across **macOS, Windows, and Linux**.

## Screenshots

<p align="center">
  <img src="assets/media/preview-light.png" width="92%" alt="VivaPad Main Editor" />
</p>

<details open>
<summary><b>Command Palette & Modern Preferences</b></summary>
<p align="center">
  <img src="assets/media/preview-palette.png" width="48%" alt="VivaPad Command Palette" />
  <img src="assets/media/preview-settings.png" width="48%" alt="VivaPad Preferences" />
</p>
</details>

## Highlights

| Category | Capabilities |
| :--- | :--- |
| **Blazing Large-File & Archive Engine** | Paged, bounded-memory viewer & piece-overlay editor for 200 MiB+ logs and sparse files (>1 GiB) with sub-millisecond first-frame open (`512.0 MiB · 1.2 ms`), **full viewport syntax & Rainbow CSV highlighting**, **cross-viewport multi-screen byte selection & copy**, **zero-extraction `.gz` / `.zip` / `.tar.gz` direct open** (up to 2 GiB with multi-entry archive switching), **Large-File Multi-Color Token Marker Bar**, **Time-Window Log Slice**, calibrated CJK IME preedit, crash recovery journal, and **Save As...** export. |
| **Launchpad, Split Views & Navigation** | Clean **Empty-Tab Launchpad**, **Vertical & Horizontal (Top/Bottom) Split Views** with **Drag-Tab-to-Split** drop zones and rapid-close tab width locking, left-anchored Status Bar **Git branch** badge with 1-click **Compare with Git HEAD**, searchable **Language** menu (`Dockerfile`, `TSX`, `Vue`, `Kotlin`, `Proto`, `Terraform`), global **Command Palette** (`Primary+Shift+P`), and **Quick Switcher** (`Primary+P`). |
| **Zero-Friction Scratchpad, Clipboard Ring & Snippets** | **Smart Auto-Derived Scratch Titles**, **Closed Scratch Drafts Trash** (7-day local retention), backdrop-free cursor-anchored **In-Memory Clipboard History Ring** (`Primary+Shift+V`, never written to disk), inline **`Prefix + Tab` Code Snippets**, **Local History** with inline unified diff, and instant selection decoding (Base64, URL, JWT, `\uXXXX` Unicode escapes, Unix timestamps, `#Hex`). |
| **Live Text Pipeline, Diff 2.0 & Dirty JSON** | Interactive **Live Text Transformation Pipeline** (`Primary+\`: pure-Go `grep \| jq \| cut \| sort \| uniq -c \| pretty` with instant preview & single-step Undo apply), **1-click Escaped & Dirty JSON Repair**, side-by-side **Compare 2.0** (`26px` visual hunk bridge connectors, inline 1-click `←`/`→` hunk apply, **`JSON/XML` Semantic Diff**), **CJK-aware Rich Markdown Preview 2.0**, **CSV/TSV Table Mode**, and unified Bottom Dock Switcher. |
| **Multi-Cursor & Column Editing** | `Primary+Shift+D` select next occurrence, `Primary+Shift+L` select all, `Primary+Shift+J` skip, `Alt+Click` add/remove carets, `Alt+Drag` rectangular column selection, per-line multi-cursor paste, and single-step atomic Undo/Redo. |
| **Companion `vp` CLI & Single-Instance IPC** | One-click **`vp` CLI** installation with automatic cross-platform user `PATH` setup (`macOS`/`Linux`/`Windows`) and cross-platform single-instance IPC routing supporting `vp file:line[:col]`, `vp --diff a b`, `vp --json`, `vp --new-window`, and piped stdin (`cmd \| vp -`). |
| **Search History, Presets & Localization** | Search/replace history navigation with saved regex presets (`RE2`/`PCRE` indicator), Precision Atelier themes (`Classic Light`, `Modern Dark`, `Monokai`, `Follow System`), **Style Configurator**, 8 built-in **UDL** packs, and complete English / Simplified Chinese localization (including macOS `.app` native Print & file dialogs). |
| **Encoding, Extensions & Delta Updates** | Full UTF-8 / UTF-16 / GB18030 / Windows-1252 & LF/CRLF/CR conversion with **Batch Convert** preview, sandboxed **External Extensions**, customizable fonts, Explorer/Finder integration, and Ed25519-signed incremental bsdiff auto-updates (`viva/update`). |

## Keyboard Shortcuts

> `Primary` is `⌘` (Command) on macOS and `Ctrl` on Windows / Linux. Every shortcut can be customized in **Settings → Shortcut Mapper…**.

| Action | Shortcut |
| :--- | :--- |
| Command Palette | `Primary + Shift + P` |
| Quick Switch Tab / File | `Primary + P` |
| Clipboard History Ring (In-Memory) | `Primary + Shift + V` |
| Live Text Transformation Pipeline | `Primary + \` |
| Preferences | `Primary + ,` |
| Find / Replace / Find in Files | `Primary + F` / `Primary + H` / `Primary + Shift + F` |
| Multi-select Next / All / Skip | `Primary + Shift + D` / `Primary + Shift + L` / `Primary + Shift + J` |
| Add / Remove Caret | `Alt + Click` |
| Exit Multi-Cursor | `Esc` |
| Switch Tab 1–9 | `Primary + 1..9` |

## Installation & First Launch (Unnotarized Builds)

macOS bundles are ad-hoc signed so in-app updates can verify and replace them, but they do not have Apple Developer ID signatures or notarization. Windows installers do not yet have an Authenticode certificate. Update feeds are separately signed and verified on every platform.

- **macOS / Linux (One-line SHA-256 verified installer — clears Gatekeeper quarantine & links `vp`)**:
  ```sh
  curl -fsSL https://github.com/caichangqing1120/vivapad/releases/latest/download/install.sh | sh
  ```
- **macOS (Homebrew Cask — auto-clears Gatekeeper quarantine)**:
  ```sh
  brew install --cask https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.rb
  ```
  Or for manual `.zip` installation into `/Applications`:
  ```sh
  xattr -dr com.apple.quarantine /Applications/VivaPad.app && open /Applications/VivaPad.app
  ```
- **Windows (PowerShell one-liner or Scoop — zero SmartScreen prompt & auto-registers `vp` CLI)**:
  ```powershell
  irm https://github.com/caichangqing1120/vivapad/releases/latest/download/install.ps1 | iex
  # Or via Scoop:
  scoop install https://github.com/caichangqing1120/vivapad/releases/latest/download/vivapad.json
  ```
  If using the NSIS `-setup.exe` installer and SmartScreen displays a warning, click **More info** → **Run anyway**.
- **Linux**: Install the `.deb` package with:
  ```sh
  sudo apt install ./vivapad_*.deb
  ```

When saving an already-open protected file (for example `/etc/hosts`), VivaPad asks the OS to authorize that one write. Canceling authorization keeps the edited tab unsaved; a file changed externally or explicitly marked read-only is never overwritten by this path. On Windows, **File → Open as Administrator** opens the saved current file in a separate elevated window. Save any unsaved edits first; they are not copied into that window.

**Files without an extension** (such as `hosts`): On macOS, the packaged app registers as an alternate editor for `public.data`; use Finder **Get Info → Open with → VivaPad → Change All** to choose it. This macOS type also covers other unrecognized files, including binary data, so set it as the default only if that broad association is intended. On Windows, launch VivaPad once to register a per-user Open With candidate, then right-click the file and choose **Open with → Choose another app → VivaPad → Always**. Registration does not replace an existing default automatically. A portable executable moved to a different path must be launched again to refresh its command.

**Updates** can use the Stable or Beta channel under **Settings → Preferences → About & Updates**. The installed build's channel is selected by default. Each channel uses its own signed feed and public key. Within a channel VivaPad prefers a binary delta and falls back to the verified full package; switching channels always downloads the full package and requires separate confirmation if the target version is older. Automatic updates are opt-in: they check after five seconds and hourly, download an available update, then ask before installing and restarting. Unsaved tabs must be saved or explicitly discarded through the existing close confirmation; canceling keeps the current session. Linux `.deb` installations continue to use the system package manager.

## Build & Package

Requires **Go 1.26+** and the platform prerequisites documented by Viva.

```sh
# Run from source
go run ./cmd/vivapad
go run ./cmd/vivapad path/to/file.txt

# Run tests
go test ./... -count=1

# Package macOS .app (unsigned local build)
go tool viva package --no-sign
go run ./tools/macfiletypes -app build/VivaPad.app # before signing the bundle
```

```sh
# Install vp from Settings → Preferences → General → Install vp (auto-configures PATH)
vp main.go:42:10         # Open file at line 42, column 10 in running instance
vp --diff old.json new.json
git status | vp -        # Open piped stdin in a new tab
vp --json payload.json   # Pretty-open structured JSON
```

Cross-platform CI (`ci.yml`) runs fast sharded race tests, native platform checks, and headless UI preview verification (`VIVAPAD_UI_PREVIEW_DIR`), while `package-check.yml` and `release.yml` build signed-feed desktop packages for **macOS** (`.app` / `.zip`), **Windows** (`.exe` NSIS installer & portable `.zip`), and **Linux** (`.deb` / `.tar.gz`).

Each published build must include its actual changes in `release-notes/<version>.md` (for example `0.1.0-beta.5.md` or `v0.1.1.md`), with Chinese first and English second and changes grouped under Features, Improvements, Fixes, or other applicable categories. The release workflows validate this file and use it as the GitHub release description.

## License

VivaPad is licensed under the **[Apache License 2.0](LICENSE)**.

Third-party libraries and assets remain subject to their respective open-source licenses (including [Viva](https://github.com/vivaui/viva) and Go standard/extended libraries declared in `go.mod`).
