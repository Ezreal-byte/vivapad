package main

func closeFileWatcher(close func()) {
	go close()
}
