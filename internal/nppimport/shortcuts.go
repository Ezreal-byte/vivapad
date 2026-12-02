package nppimport

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"vivapad/internal/macro"
	"vivapad/internal/runcommand"
	"vivapad/internal/shortcuts"
)

type nppBinding struct {
	Name  string `xml:"name,attr"`
	ID    int    `xml:"id,attr"`
	Ctrl  string `xml:"Ctrl,attr"`
	Alt   string `xml:"Alt,attr"`
	Shift string `xml:"Shift,attr"`
	Win   string `xml:"Win,attr"`
	Cmd   string `xml:"Cmd,attr"`
	Meta  string `xml:"Meta,attr"`
	Key   int    `xml:"Key,attr"`
}

type nppAction struct {
	Type    int    `xml:"type,attr"`
	Message int    `xml:"message,attr"`
	WParam  int64  `xml:"wParam,attr"`
	LParam  int64  `xml:"lParam,attr"`
	SParam  string `xml:"sParam,attr"`
}

type nppMacro struct {
	nppBinding
	Actions []nppAction `xml:"Action"`
}
type nppRun struct {
	nppBinding
	Text string `xml:",chardata"`
}

// Deliberately small, exact name aliases, checked against shortcuts.Defaults.
// IDs are the stable menuCmdID.h constants; no substring/fuzzy matching of
// executable or command names is performed.
var commandNames = map[string]string{
	"new": "New", "open": "Open...", "open...": "Open...",
	"save": "Save", "save as": "Save As...", "save as...": "Save As...", "close": "Close",
	"find": "Find...", "find...": "Find...", "replace": "Replace...", "replace...": "Replace...",
	"go to": "Go to Line...", "go to...": "Go to Line...", "go to line": "Go to Line...", "go to line...": "Go to Line...",
	"duplicate line": "Duplicate Line", "delete line": "Delete Line",
	"comment": "Toggle Single Line Comment", "single line comment": "Toggle Single Line Comment", "toggle single line comment": "Toggle Single Line Comment",
	"find next": "Find Next", "find previous": "Find Previous", "find in files": "Find in Files...", "find in files...": "Find in Files...",
	"indent lines": "Indent Lines", "unindent lines": "Unindent Lines", "lowercase": "lowercase", "uppercase": "UPPERCASE",
	"undo": "Undo", "redo": "Redo", "copy": "Copy", "cut": "Cut", "paste": "Paste", "select all": "Select All",
}

var commandIDs = map[int]string{
	41001: "New", 41002: "Open...", 41003: "Close", 41006: "Save", 41008: "Save As...",
	42010: "Duplicate Line", 43001: "Find...", 43002: "Find Next", 43003: "Replace...", 43004: "Go to Line...",
}

// VK OEM punctuation assumes the common US layout. That assumption is reported
// in the item's Reason; scan codes and arbitrary Unicode are not VK values.
func virtualKey(vk int) string {
	if vk >= 0x41 && vk <= 0x5a || vk >= 0x30 && vk <= 0x39 {
		return string(rune(vk))
	}
	if vk >= 0x70 && vk <= 0x7b {
		return "F" + strconv.Itoa(vk-0x6f)
	}
	return map[int]string{0x09: "Tab", 0x0d: "Enter", 0x1b: "Escape", 0x20: "Space", 0x21: "PageUp", 0x22: "PageDown", 0x23: "End", 0x24: "Home", 0x25: "Left", 0x26: "Up", 0x27: "Right", 0x28: "Down", 0x2d: "Insert", 0x2e: "Delete", 0xba: ";", 0xbb: "=", 0xbc: ",", 0xbd: "-", 0xbe: ".", 0xbf: "/", 0xc0: "`", 0xdb: "[", 0xdc: "\\", 0xdd: "]", 0xde: "'"}[vk]
}

