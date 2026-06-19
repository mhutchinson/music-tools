package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// Initialize low-latency synthesizer click engine
	InitAudio()

	// Initialize Bubble Tea program
	p := tea.NewProgram(initialModel())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running rhythm learning engine: %v\n", err)
		os.Exit(1)
	}
}
