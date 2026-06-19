package main

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sync"
	"time"
)

type GameMode int

const (
	ModeCalibration GameMode = iota
	ModeSubdivision
	ModeRudiments
)

func (m GameMode) String() string {
	switch m {
	case ModeCalibration:
		return "Latency Calibration"
	case ModeSubdivision:
		return "Subdivision Switcher"
	case ModeRudiments:
		return "Limb Independence / Rudiments"
	default:
		return "Unknown"
	}
}

type SubdivisionType int

const (
	SubQuarter SubdivisionType = iota
	SubEighth
	SubTriplet
	SubSixteenth
)

func (s SubdivisionType) String() string {
	switch s {
	case SubQuarter:
		return "1/4 Notes (Quarter)"
	case SubEighth:
		return "1/8 Notes (Eighth)"
	case SubTriplet:
		return "1/8 Triplet (Triplets)"
	case SubSixteenth:
		return "1/16 Notes (Sixteenth)"
	default:
		return "Unknown"
	}
}

type HitStatus int

const (
	StatusUnplayed HitStatus = iota
	StatusPerfect
	StatusGood
	StatusOk
	StatusMiss
)

type ExpectedHit struct {
	TickIndex int64
	Voice     VoiceType
	Time      time.Time
	Status    HitStatus
	Deviation time.Duration
}

type TimelineStep struct {
	TickInBar      int
	QuarterBeat    int // 1, 2, 3, 4
	ExpectedVoices map[VoiceType]bool
	HitVoices      map[VoiceType]HitStatus
}

type Level struct {
	Index                   int
	Name                    string
	Description             string
	Mode                    GameMode
	Subdivision             SubdivisionType
	PatternIdx              int
	RequiredConsecutiveBars int
}

var Levels = []Level{
	{
		Index:                   1,
		Name:                    "Bass Drum Grounding",
		Description:             "Hit all Bass Drum (▲) expected notes on the quarter beats for 4 bars.",
		Mode:                    ModeSubdivision,
		Subdivision:             SubQuarter,
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   2,
		Name:                    "Hi-Hat Eighth Notes",
		Description:             "Hit all Hi-Hat (◉) expected notes on the eighth subdivisions for 4 bars.",
		Mode:                    ModeSubdivision,
		Subdivision:             SubEighth,
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   3,
		Name:                    "Snare Beat Alternation",
		Description:             "Alternating Snare hits (◓) on beats 2 & 4. Don't miss for 4 bars.",
		Mode:                    ModeSubdivision,
		Subdivision:             SubQuarter,
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   4,
		Name:                    "Single Paradiddle Pattern",
		Description:             "Play the paradiddle: R L R R   L R L L on the 1/16th grid.",
		Mode:                    ModeRudiments,
		PatternIdx:              0, // Paradiddle
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   5,
		Name:                    "Basic Rock Groove",
		Description:             "Independence: Kick on 1&3, Snare on 2&4, Hi-Hat eighth notes.",
		Mode:                    ModeRudiments,
		PatternIdx:              2, // Rock Groove
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   6,
		Name:                    "Triplet Coordination",
		Description:             "Kick on quarter notes while hands play eighth note triplets.",
		Mode:                    ModeRudiments,
		PatternIdx:              3, // Triplet Coordination
		RequiredConsecutiveBars: 4,
	},
	{
		Index:                   7,
		Name:                    "Infinite Switcher Practice",
		Description:             "Challenge Level: Subdivisions switch randomly every 2-4 bars!",
		Mode:                    ModeSubdivision,
		Subdivision:             SubQuarter,
		RequiredConsecutiveBars: 999999, // Infinite
	},
}

