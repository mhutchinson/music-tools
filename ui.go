package main

import (
	"fmt"
	"math"
	"runtime"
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
	StepsPerBeat    int // Number of subdivisions per beat
	Description     string
}

// Predefined time signatures.
var DefaultSignatures = []TimeSignature{
	{Name: "4/4", BeatsPerMeasure: 4, StepsPerBeat: 4, Description: "4 quarter-note beats (Common time)"},
	{Name: "3/4", BeatsPerMeasure: 3, StepsPerBeat: 4, Description: "3 quarter-note beats (Waltz time)"},
	{Name: "2/4", BeatsPerMeasure: 2, StepsPerBeat: 4, Description: "2 quarter-note beats"},
	{Name: "6/8 (compound)", BeatsPerMeasure: 2, StepsPerBeat: 6, Description: "2 dotted-quarter beats"},
	{Name: "6/8 (simple)", BeatsPerMeasure: 6, StepsPerBeat: 2, Description: "6 eighth-note beats"},
	{Name: "12/8", BeatsPerMeasure: 4, StepsPerBeat: 6, Description: "4 dotted-quarter beats"},
	{Name: "5/4", BeatsPerMeasure: 5, StepsPerBeat: 4, Description: "5 quarter-note beats (Odd meter)"},
	{Name: "7/8", BeatsPerMeasure: 7, StepsPerBeat: 2, Description: "7 eighth-note beats (Odd meter)"},
}

// Message types for Bubble Tea event loop.
type tickMsg struct {
	id           int
	stepsElapsed int64
}

type tickerConfig struct {
	id           int
	bpm          float64
	beats        int
	steps        int
	audioEnabled bool
	mode         Mode
	startStep    int64
	anchorTime   time.Time
}

type flashResetMsg struct{}

// Bubble Tea model struct.
type model struct {
	tapper            *Tapper
	signatures        []TimeSignature
	sigIndex          int
	bpm               float64
	consistency       float64
	totalTaps         int
	currentBeat       int
	tickID            int
	audioEnabled      bool
	flash             bool
	lastTapTime       time.Time
	lastBeatTime      time.Time
	mode              Mode
	tempBPM           float64
	lastBarStartTime  time.Time
	currentStep       int
	tapGrid           []int
	anchorTime        time.Time
	totalStepsElapsed int64

	tickChan          chan tickMsg
	configChan        chan tickerConfig
}

func initialModel() model {
	tickChan := make(chan tickMsg, 100)
	configChan := make(chan tickerConfig, 100)

	m := model{
		tapper:       NewTapper(16, 2500*time.Millisecond),
		signatures:   DefaultSignatures,
		sigIndex:     0,
		audioEnabled: false,
		lastBeatTime: time.Now(),
		mode:         ModeFollow,
		tempBPM:      120,
		anchorTime:   time.Now(),
		tickChan:     tickChan,
		configChan:   configChan,
	}

	go backgroundTicker(tickChan, configChan)

	return m
}

// handleSigChange adjusts metronome tracking states when the time signature changes.
func (m *model) handleSigChange() tea.Cmd {
	m.currentBeat = 0
	m.currentStep = 0
	if m.mode == ModeLocked {
		sig := m.signatures[m.sigIndex]
		totalSteps := sig.BeatsPerMeasure * sig.StepsPerBeat
		m.tapGrid = make([]int, totalSteps*4)
		m.totalStepsElapsed = 0
		m.anchorTime = time.Now()
		m.lastBarStartTime = m.anchorTime
		m.lastBeatTime = m.anchorTime
		m.tickID++

		if m.audioEnabled {
			PlayDownbeat()
		}
		// Start background ticker from step 1
		m.totalStepsElapsed = 1
		m.currentStep = 1

		m.sendTickerConfig()

		return m.listenTick()
	}
	return nil
}

func (m *model) getDurations() (beatDuration time.Duration, stepDuration time.Duration) {
	sig := m.signatures[m.sigIndex]
	if m.bpm <= 0 {
		return 0, 0
	}
	beatDuration = time.Duration(60.0 / m.bpm * float64(time.Second))
	stepDuration = beatDuration / time.Duration(sig.StepsPerBeat)
	return
}

// Init initializes the bubble tea model.
func (m model) Init() tea.Cmd {
	return m.listenTick()
}

// Update handles CLI events and updates the model state.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	resModel, cmd := m.updateInternal(msg)
	switch msg.(type) {
	case tickMsg:
		UpdateStateSnapshotBeat(resModel.currentBeat, resModel.currentStep)
	case flashResetMsg:
		// Do nothing, no relevant snapshot state changed
	default:
		UpdateStateSnapshot(&resModel)
	}
	return resModel, cmd
}

