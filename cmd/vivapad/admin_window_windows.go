//go:build windows

package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func launchVivaPadAdminWindow(paths ...string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	program, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		return err
	}
	params, err := windows.UTF16PtrFromString(administratorArguments(paths))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, program, params, nil, 1)
}

func administratorArguments(paths []string) string {
	arguments := []string{"--new-window", "--"}
	for _, path := range paths {
		arguments = append(arguments, windows.EscapeArg(path))
	}
	return strings.Join(arguments, " ")
}