type EngineState struct {
	BPM              float64
	Mode             GameMode
	Subdivision      SubdivisionType
	NextSubdivision  SubdivisionType
	BarsUntilChange  int
	ActivePatternIdx int
	PatternName      string
	PatternDesc      string

	LevelIndex           int
	LevelName            string
	LevelDescription     string
	LevelProgress        int
	LevelGoal            int
	LevelCelebration     string
	LevelCelebrationTime time.Time

	Score         int
	Combo         int
	MaxCombo      int
	Streak        int
	Accuracy      float64
	RatingMessage string
	RatingColor   string

	TotalExpected int
	HitsCount     int
	PerfectCount  int
	GoodCount     int
	OkCount       int
	MissCount     int

	CurrentTick int64
	CurrentBeat int
	CurrentBar  int
	IsRunning   bool

	CalibrationTaps []time.Duration
	LatencyOffset   time.Duration
	CalibrationDone bool

	Timeline     []TimelineStep // Grid of the current bar (48 ticks)
	LastHitVoice VoiceType
	LastHitDev   time.Duration
	LastHitRate  string
}

type HitEvent struct {
	Voice     VoiceType
	Timestamp time.Time
}
type Engine struct {
	mu           sync.RWMutex
	state        EngineState
	anchorTime   time.Time
	tickDuration time.Duration
	inputChan    chan HitEvent
	stopChan     chan struct{}
	expectedHits map[int64][]*ExpectedHit

	// Channel to trigger UI updates
	StateChan chan struct{}
}

type RudimentPattern struct {
	Name        string
	Description string
	Beats       int
	Steps       []struct {
		TickOffset int // 0 to 47
		Voice      VoiceType
	}
}

var RudimentPatterns = []RudimentPattern{
	{
		Name:        "Single Paradiddle",
		Description: "Play R-L-R-R L-R-L-L as 1/16th notes",
		Beats:       4,
		Steps: []struct {
			TickOffset int
			Voice      VoiceType
		}{
			{0, VoiceRightHand}, {3, VoiceLeftHand}, {6, VoiceRightHand}, {9, VoiceRightHand},
			{12, VoiceLeftHand}, {15, VoiceRightHand}, {18, VoiceLeftHand}, {21, VoiceLeftHand},
			{24, VoiceRightHand}, {27, VoiceLeftHand}, {30, VoiceRightHand}, {33, VoiceRightHand},
			{36, VoiceLeftHand}, {39, VoiceRightHand}, {42, VoiceLeftHand}, {45, VoiceLeftHand},
		},
	},
	{
		Name:        "Paradiddle + Bass Foot",
		Description: "Paradiddle hands with steady quarter-note foot kick",
		Beats:       4,
		Steps: []struct {
			TickOffset int
			Voice      VoiceType
		}{
			// Hands
			{0, VoiceRightHand}, {3, VoiceLeftHand}, {6, VoiceRightHand}, {9, VoiceRightHand},
			{12, VoiceLeftHand}, {15, VoiceRightHand}, {18, VoiceLeftHand}, {21, VoiceLeftHand},
			{24, VoiceRightHand}, {27, VoiceLeftHand}, {30, VoiceRightHand}, {33, VoiceRightHand},
			{36, VoiceLeftHand}, {39, VoiceRightHand}, {42, VoiceLeftHand}, {45, VoiceLeftHand},
			// Foot
			{0, VoiceFoot}, {12, VoiceFoot}, {24, VoiceFoot}, {36, VoiceFoot},
		},
	},
	{
		Name:        "Basic Rock Groove",
		Description: "Kick on 1 & 3, Snare on 2 & 4, 1/8th Note Hi-Hats",
		Beats:       4,
		Steps: []struct {
			TickOffset int
			Voice      VoiceType
		}{
			// Hi-Hats (Right Hand) on eighths
			{0, VoiceRightHand}, {6, VoiceRightHand}, {12, VoiceRightHand}, {18, VoiceRightHand},
			{24, VoiceRightHand}, {30, VoiceRightHand}, {36, VoiceRightHand}, {42, VoiceRightHand},
			// Snare (Left Hand) on 2 and 4
			{12, VoiceLeftHand}, {36, VoiceLeftHand},
			// Kick (Foot) on 1 and 3
			{0, VoiceFoot}, {24, VoiceFoot},
		},
	},
	{
		Name:        "Triplet Coordination",
		Description: "Quarter-note Kick with alternating triplet Hands (R-L-R L-R-L...)",
		Beats:       4,
		Steps: []struct {
			TickOffset int
			Voice      VoiceType
		}{
			// Kick on quarter notes
			{0, VoiceFoot}, {12, VoiceFoot}, {24, VoiceFoot}, {36, VoiceFoot},
			// Triplet hands (ticks 0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44)
			{0, VoiceRightHand}, {4, VoiceLeftHand}, {8, VoiceRightHand},
			{12, VoiceLeftHand}, {16, VoiceRightHand}, {20, VoiceLeftHand},
			{24, VoiceRightHand}, {28, VoiceLeftHand}, {32, VoiceRightHand},
			{36, VoiceLeftHand}, {40, VoiceRightHand}, {44, VoiceLeftHand},
		},
	},
}

