package main

import (
	"testing"
	"time"
)

func TestEngineCalibration(t *testing.T) {
	// Create engine without UI triggers
	e := NewEngine()
	e.SetMode(ModeCalibration)

	// Set a clean BPM (100 BPM -> 600ms per beat)
	e.SetBPM(100)

	// Pre-generate expectations for Bar 0 and Bar 1
	startTime := time.Now()
	e.mu.Lock()
	e.anchorTime = startTime
	e.preGenerateBar(0, startTime)
	e.preGenerateBar(1, startTime.Add(2400*time.Millisecond)) // 4 beats * 600ms = 2400ms
	e.mu.Unlock()

	// In calibration mode, expectation is on beats 1, 2, 3, 4 (0ms, 600ms, 1200ms, 1800ms)
	// Simulate 8 taps, each exactly 45ms late
	for i := 0; i < 8; i++ {
		beatTime := startTime.Add(time.Duration(i) * 600 * time.Millisecond)
		tapTime := beatTime.Add(45 * time.Millisecond)
		e.evaluateHit(HitEvent{Voice: VoiceLeftHand, Timestamp: tapTime})
	}

	state := e.GetState()
	if !state.CalibrationDone {
		t.Fatalf("Expected calibration to be completed after 8 taps")
	}

	expectedLatency := 45 * time.Millisecond
	// Allowed float/duration accuracy range
	diff := state.LatencyOffset - expectedLatency
	if diff < -time.Millisecond || diff > time.Millisecond {
		t.Errorf("Expected LatencyOffset to be close to 45ms, got %v", state.LatencyOffset)
	}
}

func TestEngineEvaluation(t *testing.T) {
	e := NewEngine()
	e.SetMode(ModeSubdivision) // defaults to Subdivision = SubQuarter
	e.SetBPM(120)              // 120 BPM -> 500ms per beat, 12 ticks/beat -> 41.67ms/tick

	e.mu.Lock()
	// Set LatencyOffset to 0 for pure timing math
	e.state.LatencyOffset = 0
	startTime := time.Now()
	e.anchorTime = startTime
	e.preGenerateBar(0, startTime)
	e.mu.Unlock()

	// Subdivision SubQuarter: expectations for Foot (Kick) on beats 1, 2, 3, 4 (0ms, 500ms, 1000ms, 1500ms)
	// and Right Hand (Hi-Hat) on beat 1, 2, 3, 4 (since SubQuarter targets beats)

	// 1. Simulate PERFECT tap (exactly on beat 2)
	beat2Time := startTime.Add(500 * time.Millisecond)
	e.evaluateHit(HitEvent{Voice: VoiceFoot, Timestamp: beat2Time})

	state := e.GetState()
	if state.PerfectCount != 1 {
		t.Errorf("Expected 1 perfect hit, got %d", state.PerfectCount)
	}
	if state.LastHitRate != "PERFECT" {
		t.Errorf("Expected PERFECT rating, got %s", state.LastHitRate)
	}

	// 2. Simulate GOOD tap (30ms late on beat 3)
	beat3Time := startTime.Add(1000 * time.Millisecond)
	e.evaluateHit(HitEvent{Voice: VoiceFoot, Timestamp: beat3Time.Add(30 * time.Millisecond)})

	state = e.GetState()
	if state.GoodCount != 1 {
		t.Errorf("Expected 1 good hit, got %d", state.GoodCount)
	}
	if state.LastHitRate != "GOOD" {
		t.Errorf("Expected GOOD rating, got %s", state.LastHitRate)
	}

	// 3. Simulate OK tap (70ms late on beat 4)
	beat4Time := startTime.Add(1500 * time.Millisecond)
	e.evaluateHit(HitEvent{Voice: VoiceFoot, Timestamp: beat4Time.Add(70 * time.Millisecond)})

	state = e.GetState()
	if state.OkCount != 1 {
		t.Errorf("Expected 1 OK hit, got %d", state.OkCount)
	}
	if state.LastHitRate != "OK" {
		t.Errorf("Expected OK rating, got %s", state.LastHitRate)
	}
}

func TestLevelProgression(t *testing.T) {
	e := NewEngine()
	e.SetBPM(100) // 100 BPM -> 600ms per beat, 2400ms per bar

	// We start at Level 1 by default (4 bars required)
	state := e.GetState()
	if state.LevelIndex != 1 {
		t.Fatalf("Expected starting level index to be 1, got %d", state.LevelIndex)
	}

	startTime := time.Now()
	e.mu.Lock()
	e.anchorTime = startTime
	e.state.LatencyOffset = 0
	e.mu.Unlock()

	// Simulate playing 4 bars (Bar 0, 1, 2, 3) perfectly
	for bar := 0; bar < 4; bar++ {
		barStartTime := startTime.Add(time.Duration(bar) * 2400 * time.Millisecond)

		e.mu.Lock()
		e.state.CurrentBar = bar
		e.state.CurrentTick = int64(bar * 48)
		e.preGenerateBar(bar, barStartTime)
		e.mu.Unlock()

		// Level 1 expectations: Bass Drum (VoiceFoot) on beats 1, 2, 3, 4
		for beat := 0; beat < 4; beat++ {
			tapTime := barStartTime.Add(time.Duration(beat) * 600 * time.Millisecond)
			e.evaluateHit(HitEvent{Voice: VoiceFoot, Timestamp: tapTime})
		}

		// At the start of the next bar (e.g., when transitioning bar), check progress
		e.mu.Lock()
		// Simulates processTick bar boundary evaluation
		passed := e.checkPreviousBarPass(bar)
		if passed {
			e.state.LevelProgress++
			if e.state.LevelProgress >= e.getLevelGoal() {
				e.triggerLevelUp()
			}
		}
		e.mu.Unlock()
	}

	// Verify that Level Up was triggered and we are now on Level 2!
	state = e.GetState()
	if state.LevelIndex != 2 {
		t.Errorf("Expected LevelIndex to advance to 2, got %d", state.LevelIndex)
	}
}
