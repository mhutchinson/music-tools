package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type uiScreen int

const (
	screenDeviceSelect uiScreen = iota
	screenMainGame
)

type stateUpdateMsg struct{}

type uiModel struct {
	engine         *Engine
	state          EngineState
	midiDevices    []string
	midiSelIndex   int
	screen         uiScreen
	selectedDevice string
	err            error
	lastUpdate     time.Time
}

func initialModel() uiModel {
	// Re-scan MIDI devices
	devices := ListMidiDevices()
	devices = append(devices, "Keyboard Only (Use Space, F, J)")

	m := uiModel{
		midiDevices:  devices,
		midiSelIndex: 0,
		screen:       screenDeviceSelect,
	}

	return m
}

func (m uiModel) Init() tea.Cmd {
	return nil
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			// Clean up MIDI on quit
			StopMidiListener()
			if m.engine != nil {
				m.engine.Stop()
			}
			CloseMidiDriver()
			return m, tea.Quit

		case "esc":
			if m.screen == screenMainGame {
				// Go back to device selection
				StopMidiListener()
				m.engine.Stop()
				m.screen = screenDeviceSelect
				m.midiDevices = ListMidiDevices()
				m.midiDevices = append(m.midiDevices, "Keyboard Only (Use Space, F, J)")
				m.midiSelIndex = 0
				m.engine = nil
				return m, nil
			}
		}

		if m.screen == screenDeviceSelect {
			switch msg.String() {
			case "up", "k":
				if m.midiSelIndex > 0 {
					m.midiSelIndex--
				}
			case "down", "j":
				if m.midiSelIndex < len(m.midiDevices)-1 {
					m.midiSelIndex++
				}
			case "r", "R":
				// Re-detect MIDI devices
				m.midiDevices = ListMidiDevices()
				m.midiDevices = append(m.midiDevices, "Keyboard Only (Use Space, F, J)")
				if m.midiSelIndex >= len(m.midiDevices) {
					m.midiSelIndex = len(m.midiDevices) - 1
				}
			case "enter":
				selDev := m.midiDevices[m.midiSelIndex]
				m.selectedDevice = selDev

				// Create game engine
				m.engine = NewEngine()

				// If not keyboard-only, start MIDI listener
				if m.midiSelIndex < len(m.midiDevices)-1 {
					err := StartMidiListener(selDev, func(voice VoiceType, ts time.Time) {
						m.engine.RegisterHit(voice, ts)
					})
					if err != nil {
						m.err = err
						return m, nil
					}
				}

				m.engine.Start()
				m.state = m.engine.GetState()
				m.screen = screenMainGame

				return m, m.listenEngine()
			}
		} else if m.screen == screenMainGame {
			// Game screen keyboard inputs
			switch msg.String() {
			case " ": // Foot (Kick)
				m.engine.RegisterHit(VoiceFoot, time.Now())
			case "f", "d": // Left Hand (Snare)
				m.engine.RegisterHit(VoiceLeftHand, time.Now())
			case "j", "k": // Right Hand (Hi-Hat)
				m.engine.RegisterHit(VoiceRightHand, time.Now())

			case "tab": // Cycle Game Modes
				nextMode := (m.state.Mode + 1) % 3
				m.engine.SetMode(nextMode)
				m.state = m.engine.GetState()

			case "shift+tab": // Cycle Game Modes Backward
				nextMode := (m.state.Mode - 1 + 3) % 3
				m.engine.SetMode(nextMode)
				m.state = m.engine.GetState()

			case "right": // Cycle Rudiment Patterns
				if m.state.Mode == ModeRudiments {
					nextPat := (m.state.ActivePatternIdx + 1) % len(RudimentPatterns)
					m.engine.SetRudimentPattern(nextPat)
					m.state = m.engine.GetState()
				}

			case "left": // Cycle Rudiment Patterns Backward
				if m.state.Mode == ModeRudiments {
					nextPat := (m.state.ActivePatternIdx - 1 + len(RudimentPatterns)) % len(RudimentPatterns)
					m.engine.SetRudimentPattern(nextPat)
					m.state = m.engine.GetState()
				}

			case "up": // Increase BPM
				m.engine.SetBPM(m.state.BPM + 5)
				m.state = m.engine.GetState()

			case "down": // Decrease BPM
				m.engine.SetBPM(m.state.BPM - 5)
				m.state = m.engine.GetState()

			case "c", "C": // Recalibrate latency
				m.engine.SetMode(ModeCalibration)
				m.state = m.engine.GetState()

			case "l", "L": // Cycle Level manually
				nextLvlIdx := m.state.LevelIndex % len(Levels)
				m.engine.SetLevel(nextLvlIdx + 1)
				m.state = m.engine.GetState()

			case "r", "R": // Reset statistics
				m.engine.resetStats()
				m.state = m.engine.GetState()
			}
		}

	case stateUpdateMsg:
		if m.engine != nil {
			m.state = m.engine.GetState()
			m.lastUpdate = time.Now()
			return m, m.listenEngine()
		}
	}

	return m, nil
}

