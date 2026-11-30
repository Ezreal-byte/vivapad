//go:build !windows

package main

import "errors"

func launchVivaPadAdminWindow(...string) error {
	return errors.New("administrator window is only available on Windows")
}