func chordFrom(b nppBinding) (shortcuts.Chord, string, error) {
	var chord shortcuts.Chord
	for _, v := range []string{b.Win, b.Cmd, b.Meta} {
		if v == "" {
			continue
		}
		enabled, ok := yesNo(v)
		if !ok || enabled {
			return chord, "", fmt.Errorf("Win/Cmd/Meta modifier has no portable counterpart")
		}
	}
	for _, v := range []struct {
		value string
		flag  shortcuts.Modifiers
	}{{b.Ctrl, shortcuts.Primary}, {b.Alt, shortcuts.Alt}, {b.Shift, shortcuts.Shift}} {
		if v.value == "" {
			continue
		}
		enabled, ok := yesNo(v.value)
		if !ok {
			return chord, "", fmt.Errorf("invalid modifier value")
		}
		if enabled {
			chord.Modifiers |= v.flag
		}
	}
	if b.Key == 0 {
		return shortcuts.Chord{}, "unassigned shortcut", nil
	}
	chord.Key = virtualKey(b.Key)
	if chord.Key == "" {
		return chord, "", fmt.Errorf("unsupported Win32 virtual key %d", b.Key)
	}
	if !chord.Valid() {
		return chord, "", fmt.Errorf("%s cannot be represented by shortcuts.Chord.Valid()", chord.Key)
	}
	if b.Key >= 0xba {
		return chord, "OEM punctuation mapped using US keyboard layout", nil
	}
	return chord, "", nil
}

func physicalEqual(a, b shortcuts.Chord) bool {
	if a.Empty() || b.Empty() {
		return false
	}
	canonical := func(c shortcuts.Chord) shortcuts.Chord {
		if c.Modifiers&shortcuts.Control != 0 {
			c.Modifiers = (c.Modifiers &^ shortcuts.Control) | shortcuts.Primary
		}
		return c
	}
	return canonical(a) == canonical(b)
}

