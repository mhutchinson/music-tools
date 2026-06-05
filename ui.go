package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TimeSignature represents a musical time signature and its properties.
type TimeSignature struct {
	Name            string
	BeatsPerMeasure int
	Description     string
}

// Predefined time signatures.
var DefaultSignatures = []TimeSignature{
	{Name: "4/4", BeatsPerMeasure: 4, Description: "4 quarter-note beats (Common time)"},
	{Name: "3/4", BeatsPerMeasure: 3, Description: "3 quarter-note beats (Waltz time)"},
	{Name: "2/4", BeatsPerMeasure: 2, Description: "2 quarter-note beats"},
	{Name: "6/8 (compound)", BeatsPerMeasure: 2, Description: "2 dotted-quarter beats"},
	{Name: "6/8 (simple)", BeatsPerMeasure: 6, Description: "6 eighth-note beats"},
	{Name: "12/8", BeatsPerMeasure: 4, Description: "4 dotted-quarter beats"},
	{Name: "5/4", BeatsPerMeasure: 5, Description: "5 quarter-note beats (Odd meter)"},
	{Name: "7/8", BeatsPerMeasure: 7, Description: "7 eighth-note beats (Odd meter)"},
}

// Message types for Bubble Tea event loop.
type tickMsg struct {
	id int
}

type flashResetMsg struct{}

// Bubble Tea model struct.
type model struct {
	tapper       *Tapper
	signatures   []TimeSignature
	sigIndex     int
	bpm          float64
	consistency  float64
	totalTaps    int
	currentBeat  int
	tickID       int
	audioEnabled bool
	flash        bool
	lastTapTime  time.Time
}

func initialModel() model {
	return model{
		tapper:       NewTapper(16, 2500*time.Millisecond),
		signatures:   DefaultSignatures,
		sigIndex:     0,
		audioEnabled: false,
	}
}

// Init initializes the bubble tea model.
func (m model) Init() tea.Cmd {
	return nil
}

// Update handles CLI events and updates the model state.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit

		case " ":
			// Register spacebar tap
			now := time.Now()
			m.lastTapTime = now

			// Cancel any outstanding metronome ticks from previous sequence
			m.tickID++

			bpm, consistency, totalTaps := m.tapper.Tap(now)
			m.bpm = bpm
			m.consistency = consistency
			m.totalTaps = totalTaps

			sig := m.signatures[m.sigIndex]
			m.currentBeat = (totalTaps - 1) % sig.BeatsPerMeasure

			// Brief visual flash
			m.flash = true
			cmds := []tea.Cmd{flashResetCmd()}

			// Play downbeat/beat sound if audio enabled
			if m.audioEnabled {
				if m.currentBeat == 0 {
					PlaySound(soundDownbeat)
				} else {
					PlaySound(soundBeat)
				}
			}

			// If we have a valid BPM, schedule the next metronome tick
			if bpm > 0 {
				beatDuration := time.Duration(60.0 / bpm * float64(time.Second))
				cmds = append(cmds, scheduleTick(beatDuration, m.tickID))
			}

			return m, tea.Batch(cmds...)

		case "r", "R":
			m.tapper.Reset()
			m.bpm = 0
			m.consistency = 0
			m.totalTaps = 0
			m.currentBeat = 0
			m.tickID++ // Cancel pending tick loop
			m.flash = false
			return m, nil

		case "m", "M", "a", "A":
			m.audioEnabled = !m.audioEnabled
			return m, nil

		case "right", "tab":
			m.sigIndex = (m.sigIndex + 1) % len(m.signatures)
			m.currentBeat = 0
			return m, nil

		case "left", "shift+tab":
			m.sigIndex = (m.sigIndex - 1 + len(m.signatures)) % len(m.signatures)
			m.currentBeat = 0
			return m, nil

		// Direct keyboard number shortcuts for time signatures
		case "4":
			m.sigIndex = 0 // 4/4
			m.currentBeat = 0
			return m, nil
		case "3":
			m.sigIndex = 1 // 3/4
			m.currentBeat = 0
			return m, nil
		case "2":
			m.sigIndex = 2 // 2/4
			m.currentBeat = 0
			return m, nil
		case "6":
			m.sigIndex = 3 // 6/8 compound
			m.currentBeat = 0
			return m, nil
		case "5":
			m.sigIndex = 6 // 5/4
			m.currentBeat = 0
			return m, nil
		case "7":
			m.sigIndex = 7 // 7/8
			m.currentBeat = 0
			return m, nil
		}

	case tickMsg:
		// Process the metronome tick only if it matches the current sequence and BPM is valid
		if msg.id == m.tickID && m.bpm > 0 {
			beatDuration := time.Duration(60.0 / m.bpm * float64(time.Second))
			timeSinceLastTap := time.Since(m.lastTapTime)

			sig := m.signatures[m.sigIndex]

			// Only advance the beat if the user hasn't just manually tapped (debounce)
			if timeSinceLastTap >= (beatDuration * 8 / 10) {
				m.currentBeat = (m.currentBeat + 1) % sig.BeatsPerMeasure
			}

			// Play tick audio if enabled
			if m.audioEnabled {
				if m.currentBeat == 0 {
					PlaySound(soundDownbeat)
				} else {
					PlaySound(soundBeat)
				}
			}

			// Flash display
			m.flash = true

			// Schedule the next tick
			m.tickID++
			return m, tea.Batch(
				flashResetCmd(),
				scheduleTick(beatDuration, m.tickID),
			)
		}

	case flashResetMsg:
		m.flash = false
		return m, nil
	}

	return m, nil
}

