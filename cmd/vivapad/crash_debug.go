//go:build vivapad_debug

package main

const debugPanicCommand = "debug.panic"

func (state *model) handleDebugCrashCommand(command string) bool {
	if command == debugPanicCommand {
		panic("vivapad_debug: synthetic panic triggered via debug.panic")
	}
	return false
}