func NewEngine() *Engine {
	e := &Engine{
		inputChan:    make(chan HitEvent, 100),
		stopChan:     make(chan struct{}),
		expectedHits: make(map[int64][]*ExpectedHit),
		StateChan:    make(chan struct{}, 1),
	}

	e.state = EngineState{
		BPM:             100.0,
		Mode:            ModeSubdivision,
		Subdivision:     SubQuarter,
		NextSubdivision: SubEighth,
		BarsUntilChange: 2,
		LatencyOffset:   30 * time.Millisecond, // default fallback
		Timeline:        make([]TimelineStep, 48),

		LevelIndex:       1,
		LevelName:        Levels[0].Name,
		LevelDescription: Levels[0].Description,
		LevelProgress:    0,
		LevelGoal:        Levels[0].RequiredConsecutiveBars,
	}

	e.resetTimelineGrid()
	return e
}

func (e *Engine) Start() {
	e.mu.Lock()
	if e.state.IsRunning {
		e.mu.Unlock()
		return
	}
	e.state.IsRunning = true
	e.anchorTime = time.Now()
	e.mu.Unlock()

	go e.runTimingLoop()
}

func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.state.IsRunning {
		e.mu.Unlock()
		return
	}
	e.state.IsRunning = false
	close(e.stopChan)
	e.mu.Unlock()
}

func (e *Engine) SetBPM(bpm float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if bpm < 30 {
		bpm = 30
	} else if bpm > 240 {
		bpm = 240
	}
	e.state.BPM = bpm
	e.tickDuration = time.Duration((60.0 / bpm / 12.0) * float64(time.Second))
	e.anchorTime = time.Now()
	e.state.CurrentTick = 0
	e.state.CurrentBeat = 0
	e.state.CurrentBar = 0
	e.expectedHits = make(map[int64][]*ExpectedHit)
	e.resetTimelineGrid()
}

func (e *Engine) SetMode(mode GameMode) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state.Mode = mode
	e.resetStats()
	e.expectedHits = make(map[int64][]*ExpectedHit)
	e.resetTimelineGrid()

	if mode == ModeCalibration {
		e.state.CalibrationTaps = nil
		e.state.CalibrationDone = false
	} else if mode == ModeSubdivision {
		e.state.Subdivision = SubQuarter
		e.state.NextSubdivision = SubEighth
		e.state.BarsUntilChange = 2
	}
}

func (e *Engine) SetRudimentPattern(idx int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if idx < 0 || idx >= len(RudimentPatterns) {
		return
	}
	e.state.ActivePatternIdx = idx
	e.state.PatternName = RudimentPatterns[idx].Name
	e.state.PatternDesc = RudimentPatterns[idx].Description
	e.resetStats()
	e.expectedHits = make(map[int64][]*ExpectedHit)
	e.resetTimelineGrid()
}

func (e *Engine) GetState() EngineState {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Deep copy state to prevent concurrent map read/write panic
	stateCopy := e.state

	// Deep copy Timeline slice
	stateCopy.Timeline = make([]TimelineStep, len(e.state.Timeline))
	for i, step := range e.state.Timeline {
		stepCopy := TimelineStep{
			TickInBar:      step.TickInBar,
			QuarterBeat:    step.QuarterBeat,
			ExpectedVoices: make(map[VoiceType]bool),
			HitVoices:      make(map[VoiceType]HitStatus),
		}
		for k, v := range step.ExpectedVoices {
			stepCopy.ExpectedVoices[k] = v
		}
		for k, v := range step.HitVoices {
			stepCopy.HitVoices[k] = v
		}
		stateCopy.Timeline[i] = stepCopy
	}

	// Deep copy CalibrationTaps slice
	if e.state.CalibrationTaps != nil {
		stateCopy.CalibrationTaps = make([]time.Duration, len(e.state.CalibrationTaps))
		copy(stateCopy.CalibrationTaps, e.state.CalibrationTaps)
	}

	return stateCopy
}

