package nppimport

import (
	"encoding/xml"
	"strconv"
	"strings"

	"vivapad/internal/preferences"
)

type guiConfig struct {
	Name  string     `xml:"name,attr"`
	Text  string     `xml:",chardata"`
	Attrs []xml.Attr `xml:",any,attr"`
}

func (g guiConfig) attr(name string) string {
	for _, a := range g.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func yesNo(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "1":
		return true, true
	case "no", "false", "0":
		return false, true
	}
	return false, false
}

func (p *Plan) loadPreferences(data []byte) error {
	var doc struct {
		Configs []guiConfig `xml:"GUIConfigs>GUIConfig"`
	}
	if err := decodeXML(data, &doc); err != nil {
		return err
	}
	for _, g := range doc.Configs {
		addBool := func(name, value string, target **bool) {
			b, ok := yesNo(value)
			if !ok {
				p.item(Preference, name, Unsupported, "invalid boolean value")
				return
			}
			*target = &b
			p.item(Preference, name, Importable, "")
		}
		switch g.Name {
		case "ScintillaPrimaryView":
			// Published Parameters.cpp stores Wrap and lineNumberMargin as
			// attributes here. lineWrapMethod is continuation indentation
			// (default/aligned/indent), not the wrapping on/off switch.
			if value := g.attr("Wrap"); value != "" {
				addBool(g.Name+".Wrap", value, &p.Preferences.Wrap)
			}
			if value := g.attr("lineNumberMargin"); value != "" {
				switch value {
				case "show":
					value = "yes"
				case "hide":
					value = "no"
				}
				addBool(g.Name+".lineNumberMargin", value, &p.Preferences.LineNumbers)
			}
			if g.attr("lineWrapMethod") != "" {
				p.item(Preference, g.Name+".lineWrapMethod", Unsupported, "wrapped continuation indentation has no preferences.State field; Wrap alone controls wrapping")
			}
		case "Wrap":
			addBool("Wrap", g.Text, &p.Preferences.Wrap)
		case "lineWrapMethod":
			n, err := strconv.Atoi(strings.TrimSpace(g.Text))
			if err != nil || n < 0 || n > 3 {
				p.item(Preference, g.Name, Unsupported, "invalid wrap method")
				continue
			}
			b := n != 0
			p.Preferences.Wrap = &b
			p.item(Preference, g.Name, Degraded, "wrap mode mapped to a boolean; word/character/whitespace distinction is lost")
		case "TabSettings", "TabSetting":
			if size := g.attr("size"); size != "" {
				n, err := strconv.Atoi(size)
				if err != nil || n < 1 || n > 16 {
					p.item(Preference, "TabSettings.size", Unsupported, "tab width must be between 1 and 16")
				} else {
					p.Preferences.TabWidth = &n
					p.item(Preference, "TabSettings.size", Importable, "")
				}
			}
			if value := g.attr("replaceBySpace"); value != "" {
				b, ok := yesNo(value)
				if !ok {
					p.item(Preference, "TabSettings.replaceBySpace", Unsupported, "invalid boolean value")
				} else {
					mode := "tabs"
					if b {
						mode = "spaces"
					}
					p.Preferences.IndentMode = &mode
					p.item(Preference, "TabSettings.replaceBySpace", Importable, "")
				}
			}
		case "Margins":
			if value := g.attr("lineNumber"); value != "" {
				addBool("Margins.lineNumber", value, &p.Preferences.LineNumbers)
			}
		case "NewDocDefaultSettings":
			p.item(Preference, g.Name, Unsupported, "preferences.State has no default encoding or default EOL field; format/encoding are not applied")
		}
	}
	return nil
}

type widgetStyle struct {
	Name       string `xml:"name,attr"`
	FG         string `xml:"fgColor,attr"`
	BG         string `xml:"bgColor,attr"`
	ColorStyle string `xml:"colorStyle,attr"`
}

func styleIndex(name string) int {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "DEFAULT STYLE", "DEFAULT":
		return 1
	case "KEYWORD", "KEYWORDS", "INSTRUCTION WORD", "TYPE WORD":
		return 2
	case "STRING", "STRINGEOL", "CHARACTER", "STRINGRAW":
		return 3
	case "COMMENT", "COMMENT LINE", "COMMENTLINE", "COMMENT DOC", "COMMENTDOC":
		return 4
	case "NUMBER", "NUMBERS":
		return 5
	case "FUNCTION", "FUNCTION NAME":
		return 6
	}
	return -1
}

func (p *Plan) loadTheme(name string, data []byte) error {
	var doc struct {
		Lexers []struct {
			Styles []widgetStyle `xml:"WordsStyle"`
		} `xml:"LexerStyles>LexerType"`
		Globals []widgetStyle `xml:"GlobalStyles>WidgetStyle"`
	}
	if err := decodeXML(data, &doc); err != nil {
		return err
	}
	var colors preferences.StyleColors
	var reasons []string
	assign := func(index int, value string) {
		if value == "" {
			return
		}
		// Notepad++ XML uses RRGGBB, independently of Win32 COLORREF/BGR.
		color := "#" + strings.ToUpper(value)
		if len(value) != 6 {
			reasons = append(reasons, "invalid RGB color ignored")
			return
		}
		if _, ok := preferences.ParseStyleColor(color); !ok {
			reasons = append(reasons, "invalid RGB color ignored")
			return
		}
		if colors[index] != "" && colors[index] != color {
			reasons = append(reasons, "lexer-specific colors flattened; first token color retained")
			return
		}
		colors[index] = color
	}
	consume := func(style widgetStyle) {
		i := styleIndex(style.Name)
		if i < 0 {
			return
		}
		flags := 3
		if style.ColorStyle != "" {
			n, err := strconv.Atoi(style.ColorStyle)
			if err != nil || n < 0 || n > 3 {
				reasons = append(reasons, "invalid colorStyle ignored")
				return
			}
			flags = n
		}
		if flags&1 != 0 {
			assign(i, style.FG)
		}
		if flags&2 != 0 {
			if i == 1 {
				assign(0, style.BG)
			} else if style.BG != "" {
				reasons = append(reasons, "per-token backgrounds are not supported")
			}
		}
	}
	for _, s := range doc.Globals {
		consume(s)
	}
	for _, lexer := range doc.Lexers {
		for _, s := range lexer.Styles {
			consume(s)
		}
	}
	if colors == (preferences.StyleColors{}) {
		p.item(Theme, name, Unsupported, "no supported token colors")
		return nil
	}
	p.Themes = append(p.Themes, ThemeColors{name, colors})
	status := Importable
	if len(reasons) > 0 {
		status = Degraded
	}
	p.item(Theme, name, status, strings.Join(reasons, "; "))
	return nil
}