func (m uiModel) listenEngine() tea.Cmd {
	return func() tea.Msg {
		if m.engine != nil {
			<-m.engine.StateChan
			return stateUpdateMsg{}
		}
		return nil
	}
}

// Visual formatting using Lipgloss
var (
	purpleColor = lipgloss.Color("#7D56F4")
	cyanColor   = lipgloss.Color("#00F0FF")
	pinkColor   = lipgloss.Color("#FF2E93")
	greenColor  = lipgloss.Color("#2ecc71")
	yellowColor = lipgloss.Color("#f1c40f")
	redColor    = lipgloss.Color("#e74c3c")
	dimGray     = lipgloss.Color("#555555")
	bgCardColor = lipgloss.Color("#1a1a24")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(purpleColor).
			Padding(1, 4).
			MarginBottom(1)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyanColor).
			MarginBottom(1)

	cardStyle = lipgloss.NewStyle().
			Background(bgCardColor).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(purpleColor).
			Padding(1, 3).
			MarginBottom(1)

	activeItemStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyanColor).
			PaddingLeft(2)

	inactiveItemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#bbbbbb")).
			PaddingLeft(2)

	highlightStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(pinkColor)

	descStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#aaaaaa")).
			Italic(true)

	statLabelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(dimGray)

	statValStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF"))
)