func (e *Engine) RegisterHit(voice VoiceType, timestamp time.Time) {
	select {
	case e.inputChan <- HitEvent{Voice: voice, Timestamp: timestamp}:
	default:
		// Drop input if channel is full (prevent locks)
	}
}

func (e *Engine) resetStats() {
	e.state.Score = 0
	e.state.Combo = 0
	e.state.MaxCombo = 0
	e.state.Streak = 0
	e.state.Accuracy = 100.0
	e.state.TotalExpected = 0
	e.state.HitsCount = 0
	e.state.PerfectCount = 0
	e.state.GoodCount = 0
	e.state.OkCount = 0
	e.state.MissCount = 0
	e.state.RatingMessage = ""
	e.state.RatingColor = ""
	e.state.LastHitRate = ""
}

func (e *Engine) resetTimelineGrid() {
	for i := 0; i < 48; i++ {
		e.state.Timeline[i] = TimelineStep{
			TickInBar:      i,
			QuarterBeat:    (i / 12) + 1,
			ExpectedVoices: make(map[VoiceType]bool),
			HitVoices:      make(map[VoiceType]HitStatus),
		}
	}
}

// runTimingLoop is the high-priority thread-locked execution block
func (e *Engine) runTimingLoop() {
	runtime.LockOSThread()

	e.mu.Lock()
	bpm := e.state.BPM
	e.tickDuration = time.Duration((60.0 / bpm / 12.0) * float64(time.Second))
	e.anchorTime = time.Now()
	tickIndex := int64(0)
	e.mu.Unlock()

	for {
		select {
		case <-e.stopChan:
			return
		default:
		}

		e.mu.Lock()
		curDuration := e.tickDuration
		curAnchor := e.anchorTime
		e.mu.Unlock()

		expectedTime := curAnchor.Add(time.Duration(tickIndex) * curDuration)
		sleepDuration := expectedTime.Sub(time.Now())

		if sleepDuration > 0 {
			time.Sleep(sleepDuration)
		} else if sleepDuration < -curDuration*12 {
			// System suspended or massive CPU stutter: reset anchor to re-sync
			e.mu.Lock()
			e.anchorTime = time.Now()
			tickIndex = 0
			e.mu.Unlock()
			continue
		}

		// Process the clock tick!
		e.processTick(tickIndex, expectedTime)
		tickIndex++
	}
}

