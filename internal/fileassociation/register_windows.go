package fileassociation

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func Register() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	changed, err := cleanupLegacyAt(registry.CURRENT_USER, "")
	if err != nil {
		return err
	}
	if isInstalledExecutable(program) {
		ctxChanged, err := writeEntriesIfChanged(registry.CURRENT_USER, "", explorerContextEntries(program))
		if err != nil {
			return err
		}
		appChanged, err := writeEntriesIfChanged(registry.CURRENT_USER, "", applicationEntries(program))
		if err != nil {
			return err
		}
		changed = changed || ctxChanged || appChanged
	}
	if changed {
		return notifyShellAssociationsChanged()
	}
	return nil
}

// Unregister removes VivaPad's runtime Explorer context-menu, Applications
// registration, and any legacy polluted OpenWithProgids entries from HKCU.
func Unregister() error {
	changed, err := unregisterAt(registry.CURRENT_USER, "")
	if err != nil {
		return err
	}
	if changed {
		return notifyShellAssociationsChanged()
	}
	return nil
}

func unregisterAt(root registry.Key, prefix string) (bool, error) {
	legacyChanged, err := cleanupLegacyAt(root, prefix)
	if err != nil {
		return legacyChanged, err
	}
	removed, err := deleteKeyTrees(root, prefix, unregisterKeyTrees())
	if err != nil {
		return legacyChanged || removed, err
	}
	return legacyChanged || removed, nil
}

func notifyShellAssociationsChanged() error {
	windowShell := windows.NewLazySystemDLL("shell32.dll")
	changeNotify := windowShell.NewProc("SHChangeNotify")
	if err := changeNotify.Find(); err != nil {
		return err
	}
	changeNotify.Call(0x08000000, 0, 0, 0)
	return nil
}

func joinRegistryPath(prefix, path string) string {
	if prefix == "" {
		return path
	}
	return prefix + `\` + path
}

func writeEntriesIfChanged(root registry.Key, prefix string, entries []entry) (bool, error) {
	changed := false
	for _, item := range entries {
		fullPath := joinRegistryPath(prefix, item.Path)
		if key, err := registry.OpenKey(root, fullPath, registry.QUERY_VALUE); err == nil {
			existing, _, valErr := key.GetStringValue(item.Name)
			_ = key.Close()
			if valErr == nil && existing == item.Value {
				continue
			}
		}
		key, _, err := registry.CreateKey(root, fullPath, registry.SET_VALUE)
		if err != nil {
			return changed, err
		}
		err = key.SetStringValue(item.Name, item.Value)
		closeErr := key.Close()
		if err != nil {
			return changed, err
		}
		if closeErr != nil {
			return changed, closeErr
		}
		changed = true
	}
	return changed, nil
}

func cleanupLegacyAt(root registry.Key, prefix string) (bool, error) {
	valsChanged, err := deleteValues(root, prefix, legacyCleanupValues())
	if err != nil {
		return valsChanged, err
	}
	keysChanged, err := deleteKeyTrees(root, prefix, legacyCleanupKeyTrees())
	if err != nil {
		return valsChanged || keysChanged, err
	}
	return valsChanged || keysChanged, nil
}

func deleteValues(root registry.Key, prefix string, values []entry) (bool, error) {
	changed := false
	for _, item := range values {
		fullPath := joinRegistryPath(prefix, item.Path)
		key, err := registry.OpenKey(root, fullPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return changed, err
		}
		delErr := key.DeleteValue(item.Name)
		closeErr := key.Close()
		if delErr != nil {
			if errors.Is(delErr, registry.ErrNotExist) {
				continue
			}
			return changed, delErr
		}
		if closeErr != nil {
			return changed, closeErr
		}
		changed = true
	}
	return changed, nil
}

func deleteKeyTrees(root registry.Key, prefix string, keys []string) (bool, error) {
	changed := false
	for _, path := range keys {
		fullPath := joinRegistryPath(prefix, path)
		key, err := registry.OpenKey(root, fullPath, registry.QUERY_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return changed, err
		}
		stat, statErr := key.Stat()
		_ = key.Close()
		if statErr == nil && stat.SubKeyCount > 0 {
			continue
		}
		if err := registry.DeleteKey(root, fullPath); err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return changed, err
		}
		changed = true
	}
	return changed, nil
}