func (p *Plan) loadShortcuts(data []byte, platform string) error {
	var doc struct {
		Internal []nppBinding `xml:"InternalCommands>Command"`
		Macros   []nppMacro   `xml:"Macros>Macro"`
		Runs     []nppRun     `xml:"UserDefinedCommands>Command"`
	}
	if err := decodeXML(data, &doc); err != nil {
		return err
	}
	// Notepad++ 8.5.3+ recognizes numeric entities in shortcuts only when
	// they have exactly two hex digits and denote ASCII. Other numeric
	// entities are literal text. Validate original XML first, then protect
	// those literals from encoding/xml's broader entity interpretation.
	// https://npp-user-manual.org/docs/config-files/#shortcutsxml-encoding-and-entities
	protected := nppNumericEntity.ReplaceAllStringFunc(string(data), func(entity string) string {
		if strings.HasPrefix(entity, "&#x") && len(entity) == 6 {
			n, err := strconv.ParseUint(entity[3:5], 16, 8)
			if err == nil && n > 0 && n < 128 {
				return entity
			}
		}
		return "&amp;" + entity[1:]
	})
	if protected != string(data) {
		doc.Internal = nil
		doc.Macros = nil
		doc.Runs = nil
		if err := decodeXML([]byte(protected), &doc); err != nil {
			return err
		}
	}
	catalog := map[string]shortcuts.Command{}
	for _, c := range shortcuts.Defaults() {
		catalog[c.ID] = c
	}
	for _, b := range doc.Internal {
		id := commandNames[strings.ToLower(strings.TrimSpace(b.Name))]
		if id == "" && b.Name == "" {
			id = commandIDs[b.ID]
		}
		name := b.Name
		if name == "" {
			name = fmt.Sprintf("command id=%d", b.ID)
		}
		c, ok := catalog[id]
		if !ok {
			p.item(Shortcut, name, Unsupported, "no verified VivaPad command mapping for "+name)
			continue
		}
		chord, reason, err := chordFrom(b)
		if err != nil {
			p.item(Shortcut, name, Skipped, err.Error())
			continue
		}
		if c.Fixed {
			p.item(Shortcut, name, Unsupported, "native text-input binding is fixed and cannot be overridden")
			continue
		}
		status := Importable
		for _, prior := range p.Shortcuts {
			if prior.CommandID == id || physicalEqual(prior.Chord, chord) {
				reason = joinReason(reason, "conflicts within import batch with "+prior.CommandID)
				status = Degraded
			}
		}
		for _, other := range shortcuts.Defaults() {
			if other.ID == id {
				continue
			}
			for _, key := range append([]shortcuts.Chord{other.Default}, other.Aliases...) {
				if physicalEqual(key, chord) {
					reason = joinReason(reason, "conflicts with default "+other.ID)
					status = Degraded
					break
				}
			}
		}
		if reason != "" && !chord.Empty() {
			status = Degraded
		}
		p.Shortcuts = append(p.Shortcuts, ShortcutOverride{id, chord})
		p.item(Shortcut, name, status, reason)
	}
	macroNames := map[string]bool{}
	for _, m := range doc.Macros {
		item := macro.Named{Name: strings.TrimSpace(m.Name)}
		var err error
		for _, action := range m.Actions {
			var step macro.Step
			step, err = macroAction(action)
			if err != nil {
				break
			}
			item.Steps = append(item.Steps, step)
		}
		if err == nil {
			err = macro.ValidateNamed([]macro.Named{item})
		}
		if err == nil {
			err = macroStorageSize([]macro.Named{item})
		}
		if err != nil {
			p.item(Macro, m.Name, Unsupported, err.Error())
			continue
		}
		reason := ""
		if macroNames[strings.ToLower(item.Name)] {
			reason = "duplicate macro name; Apply conflict policy required"
		}
		macroNames[strings.ToLower(item.Name)] = true
		if m.Key != 0 {
			reason = joinReason(reason, "macro shortcut is not imported; named macro remains available for playback")
		}
		status := Importable
		if reason != "" {
			status = Degraded
		}
		p.Macros = append(p.Macros, item)
		p.item(Macro, m.Name, status, reason)
	}
	runNames := map[string]bool{}
	for _, r := range doc.Runs {
		item := runcommand.Named{Name: strings.TrimSpace(r.Name), Template: strings.TrimSpace(r.Text)}
		reason, err := validateRun(item, platform)
		if err != nil {
			p.item(RunCommand, r.Name, Unsupported, err.Error())
			continue
		}
		if len(p.RunCommands) >= 64 {
			p.item(RunCommand, r.Name, Unsupported, "at most 64 Run commands are supported")
			continue
		}
		if runNames[strings.ToLower(item.Name)] {
			reason = joinReason(reason, "duplicate Run command name; Apply conflict policy required")
		}
		runNames[strings.ToLower(item.Name)] = true
		if r.Key != 0 {
			reason = joinReason(reason, "Run shortcut is not imported; command remains available in Run menu")
		}
		status := Importable
		if reason != "" {
			status = Degraded
		}
		p.RunCommands = append(p.RunCommands, item)
		p.item(RunCommand, r.Name, status, reason)
	}
	return nil
}

