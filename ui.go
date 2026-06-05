package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Mode represents the operational mode of the metronome.
type Mode int

const (
	ModeFollow Mode = iota
	ModeSetTempo
	ModeLocked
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
	lastBeatTime time.Time
	mode         Mode
	tempBPM      float64
}

func initialModel() model {
	return model{
		tapper:       NewTapper(16, 2500*time.Millisecond),
		signatures:   DefaultSignatures,
		sigIndex:     0,
		audioEnabled: false,
		lastBeatTime: time.Now(),
		mode:         ModeFollow,
		tempBPM:      120,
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
		// 1. Intercept keys in Set Tempo mode
		if m.mode == ModeSetTempo {
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "esc":
				if m.bpm > 0 {
					m.mode = ModeLocked
				} else {
					m.mode = ModeFollow
				}
				return m, nil
			case "f", "F":
				m.mode = ModeFollow
				return m, nil
			case "enter":
				m.bpm = m.tempBPM
				m.mode = ModeLocked
				m.tapper.Reset()
				m.totalTaps = 0
				m.currentBeat = 0
				m.tickID++
				m.lastBeatTime = time.Now()
				beatDuration := time.Duration(60.0 / m.bpm * float64(time.Second))
				return m, scheduleTick(beatDuration, m.tickID)
			case "up":
				m.tempBPM += 5
				if m.tempBPM > 300 {
					m.tempBPM = 300
				}
				return m, nil
			case "down":
				m.tempBPM -= 5
				if m.tempBPM < 20 {
					m.tempBPM = 20
				}
				return m, nil
			case "shift+up":
				m.tempBPM += 1
				if m.tempBPM > 300 {
					m.tempBPM = 300
				}
				return m, nil
			case "shift+down":
				m.tempBPM -= 1
				if m.tempBPM < 20 {
					m.tempBPM = 20
				}
				return m, nil
			}
			return m, nil
		}

		// 2. Regular keys in Follow and Locked modes
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit

		case " ":
			// Debounce check to ignore mechanical bounces or key repeats (holding down space)
			now := time.Now()
			if m.totalTaps > 0 && now.Sub(m.lastTapTime) < 120*time.Millisecond {
				return m, nil
			}

			m.lastTapTime = now

			// Cancel any outstanding metronome ticks from previous sequence
			m.tickID++

			sig := m.signatures[m.sigIndex]

			var beatIndex int
			if m.mode == ModeLocked {
				// Locked mode: align to the nearest beat of the constant metronome grid
				beatDuration := time.Duration(60.0 / m.bpm * float64(time.Second))
				timeSinceLastBeat := now.Sub(m.lastBeatTime)
				if timeSinceLastBeat < beatDuration/2 {
					beatIndex = m.currentBeat
				} else {
					beatIndex = (m.currentBeat + 1) % sig.BeatsPerMeasure
				}
			} else {
				// Follow mode: determine index sequentially, accounting for skipped beats.
				// This allows the user to speed up, slow down, or tap irregular intervals
				// without the grid snapping locking the beat index.
				if m.bpm == 0 || len(m.tapper.taps) < 2 {
					if m.totalTaps == 0 {
						beatIndex = 0
					} else {
						beatIndex = (m.currentBeat + 1) % sig.BeatsPerMeasure
					}
				} else {
					avgInterval := time.Duration(60.0 / m.bpm * float64(time.Second))
					timeSinceLastBeat := now.Sub(m.lastBeatTime)
					elapsedBeats := int(math.Round(float64(timeSinceLastBeat) / float64(avgInterval)))
					if elapsedBeats < 1 {
						elapsedBeats = 1
					}
					beatIndex = (m.currentBeat + elapsedBeats) % sig.BeatsPerMeasure
				}
			}

			bpm, consistency, totalTaps := m.tapper.Tap(now, beatIndex)
			if m.mode == ModeFollow {
				m.bpm = bpm
				m.consistency = consistency
			} else {
				// Locked mode: BPM is locked, but consistency is updated from tapping history
				_, m.consistency = m.tapper.Stats()
			}
			m.totalTaps = totalTaps
			m.currentBeat = beatIndex
			m.lastBeatTime = now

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
			if m.bpm > 0 {
				beatDuration := time.Duration(60.0 / m.bpm * float64(time.Second))
				cmds = append(cmds, scheduleTick(beatDuration, m.tickID))
			}

			return m, tea.Batch(cmds...)

		case "t", "T":
			m.mode = ModeSetTempo
			if m.bpm > 0 {
				m.tempBPM = math.Round(m.bpm)
			} else {
				m.tempBPM = 120
			}
			return m, nil

		case "f", "F":
			if m.mode == ModeLocked {
				m.mode = ModeFollow
				// Re-initialize consistency based on what's in tapper
				_, m.consistency = m.tapper.Stats()
			}
			return m, nil

		case "r", "R":
			m.tapper.Reset()
			m.bpm = 0
			m.consistency = 0
			m.totalTaps = 0
			m.currentBeat = 0
			m.tickID++ // Cancel pending tick loop
			m.flash = false
			m.mode = ModeFollow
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
				m.lastBeatTime = time.Now()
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
	var labelStr string

	if m.mode == ModeSetTempo {
		bpmStr = fmt.Sprintf(" > %3.0f < ", m.tempBPM)
		labelStr = " SET TEMPO "
	} else {
		if m.bpm == 0 {
			bpmStr = " ---.- "
		} else {
			bpmStr = fmt.Sprintf(" %5.1f ", m.bpm)
		}

		if m.mode == ModeLocked {
			labelStr = "  LOCKED   "
		} else {
			labelStr = "   BPM     "
		}
	}

	var bpmNumRendered string
	var bpmBox string

	if m.mode == ModeSetTempo {
		bpmNumRendered = lipgloss.NewStyle().Foreground(lipgloss.Color("#f1c40f")).Bold(true).Render(bpmStr)
		bpmBox = borderNormalStyle.BorderForeground(lipgloss.Color("#f1c40f")).Render(
			fmt.Sprintf("%s\n%s", bpmNumRendered, bpmLabelStyle.Foreground(lipgloss.Color("#f1c40f")).Render(labelStr)),
		)
	} else if m.flash {
		bpmNumRendered = bpmNumFlashStyle.Render(bpmStr)
		var labelColor lipgloss.Color
		if m.mode == ModeLocked {
			labelColor = accentColor
		} else {
			labelColor = neutralDim
		}
		bpmBox = borderFlashStyle.Render(
			fmt.Sprintf("%s\n%s", bpmNumRendered, bpmLabelStyle.Foreground(labelColor).Render(labelStr)),
		)
	} else {
		bpmNumRendered = bpmNumNormalStyle.Render(bpmStr)
		var labelColor lipgloss.Color
		if m.mode == ModeLocked {
			labelColor = accentColor
		} else {
			labelColor = neutralDim
		}
		bpmBox = borderNormalStyle.Render(
			fmt.Sprintf("%s\n%s", bpmNumRendered, bpmLabelStyle.Foreground(labelColor).Render(labelStr)),
		)
	}

	// 3. Right column stats
	sigLine := fmt.Sprintf("Signature:   %s", sigLabelStyle.Render(sig.Name))
	descLine := descStyle.Render("             " + sig.Description)

	var modeStatus string
	switch m.mode {
	case ModeFollow:
		modeStatus = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true).Render("FOLLOW MODE (Tapped Tempo)")
	case ModeLocked:
		modeStatus = lipgloss.NewStyle().Foreground(accentColor).Bold(true).Render("TEMPO LOCKED")
	case ModeSetTempo:
		modeStatus = lipgloss.NewStyle().Foreground(lipgloss.Color("#f1c40f")).Bold(true).Render("ADJUSTING TEMPO...")
	}
	modeLine := fmt.Sprintf("Mode:        %s", modeStatus)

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

	var rightColLines []string
	if m.mode == ModeSetTempo {
		rightColLines = []string{
			sigLine,
			descLine,
			"",
			modeLine,
			lipgloss.NewStyle().Foreground(white).Render("  [Up / Down]       Adjust ±5 BPM"),
			lipgloss.NewStyle().Foreground(white).Render("  [Shift+Up/Down]   Adjust ±1 BPM"),
			lipgloss.NewStyle().Foreground(primaryColor).Render("  [Enter] Lock Tempo  •  [Esc] Cancel"),
		}
	} else {
		rightColLines = []string{
			sigLine,
			descLine,
			"",
			modeLine,
			consistencyLine,
			tapsLine,
			audioLine,
		}
	}

	rightCol := lipgloss.JoinVertical(lipgloss.Left, rightColLines...)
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

	// 4.5 Diagnostics Panel
	var diagContent string
	var targetBPMForDiags float64
	if m.mode == ModeLocked {
		targetBPMForDiags = m.bpm
	} else {
		targetBPMForDiags = 0
	}

	diags := m.tapper.GetDiagnostics(sig.BeatsPerMeasure, targetBPMForDiags)

	if m.mode == ModeSetTempo {
		diagContent = lipgloss.NewStyle().Foreground(neutralDim).Render("Timing analysis paused during tempo adjustment...")
	} else if len(m.tapper.taps) < 2 {
		diagContent = lipgloss.NewStyle().Foreground(neutralDim).Render("Tap space along to a rhythm to analyze timing...")
	} else {
		// Draw slider
		slider := renderSlider(diags.LastDevPct, diags.LastDeviation, diags.LastLabel)

		// Draw beat-by-beat diagnostics
		var beatDiagsText string
		for _, bd := range diags.BeatDiags {
			var labelColor lipgloss.Color
			switch bd.Label {
			case "Steady":
				labelColor = lipgloss.Color("#2ecc71") // Green
			case "Rushing":
				labelColor = accentColor // Pink
			case "Dragging":
				labelColor = lipgloss.Color("#f1c40f") // Yellow
			default:
				labelColor = neutralDim
			}

			labelStr := lipgloss.NewStyle().Foreground(labelColor).Bold(true).Render(fmt.Sprintf("%-8s", bd.Label))

			// Format deviation
			var devText string
			if bd.Label == "No Data" {
				devText = ""
			} else {
				ms := bd.AvgDeviation * 1000.0
				if ms >= 0 {
					devText = fmt.Sprintf("+%.0fms", ms)
				} else {
					devText = fmt.Sprintf("%.0fms", ms)
				}
				// Make color match standard deviation direction
				devTextColor := neutralDim
				if math.Abs(ms) > 15 {
					devTextColor = labelColor
				}
				devText = lipgloss.NewStyle().Foreground(devTextColor).Render(fmt.Sprintf("(%s)", devText))
			}

			// Highlight downbeat
			beatName := fmt.Sprintf("Beat %d", bd.BeatNum)
			if bd.BeatNum == 1 {
				beatName = "Beat 1 (Down)"
			}

			beatDiagsText += fmt.Sprintf("  %-13s:  %s  %s\n", beatName, labelStr, devText)
		}

		diagContent = fmt.Sprintf("Last Tap:  %s\n\nBeat Drift Analysis:\n%s", slider, beatDiagsText)
	}

	diagBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#333333")).
		Padding(1, 2).
		MarginBottom(1).
		Width(48).
		Render(diagContent)

	// 5. Instruction Footer
	var instructions string
	if m.mode == ModeSetTempo {
		instructions = helpStyle.Render("[Enter] Lock Tempo  •  [F] Follow Mode  •  [Esc] Cancel  •  [Q] Quit")
	} else if m.mode == ModeLocked {
		instructions = helpStyle.Render("[Space] Sync Phase  •  [T] Adjust Tempo  •  [F] Follow Mode (Unlock)  •  [M] Audio  •  [Q] Quit")
	} else {
		instructions = helpStyle.Render("[Space] Tap Beat  •  [R] Reset  •  [T] Lock Tempo  •  [←/→] Signature  •  [M] Audio  •  [Q] Quit")
	}
	numberShortcuts := helpStyle.Render("Shortcuts:   [4] 4/4  •  [3] 3/4  •  [2] 2/4  •  [6] 6/8 (Comp.)  •  [5] 5/4  •  [7] 7/8")

	return lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		topRow,
		"",
		"Beat Pulse:",
		beatContainer,
		"Timing Analysis:",
		diagBox,
		"",
		instructions,
		numberShortcuts,
	) + "\n"
}