func (m model) updateInternal(msg tea.Msg) (model, tea.Cmd) {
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
				m.currentStep = 0
				m.totalStepsElapsed = 0

				// Initialize the tap grid
				sig := m.signatures[m.sigIndex]
				totalSteps := sig.BeatsPerMeasure * sig.StepsPerBeat
				m.tapGrid = make([]int, totalSteps*4)

				m.tickID++
				m.anchorTime = time.Now()
				m.lastBeatTime = m.anchorTime
				m.lastBarStartTime = m.anchorTime

				if m.audioEnabled {
					PlayDownbeat()
				}
				// Start background ticker from step 1
				m.totalStepsElapsed = 1
				m.currentStep = 1

				m.sendTickerConfig()
				return m, m.listenTick()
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
			now := time.Now()

			// Debounce check to ignore key repeats or taps that are too fast (120ms limit)
			if m.totalTaps > 0 {
				if now.Sub(m.lastTapTime) < 120*time.Millisecond {
					return m, nil
				}
			}

			m.lastTapTime = now

			if m.mode == ModeLocked {
				sig := m.signatures[m.sigIndex]
				beatDuration, _ := m.getDurations()

				// 1. Determine nearest beat on the metronome grid for diagnostics
				// Calculate using absolute anchor time to bypass UI thread lag
				elapsedSinceAnchor := now.Sub(m.anchorTime)
				elapsedBeats := elapsedSinceAnchor.Seconds() / beatDuration.Seconds()
				beatIndex := int(math.Round(elapsedBeats)) % sig.BeatsPerMeasure
				if beatIndex < 0 {
					beatIndex = (beatIndex + sig.BeatsPerMeasure) % sig.BeatsPerMeasure
				}

				// 2. Calculate column in the bar timeline where the tap landed.
				totalSteps := sig.BeatsPerMeasure * sig.StepsPerBeat
				totalWidth := totalSteps * 4
				barDuration := beatDuration * time.Duration(sig.BeatsPerMeasure)

				// Calculate elapsed time in the current bar relative to the anchor time
				var elapsedInBar float64
				if elapsedSinceAnchor >= 0 {
					elapsedInBar = math.Mod(elapsedSinceAnchor.Seconds(), barDuration.Seconds())
				} else {
					elapsedInBar = barDuration.Seconds() + math.Mod(elapsedSinceAnchor.Seconds(), barDuration.Seconds())
				}

				// Map elapsed duration to fractional position in bar
				frac := elapsedInBar / barDuration.Seconds()
				colIndex := int(math.Round(frac * float64(totalWidth)))
				if colIndex >= totalWidth {
					colIndex = 0 // Wrap around to start of bar
				}
				if colIndex < 0 {
					colIndex = 0
				}

				// Register the tap in the grid
				if m.tapGrid != nil && len(m.tapGrid) > colIndex {
					m.tapGrid[colIndex] = 1
				}

				// 3. Register tap in the tapper for diagnostics/consistency statistics
				_, m.consistency, m.totalTaps = m.tapper.Tap(now, beatIndex)

				// 4. Trigger brief visual flash of the BPM box
				m.flash = true
				return m, flashResetCmd()

			} else {
				// Follow mode: spacebar taps determine the metronome tempo/ticks
				m.tickID++

				sig := m.signatures[m.sigIndex]

				var beatIndex int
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

				bpm, consistency, totalTaps := m.tapper.Tap(now, beatIndex)
				m.bpm = bpm
				m.consistency = consistency
				m.totalTaps = totalTaps
				m.currentBeat = beatIndex
				m.lastBeatTime = now

				// Brief visual flash
				m.flash = true
				cmds := []tea.Cmd{flashResetCmd()}

				// Play sound if audio enabled
				if m.audioEnabled {
					if m.currentBeat == 0 {
						PlayDownbeat()
					} else {
						PlayBeat()
					}
				}

				// Update background ticker configuration and start listening for ticks
				m.sendTickerConfig()
				cmds = append(cmds, m.listenTick())

				return m, tea.Batch(cmds...)
			}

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
				m.sendTickerConfig()
			}
			return m, nil

		case "r":
			if m.bpm > 0 {
				m.currentBeat = 0
				m.currentStep = 0
				m.totalStepsElapsed = 0
				m.anchorTime = time.Now()
				m.lastBeatTime = m.anchorTime
				m.lastBarStartTime = m.anchorTime
				m.tickID++

				if m.audioEnabled {
					PlayDownbeat()
				}
				// Start background ticker from step 1 / beat 1
				if m.mode == ModeLocked {
					m.totalStepsElapsed = 1
					m.currentStep = 1
				}

				m.sendTickerConfig()
				return m, m.listenTick()
			}
			return m, nil

		case "R":
			m.tapper.Reset()
			m.bpm = 0
			m.consistency = 0
			m.totalTaps = 0
			m.currentBeat = 0
			m.currentStep = 0
			m.totalStepsElapsed = 0
			m.tickID++ // Cancel pending tick loop
			m.flash = false
			m.mode = ModeFollow
			m.sendTickerConfig()
			return m, nil

		case "m", "M", "a", "A":
			m.audioEnabled = !m.audioEnabled
			m.sendTickerConfig()
			return m, nil

		case "right", "tab":
			m.sigIndex = (m.sigIndex + 1) % len(m.signatures)
			cmd := m.handleSigChange()
			return m, cmd

		case "left", "shift+tab":
			m.sigIndex = (m.sigIndex - 1 + len(m.signatures)) % len(m.signatures)
			cmd := m.handleSigChange()
			return m, cmd

		// Direct keyboard number shortcuts for time signatures
		case "4":
			m.sigIndex = 0 // 4/4
			cmd := m.handleSigChange()
			return m, cmd
		case "3":
			m.sigIndex = 1 // 3/4
			cmd := m.handleSigChange()
			return m, cmd
		case "2":
			m.sigIndex = 2 // 2/4
			cmd := m.handleSigChange()
			return m, cmd
		case "6":
			m.sigIndex = 3 // 6/8 compound
			cmd := m.handleSigChange()
			return m, cmd
		case "5":
			m.sigIndex = 6 // 5/4
			cmd := m.handleSigChange()
			return m, cmd
		case "7":
			m.sigIndex = 7 // 7/8
			cmd := m.handleSigChange()
			return m, cmd
		}

	case tickMsg:
		// Process the metronome tick only if it matches the current sequence and BPM is valid
		if msg.id == m.tickID && m.bpm > 0 {
			sig := m.signatures[m.sigIndex]
			_, stepDuration := m.getDurations()

			if m.mode == ModeLocked {
				totalSteps := sig.BeatsPerMeasure * sig.StepsPerBeat

				// Advance total steps elapsed
				m.totalStepsElapsed = msg.stepsElapsed

				// Compute currentStep from total steps elapsed
				m.currentStep = int(m.totalStepsElapsed % int64(totalSteps))

				// Compute theoretical expected time of the step we just entered to avoid jitter
				expectedStepTime := m.anchorTime.Add(time.Duration(m.totalStepsElapsed) * stepDuration)

				// Update lastBeatTime if we crossed a beat boundary
				// and update currentBeat for metronome sound and visuals
				if m.currentStep%sig.StepsPerBeat == 0 {
					m.currentBeat = m.currentStep / sig.StepsPerBeat
					m.lastBeatTime = expectedStepTime
				}

				if m.currentStep == 0 {
					m.lastBarStartTime = expectedStepTime
				}

				// Pre-wipe taps in the upcoming step
				stepStartCol := m.currentStep * 4
				for c := stepStartCol; c < stepStartCol+4; c++ {
					if m.tapGrid != nil && c < len(m.tapGrid) {
						m.tapGrid[c] = 0
					}
				}

				// Flash display (visual pulse on beats)
				if m.currentStep%sig.StepsPerBeat == 0 {
					m.flash = true
				}

				return m, tea.Batch(
					flashResetCmd(),
					m.listenTick(),
				)

			} else { // ModeFollow
				m.totalStepsElapsed = msg.stepsElapsed
				m.currentBeat = int(m.totalStepsElapsed % int64(sig.BeatsPerMeasure))
				m.lastBeatTime = time.Now()

				// Flash display
				m.flash = true

				return m, tea.Batch(
					flashResetCmd(),
					m.listenTick(),
				)
			}
		}

	case flashResetMsg:
		m.flash = false
		return m, nil
	}

	return m, nil
}