func joinReason(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// Only parameter-free basic editing actions and exact text replacement are
// accepted. A single unknown/parameterized action rejects the entire macro.
// Scintilla IDs: https://www.scintilla.org/ScintillaDoc.html
func macroAction(a nppAction) (macro.Step, error) {
	bad := func() (macro.Step, error) {
		return macro.Step{}, fmt.Errorf("unsupported macro action type=%d message=%d wParam=%d lParam=%d", a.Type, a.Message, a.WParam, a.LParam)
	}
	if a.Type == 1 && a.Message == 2170 && a.WParam == 0 && a.LParam == 0 && !strings.ContainsRune(a.SParam, 0) {
		return macro.Step{Kind: macro.TextStep, TextKind: app.TextInsert, Text: strings.ReplaceAll(strings.ReplaceAll(a.SParam, "\r\n", "\n"), "\r", "\n")}, nil
	}
	if a.Type != 0 || a.WParam != 0 || a.LParam != 0 || a.SParam != "" {
		return bad()
	}
	if command, ok := map[int]app.TextCommand{
		2304: app.TextMoveLeft, 2305: app.TextMoveLeftAndModifySelection, 2306: app.TextMoveRight, 2307: app.TextMoveRightAndModifySelection,
		2308: app.TextMoveWordLeft, 2309: app.TextMoveWordLeftAndModifySelection, 2310: app.TextMoveWordRight, 2311: app.TextMoveWordRightAndModifySelection,
		2312: app.TextMoveLineStart, 2313: app.TextMoveLineStartAndModifySelection, 2314: app.TextMoveLineEnd, 2315: app.TextMoveLineEndAndModifySelection,
		2316: app.TextMoveDocumentStart, 2317: app.TextMoveDocumentStartAndModifySelection, 2318: app.TextMoveDocumentEnd, 2319: app.TextMoveDocumentEndAndModifySelection,
		2326: app.TextDeleteBackward, 2395: app.TextDeleteToLineStart, 2396: app.TextDeleteToLineEnd,
	}[a.Message]; ok {
		return macro.Step{Kind: macro.TextStep, TextKind: app.TextCommandEvent, Command: command}, nil
	}
	switch a.Message {
	case 2327:
		return macro.Step{Kind: macro.CodeStep, Code: components.CodeEditorInsertTab}, nil
	case 2328:
		return macro.Step{Kind: macro.CodeStep, Code: components.CodeEditorOutdent}, nil
	case 2329:
		return macro.Step{Kind: macro.TextStep, TextKind: app.TextInsert, Text: "\n"}, nil
	case 2338:
		return macro.Step{Kind: macro.LineStep, Line: "Delete Line"}, nil
	case 2404:
		return macro.Step{Kind: macro.LineStep, Line: "Duplicate Line"}, nil
	}
	return bad()
}

var runVariable = regexp.MustCompile(`\$\(([^)]*)\)`)
var environmentVariable = regexp.MustCompile(`%[\pL\pN_][\pL\pN_.()-]*%`)
var nppNumericEntity = regexp.MustCompile(`&#(?:x[0-9a-fA-F]+|[0-9]+);`)

func validateRun(item runcommand.Named, platform string) (string, error) {
	if err := runcommand.ValidateNamed([]runcommand.Named{item}); err != nil {
		return "", err
	}
	reason := ""
	for _, match := range runVariable.FindAllStringSubmatch(item.Template, -1) {
		switch match[1] {
		case "FULL_CURRENT_PATH", "CURRENT_DIRECTORY", "FILE_NAME", "NAME_PART", "EXT_PART", "CURRENT_WORD", "CURRENT_LINE", "CURRENT_COLUMN", "CURRENT_LINESTR":
		case "NPP_DIRECTORY", "NPP_FULL_FILE_PATH":
			reason = joinReason(reason, match[1]+" refers to VivaPad executable instead of Notepad++")
		default:
			return "", fmt.Errorf("unsupported Run variable %s", match[0])
		}
	}
	if strings.Contains(runVariable.ReplaceAllString(item.Template, ""), "$(") {
		return "", fmt.Errorf("unterminated Run variable")
	}
	if platform != "windows" && (environmentVariable.MatchString(item.Template) || strings.Contains(item.Template, `:\`) || strings.Contains(strings.ToLower(item.Template), ".exe")) {
		return "", fmt.Errorf("Windows executable/path/environment is not portable to %s", platform)
	}
	// shlex and CreateProcess quoting differ for backslashes even on Windows.
	if strings.Contains(item.Template, `\`) {
		return "", fmt.Errorf("Windows backslash quoting requires manual conversion to Run template syntax")
	}
	if strings.ContainsAny(item.Template, "|&<>") {
		return "", fmt.Errorf("shell operators are not supported by Run's direct execution")
	}
	return reason, nil
}
