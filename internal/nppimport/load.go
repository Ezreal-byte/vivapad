package nppimport

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const MaxFileBytes = 4 << 20

// LoadOptions allows deterministic path tests on every host. PathAccessible
// defaults to os.Stat; it must be a read-only predicate. Platform defaults to
// runtime.GOOS. It controls session-path syntax, not source-directory syntax.
type LoadOptions struct {
	Platform       string
	PathAccessible func(string) bool
}

func Detect() []string { return detect(runtime.GOOS, os.Getenv("APPDATA")) }

func detect(platform, appdata string) []string {
	if platform != "windows" || appdata == "" {
		return nil
	}
	dir := filepath.Join(appdata, "Notepad++")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	return []string{dir}
}

func Load(dir string) (*Plan, error) { return LoadWithOptions(dir, LoadOptions{}) }

func LoadWithOptions(dir string, opts LoadOptions) (*Plan, error) {
	if opts.Platform == "" {
		opts.Platform = runtime.GOOS
	}
	if opts.Platform != "windows" && opts.Platform != "linux" && opts.Platform != "darwin" {
		return nil, fmt.Errorf("unknown platform %q", opts.Platform)
	}
	if opts.PathAccessible == nil {
		opts.PathAccessible = func(path string) bool {
			info, err := os.Stat(path)
			return err == nil && (info.Mode().IsRegular() || info.IsDir())
		}
	}
	if err := safeDirectory(dir); err != nil {
		return nil, err
	}
	// os.Root prevents following an attacker-controlled path outside this root;
	// Lstat rejects symlinks even when their targets stay inside it.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	plan := &Plan{}
	for _, name := range []string{"userDefineLang.xml", "shortcuts.xml", "config.xml", "session.xml"} {
		data, err := readSource(root, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		switch name {
		case "userDefineLang.xml":
			err = plan.loadUDLs(data)
		case "shortcuts.xml":
			err = plan.loadShortcuts(data, opts.Platform)
		case "config.xml":
			err = plan.loadPreferences(data)
		case "session.xml":
			err = plan.loadSession(data, opts)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	// Theme XMLs are discovered only in the selected directory and themes/;
	// XML attributes never determine a filesystem path.
	names, err := themeFiles(root)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := readSource(root, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if err := plan.loadTheme(name, data); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return plan, nil
}

func safeDirectory(dir string) error {
	if dir == "" {
		return fmt.Errorf("empty source directory")
	}
	for _, part := range strings.FieldsFunc(dir, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return fmt.Errorf("source directory contains traversal")
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for path := abs; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		// macOS exposes OS-owned namespace aliases (/var -> /private/var,
		// etc.) in paths returned by os.TempDir. Permit only those exact
		// ancestors; selected roots and arbitrary ancestor links still fail.
		if path != abs && info.Mode()&os.ModeSymlink != 0 && systemDirectoryAlias(path) {
			continue
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("source directory contains a symlink or non-directory: %s", path)
		}
		if filepath.Dir(path) == path {
			break
		}
	}
	return nil
}

func systemDirectoryAlias(path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	expected := map[string]string{"/var": "/private/var", "/tmp": "/private/tmp", "/etc": "/private/etc"}[path]
	if expected == "" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && resolved == expected
}

func readSource(root *os.Root, name string) ([]byte, error) {
	if !filepath.IsLocal(name) {
		return nil, fmt.Errorf("non-local source path")
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("source must be regular, not a symlink")
	}
	if info.Size() > MaxFileBytes {
		return nil, fmt.Errorf("source exceeds 4 MiB")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("source changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("source exceeds 4 MiB")
	}
	return data, nil
}

func themeFiles(root *os.Root) ([]string, error) {
	var names []string
	for _, dir := range []string{".", "themes"} {
		if dir != "." {
			info, err := root.Lstat(dir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("themes: must be a regular directory")
			}
		}
		entries, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.EqualFold(filepath.Ext(name), ".xml") {
				continue
			}
			if dir == "." {
				switch name {
				case "userDefineLang.xml", "shortcuts.xml", "config.xml", "session.xml", "langs.xml", "contextMenu.xml", "nativeLang.xml", "toolbarIcons.xml":
					continue
				}
			}
			names = append(names, filepath.Join(dir, name))
		}
	}
	sort.Strings(names)
	return names, nil
}

// XML decoding is strict, has no Entity or CharsetReader hook, and rejects
// directives (including DTDs). Consume the entire document to reject trailing
// roots/text rather than accepting a valid prefix of a malformed file.
func decodeXML(data []byte, out any) error {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	d := xml.NewDecoder(bytes.NewReader(data))
	seen, declared := false, false
	depth := 0
	for {
		token, err := d.Token()
		if err == io.EOF && seen {
			break
		}
		if err != nil {
			return err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seen {
					return fmt.Errorf("multiple XML roots")
				}
				if token.Name.Local != "NotepadPlus" || token.Name.Space != "" {
					return fmt.Errorf("expected NotepadPlus root")
				}
				seen = true
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(token)) != 0 {
				return fmt.Errorf("text outside XML root")
			}
		case xml.Comment:
		case xml.ProcInst:
			if seen || declared || token.Target != "xml" {
				return fmt.Errorf("unexpected XML processing instruction")
			}
			declared = true
		default:
			return fmt.Errorf("XML directives are not supported")
		}
	}
	return xml.NewDecoder(bytes.NewReader(data)).Decode(out)
}
