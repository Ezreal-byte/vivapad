package sharepack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vivapad/internal/logfilter"
	"vivapad/internal/snippets"
	"vivapad/internal/themeimport"
)

// SchemaVersion identifies the VivaPad single-file group share pack format.
const SchemaVersion = 1

// Pack bundles themes, log filter rule sets, and code snippets into one portable
// JSON file designed for direct sharing in chat groups or Git repos.
type Pack struct {
	SchemaVersion int                 `json:"schema_version"`
	Name          string              `json:"name"`
	Author        string              `json:"author,omitempty"`
	Description   string              `json:"description,omitempty"`
	CreatedAt     string              `json:"created_at,omitempty"`
	Themes        []themeimport.Theme `json:"themes,omitempty"`
	LogRuleSets   []logfilter.RuleSet `json:"log_rule_sets,omitempty"`
	Snippets      []snippets.Snippet  `json:"snippets,omitempty"`
}

// Summary reports item counts inside a Pack.
type Summary struct {
	Themes      int
	LogRuleSets int
	Snippets    int
}

// Total returns the total number of bundled artifacts.
func (s Summary) Total() int {
	return s.Themes + s.LogRuleSets + s.Snippets
}

// Count returns item counts for p.
func (p Pack) Count() Summary {
	return Summary{
		Themes:      len(p.Themes),
		LogRuleSets: len(p.LogRuleSets),
		Snippets:    len(p.Snippets),
	}
}

// Marshal encodes p into pretty-printed JSON with normalized schema metadata.
func Marshal(p Pack) ([]byte, error) {
	if p.SchemaVersion == 0 {
		p.SchemaVersion = SchemaVersion
	}
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "VivaPad Share Pack"
	}
	if p.CreatedAt == "" {
		p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if p.Count().Total() == 0 {
		return nil, errors.New("share pack is empty: select at least one theme, rule set, or snippet")
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Parse validates and decodes a Pack JSON payload.
func Parse(raw []byte) (Pack, error) {
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return Pack{}, fmt.Errorf("invalid share pack JSON: %w", err)
	}
	if p.SchemaVersion > SchemaVersion {
		return Pack{}, fmt.Errorf("unsupported share pack schema_version %d (max %d)", p.SchemaVersion, SchemaVersion)
	}
	if p.Count().Total() == 0 {
		return Pack{}, errors.New("share pack contains no themes, rule sets, or snippets")
	}
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "Imported Share Pack"
	}
	return p, nil
}

// SaveFile writes p to path with 0600 permissions.
func SaveFile(path string, p Pack) error {
	data, err := Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// LoadFile reads and parses a Pack JSON file from path.
func LoadFile(path string) (Pack, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Pack{}, err
	}
	return Parse(raw)
}

// SyncPointer persists a custom serverless sync directory (iCloud / OneDrive / Git folder).
type SyncPointer struct {
	ConfigDir string `json:"config_dir"`
}

const syncPointerFile = "sync-pointer.json"

// ResolveConfigDir returns the effective VivaPad config directory following precedence:
// 1) VIVAPAD_CONFIG_DIR env var; 2) defaultDir/sync-pointer.json if pointing to an accessible path;
// 3) defaultDir.
func ResolveConfigDir(defaultDir string) string {
	if env := strings.TrimSpace(os.Getenv("VIVAPAD_CONFIG_DIR")); env != "" {
		return filepath.Clean(env)
	}
	if defaultDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(defaultDir, syncPointerFile))
	if err != nil {
		return defaultDir
	}
	var ptr SyncPointer
	if json.Unmarshal(raw, &ptr) != nil || strings.TrimSpace(ptr.ConfigDir) == "" {
		return defaultDir
	}
	return filepath.Clean(ptr.ConfigDir)
}

// SetSyncConfigDir stores customDir in defaultDir/sync-pointer.json (passing "" resets to default).
func SetSyncConfigDir(defaultDir, customDir string) error {
	if defaultDir == "" {
		return errors.New("default config directory unavailable")
	}
	pointerPath := filepath.Join(defaultDir, syncPointerFile)
	trimmed := strings.TrimSpace(customDir)
	if trimmed == "" {
		if err := os.Remove(pointerPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	clean := filepath.Clean(trimmed)
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(SyncPointer{ConfigDir: clean}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pointerPath, append(data, '\n'), 0o600)
}
