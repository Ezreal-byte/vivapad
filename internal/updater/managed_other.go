//go:build !linux

package updater

func managedByPackageManager() bool { return false }
