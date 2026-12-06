//go:build !vivapad_debug

package main

func (state *model) handleDebugCrashCommand(string) bool {
	return false
}
