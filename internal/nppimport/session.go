package nppimport

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"vivapad/internal/session"
)

// A small preserving XML tree lets LoadNPP remain the authority for all file
// metadata, encodings, marks, folds and view validation after path filtering.
type element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []element  `xml:",any"`
}

func (e *element) attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (e *element) set(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Name.Local == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

func portableAbsolute(path, platform string) bool {
	if strings.ContainsRune(path, 0) || path == "" {
		return false
	}
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return false
		}
	}
	if platform == "windows" {
		p := strings.ReplaceAll(path, `\`, "/")
		if strings.HasPrefix(p, "//") {
			parts := strings.Split(strings.TrimPrefix(p, "//"), "/")
			return len(parts) >= 2 && parts[0] != "" && parts[1] != "" && parts[0] != "?" && parts[0] != "."
		}
		return len(p) >= 3 && (p[0] >= 'A' && p[0] <= 'Z' || p[0] >= 'a' && p[0] <= 'z') && p[1] == ':' && p[2] == '/'
	}
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.Contains(path, `\`)
}

func (p *Plan) loadSession(data []byte, opts LoadOptions) error {
	var doc element
	if err := decodeXML(data, &doc); err != nil {
		return err
	}
	var state *element
	for i := range doc.Children {
		if doc.Children[i].XMLName.Local == "Session" {
			if state != nil {
				return fmt.Errorf("multiple Session elements")
			}
			state = &doc.Children[i]
		}
	}
	if state == nil {
		return fmt.Errorf("Session element is missing")
	}
	// LoadNPP exposes a path API only. This task-owned temporary is sanitized
	// source XML, never user configuration, and is removed on every exit path.
	tmp, err := os.MkdirTemp("", "vivapad-npp-import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	originals := map[string]string{}
	decisions := map[string]bool{}
	translate := func(path string) string {
		// Native paths must reach LoadNPP verbatim: cleaning them here could
		// bypass its stricter validation of FileBrowser folder paths.
		if opts.Platform == runtime.GOOS {
			originals[path] = path
			return path
		}
		// Preserve ancestry in simulated-platform tests so FileBrowser checks
		// still exercise the existing loader's path-within-root validation.
		normal := strings.ReplaceAll(path, `\`, "/")
		category := "unix"
		if opts.Platform == "windows" {
			category = "windows"
			normal = strings.ReplaceAll(normal, ":", "_drive_")
		}
		alias := filepath.Join(tmp, "paths", category, filepath.FromSlash(strings.TrimLeft(normal, "/")))
		originals[alias] = path
		return alias
	}
	accept := func(path string) bool {
		if decision, seen := decisions[path]; seen {
			return decision
		}
		decisions[path] = false
		if !portableAbsolute(path, opts.Platform) {
			p.item(Session, path, Skipped, "path is relative, unsafe, or belongs to another platform (target "+opts.Platform+")")
			return false
		}
		if !opts.PathAccessible(path) {
			p.item(Session, path, Skipped, "path is not accessible on target "+opts.Platform)
			return false
		}
		decisions[path] = true
		return true
	}
	count := 0
	subCount := 0
	for i := range state.Children {
		view := &state.Children[i]
		if view.XMLName.Local != "mainView" && view.XMLName.Local != "subView" {
			continue
		}
		active, err := strconv.Atoi(view.attr("activeIndex"))
		if view.attr("activeIndex") == "" {
			active = 0
			err = nil
		}
		if err != nil || active < 0 {
			return fmt.Errorf("invalid activeIndex")
		}
		files, activeMapped, oldIndex, keptFiles := []element{}, 0, 0, 0
		for _, entry := range view.Children {
			if entry.XMLName.Local != "File" {
				files = append(files, entry)
				continue
			}
			path := entry.attr("filename")
			if accept(path) {
				if oldIndex <= active {
					activeMapped = keptFiles
				}
				entry.set("filename", translate(path))
				files = append(files, entry)
				keptFiles++
				count++
				p.item(Session, path, Importable, "")
			}
			oldIndex++
		}
		if oldIndex > 0 && active >= oldIndex || oldIndex == 0 && active != 0 {
			return fmt.Errorf("invalid activeIndex")
		}
		view.Children = files
		view.set("activeIndex", strconv.Itoa(activeMapped))
		if view.XMLName.Local == "subView" {
			subCount = keptFiles
		}
	}
	for i := range state.Children {
		browser := &state.Children[i]
		if browser.XMLName.Local != "FileBrowser" {
			continue
		}
		var roots []element
		for _, root := range browser.Children {
			if root.XMLName.Local != "root" {
				roots = append(roots, root)
				continue
			}
			path := root.attr("foldername")
			if !accept(path) {
				for _, child := range root.Children {
					if child.XMLName.Local == "expanded" {
						childPath := child.attr("path")
						if accept(childPath) {
							p.item(Session, childPath, Skipped, "parent folder root is unavailable")
						}
					}
				}
				continue
			}
			root.set("foldername", translate(path))
			var expanded []element
			for _, child := range root.Children {
				if child.XMLName.Local != "expanded" {
					expanded = append(expanded, child)
					continue
				}
				path := child.attr("path")
				if accept(path) {
					child.set("path", translate(path))
					expanded = append(expanded, child)
				}
			}
			root.Children = expanded
			roots = append(roots, root)
			count++
			p.item(Session, path, Importable, "folder browser root")
		}
		browser.Children = roots
		if path := browser.attr("latestSelectedItem"); path != "" {
			if accept(path) && len(roots) > 0 {
				browser.set("latestSelectedItem", translate(path))
			} else {
				if decisions[path] {
					p.item(Session, path, Skipped, "selected item has no available folder root")
				}
				browser.set("latestSelectedItem", "")
			}
		}
	}
	if state.attr("activeView") == "1" && subCount == 0 {
		state.set("activeView", "0")
	}
	sanitized, err := xml.Marshal(doc)
	if err != nil {
		return err
	}
	file := filepath.Join(tmp, "session.xml")
	if err := os.WriteFile(file, sanitized, 0600); err != nil {
		return err
	}
	loaded, err := session.LoadNPP(file)
	if err != nil {
		return err
	}
	for _, files := range [][]session.NPPFile{loaded.Main, loaded.Sub} {
		for i := range files {
			files[i].Path = originals[files[i].Path]
		}
	}
	for i := range loaded.FolderRoots {
		root := &loaded.FolderRoots[i]
		root.Path = originals[root.Path]
		for j, path := range root.Expanded {
			root.Expanded[j] = originals[path]
		}
	}
	if loaded.FolderSelected != "" {
		loaded.FolderSelected = originals[loaded.FolderSelected]
	}
	if count > 0 {
		p.Session = &loaded
	}
	return nil
}