// Helper commands for ticks
func (m *model) listenTick() tea.Cmd {
	return func() tea.Msg {
		return <-m.tickChan
	}
}

func (m *model) sendTickerConfig() {
	sig := m.signatures[m.sigIndex]
	var startStep int64
	if m.mode == ModeLocked {
		startStep = m.totalStepsElapsed
	} else {
		// In Follow mode, the next tick should be currentBeat + 1
		startStep = int64((m.currentBeat + 1) % sig.BeatsPerMeasure)
	}

	cfg := tickerConfig{
		id:           m.tickID,
		bpm:          m.bpm,
		beats:        sig.BeatsPerMeasure,
		steps:        sig.StepsPerBeat,
		audioEnabled: m.audioEnabled,
		mode:         m.mode,
		startStep:    startStep,
		anchorTime:   m.anchorTime,
	}

	select {
	case m.configChan <- cfg:
	default:
		// Drain channel completely to ensure the background ticker gets the latest config
		for len(m.configChan) > 0 {
			<-m.configChan
		}
		m.configChan <- cfg
	}
}

func backgroundTicker(tickChan chan tickMsg, configChan chan tickerConfig) {
	runtime.LockOSThread()

	var cfg tickerConfig
	var totalStepsElapsed int64
	var startStepOffset int64
	var anchorTime time.Time
	var tickID int

	for {
		// Non-blocking check for new config
		select {
		case newCfg := <-configChan:
			if newCfg.id != cfg.id || newCfg.startStep != cfg.startStep || newCfg.bpm != cfg.bpm || newCfg.mode != cfg.mode || newCfg.beats != cfg.beats || newCfg.steps != cfg.steps {
				anchorTime = newCfg.anchorTime
				totalStepsElapsed = newCfg.startStep
				startStepOffset = newCfg.startStep
				tickID = newCfg.id
			}
			cfg = newCfg
		default:
		}

		if cfg.bpm <= 0 {
			// metronome is idle, sleep a bit and check again
			select {
			case newCfg := <-configChan:
				if newCfg.id != cfg.id || newCfg.startStep != cfg.startStep || newCfg.bpm != cfg.bpm || newCfg.mode != cfg.mode || newCfg.beats != cfg.beats || newCfg.steps != cfg.steps {
					anchorTime = newCfg.anchorTime
					totalStepsElapsed = newCfg.startStep
					startStepOffset = newCfg.startStep
					tickID = newCfg.id
				}
				cfg = newCfg
			case <-time.After(50 * time.Millisecond):
				// idle
			}
			continue
		}

		// Calculate step duration
		beatDuration := time.Duration(60.0 / cfg.bpm * float64(time.Second))
		var stepDuration time.Duration
		if cfg.mode == ModeLocked {
			stepDuration = beatDuration / time.Duration(cfg.steps)
		} else {
			stepDuration = beatDuration
		}

		// Calculate expected time for the next tick
		nextTickTime := anchorTime.Add(time.Duration(totalStepsElapsed - startStepOffset + 1) * stepDuration)
		now := time.Now()
		sleepDuration := nextTickTime.Sub(now)

		if sleepDuration > 0 {
			time.Sleep(sleepDuration)
		} else if sleepDuration < -stepDuration {
			// Resynchronize if we are extremely far behind (e.g. system suspended)
			anchorTime = time.Now()
			totalStepsElapsed = cfg.startStep
			startStepOffset = cfg.startStep
			nextTickTime = anchorTime
		}

		// Recheck config immediately after sleep
		select {
		case newCfg := <-configChan:
			if newCfg.id != cfg.id || newCfg.startStep != cfg.startStep || newCfg.bpm != cfg.bpm || newCfg.mode != cfg.mode || newCfg.beats != cfg.beats || newCfg.steps != cfg.steps {
				anchorTime = newCfg.anchorTime
				totalStepsElapsed = newCfg.startStep
				startStepOffset = newCfg.startStep
				tickID = newCfg.id
			}
			cfg = newCfg
			continue
		default:
		}

		// Play audio if enabled
		if cfg.audioEnabled {
			isBeatBoundary := false
			isDownbeat := false

			if cfg.mode == ModeLocked {
				totalSteps := cfg.beats * cfg.steps
				currentStep := int(totalStepsElapsed % int64(totalSteps))
				if currentStep%cfg.steps == 0 {
					isBeatBoundary = true
					currentBeat := currentStep / cfg.steps
					isDownbeat = (currentBeat == 0)
				}
			} else {
				isBeatBoundary = true
				currentBeat := int(totalStepsElapsed % int64(cfg.beats))
				isDownbeat = (currentBeat == 0)
			}

			if isBeatBoundary {
				if isDownbeat {
					PlayDownbeat()
				} else {
					PlayBeat()
				}
			}
		}

		// Send tick message to UI
		select {
		case tickChan <- tickMsg{id: tickID, stepsElapsed: totalStepsElapsed}:
		default:
			// If UI queue is full, do not block the timing loop; just discard or let it catch up
		}

		totalStepsElapsed++
	}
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

	gridRowStyle = lipgloss.NewStyle().
			MarginTop(0).
			MarginBottom(0)

	tapRowStyle = lipgloss.NewStyle().
			MarginTop(0).
			MarginBottom(1)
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

	// 4. Beat indicator / sequencer grid
	var beatContainer string
	if m.mode == ModeLocked {
		beatContainer = renderTimelineGrid(m)
	} else {
		beatIndicator := renderBeatIndicator(m.currentBeat, sig.BeatsPerMeasure)
		beatContainer = lipgloss.NewStyle().
			MarginTop(1).
			MarginBottom(1).
			Render(beatIndicator)
	}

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
		instructions = helpStyle.Render("[Space] Tap Beat  •  [r] Align Beat  •  [Shift+R] Reset  •  [T] Adjust Tempo  •  [F] Follow Mode (Unlock)  •  [M] Audio  •  [Q] Quit")
	} else {
		instructions = helpStyle.Render("[Space] Tap Beat  •  [r] Align Beat  •  [Shift+R] Reset  •  [T] Lock Tempo  •  [←/→] Signature  •  [M] Audio  •  [Q] Quit")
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

// renderTimelineGrid draws a full-width timeline representing a whole bar divided into 16th subdivisions.
func renderTimelineGrid(m model) string {
	sig := m.signatures[m.sigIndex]
	totalSteps := sig.BeatsPerMeasure * sig.StepsPerBeat
	totalWidth := totalSteps * 4

	// 1. Playhead Row (Row 1)
	playheadCol := m.currentStep * 4
	var playheadBuilder strings.Builder
	for c := 0; c < totalWidth; c++ {
		if c == playheadCol {
			playheadBuilder.WriteString(lipgloss.NewStyle().Foreground(accentColor).Bold(true).Render("▼"))
		} else {
			playheadBuilder.WriteString(" ")
		}
	}
	playheadRow := playheadBuilder.String()

	// 2. Timeline Grid Row (Row 2)
	var gridBuilder strings.Builder
	for s := 0; s < totalSteps; s++ {
		isActive := s == m.currentStep
		isDownbeat := s == 0
		isBeat := s%sig.StepsPerBeat == 0
		isSub := false

		var symbol string
		var symStyle lipgloss.Style

		if isDownbeat {
			symbol = "❶"
			if isActive {
				symStyle = downbeatActiveStyle
			} else {
				symStyle = downbeatInactiveStyle
			}
		} else if isBeat {
			beatNum := (s / sig.StepsPerBeat) + 1
			switch beatNum {
			case 2: symbol = "❷"
			case 3: symbol = "❸"
			case 4: symbol = "❹"
			case 5: symbol = "❺"
			case 6: symbol = "❻"
			case 7: symbol = "❼"
			default: symbol = "●"
			}
			if isActive {
				symStyle = beatActiveStyle
			} else {
				symStyle = beatInactiveStyle
			}
		} else {
			// Subdivision (8th note or 16th note)
			isEighth := (sig.StepsPerBeat == 4 && s%2 == 0) || (sig.StepsPerBeat == 6 && s%3 == 0)
			if isEighth {
				symbol = "┼"
				if isActive {
					symStyle = lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
				} else {
					symStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#4c3b7a"))
				}
			} else {
				symbol = "·"
				if isActive {
					symStyle = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true)
				} else {
					symStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#222222"))
				}
			}
			isSub = true
		}

		gridBuilder.WriteString(symStyle.Render(symbol))
		if s < totalSteps-1 {
			var lineStyle lipgloss.Style
			if isSub {
				lineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#161616"))
			} else {
				lineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#2f2f2f"))
			}
			gridBuilder.WriteString(lineStyle.Render("───"))
		}
	}
	gridRow := gridRowStyle.Render(gridBuilder.String())

	// 3. Tap Registration Row (Row 3)
	var tapBuilder strings.Builder
	for c := 0; c < totalWidth; c++ {
		if m.tapGrid != nil && c < len(m.tapGrid) && m.tapGrid[c] == 1 {
			tapBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#2ecc71")).Bold(true).Render("▲"))
		} else {
			tapBuilder.WriteString(" ")
		}
	}
	tapRow := tapRowStyle.Render(tapBuilder.String())

	return lipgloss.JoinVertical(
		lipgloss.Left,
		playheadRow,
		gridRow,
		tapRow,
	)
}
