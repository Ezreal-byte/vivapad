package fileassociation

import (
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func Register() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err := writeEntries(extensionlessEntries(program)); err != nil {
		return err
	}
	if err := writeEntries(explorerContextEntries(program)); err != nil {
		return err
	}
	if err := writeEntries(devExtensionEntries(program)); err != nil {
		return err
	}
	windowShell := windows.NewLazySystemDLL("shell32.dll")
	changeNotify := windowShell.NewProc("SHChangeNotify")
	if err := changeNotify.Find(); err != nil {
		return err
	}
	changeNotify.Call(0x08000000, 0, 0, 0)
	return nil
}

func writeEntries(entries []entry) error {
	for _, entry := range entries {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, entry.Path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = key.SetStringValue(entry.Name, entry.Value)
		closeErr := key.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
