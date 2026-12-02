package nppimport

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"vivapad/internal/syntax"
)

type keywordList struct {
	Name string `xml:"name,attr"`
	Text string `xml:",chardata"`
}

type userLanguage struct {
	Name     string        `xml:"name,attr"`
	Ext      string        `xml:"ext,attr"`
	Version  string        `xml:"udlVersion,attr"`
	Keywords []keywordList `xml:"KeywordLists>Keywords"`
	Settings struct {
		Global struct {
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"Global"`
		Prefix struct {
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"Prefix"`
	} `xml:"Settings"`
}

// UDL 2.x uses Comments 00=line open, 01=continuation, 02=line close,
// 03=block open, 04=block close. Delimiters are eight open/escape/close
// triplets, 00..23. Sources:
// https://npp-user-manual.org/docs/user-defined-language-system/
// https://github.com/notepad-plus-plus/notepad-plus-plus/blob/master/PowerEditor/bin/userDefineLangs/markdown._preinstalled.udl.xml
// Never reinterpret 01/02 as block delimiters (the legacy UDL schema differs).
var numberedMarker = regexp.MustCompile(`(?:^|\s)([0-9]{2})`)

func numbered(text string) map[int][]string {
	result := map[int][]string{}
	matches := numberedMarker.FindAllStringSubmatchIndex(text, -1)
	for i, m := range matches {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		end := len(text)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		if value := strings.TrimSpace(text[m[3]:end]); value != "" {
			result[n] = append(result[n], value)
		}
	}
	return result
}

func (p *Plan) loadUDLs(data []byte) error {
	var doc struct {
		Languages []userLanguage `xml:"UserLang"`
	}
	if err := decodeXML(data, &doc); err != nil {
		return err
	}
	usedNames, usedExt := map[string]bool{}, map[string]bool{}
	for _, lang := range doc.Languages {
		u, reasons, err := convertUDL(lang)
		if err != nil {
			p.item(UDL, lang.Name, Unsupported, err.Error())
			continue
		}
		if len(p.UDLs) >= 64 {
			p.item(UDL, lang.Name, Unsupported, "at most 64 user languages are supported")
			continue
		}
		if usedNames[u.Mode()] {
			reasons = append(reasons, "name conflicts within import batch; Apply conflict policy required")
		}
		usedNames[u.Mode()] = true
		for _, ext := range u.Extensions {
			if usedExt[ext] {
				reasons = append(reasons, fmt.Sprintf("extension %q conflicts within import batch; Apply conflict policy required", ext))
			}
			usedExt[ext] = true
		}
		p.UDLs = append(p.UDLs, u)
		status := Importable
		if len(reasons) != 0 {
			status = Degraded
		}
		p.item(UDL, lang.Name, status, strings.Join(reasons, "; "))
	}
	return nil
}

func convertUDL(lang userLanguage) (syntax.UDL, []string, error) {
	u := syntax.UDL{Name: strings.TrimSpace(lang.Name), Extensions: strings.Fields(lang.Ext)}
	for i, ext := range u.Extensions {
		u.Extensions[i] = strings.TrimPrefix(strings.ToLower(ext), ".")
	}
	var reasons []string
	if lang.Version != "" && lang.Version != "2.0" && lang.Version != "2.1" {
		return u, nil, fmt.Errorf("unsupported UDL version %q", lang.Version)
	}
	for _, attr := range lang.Settings.Global.Attrs {
		if attr.Name.Local == "caseIgnored" && attr.Value == "yes" {
			reasons = append(reasons, "case-insensitive matching becomes case-sensitive")
		}
		if attr.Name.Local == "forcePureLC" && attr.Value != "0" {
			reasons = append(reasons, "line-comment position restrictions are lost")
		}
	}
	for _, attr := range lang.Settings.Prefix.Attrs {
		if attr.Value == "yes" {
			reasons = append(reasons, "keyword prefix matching becomes whole-word matching")
			break
		}
	}
	seenKeywords := map[string]bool{}
	for _, list := range lang.Keywords {
		switch {
		case len(list.Name) == 9 && strings.HasPrefix(list.Name, "Keywords") && list.Name[8] >= '1' && list.Name[8] <= '8':
			for _, word := range strings.Fields(list.Text) {
				if !seenKeywords[word] {
					u.Keywords = append(u.Keywords, word)
					seenKeywords[word] = true
				}
			}
		case list.Name == "Comments":
			m := numbered(list.Text)
			if len(m[0]) > 0 {
				u.LineComment = strings.Fields(m[0][0])[0]
			}
			if len(m[3]) > 0 {
				u.BlockStart = strings.Fields(m[3][0])[0]
			}
			if len(m[4]) > 0 {
				u.BlockEnd = strings.Fields(m[4][0])[0]
			}
			if len(m[1]) > 0 || len(m[2]) > 0 {
				reasons = append(reasons, "line-comment continuation/custom end rules are lost")
			}
			for _, n := range []int{0, 3, 4} {
				if len(m[n]) > 1 || len(m[n]) == 1 && len(strings.Fields(m[n][0])) > 1 {
					reasons = append(reasons, "additional comment delimiters are lost")
					break
				}
			}
		case list.Name == "Delimiters":
			m := numbered(list.Text)
			for i := 0; i < 24; i += 3 {
				if len(m[i]) == 0 && len(m[i+1]) == 0 && len(m[i+2]) == 0 {
					continue
				}
				if len(m[i]) != 1 || len(m[i+2]) != 1 || m[i][0] != m[i+2][0] || len(strings.Fields(m[i][0])) != 1 {
					reasons = append(reasons, fmt.Sprintf("delimiter group %d is asymmetric or has alternatives and is omitted", i/3+1))
					continue
				}
				if len(m[i+1]) != 1 || m[i+1][0] != `\` {
					reasons = append(reasons, fmt.Sprintf("delimiter group %d uses VivaPad's backslash escape rule", i/3+1))
				}
				u.Quotes = append(u.Quotes, m[i][0])
			}
		case strings.TrimSpace(list.Text) != "":
			reasons = append(reasons, "not represented: "+list.Name+" (folding, number patterns or operator highlighting)")
		}
	}
	if len(u.Keywords) > 0 {
		reasons = append(reasons, "Keywords1..8 share one keyword color; keyword-group styles are lost")
	}
	// These exports use the same normalization/validation as SaveUDLs without
	// writing a file, including the 96-byte name and extension/marker rules.
	b, err := syntax.ExportUDLBundle([]syntax.UDL{u})
	if err != nil {
		return u, nil, err
	}
	normalized, err := syntax.ParseUDLBundle(b)
	if err != nil {
		return u, nil, err
	}
	if err := storageSize(normalized, 256<<10); err != nil {
		return u, nil, err
	}
	slices.Sort(reasons)
	reasons = slices.Compact(reasons)
	return normalized[0], reasons, nil
}
