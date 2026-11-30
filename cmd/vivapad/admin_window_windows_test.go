//go:build windows

package main

import (
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

func TestAdministratorWindowPreservesFileArguments(t *testing.T) {
	paths := []string{`C:\Program Files\sample "quoted"\hosts`, `C:\temp\trailing\`}
	arguments, err := windows.DecomposeCommandLine(administratorArguments(paths))
	if err != nil {
		t.Fatal(err)
	}
	want := append([]string{"--new-window", "--"}, paths...)
	if !slices.Equal(arguments, want) {
		t.Fatalf("administrator arguments = %q, want %q", arguments, want)
	}
}