func (m uiModel) View() string {
	var s strings.Builder

	// Logo Header
	s.WriteString(titleStyle.Render("⚡ RHYTHM-GROOVE LEARNING ENGINE ⚡"))
	s.WriteString("\n")

	if m.screen == screenDeviceSelect {
		s.WriteString(headerStyle.Render("🔌 SELECT MIDI DEVICE CONNECTED:"))
		s.WriteString("\n")

		var devList strings.Builder
		for i, dev := range m.midiDevices {
			if i == m.midiSelIndex {
				devList.WriteString(activeItemStyle.Render(fmt.Sprintf("👉 %s", dev)) + "\n")
			} else {
				devList.WriteString(inactiveItemStyle.Render(fmt.Sprintf("   %s", dev)) + "\n")
			}
		}

		s.WriteString(cardStyle.Render(devList.String()))
		s.WriteString("\n")

		if m.err != nil {
			s.WriteString(lipgloss.NewStyle().Foreground(redColor).Bold(true).Render(fmt.Sprintf("❌ Error: %v\n\n", m.err)))
		}

		s.WriteString(lipgloss.NewStyle().Foreground(dimGray).Render(
			"Controls: ↑/↓ to navigate | Enter to select | R to refresh devices | Q to quit\n",
		))
	} else {
		// Main rhythm trainer interface

		// 1. TOP STATS ROW
		var statsRow strings.Builder

		if m.state.LevelCelebration != "" {
			levelUpBanner := lipgloss.NewStyle().
				Bold(true).
				Foreground(cyanColor).
				Background(purpleColor).
				Border(lipgloss.DoubleBorder()).
				BorderForeground(cyanColor).
				Padding(0, 10).
				MarginBottom(1).
				Render(fmt.Sprintf("🎉 %s 🎉", m.state.LevelCelebration))
			statsRow.WriteString(levelUpBanner + "\n\n")
		}

		if m.state.Mode != ModeCalibration {
			statsRow.WriteString(fmt.Sprintf("%s  %s\n",
				highlightStyle.Render(fmt.Sprintf("Level %d: %s", m.state.LevelIndex, m.state.LevelName)),
				descStyle.Render(m.state.LevelDescription),
			))

			var pbStr string
			if m.state.LevelGoal < 100 {
				pbStr = renderProgressBar(m.state.LevelProgress, m.state.LevelGoal)
			} else {
				pbStr = "Practice Mode"
			}
			statsRow.WriteString(fmt.Sprintf("%s %s\n\n",
				statLabelStyle.Render("Progress:"),
				statValStyle.Foreground(greenColor).Render(pbStr),
			))
		} else {
			statsRow.WriteString(statValStyle.Foreground(purpleColor).Render("🎵 Calibration Mode: Tap SPACE or drum pad exactly on the beat!\n\n"))
		}

		statsRow.WriteString(fmt.Sprintf("%s  %-6s  ", statLabelStyle.Render("BPM:"), statValStyle.Foreground(cyanColor).Render(fmt.Sprintf("%.1f", m.state.BPM))))
		statsRow.WriteString(fmt.Sprintf("%s  %-6s  ", statLabelStyle.Render("Latency:"), statValStyle.Render(fmt.Sprintf("%dms", m.state.LatencyOffset.Milliseconds()))))

		// Game variables depending on mode
		if m.state.Mode == ModeSubdivision && m.state.LevelIndex == 7 {
			statsRow.WriteString("\n")
			statsRow.WriteString(fmt.Sprintf("%s  %-22s  ", statLabelStyle.Render("Target Sub:"), statValStyle.Foreground(pinkColor).Render(m.state.Subdivision.String())))
			statsRow.WriteString(fmt.Sprintf("%s  %-22s  ", statLabelStyle.Render("Next Sub:"), statValStyle.Foreground(purpleColor).Render(m.state.NextSubdivision.String())))
			statsRow.WriteString(fmt.Sprintf("%s  %-6s  ", statLabelStyle.Render("Bars Left:"), statValStyle.Render(fmt.Sprintf("%d", m.state.BarsUntilChange))))
		} else if m.state.Mode == ModeRudiments {
			statsRow.WriteString("\n")
			statsRow.WriteString(fmt.Sprintf("%s  %-22s  ", statLabelStyle.Render("Pattern:"), statValStyle.Foreground(pinkColor).Render(m.state.PatternName)))
			statsRow.WriteString(fmt.Sprintf("%s  %-40s  ", statLabelStyle.Render("Desc:"), statValStyle.Render(m.state.PatternDesc)))
		}
		statsRow.WriteString("\n")

		s.WriteString(cardStyle.Width(84).Render(statsRow.String()))
		s.WriteString("\n")

		// 2. TIMELINE STEP SEQUENCER
		s.WriteString(headerStyle.Render("🥁 SCROLLING SEQUENCER GRID (4/4 Bar timeline):"))
		s.WriteString("\n")

		var grid strings.Builder

		// Render Playhead Cursor
		playheadCol := int(m.state.CurrentTick % 48)
		grid.WriteString("     ")
		for t := 0; t < 48; t++ {
			if t == playheadCol {
				grid.WriteString(lipgloss.NewStyle().Foreground(cyanColor).Bold(true).Render("▼"))
			} else if t%12 == 0 {
				grid.WriteString(lipgloss.NewStyle().Foreground(purpleColor).Render("↓"))
			} else if t%3 == 0 {
				grid.WriteString(" ")
			} else {
				grid.WriteString(" ")
			}
		}
		grid.WriteString("\n")

		// Helper to render a specific voice track
		renderTrack := func(label string, voice VoiceType, symbol string) string {
			var tr strings.Builder
			tr.WriteString(statLabelStyle.Render(fmt.Sprintf("%3s  ", label)))

			for t := 0; t < 48; t++ {
				exp := m.state.Timeline[t].ExpectedVoices[voice]
				hit, hitOk := m.state.Timeline[t].HitVoices[voice]

				// Highlight beat grids slightly for readability
				bgChar := "·"
				if t%12 == 0 {
					bgChar = "│"
				}

				if hitOk {
					switch hit {
					case StatusPerfect:
						tr.WriteString(lipgloss.NewStyle().Foreground(cyanColor).Bold(true).Render("P"))
					case StatusGood:
						tr.WriteString(lipgloss.NewStyle().Foreground(greenColor).Bold(true).Render("G"))
					case StatusOk:
						tr.WriteString(lipgloss.NewStyle().Foreground(yellowColor).Bold(true).Render("O"))
					case StatusMiss:
						tr.WriteString(lipgloss.NewStyle().Foreground(redColor).Bold(true).Render("x"))
					default:
						tr.WriteString(bgChar)
					}
				} else if exp {
					tr.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true).Render(symbol))
				} else {
					if t == playheadCol {
						tr.WriteString(lipgloss.NewStyle().Background(lipgloss.Color("#3a3a4c")).Render(bgChar))
					} else {
						tr.WriteString(bgChar)
					}
				}
			}
			return tr.String()
		}

		grid.WriteString(renderTrack("R H", VoiceRightHand, "◉") + "\n")
		grid.WriteString(renderTrack("L S", VoiceLeftHand, "◓") + "\n")
		grid.WriteString(renderTrack("F K", VoiceFoot, "▲") + "\n")

		s.WriteString(cardStyle.Width(84).Render(grid.String()))
		s.WriteString("\n")

		// 3. SCOREBOARD AND EVALUATION
		var scoreBoard strings.Builder

		accColor := greenColor
		if m.state.Accuracy < 70 {
			accColor = redColor
		} else if m.state.Accuracy < 88 {
			accColor = yellowColor
		}

		scoreBoard.WriteString(fmt.Sprintf("%s %-12s   %s %-12s   %s %-12s\n",
			statLabelStyle.Render("Score:"), statValStyle.Foreground(cyanColor).Render(fmt.Sprintf("%d", m.state.Score)),
			statLabelStyle.Render("Accuracy:"), statValStyle.Foreground(accColor).Render(fmt.Sprintf("%.1f%%", m.state.Accuracy)),
			statLabelStyle.Render("Combo:"), statValStyle.Foreground(pinkColor).Render(fmt.Sprintf("%d (Max %d)", m.state.Combo, m.state.MaxCombo)),
		))

		scoreBoard.WriteString(fmt.Sprintf("%s %d | %s %d | %s %d | %s %d\n\n",
			statLabelStyle.Render("Perfects:"), m.state.PerfectCount,
			statLabelStyle.Render("Goods:"), m.state.GoodCount,
			statLabelStyle.Render("OKs:"), m.state.OkCount,
			statLabelStyle.Render("Misses:"), m.state.MissCount,
		))

		// Big interactive strike display
		var feedback string
		if m.state.RatingMessage != "" {
			feedback = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(m.state.RatingColor)).
				Background(lipgloss.Color("#0c0c14")).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(m.state.RatingColor)).
				Padding(0, 4).
				Render(m.state.RatingMessage)
		} else {
			feedback = statLabelStyle.Render("   (WAITING FOR TAP)   ")
		}

		scoreBoard.WriteString(feedback + "\n")

		s.WriteString(cardStyle.Width(84).Render(scoreBoard.String()))
		s.WriteString("\n")

		// 4. FOOTER CONTROLS HELP
		s.WriteString(lipgloss.NewStyle().Foreground(dimGray).Render(
			"Play: Space (Foot Kick) | F / D (Left Snare) | J / K (Right HiHat)\n" +
				"Config: Tab (Cycle Modes) | L (Cycle Level) | Left/Right (Cycle Rudiments) | ↑/↓ (Tempo/BPM)\n" +
				"System: C (Calibrate Latency) | R (Reset stats) | Esc (Device settings) | Q (Quit)\n",
		))
	}

	return s.String()
}

func renderProgressBar(progress, goal int) string {
	if goal <= 0 || goal > 10000 {
		return "Practice Mode"
	}
	width := 10
	filled := int(float64(progress) / float64(goal) * float64(width))
	if filled > width {
		filled = width
	}
	var pb strings.Builder
	pb.WriteString("[")
	for i := 0; i < width; i++ {
		if i < filled {
			pb.WriteString("█")
		} else {
			pb.WriteString("░")
		}
	}
	pb.WriteString(fmt.Sprintf("] %d/%d bars", progress, goal))
	return pb.String()
}