func (e *Engine) processTick(tick int64, tickTime time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.state.CurrentTick = tick
	tickInBar := int(tick % 48)
	beatInBar := tickInBar / 12
	bar := int(tick / 48)

	e.state.CurrentBeat = beatInBar
	e.state.CurrentBar = bar

	// 1. If we entered a new bar, generate expected hits and update exercise progression
	if tickInBar == 0 {
		// Evaluate the previous bar for level progression
		if bar > 0 && e.state.Mode != ModeCalibration {
			passed := e.checkPreviousBarPass(bar - 1)
			if passed {
				e.state.LevelProgress++
				if e.state.LevelProgress >= e.getLevelGoal() {
					e.triggerLevelUp()
				}
			} else {
				e.state.LevelProgress = 0 // Reset progress if they miss any notes
			}
		}

		e.preGenerateBar(bar, tickTime)
		e.resetTimelineGrid()

		// Update Subdivision Switcher state machine
		if e.state.Mode == ModeSubdivision {
			e.state.BarsUntilChange--
			if e.state.BarsUntilChange <= 0 {
				e.state.Subdivision = e.state.NextSubdivision
				// Pick a different next subdivision randomly
				subOpts := []SubdivisionType{SubQuarter, SubEighth, SubTriplet, SubSixteenth}
				var filtered []SubdivisionType
				for _, s := range subOpts {
					if s != e.state.Subdivision {
						filtered = append(filtered, s)
					}
				}
				e.state.NextSubdivision = filtered[rand.Intn(len(filtered))]
				e.state.BarsUntilChange = rand.Intn(3) + 2 // 2 to 4 bars
			}
		}
	}

	// 2. Play metronome sounds directly from the timing thread
	// In subdivision mode, foot kick acts as metronome on quarter notes
	isDownbeat := (tickInBar == 0)
	isQuarter := (tickInBar%12 == 0)

	if e.state.Mode == ModeCalibration {
		if isQuarter {
			if isDownbeat {
				PlaySound(SoundDownbeat)
			} else {
				PlaySound(SoundBeat)
			}
		}
	} else if e.state.Mode == ModeSubdivision {
		// Quarter note bass drum pulse
		if isQuarter {
			PlaySound(SoundKick)
		}
	} else if e.state.Mode == ModeRudiments {
		// metronome clicks on quarter notes to anchor the rudiment playing
		if isQuarter {
			if isDownbeat {
				PlaySound(SoundDownbeat)
			} else {
				PlaySound(SoundBeat)
			}
		}
	}

	// Populate the local scrolling timeline grid for the UI
	// We read expected hits from this bar and copy them to e.state.Timeline
	if expectedList, ok := e.expectedHits[tick]; ok {
		for _, exp := range expectedList {
			e.state.Timeline[tickInBar].ExpectedVoices[exp.Voice] = true
			if exp.Status != StatusUnplayed {
				e.state.Timeline[tickInBar].HitVoices[exp.Voice] = exp.Status
			}
		}
	}

	// 3. Process inputs that arrived since the last tick
	e.drainAndEvaluateInputs(tickTime)

	// 4. Clean up and mark Misses for expected hits that are too old
	e.checkForMisses(tickTime)

	// Clear level celebration message after 2.5 seconds
	if e.state.LevelCelebration != "" && time.Since(e.state.LevelCelebrationTime) > 2500*time.Millisecond {
		e.state.LevelCelebration = ""
	}

	// Trigger UI refresh via non-blocking channel send
	select {
	case e.StateChan <- struct{}{}:
	default:
	}
}

// preGenerateBar builds expected targets for a given bar
func (e *Engine) preGenerateBar(bar int, barStartTime time.Time) {
	barStartTick := int64(bar * 48)

	// Calibration mode returns early
	if e.state.Mode == ModeCalibration {
		for b := 0; b < 4; b++ {
			tOffset := int64(b * 12)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     VoiceLeftHand,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
		}
		return
	}

	// Intercept Custom Level Generations
	if e.state.LevelIndex == 1 {
		// Level 1: Only Bass Drum (Foot) on beats 1, 2, 3, 4
		for b := 0; b < 4; b++ {
			tOffset := int64(b * 12)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     VoiceFoot,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}
		return
	}

	if e.state.LevelIndex == 2 {
		// Level 2: Only Hi-Hat eighth notes (alternating R L R L ...)
		for t := 0; t < 48; t += 6 {
			tOffset := int64(t)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			voice := VoiceRightHand
			if (t/6)%2 != 0 {
				voice = VoiceLeftHand
			}

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     voice,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}
		return
	}

	if e.state.LevelIndex == 3 {
		// Level 3: Only Snare on beats 2 and 4 (alternating hands or just snare VoiceLeftHand)
		for _, b := range []int{1, 3} {
			tOffset := int64(b * 12)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     VoiceLeftHand,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}
		return
	}

	// Normal level generation logic
	switch e.state.Mode {
	case ModeSubdivision:
		// Steady quarter notes on Foot (Kick)
		for b := 0; b < 4; b++ {
			tOffset := int64(b * 12)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     VoiceFoot,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}

		// Hands playing the target subdivision
		var stepTicks int
		switch e.state.Subdivision {
		case SubQuarter:
			stepTicks = 12
		case SubEighth:
			stepTicks = 6
		case SubTriplet:
			stepTicks = 4
		case SubSixteenth:
			stepTicks = 3
		}

		for t := 0; t < 48; t += stepTicks {
			tOffset := int64(t)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			// Alternate hands R L R L ...
			voice := VoiceRightHand
			if (t/stepTicks)%2 != 0 {
				voice = VoiceLeftHand
			}

			// In Quarter notes, let's just make it Right Hand
			if e.state.Subdivision == SubQuarter {
				voice = VoiceRightHand
			}

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     voice,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}

	case ModeRudiments:
		pat := RudimentPatterns[e.state.ActivePatternIdx]
		for _, step := range pat.Steps {
			tOffset := int64(step.TickOffset)
			absTick := barStartTick + tOffset
			expectedTime := barStartTime.Add(time.Duration(tOffset) * e.tickDuration)

			e.expectedHits[absTick] = append(e.expectedHits[absTick], &ExpectedHit{
				TickIndex: absTick,
				Voice:     step.Voice,
				Time:      expectedTime,
				Status:    StatusUnplayed,
			})
			e.state.TotalExpected++
		}
	}

	// Clean up old expected hits from 2 bars ago to prevent memory growth
	oldBarTick := int64((bar - 2) * 48)
	if oldBarTick >= 0 {
		for i := int64(0); i < 48; i++ {
			delete(e.expectedHits, oldBarTick+i)
		}
	}
}

