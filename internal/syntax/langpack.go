package syntax

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/vivaui/viva/components"
)

// LanguagePack describes a pure-Go external Chroma XML lexer loaded from disk.
type LanguagePack struct {
	Name       string   `json:"name"`
	FileName   string   `json:"file_name"`
	Path       string   `json:"path"`
	Extensions []string `json:"extensions"`
	Aliases    []string `json:"aliases"`
	Mode       string   `json:"mode"`
	lexer      chroma.Lexer
}

var (
	langPackMu    sync.RWMutex
	langPacks     []LanguagePack
	langPackByExt = map[string]chroma.Lexer{}
)

// LoadLanguagePacks loads all valid Chroma XML lexer files (*.xml) from dir.
// It is pure Go with zero cgo dependencies and replaces the active loaded set.
func LoadLanguagePacks(dir string) ([]LanguagePack, []error) {
	if strings.TrimSpace(dir) == "" {
		setLoadedPacks(nil)
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			setLoadedPacks(nil)
			return nil, nil
		}
		return nil, []error{err}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	fsys := os.DirFS(dir)
	var loaded []LanguagePack
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".xml") {
			continue
		}
		pack, loadErr := loadSingleXMLPack(fsys, dir, entry.Name())
		if loadErr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", entry.Name(), loadErr))
			continue
		}
		loaded = append(loaded, pack)
	}
	setLoadedPacks(loaded)
	return loaded, errs
}

func loadSingleXMLPack(fsys fs.FS, dir, fileName string) (LanguagePack, error) {
	lex, err := chroma.NewXMLLexer(fsys, fileName)
	if err != nil {
		return LanguagePack{}, err
	}
	return buildPackMeta(filepath.Join(dir, fileName), fileName, lex), nil
}

// InstallLanguagePack validates a Chroma XML lexer file at srcPath and copies it
// into destDir/baseName, then reloads all packs in destDir.
func InstallLanguagePack(srcPath, destDir string) (LanguagePack, error) {
	if strings.TrimSpace(srcPath) == "" || strings.TrimSpace(destDir) == "" {
		return LanguagePack{}, fmt.Errorf("source path and destination directory are required")
	}
	base := filepath.Base(srcPath)
	if !strings.EqualFold(filepath.Ext(base), ".xml") {
		return LanguagePack{}, fmt.Errorf("language pack must be a Chroma .xml file")
	}
	srcDir := filepath.Dir(srcPath)
	lex, err := chroma.NewXMLLexer(os.DirFS(srcDir), base)
	if err != nil {
		return LanguagePack{}, fmt.Errorf("invalid Chroma XML lexer: %w", err)
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return LanguagePack{}, err
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return LanguagePack{}, err
	}
	dst := filepath.Join(destDir, base)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return LanguagePack{}, err
	}
	pack := buildPackMeta(dst, base, lex)
	_, _ = LoadLanguagePacks(destDir)
	return pack, nil
}

// LoadedLanguagePacks returns a snapshot of installed external Chroma XML language packs.
func LoadedLanguagePacks() []LanguagePack {
	langPackMu.RLock()
	defer langPackMu.RUnlock()
	out := make([]LanguagePack, len(langPacks))
	copy(out, langPacks)
	return out
}

// HighlightWithLanguagePack highlights line if mode matches an installed external XML pack.
func HighlightWithLanguagePack(mode, line string, dst []components.CodeEditorRun) ([]components.CodeEditorRun, bool) {
	langPackMu.RLock()
	lex := langPackByExt[strings.ToLower(strings.TrimSpace(mode))]
	langPackMu.RUnlock()
	if lex == nil {
		return dst, false
	}
	it, err := lex.Tokenise(nil, line)
	if err != nil {
		return dst, false
	}
	offset := 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		n := len(tok.Value)
		if n == 0 {
			continue
		}
		if c, ok := tokenColor(tok.Type); ok {
			dst = append(dst, components.CodeEditorRun{Start: offset, End: offset + n, Color: c})
		}
		offset += n
	}
	return dst, true
}

func setLoadedPacks(packs []LanguagePack) {
	byExt := make(map[string]chroma.Lexer, len(packs)*2)
	for _, p := range packs {
		if p.lexer == nil {
			continue
		}
		lexers.Register(p.lexer)
		if p.Mode != "" {
			byExt[strings.ToLower(p.Mode)] = p.lexer
		}
		for _, ext := range p.Extensions {
			byExt[strings.ToLower(ext)] = p.lexer
		}
		for _, alias := range p.Aliases {
			byExt["pack:"+strings.ToLower(alias)] = p.lexer
		}
	}
	langPackMu.Lock()
	langPacks = append([]LanguagePack(nil), packs...)
	langPackByExt = byExt
	langPackMu.Unlock()
}

func buildPackMeta(fullPath, fileName string, lex *chroma.RegexLexer) LanguagePack {
	cfg := lex.Config()
	var exts []string
	for _, glob := range cfg.Filenames {
		if strings.HasPrefix(glob, "*.") && !strings.ContainsAny(glob[2:], "*?[") {
			exts = append(exts, "."+strings.ToLower(glob[2:]))
		}
	}
	mode := "pack:" + strings.ToLower(strings.TrimSuffix(fileName, filepath.Ext(fileName)))
	if len(exts) > 0 {
		mode = exts[0]
	}
	return LanguagePack{
		Name:       cfg.Name,
		FileName:   fileName,
		Path:       fullPath,
		Extensions: exts,
		Aliases:    append([]string(nil), cfg.Aliases...),
		Mode:       mode,
		lexer:      chroma.Coalesce(lex),
	}
}
