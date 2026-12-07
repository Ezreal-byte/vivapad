package fileassociation

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func deleteTreeRecursive(root registry.Key, path string) {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	names, _ := key.ReadSubKeyNames(-1)
	_ = key.Close()
	for _, name := range names {
		deleteTreeRecursive(root, path+`\`+name)
	}
	_ = registry.DeleteKey(root, path)
}

func TestWriteEntriesIfChangedIsIdempotent(t *testing.T) {
	prefix := fmt.Sprintf(`Software\VivaPadAssociationTest%d`, os.Getpid())
	t.Cleanup(func() { deleteTreeRecursive(registry.CURRENT_USER, prefix) })

	entries := []entry{
		{Path: `Software\Classes\*\shell\VivaPad`, Value: "Edit with VivaPad"},
		{Path: `Software\Classes\*\shell\VivaPad\command`, Value: `"C:\Program Files\VivaPad\vivapad.exe" "%1"`},
	}
	changed, err := writeEntriesIfChanged(registry.CURRENT_USER, prefix, entries)
	if err != nil || !changed {
		t.Fatalf("first writeEntriesIfChanged = (%v, %v), want (true, nil)", changed, err)
	}
	changed, err = writeEntriesIfChanged(registry.CURRENT_USER, prefix, entries)
	if err != nil || changed {
		t.Fatalf("second identical writeEntriesIfChanged = (%v, %v), want (false, nil)", changed, err)
	}

	entries[1].Value = `"D:\Program Files\VivaPad\vivapad.exe" "%1"`
	changed, err = writeEntriesIfChanged(registry.CURRENT_USER, prefix, entries)
	if err != nil || !changed {
		t.Fatalf("updated writeEntriesIfChanged = (%v, %v), want (true, nil)", changed, err)
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, entries[1].Path), registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	got, _, err := key.GetStringValue("")
	if err != nil || got != entries[1].Value {
		t.Fatalf("registered command = %q, err = %v", got, err)
	}
}

func TestCleanupLegacyRemovesBatPollutionAndPreservesOtherApps(t *testing.T) {
	prefix := fmt.Sprintf(`Software\VivaPadAssociationCleanupTest%d`, os.Getpid())
	t.Cleanup(func() { deleteTreeRecursive(registry.CURRENT_USER, prefix) })

	polluted := []entry{
		{Path: `Software\Classes\dev.vivapad.app.text\shell\open\command`, Value: `"D:\VivaPad\vivapad.exe" "%1"`},
		{Path: `Software\Classes\dev.vivapad.app.noext\shell\open\command`, Value: `"D:\VivaPad\vivapad.exe" "%1"`},
		{Path: `Software\Classes\.bat\OpenWithProgids`, Name: "dev.vivapad.app.text"},
		{Path: `Software\Classes\.bat\OpenWithProgids`, Name: "other.app.progid"},
		{Path: `Software\Classes\.ps1\OpenWithProgids`, Name: "dev.vivapad.app.text"},
		{Path: `Software\Classes\.\OpenWithProgids`, Name: "dev.vivapad.app.noext"},
		{Path: `Software\Classes\Applications\vivapad.exe\SupportedTypes`, Name: ".bat"},
		{Path: `Software\Classes\Applications\vivapad.exe\SupportedTypes`, Name: ".txt"},
		{Path: `Software\Microsoft\Windows\CurrentVersion\ApplicationAssociationToasts`, Name: "dev.vivapad.app.text_.bat", Value: "0"},
		{Path: `Software\Microsoft\Windows\CurrentVersion\ApplicationAssociationToasts`, Name: "other.app_.bat", Value: "0"},
	}
	if _, err := writeEntriesIfChanged(registry.CURRENT_USER, prefix, polluted); err != nil {
		t.Fatal(err)
	}

	changed, err := cleanupLegacyAt(registry.CURRENT_USER, prefix)
	if err != nil || !changed {
		t.Fatalf("first cleanupLegacyAt = (%v, %v), want (true, nil)", changed, err)
	}
	changed, err = cleanupLegacyAt(registry.CURRENT_USER, prefix)
	if err != nil || changed {
		t.Fatalf("second cleanupLegacyAt = (%v, %v), want (false, nil)", changed, err)
	}

	// Verify dev.vivapad.app.text was removed from .bat\OpenWithProgids while other.app.progid stayed.
	batKey, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, `Software\Classes\.bat\OpenWithProgids`), registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer batKey.Close()
	if _, _, err := batKey.GetStringValue("dev.vivapad.app.text"); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("dev.vivapad.app.text still exists under .bat\\OpenWithProgids: err=%v", err)
	}
	if _, _, err := batKey.GetStringValue("other.app.progid"); err != nil {
		t.Fatalf("cleanup removed unrelated app value under .bat\\OpenWithProgids: err=%v", err)
	}

	// Verify legacy ProgID tree is deleted.
	if key, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, `Software\Classes\dev.vivapad.app.text`), registry.QUERY_VALUE); err == nil {
		_ = key.Close()
		t.Fatal("legacy ProgID key dev.vivapad.app.text still exists")
	}

	// Verify .bat was removed from SupportedTypes while .txt remained.
	supKey, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, `Software\Classes\Applications\vivapad.exe\SupportedTypes`), registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer supKey.Close()
	if _, _, err := supKey.GetStringValue(".bat"); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf(".bat still exists under SupportedTypes: err=%v", err)
	}
	if _, _, err := supKey.GetStringValue(".txt"); err != nil {
		t.Fatalf(".txt was unexpectedly removed from SupportedTypes: err=%v", err)
	}

	// Verify ApplicationAssociationToasts cleaned only VivaPad's entry.
	toastKey, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, `Software\Microsoft\Windows\CurrentVersion\ApplicationAssociationToasts`), registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer toastKey.Close()
	if _, _, err := toastKey.GetStringValue("dev.vivapad.app.text_.bat"); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("dev.vivapad.app.text_.bat still exists in ApplicationAssociationToasts: err=%v", err)
	}
	if _, _, err := toastKey.GetStringValue("other.app_.bat"); err != nil {
		t.Fatalf("cleanup removed unrelated toast value: err=%v", err)
	}
}

func TestUnregisterRemovesExplorerContextAndApplicationKeys(t *testing.T) {
	prefix := fmt.Sprintf(`Software\VivaPadAssociationUnregisterTest%d`, os.Getpid())
	t.Cleanup(func() { deleteTreeRecursive(registry.CURRENT_USER, prefix) })

	exe := `C:\Program Files\VivaPad\vivapad.exe`
	if _, err := writeEntriesIfChanged(registry.CURRENT_USER, prefix, explorerContextEntries(exe)); err != nil {
		t.Fatal(err)
	}
	if _, err := writeEntriesIfChanged(registry.CURRENT_USER, prefix, applicationEntries(exe)); err != nil {
		t.Fatal(err)
	}

	changed, err := unregisterAt(registry.CURRENT_USER, prefix)
	if err != nil || !changed {
		t.Fatalf("first unregisterAt = (%v, %v), want (true, nil)", changed, err)
	}
	changed, err = unregisterAt(registry.CURRENT_USER, prefix)
	if err != nil || changed {
		t.Fatalf("second unregisterAt = (%v, %v), want (false, nil)", changed, err)
	}
	for _, sub := range []string{`Software\Classes\*\shell\VivaPad`, `Software\Classes\Applications\vivapad.exe`} {
		if key, err := registry.OpenKey(registry.CURRENT_USER, joinRegistryPath(prefix, sub), registry.QUERY_VALUE); err == nil {
			_ = key.Close()
			t.Fatalf("key %q still exists after Unregister", sub)
		}
	}
}