func (e *Engine) drainAndEvaluateInputs(tickTime time.Time) {
	// Drain the input channel non-blocking
Loop:
	for {
		select {
		case event := <-e.inputChan:
			e.evaluateHit(event)
		default:
			break Loop
		}
	}
}

func (e *Engine) evaluateHit(hit HitEvent) {
	e.state.LastHitVoice = hit.Voice

	// 1. Play immediate audio feedback
	switch hit.Voice {
	case VoiceFoot:
		PlaySound(SoundKick)
	case VoiceLeftHand:
		PlaySound(SoundSnare)
	case VoiceRightHand:
		PlaySound(SoundHiHat)
	}

	// 2. Adjust hit time with our latency offset
	adjustedTime := hit.Timestamp.Add(-e.state.LatencyOffset)

	// If in calibration mode
	if e.state.Mode == ModeCalibration {
		if e.state.CalibrationDone {
			return
		}
		// Look for the closest expected quarter beat click
		var bestExpected *ExpectedHit
		var minDiff time.Duration = 999999 * time.Hour

		for _, expectedList := range e.expectedHits {
			for _, exp := range expectedList {
				if exp.Status != StatusUnplayed {
					continue
				}
				diff := adjustedTime.Sub(exp.Time)
				absDiff := diff
				if diff < 0 {
					absDiff = -diff
				}
				if absDiff < minDiff && absDiff < 300*time.Millisecond {
					minDiff = absDiff
					bestExpected = exp
				}
			}
		}

		if bestExpected != nil {
			// Record raw deviation (using unadjusted hit timestamp to find offset relative to metronome)
			rawDev := hit.Timestamp.Sub(bestExpected.Time)
			e.state.CalibrationTaps = append(e.state.CalibrationTaps, rawDev)
			bestExpected.Status = StatusPerfect

			e.state.LastHitDev = rawDev
			e.state.LastHitRate = "TAP REGISTERED"

			if len(e.state.CalibrationTaps) >= 8 {
				// Finish calibration
				var sum time.Duration
				for _, tap := range e.state.CalibrationTaps {
					sum += tap
				}
				avgOffset := sum / time.Duration(len(e.state.CalibrationTaps))
				if avgOffset < 0 {
					avgOffset = 0 // Latency offset should be positive
				}
				e.state.LatencyOffset = avgOffset
				e.state.CalibrationDone = true
				e.state.RatingMessage = "CALIBRATION DONE!"
				e.state.RatingColor = "#00F0FF"
			} else {
				e.state.RatingMessage = fmt.Sprintf("Tap %d / 8", len(e.state.CalibrationTaps))
				e.state.RatingColor = "#FF2E93"
			}
		}
		return
	}

	// 3. Game Modes Scoring: Find closest unplayed expected hit of matching voice
	var bestExpected *ExpectedHit
	var minDiff time.Duration = 999999 * time.Hour

	// Scan expected hits in current, previous, and next bar
	currentBarStart := int64(e.state.CurrentBar * 48)
	scanStart := currentBarStart - 48
	if scanStart < 0 {
		scanStart = 0
	}
	scanEnd := currentBarStart + 96

	for t := scanStart; t < scanEnd; t++ {
		expectedList, ok := e.expectedHits[t]
		if !ok {
			continue
		}
		for _, exp := range expectedList {
			if exp.Status != StatusUnplayed || exp.Voice != hit.Voice {
				continue
			}

			diff := adjustedTime.Sub(exp.Time)
			absDiff := diff
			if diff < 0 {
				absDiff = -diff
			}

			if absDiff < minDiff && absDiff < 150*time.Millisecond {
				minDiff = absDiff
				bestExpected = exp
			}
		}
	}

	if bestExpected != nil {
		dev := adjustedTime.Sub(bestExpected.Time)
		e.state.LastHitDev = dev
		absDevMs := math.Abs(dev.Seconds() * 1000.0)

		var rating string
		var color string
		var status HitStatus

		switch {
		case absDevMs <= 20.0:
			rating = "PERFECT"
			color = "#00F0FF" // Neon Cyan
			status = StatusPerfect
			e.state.PerfectCount++
			e.state.Score += 100 * (1 + e.state.Combo/10)
		case absDevMs <= 45.0:
			rating = "GOOD"
			color = "#2ecc71" // Green
			status = StatusGood
			e.state.GoodCount++
			e.state.Score += 50 * (1 + e.state.Combo/10)
		case absDevMs <= 85.0:
			rating = "OK"
			color = "#f1c40f" // Yellow
			status = StatusOk
			e.state.OkCount++
			e.state.Score += 20
		default:
			rating = "BAD"
			color = "#e74c3c" // Red
			status = StatusMiss
			e.state.MissCount++
		}

		bestExpected.Status = status
		bestExpected.Deviation = dev
		e.state.HitsCount++
		e.state.LastHitRate = rating

		// Update Timeline grid indicator
		tickInBar := int(bestExpected.TickIndex % 48)
		e.state.Timeline[tickInBar].HitVoices[bestExpected.Voice] = status

		if status != StatusMiss {
			e.state.Combo++
			e.state.Streak++
			if e.state.Combo > e.state.MaxCombo {
				e.state.MaxCombo = e.state.Combo
			}
			e.state.RatingMessage = fmt.Sprintf("%s! (%dms)", rating, int(dev.Seconds()*1000.0))
			e.state.RatingColor = color
		} else {
			e.state.Combo = 0
			e.state.Streak = 0
			e.state.RatingMessage = "LATE / BAD TIME"
			e.state.RatingColor = "#e74c3c"
		}

		e.recalculateAccuracy()
	} else {
		// Ghost hit (overplay)
		e.state.LastHitRate = "GHOST HIT"
		e.state.RatingMessage = "EXTRA TAP!"
		e.state.RatingColor = "#8e44ad" // Purple
	}
}

