package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	InitAudio()
	StartServer("localhost:9876")
	p := tea.NewProgram(initialModel())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running BPM tapper: %v\n", err)
		os.Exit(1)
	}
}