// Helper commands for ticks
func scheduleTick(d time.Duration, id int) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg{id: id}
	})
}

func flashResetCmd() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg {
		return flashResetMsg{}
	})
}

// Lipgloss layout styles
var (
	primaryColor   = lipgloss.Color("#7D56F4") // Neon Indigo/Purple
	secondaryColor = lipgloss.Color("#00F0FF") // Cyan
	accentColor    = lipgloss.Color("#FF2E93") // Neon Pink
	neutralDim     = lipgloss.Color("#555555") // Muted Gray
	white          = lipgloss.Color("#FFFFFF")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(primaryColor).
			Padding(0, 3).
			MarginBottom(1)

	bpmLabelStyle = lipgloss.NewStyle().
			Foreground(neutralDim).
			Bold(true)

	sigLabelStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true)

	descStyle = lipgloss.NewStyle().
			Foreground(neutralDim).
			Italic(true)

	helpStyle = lipgloss.NewStyle().
			Foreground(neutralDim)

	bpmNumNormalStyle = lipgloss.NewStyle().
				Foreground(secondaryColor).
				Bold(true)

	bpmNumFlashStyle = lipgloss.NewStyle().
				Foreground(accentColor).
				Bold(true)

	borderNormalStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor).
				Padding(1, 4)

	borderFlashStyle = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(accentColor).
				Padding(1, 4)

	// Beat pulse indicators
	downbeatActiveStyle = lipgloss.NewStyle().
				Foreground(accentColor).
				Bold(true)

	downbeatInactiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#5F1D3D"))

	beatActiveStyle = lipgloss.NewStyle().
			Foreground(secondaryColor).
			Bold(true)

	beatInactiveStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#004C52"))
)