func (e *Engine) checkForMisses(tickTime time.Time) {
	// Look at expected hits in the past (more than 150ms ago) and mark unplayed ones as Miss
	currentBarStart := int64(e.state.CurrentBar * 48)
	scanStart := currentBarStart - 48
	if scanStart < 0 {
		scanStart = 0
	}
	scanEnd := e.state.CurrentTick

	adjustedThresholdTime := time.Now().Add(-e.state.LatencyOffset).Add(-150 * time.Millisecond)

	for t := scanStart; t <= scanEnd; t++ {
		expectedList, ok := e.expectedHits[t]
		if !ok {
			continue
		}
		for _, exp := range expectedList {
			if exp.Status == StatusUnplayed && exp.Time.Before(adjustedThresholdTime) {
				exp.Status = StatusMiss
				e.state.MissCount++
				e.state.Combo = 0
				e.state.Streak = 0
				e.state.RatingMessage = "MISS!"
				e.state.RatingColor = "#e74c3c"

				// Update timeline grid
				tickInBar := int(exp.TickIndex % 48)
				e.state.Timeline[tickInBar].HitVoices[exp.Voice] = StatusMiss

				e.recalculateAccuracy()
			}
		}
	}
}

func (e *Engine) recalculateAccuracy() {
	totalHitsEvaluated := e.state.PerfectCount + e.state.GoodCount + e.state.OkCount + e.state.MissCount
	if totalHitsEvaluated == 0 {
		e.state.Accuracy = 100.0
		return
	}

	pointsEarned := float64(e.state.PerfectCount*100 + e.state.GoodCount*70 + e.state.OkCount*40)
	maxPointsPossible := float64(totalHitsEvaluated * 100)

	e.state.Accuracy = (pointsEarned / maxPointsPossible) * 100.0
}

