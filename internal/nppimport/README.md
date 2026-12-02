# Notepad++ import planning

This package reads source data and constructs a preview. It has no UI entry,
application configuration paths, command execution, or concrete configuration
writer. All fixtures in `testdata/{windows,minimal,custom}` are handwritten,
synthetic examples.

```go
plan, err := nppimport.Load(sourceDirectory)
// Display plan.Items and plan.Summary(), then obtain user confirmation.
// The future storage adapter supplies a current target snapshot and Writer.
result, err := nppimport.Apply(plan, writer, nppimport.ApplyOptions{
    Conflict: nppimport.ConflictSkip,
    Existing: targetSnapshot,
})
// On a write error, result.Completed, result.Failed and result.Pending describe
// the destination steps. result.Resolutions describes merge decisions.
```

The adapter must serialize acquisition of `Existing` and `Apply`. Collection
save methods receive merged data, including existing entries. `MergePreferences`
receives only present fields; `PreferencesPatch.Merge` preserves unrelated
settings and absent token colors. `Writer.Backup` must atomically snapshot all
destinations and return success before any save method is called. Backup failure
stops all saves. Saves stop at the first failure; there is no automatic rollback
of earlier saves. A failed destination remains pending because its writer may
have made changes before returning the error.

## Source handling

`Detect` returns an existing `%APPDATA%/Notepad++` directory only on Windows.
`LoadWithOptions` exposes a target platform and a read-only `PathAccessible`
predicate for deterministic tests. Its defaults are the host OS and `os.Stat`.

Missing files are ignored. Empty, malformed or oversized XML returns a
filename-qualified error and a nil plan, even if an earlier file parsed
successfully. Each source file is limited to 4 MiB. Traversal, selected directory
symlinks, arbitrary ancestor symlinks, source-file symlinks and linked `themes`
directories are rejected. macOS's exact OS namespace aliases `/var`, `/tmp`,
and `/etc` are allowed as ancestors, so OS-provided temporary paths work.
`os.Root` confines reads to the selected directory. Strict `encoding/xml`
parsing rejects DTDs, processing instructions inside the document, unknown
entities, trailing roots and text.

## Mappings and limitations

| Source | Result |
| --- | --- |
| `userDefineLang.xml` | UDL 2.0/2.1: union of Keywords1–8, extensions, one line-comment marker, one block-comment pair and up to eight symmetric quote pairs. Comments use `00` for line start, `01/02` for continuation/custom end (reported as lost), and `03/04` for block open/close. Delimiters use eight open/escape/close triplets, `00`–`23`. Asymmetric/alternative delimiter groups are omitted with a reason; unsupported keyword/marker characters reject the definition. |
| UDL validation | Uses exported syntax bundle validation and merge APIs, the same normalization as `SaveUDLs`; 64 languages maximum, 96-byte names, validated extensions/keywords/markers, 256 KiB target storage limit. Duplicate names/extensions are previewed as degraded candidates, then resolved during Apply. Keyword-group colors, folding, numeric patterns, operators, prefix/case-insensitive matching and custom escape rules are reported as lost where present. |
| `shortcuts.xml`: internal commands | Exact name aliases for New/Open/Save/Save As/Close, Find/Replace/Go To/Find Next/Previous/Find in Files, Duplicate/Delete/Indent/Unindent Line, Comment and case conversion. A small verified numeric menu-ID fallback handles nameless commands. All destination IDs are checked against `shortcuts.Defaults()`. Unknown commands retain their original name in an Unsupported item. Native fixed bindings such as Copy/Undo cannot be overridden. |
| Shortcut keys | Ctrl becomes `Primary`, Alt/Shift are preserved. Letters, digits, F1–F12, navigation/editing keys and common US OEM punctuation have explicit Win32 VK mappings. Every mapped chord must pass `Chord.Valid()`. Currently Left/Right/Home/End/PageUp/PageDown/Insert/Delete and modified Escape fail that API and are skipped. OEM punctuation is degraded because keyboard layout is assumed. Win/Cmd/Meta modifiers are skipped. Default and batch conflicts are reported. |
| Macros | Exact `SCI_REPLACESEL` text insertion, supported horizontal/word/line-boundary/document-boundary movement and selection, backspace, delete-to-line-start/end, Tab/BackTab, newline, delete-line and duplicate-line. Parameters must match the supported action. Any unknown action rejects the entire macro. Macro shortcuts are reported as lost. Newlines normalize to LF. Numeric XML entities follow the documented Notepad++ 8.5.3+ rules. |
| Run commands | The requested seven context variables already have identical names in `runcommand`; CURRENT_COLUMN/CURRENT_LINESTR also work. NPP_DIRECTORY/NPP_FULL_FILE_PATH are degraded because they now refer to VivaPad. Unknown variables, shell operators and unsafe backslash quoting are unsupported. Windows executable/path/environment dependencies are unsupported on other platforms. Text remains data; nothing is launched. Run shortcuts are reported as lost. |
| `config.xml` | Partial Wrap/TabWidth/IndentMode/LineNumbers patch. Supports both requested standalone fields and published `ScintillaPrimaryView` Wrap/lineNumberMargin attributes, plus TabSetting/TabSettings. Actual `lineWrapMethod=default/aligned/indent` controls continuation indentation and is unsupported; it does not switch wrapping on. The standalone numeric wrap-mode form is reduced to a boolean. Default encoding/EOL is unsupported because `preferences.State` has no such fields. |
| `stylers.xml`, root theme XML, `themes/*.xml` | RGB `#RRGGBB`, never BGR. Maps background, foreground, keyword, string, comment, number, function. Global default colors take precedence; the first supported token color wins when lexers differ. Per-token backgrounds and lexer-specific colors are reported as degraded; unknown tokens are ignored. Each file is a separate candidate. Apply prefers `stylers.xml`, or the only candidate; otherwise `ThemeName` must select one. `TargetTheme` defaults to ClassicLight. |
| `session.xml` | Foreign/relative/unsafe/missing paths are skipped individually, including FileBrowser roots and expanded paths. Reachable metadata is passed to existing `session.LoadNPP`. Native paths remain verbatim so its validation stays authoritative. Only simulated foreign-platform tests use host-absolute surrogates, restored after validation. Active indices are remapped after filtering. A private temporary XML file bridges LoadNPP's path-only API and is always removed; user configuration is never written. LoadNPP's 1 MiB session limit still applies. |

`ConflictSkip`, `ConflictOverwrite` and `ConflictRename` apply to UDLs, named
macros and Run commands. UDL extension overwrite reassigns ownership; skip/rename
retain the existing owner and remove the conflicting incoming extension. Names
are compared case-insensitively; renamed candidates reserve names used later in
the batch. Shortcut overwrite unbinds conflicting mutable commands, while fixed
bindings remain protected. Shortcuts have no meaningful renamed command/key:
`ConflictRename` skips a conflict and reports why.

Format references:

- https://npp-user-manual.org/docs/user-defined-language-system/
- https://npp-user-manual.org/docs/config-files/
- https://github.com/notepad-plus-plus/notepad-plus-plus/blob/master/PowerEditor/src/Parameters.cpp
- https://github.com/notepad-plus-plus/notepad-plus-plus/blob/master/PowerEditor/src/menuCmdID.h
- https://learn.microsoft.com/en-us/windows/win32/inputdev/virtual-key-codes
- https://www.scintilla.org/ScintillaDoc.html
