//go:build !darwin && !windows

package main

import (
	"fmt"
	"os"
	"testing"

	"vivapad/internal/extension"
)

func TestMain(m *testing.M) {
	if handled, err := extension.HandleCommandLine(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