func (e *Engine) checkPreviousBarPass(barNum int) bool {
	barStartTick := int64(barNum * 48)
	totalExpectedInBar := 0
	totalHitInBar := 0

	for t := barStartTick; t < barStartTick+48; t++ {
		expectedList, ok := e.expectedHits[t]
		if !ok {
			continue
		}
		for _, exp := range expectedList {
			totalExpectedInBar++
			if exp.Status == StatusPerfect || exp.Status == StatusGood || exp.Status == StatusOk {
				totalHitInBar++
			}
		}
	}

	if totalExpectedInBar == 0 {
		return false
	}

	return totalHitInBar == totalExpectedInBar
}

func (e *Engine) getLevelGoal() int {
	if e.state.LevelIndex < 1 || e.state.LevelIndex > len(Levels) {
		return 4
	}
	return Levels[e.state.LevelIndex-1].RequiredConsecutiveBars
}

func (e *Engine) triggerLevelUp() {
	if e.state.LevelIndex < len(Levels) {
		e.state.LevelIndex++
		newLvl := Levels[e.state.LevelIndex-1]

		e.state.LevelProgress = 0
		e.state.LevelGoal = newLvl.RequiredConsecutiveBars
		e.state.LevelName = newLvl.Name
		e.state.LevelDescription = newLvl.Description
		e.state.LevelCelebration = "LEVEL UP!"
		e.state.LevelCelebrationTime = time.Now()

		e.state.Mode = newLvl.Mode
		if newLvl.Mode == ModeSubdivision {
			e.state.Subdivision = newLvl.Subdivision
			e.state.BarsUntilChange = 2
			e.state.NextSubdivision = SubEighth
		} else if newLvl.Mode == ModeRudiments {
			e.state.ActivePatternIdx = newLvl.PatternIdx
			e.state.PatternName = RudimentPatterns[newLvl.PatternIdx].Name
			e.state.PatternDesc = RudimentPatterns[newLvl.PatternIdx].Description
		}

		PlaySound(SoundLevelUp)
		e.resetStats()
	}
}

func (e *Engine) SetLevel(lvlIdx int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setLevel(lvlIdx)
}

func (e *Engine) setLevel(lvlIdx int) {
	if lvlIdx < 1 || lvlIdx > len(Levels) {
		return
	}
	e.state.LevelIndex = lvlIdx
	e.state.LevelProgress = 0
	e.state.LevelCelebration = fmt.Sprintf("LEVEL %d LOADED", lvlIdx)
	e.state.LevelCelebrationTime = time.Now()

	newLvl := Levels[lvlIdx-1]
	e.state.LevelGoal = newLvl.RequiredConsecutiveBars
	e.state.LevelName = newLvl.Name
	e.state.LevelDescription = newLvl.Description
	e.state.Mode = newLvl.Mode

	if newLvl.Mode == ModeSubdivision {
		e.state.Subdivision = newLvl.Subdivision
		e.state.BarsUntilChange = 2
		e.state.NextSubdivision = SubEighth
	} else if newLvl.Mode == ModeRudiments {
		e.state.ActivePatternIdx = newLvl.PatternIdx
		e.state.PatternName = RudimentPatterns[newLvl.PatternIdx].Name
		e.state.PatternDesc = RudimentPatterns[newLvl.PatternIdx].Description
	}

	e.expectedHits = make(map[int64][]*ExpectedHit)
	e.resetTimelineGrid()
	e.resetStats()
}
