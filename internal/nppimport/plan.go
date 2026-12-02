// Package nppimport builds read-only migration plans from Notepad++ XML.
// Loading never executes commands or writes application configuration. Apply
// requires an injected Writer; this package has no VivaPad directory wiring.
package nppimport

import (
	"vivapad/internal/macro"
	"vivapad/internal/preferences"
	"vivapad/internal/runcommand"
	"vivapad/internal/session"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

type Status string

const (
	Importable  Status = "Importable"
	Degraded    Status = "Degraded"
	Skipped     Status = "Skipped"
	Unsupported Status = "Unsupported"
)

type Kind string

const (
	UDL        Kind = "udl"
	Shortcut   Kind = "shortcut"
	Macro      Kind = "macro"
	RunCommand Kind = "run-command"
	Preference Kind = "preference"
	Theme      Kind = "theme"
	Session    Kind = "session"
)

type Item struct {
	Kind   Kind
	Name   string
	Status Status
	Reason string
}

type ShortcutOverride struct {
	CommandID string
	Chord     shortcuts.Chord
}

// ThemeColors is a selectable theme candidate. Colors use Style Configurator's
// order: background, foreground, keyword, string, comment, number, function.
// Empty entries are absent, so merging preserves the existing token color.
type ThemeColors struct {
	Name   string
	Colors preferences.StyleColors
}

type StylePatch struct {
	Theme  preferences.Theme
	Colors preferences.StyleColors
}

// PreferencesPatch contains only present, representable fields. In particular a
// pointer to false is different from an absent field. State currently has no
// default-encoding field; those source settings are reported as Unsupported.
type PreferencesPatch struct {
	Wrap        *bool
	TabWidth    *int
	IndentMode  *string
	LineNumbers *bool
	Styles      *StylePatch
}

func (p PreferencesPatch) Empty() bool {
	return p.Wrap == nil && p.TabWidth == nil && p.IndentMode == nil && p.LineNumbers == nil && p.Styles == nil
}

func (p PreferencesPatch) Merge(state preferences.State) preferences.State {
	if p.Wrap != nil {
		state.Wrap = *p.Wrap
	}
	if p.TabWidth != nil {
		state.TabWidth = *p.TabWidth
	}
	if p.IndentMode != nil {
		state.IndentMode = *p.IndentMode
	}
	if p.LineNumbers != nil {
		state.LineNumbers = *p.LineNumbers
	}
	if p.Styles != nil {
		colors := state.Styles.ForTheme(p.Styles.Theme)
		for i, color := range p.Styles.Colors {
			if color != "" {
				colors[i] = color
			}
		}
	}
	return state
}

// Plan payloads contain only Importable/Degraded entries. Conflicting UDL names
// and shortcut assignments remain candidates for the selected Apply policy.
// A plan is a snapshot; callers must not mutate it concurrently with Apply.
type Plan struct {
	Items       []Item
	UDLs        []syntax.UDL
	Shortcuts   []ShortcutOverride
	Macros      []macro.Named
	RunCommands []runcommand.Named
	Preferences PreferencesPatch
	Themes      []ThemeColors
	Session     *session.NPPState
}

func (p *Plan) Summary() map[Status]int {
	counts := map[Status]int{Importable: 0, Degraded: 0, Skipped: 0, Unsupported: 0}
	if p != nil {
		for _, item := range p.Items {
			counts[item.Status]++
		}
	}
	return counts
}

func (p *Plan) item(kind Kind, name string, status Status, reason string) {
	p.Items = append(p.Items, Item{kind, name, status, reason})
}

type ConflictPolicy = syntax.ConflictPolicy

const (
	ConflictSkip      = syntax.ConflictSkip
	ConflictOverwrite = syntax.ConflictOverwrite
	ConflictRename    = syntax.ConflictRename
)

// Existing is the target snapshot supplied by the future configuration adapter.
// The adapter must serialize snapshot acquisition and Apply to prevent stale
// target data. Save methods receive fully merged collections, not replacements
// containing just the imported additions.
type Existing struct {
	// ShortcutCatalog includes application and user-defined commands. Defaults remain authoritative.
	ShortcutCatalog []shortcuts.Command
	UDLs            []syntax.UDL
	Shortcuts       map[string]shortcuts.Chord
	Macros          []macro.Named
	RunCommands     []runcommand.Named
}

type ApplyOptions struct {
	Conflict ConflictPolicy
	Existing Existing
	// ThemeName selects a candidate by source-relative filename. When absent,
	// stylers.xml wins; otherwise one unique candidate is required.
	ThemeName   string
	TargetTheme preferences.Theme
}

// Writer owns durable storage. Backup MUST atomically snapshot all destinations
// before returning success. A failed Save method may have changed its own
// destination: Result therefore marks that whole step Pending (and Failed).
// Apply does not promise rollback across independent destinations.
type Writer interface {
	Backup() error
	SaveUDLs([]syntax.UDL) error
	SaveShortcuts(map[string]shortcuts.Chord) error
	SaveMacros([]macro.Named) error
	SaveRunCommands([]runcommand.Named) error
	MergePreferences(PreferencesPatch) error
	SaveSession(session.NPPState) error
}

type ApplyResult struct {
	Completed []Kind
	Pending   []Kind
	Failed    Kind
	// Resolutions records conflicts that were skipped, renamed or overwritten.
	Resolutions []Item
}