// renderSlider returns a graphical representation of the deviation.
func renderSlider(devPct float64, deviationSecs float64, label string) string {
	slots := []string{"─", "─", "─", "─", "─", "┼", "─", "─", "─", "─", "─"}

	// Clamp devPct to [-0.15, 0.15]
	clamped := devPct
	if clamped < -0.15 {
		clamped = -0.15
	} else if clamped > 0.15 {
		clamped = 0.15
	}

	// Map to slot 0 to 10
	slot := int((clamped + 0.15) / 0.30 * 10.0)
	if slot < 0 {
		slot = 0
	} else if slot > 10 {
		slot = 10
	}

	// Highlight pointer depending on label
	var pointerColor lipgloss.Color
	switch label {
	case "Rushing", "Early":
		pointerColor = accentColor // Pink
	case "Dragging", "Late":
		pointerColor = lipgloss.Color("#f1c40f") // Yellow
	case "Steady":
		pointerColor = lipgloss.Color("#2ecc71") // Green
	default:
		pointerColor = neutralDim
	}

	pointer := lipgloss.NewStyle().Foreground(pointerColor).Bold(true).Render("◆")

	var sb strings.Builder
	for i := 0; i < len(slots); i++ {
		if i == slot {
			sb.WriteString(pointer)
		} else {
			sb.WriteString(slots[i])
		}
	}

	ms := deviationSecs * 1000.0
	var devText string
	if ms >= 0 {
		devText = fmt.Sprintf("+%.0fms", ms)
	} else {
		devText = fmt.Sprintf("%.0fms", ms)
	}

	labelText := lipgloss.NewStyle().Foreground(pointerColor).Bold(true).Render(label)
	return fmt.Sprintf("Early %s Late   %s %s", sb.String(), labelText, lipgloss.NewStyle().Foreground(neutralDim).Render("("+devText+")"))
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
