package syntax

import (
	"strings"

	"github.com/vivaui/viva/components"
)

// LineHighlightFunc highlights a single line into dst using VivaPad's CodeEditorRun format.
type LineHighlightFunc = func(language string, index int, line string, dst []components.CodeEditorRun) []components.CodeEditorRun

// LineHighlighter provides stateful per-document line highlighting bound to a mode key.
type LineHighlighter interface {
	ModeKey() string
	ForText(value string) LineHighlightFunc
}

type simpleLineHighlighter struct {
	mode string
	fn   func(value string) LineHighlightFunc
}

func (s *simpleLineHighlighter) ModeKey() string                        { return s.mode }
func (s *simpleLineHighlighter) ForText(value string) LineHighlightFunc { return s.fn(value) }

// LineHighlighterFactory constructs a fresh per-document LineHighlighter for a mode.
type LineHighlighterFactory func(mode string, shared *Highlighter) LineHighlighter

// Registry maps canonical lowercase language mode strings to stateful line highlighter factories.
type Registry struct {
	exact map[string]LineHighlighterFactory
}

var defaultRegistry = newDefaultRegistry()

// DefaultRegistry returns the shared stateful line highlighter registry.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

func newDefaultRegistry() *Registry {
	r := &Registry{exact: make(map[string]LineHighlighterFactory, 24)}
	register := func(factory LineHighlighterFactory, modes ...string) {
		for _, m := range modes {
			r.exact[strings.ToLower(m)] = factory
		}
	}
	register(func(m string, shared *Highlighter) LineHighlighter {
		h := NewGoHighlighter(shared)
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".go")
	register(func(m string, shared *Highlighter) LineHighlighter {
		h := NewJSON5Highlighter(shared)
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".json5", ".jsonc")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewInnoHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".iss")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewASN1Highlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".mib")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewKixHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".kix")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewCSoundHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".orc")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewREBOLHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".reb")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewAviSynthHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".avs")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewFreeBasicHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".bas")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewOScriptHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".osx")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewPureBasicHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".pb")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewGui4CliHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".gui")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewTxt2tagsHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".t2t")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewHollywoodHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".hws")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewVisualPrologHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".pro")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewESCRIPTHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".src")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := NewBaanCHighlighter()
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".bc")
	register(func(m string, _ *Highlighter) LineHighlighter {
		h := new(ServerPageHighlighter)
		return &simpleLineHighlighter{mode: m, fn: func(value string) LineHighlightFunc {
			return h.ForText(m, value)
		}}
	}, ".asp", ".jsp")
	register(func(m string, shared *Highlighter) LineHighlighter {
		h := NewResourceHighlighter(shared)
		return &simpleLineHighlighter{mode: m, fn: h.ForText}
	}, ".rc")
	return r
}

// Register installs or replaces a factory for mode in r.
func (r *Registry) Register(mode string, factory LineHighlighterFactory) {
	if r == nil || factory == nil {
		return
	}
	r.exact[strings.ToLower(strings.TrimSpace(mode))] = factory
}

// CanonicalModeKey returns the registry lookup key for rawMode, mapping aliases
// through LanguageByMode when registered under their canonical mode.
func (r *Registry) CanonicalModeKey(rawMode string) string {
	lower := strings.ToLower(strings.TrimSpace(rawMode))
	if lower == "" {
		return ""
	}
	if _, ok := r.exact[lower]; ok {
		return lower
	}
	if lang, ok := LanguageByMode(rawMode); ok {
		canon := strings.ToLower(lang.Mode)
		if _, exists := r.exact[canon]; exists {
			return canon
		}
	}
	if SupportsMultilineContext(rawMode) {
		return "ml:" + lower
	}
	return ""
}

// Acquire reuses current if its ModeKey matches rawMode; otherwise constructs a new
// LineHighlighter or returns nil when rawMode uses the stateless highlighter.
func (r *Registry) Acquire(rawMode string, current LineHighlighter, shared *Highlighter) LineHighlighter {
	if r == nil {
		return nil
	}
	key := r.CanonicalModeKey(rawMode)
	if key == "" {
		return nil
	}
	if current != nil && current.ModeKey() == key {
		return current
	}
	if strings.HasPrefix(key, "ml:") {
		raw := strings.TrimPrefix(key, "ml:")
		mh := NewMultilineHighlighter(raw, shared)
		return &simpleLineHighlighter{mode: key, fn: mh.ForText}
	}
	factory := r.exact[key]
	if factory == nil {
		return nil
	}
	return factory(key, shared)
}

var obscureLanguageModes = map[string]bool{
	".mms": true, // MMIXAL
	".gui": true, // Gui4Cli
	".reb": true, // REBOL
	".orc": true, // Csound
	".kix": true, // KiXtart
	".avs": true, // AviSynth
	".pro": true, // Visual Prolog
	".bas": true, // FreeBASIC
	".osx": true, // OScript
	".tab": true, // nnCrontab
	".spf": true, // nnCrontab
	".bc":  true, // BaanC
	".src": true, // ESCRIPT
	".hws": true, // Hollywood
	".pb":  true, // PureBasic
	".cir": true, // SPICE
	".sp":  true, // SPICE
	".t2t": true, // txt2tags
	".mib": true, // ASN.1
	".iss": true, // Inno Setup
	".s19": true, // S-Record
	".hex": true, // Intel HEX
	".tek": true, // Tektronix HEX
}

// IsObscureLanguageMode reports whether mode represents a legacy/niche language
// collapsed under "More Languages..." in the Language menu (while retaining
// extension auto-detection and keyword search).
func IsObscureLanguageMode(mode string) bool {
	return obscureLanguageModes[strings.ToLower(strings.TrimSpace(mode))]
}
