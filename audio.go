package main

import (
	"os/exec"
	"runtime"
)

const (
	soundDownbeat = "/System/Library/Sounds/Ping.aiff"
	soundBeat     = "/System/Library/Sounds/Pop.aiff"
)

// PlaySound plays an AIFF sound file asynchronously using macOS afplay.
func PlaySound(filePath string) {
	if runtime.GOOS != "darwin" {
		return
	}
	go func() {
		// Run afplay to play the sound file.
		// Errors are ignored as audio click is best-effort.
		_ = exec.Command("afplay", filePath).Run()
	}()
}