// View renders the CLI interface.
func (m model) View() string {
	sig := m.signatures[m.sigIndex]

	// 1. Header
	title := titleStyle.Render("🎵  BPM  TAPPER  🎵")

	// 2. BPM Display Box
	var bpmStr string
	if m.bpm == 0 {
		bpmStr = " ---.- "
	} else {
		bpmStr = fmt.Sprintf(" %5.1f ", m.bpm)
	}

	var bpmNumRendered string
	if m.flash {
		bpmNumRendered = bpmNumFlashStyle.Render(bpmStr)
	} else {
		bpmNumRendered = bpmNumNormalStyle.Render(bpmStr)
	}

	var bpmBox string
	if m.flash {
		bpmBox = borderFlashStyle.Render(fmt.Sprintf("%s\n%s", bpmNumRendered, bpmLabelStyle.Render("   BPM   ")))
	} else {
		bpmBox = borderNormalStyle.Render(fmt.Sprintf("%s\n%s", bpmNumRendered, bpmLabelStyle.Render("   BPM   ")))
	}

	// 3. Right column stats
	sigLine := fmt.Sprintf("Signature:   %s", sigLabelStyle.Render(sig.Name))
	descLine := descStyle.Render("             " + sig.Description)

	var consistencyLine string
	if len(m.tapper.taps) < 2 {
		consistencyLine = fmt.Sprintf("Consistency: %s", lipgloss.NewStyle().Foreground(neutralDim).Render("N/A"))
	} else {
		label, colorHex := ConsistencyLabel(m.consistency)
		consistencyColorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(colorHex)).Bold(true)
		consistencyLine = fmt.Sprintf("Consistency: %s (%.1f%%)", consistencyColorStyle.Render(label), m.consistency)
	}

	tapsLine := fmt.Sprintf("Total Taps:  %d", m.totalTaps)

	var audioStatus string
	if m.audioEnabled {
		audioStatus = lipgloss.NewStyle().Foreground(lipgloss.Color("#2ecc71")).Bold(true).Render("ON (Beep)")
	} else {
		audioStatus = lipgloss.NewStyle().Foreground(neutralDim).Render("OFF (Muted)")
	}
	audioLine := fmt.Sprintf("Audio Click: %s", audioStatus)

	rightCol := lipgloss.JoinVertical(
		lipgloss.Left,
		sigLine,
		descLine,
		"",
		consistencyLine,
		tapsLine,
		audioLine,
	)
	rightCol = lipgloss.NewStyle().MarginLeft(4).Render(rightCol)

	// Combine top row
	topRow := lipgloss.JoinHorizontal(
		lipgloss.Center,
		bpmBox,
		rightCol,
	)

	// 4. Beat indicator
	beatIndicator := renderBeatIndicator(m.currentBeat, sig.BeatsPerMeasure)
	beatContainer := lipgloss.NewStyle().
		MarginTop(1).
		MarginBottom(1).
		Render(beatIndicator)

	// 5. Instruction Footer
	instructions := helpStyle.Render("[Space] Tap  •  [R] Reset  •  [←/→] Signature  •  [M] Audio Click  •  [Q] Quit")
	numberShortcuts := helpStyle.Render("Shortcuts:   [4] 4/4  •  [3] 3/4  •  [2] 2/4  •  [6] 6/8 (Comp.)  •  [5] 5/4  •  [7] 7/8")

	return lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		topRow,
		"",
		"Beat Pulse:",
		beatContainer,
		"",
		instructions,
		numberShortcuts,
	) + "\n"
}

// renderBeatIndicator returns a graphical bar of the beats in the measure, highlighting the current one.
func renderBeatIndicator(currentBeat int, beatsPerMeasure int) string {
	var s string
	for i := 0; i < beatsPerMeasure; i++ {
		isActive := i == currentBeat
		isDownbeat := i == 0

		var glyph string
		if isActive {
			switch i {
			case 0: glyph = "❶"
			case 1: glyph = "❷"
			case 2: glyph = "❸"
			case 3: glyph = "❹"
			case 4: glyph = "❺"
			case 5: glyph = "❻"
			case 6: glyph = "❼"
			case 7: glyph = "❽"
			case 8: glyph = "❾"
			default: glyph = "●"
			}
		} else {
			switch i {
			case 0: glyph = "①"
			case 1: glyph = "②"
			case 2: glyph = "③"
			case 3: glyph = "④"
			case 4: glyph = "⑤"
			case 5: glyph = "⑥"
			case 6: glyph = "⑦"
			case 7: glyph = "⑧"
			case 8: glyph = "⑨"
			default: glyph = "○"
			}
		}

		if isActive {
			if isDownbeat {
				s += downbeatActiveStyle.Render(glyph) + " "
			} else {
				s += beatActiveStyle.Render(glyph) + " "
			}
		} else {
			if isDownbeat {
				s += downbeatInactiveStyle.Render(glyph) + " "
			} else {
				s += beatInactiveStyle.Render(glyph) + " "
			}
		}
	}
	return s
}
