package main

import (
	"math"
	"testing"
	"time"
)

func TestTapper_BPM(t *testing.T) {
	tapper := NewTapper(10, 2*time.Second)

	// Test 1: Single tap should return 0 BPM
	now := time.Now()
	bpm, cv, count := tapper.Tap(now, 0) // Beat 1 (index 0)
	if bpm != 0 || cv != 0 || count != 1 {
		t.Errorf("Expected 0 BPM, 0 CV, count 1 on first tap; got bpm=%f, cv=%f, count=%d", bpm, cv, count)
	}

	// Test 2: Two taps exactly 500ms apart (120 BPM)
	now = now.Add(500 * time.Millisecond)
	bpm, cv, count = tapper.Tap(now, 1) // Beat 2 (index 1)
	if math.Abs(bpm-120.0) > 0.001 {
		t.Errorf("Expected 120.0 BPM, got %f", bpm)
	}
	if cv != 0 {
		t.Errorf("Expected 0%% coefficient of variation (perfect consistency) for 1 interval, got %f%%", cv)
	}
	if count != 2 {
		t.Errorf("Expected count 2, got %d", count)
	}

	// Test 3: Multiple taps with identical spacing (120 BPM)
	for i := 0; i < 5; i++ {
		now = now.Add(500 * time.Millisecond)
		bpm, cv, count = tapper.Tap(now, (i+2)%4)
	}
	if math.Abs(bpm-120.0) > 0.001 {
		t.Errorf("Expected 120.0 BPM, got %f", bpm)
	}
	if cv > 0.001 {
		t.Errorf("Expected consistency to remain near 0%%, got %f%%", cv)
	}
	if count != 7 {
		t.Errorf("Expected count 7, got %d", count)
	}
}

func TestTapper_Consistency(t *testing.T) {
	tapper := NewTapper(10, 2*time.Second)

	// Tap sequence with differing intervals:
	// 500ms, 600ms, 400ms -> average is 500ms (120 BPM)
	// but there is variance.
	now := time.Now()
	tapper.Tap(now, 0) // Beat 1

	now = now.Add(500 * time.Millisecond)
	tapper.Tap(now, 1) // Beat 2

	now = now.Add(600 * time.Millisecond)
	tapper.Tap(now, 2) // Beat 3

	now = now.Add(400 * time.Millisecond)
	bpm, cv, count := tapper.Tap(now, 3) // Beat 4

	// Mean interval = (500 + 600 + 400) / 3 = 500ms
	// BPM should be 120.0
	if math.Abs(bpm-120.0) > 0.001 {
		t.Errorf("Expected 120.0 BPM, got %f", bpm)
	}

	// Standard Deviation of {0.5, 0.6, 0.4}:
	// mean = 0.5
	// dev^2 sum = (0.5-0.5)^2 + (0.6-0.5)^2 + (0.4-0.5)^2 = 0 + 0.01 + 0.01 = 0.02
	// variance = 0.02 / 3 = 0.006666...
	// stddev = sqrt(0.006666...) ≈ 0.081649658
	// cv% = (stddev / mean) * 100 = (0.081649658 / 0.5) * 100 ≈ 16.3299%
	expectedCV := (math.Sqrt(0.02/3.0) / 0.5) * 100.0
	if math.Abs(cv-expectedCV) > 0.001 {
		t.Errorf("Expected CV %f%%, got %f%%", expectedCV, cv)
	}

	if count != 4 {
		t.Errorf("Expected count 4, got %d", count)
	}
}

func TestTapper_Timeout(t *testing.T) {
	timeout := 1 * time.Second
	tapper := NewTapper(5, timeout)

	now := time.Now()
	tapper.Tap(now, 0)
	now = now.Add(500 * time.Millisecond)
	tapper.Tap(now, 1)

	if tapper.HistoryCount() != 2 {
		t.Errorf("Expected history count 2, got %d", tapper.HistoryCount())
	}

	// Tap after timeout duration (1.5 seconds)
	now = now.Add(1500 * time.Millisecond)
	bpm, _, count := tapper.Tap(now, 0)

	// Should reset and treat this as first tap in new sequence (BPM = 0, count = 1)
	if count != 1 {
		t.Errorf("Expected history to reset, count should be 1, got %d", count)
	}
	if bpm != 0 {
		t.Errorf("Expected BPM to reset to 0, got %f", bpm)
	}
}

func TestConsistencyLabel(t *testing.T) {
	tests := []struct {
		cv            float64
		expectedLabel string
	}{
		{0.0, "N/A"},
		{1.0, "Excellent"},
		{2.5, "Good"},
		{5.0, "Okay"},
		{8.0, "Loose"},
	}

	for _, tt := range tests {
		label, _ := ConsistencyLabel(tt.cv)
		if label != tt.expectedLabel {
			t.Errorf("For CV %f, expected label %s; got %s", tt.cv, tt.expectedLabel, label)
		}
	}
}

func TestTapper_Diagnostics(t *testing.T) {
	tapper := NewTapper(10, 2*time.Second)

	// Less than 2 taps should return N/A
	d1 := tapper.GetDiagnostics(4, 0)
	if d1.LastLabel != "N/A" {
		t.Errorf("Expected N/A diagnostics for <2 taps, got %s", d1.LastLabel)
	}

	now := time.Now()
	tapper.Tap(now, 0) // Beat 1 (index 0)

	now = now.Add(500 * time.Millisecond)
	tapper.Tap(now, 1) // Beat 2 (index 1) (interval 500ms)

	now = now.Add(500 * time.Millisecond)
	tapper.Tap(now, 2) // Beat 3 (index 2) (interval 500ms)

	// Now avg is 500ms.
	// Tap a very late beat (600ms = 20% late) -> Dragging
	now = now.Add(600 * time.Millisecond)
	tapper.Tap(now, 3) // Beat 4 (index 3)

	d2 := tapper.GetDiagnostics(4, 0)
	if d2.LastLabel != "Dragging" {
		t.Errorf("Expected LastLabel 'Dragging', got '%s'", d2.LastLabel)
	}
	
	// Tap a very early beat (400ms = 20% early) -> Rushing
	now = now.Add(400 * time.Millisecond)
	tapper.Tap(now, 0) // Beat 1 (index 0)
	
	d3 := tapper.GetDiagnostics(4, 0)
	if d3.LastLabel != "Rushing" {
		t.Errorf("Expected LastLabel 'Rushing', got '%s'", d3.LastLabel)
	}

	// Test target BPM mode: lock tempo at 60 BPM (1000ms interval)
	// Tap a beat 800ms later (which is 200ms/20% early relative to 1000ms target)
	now = now.Add(800 * time.Millisecond)
	tapper.Tap(now, 1) // Beat 2
	
	// If we use targetBPM = 60, it should recognize it as Rushing (-200ms deviation)
	d4 := tapper.GetDiagnostics(4, 60.0)
	if d4.LastLabel != "Rushing" {
		t.Errorf("Expected LastLabel 'Rushing' relative to 60 BPM target, got '%s'", d4.LastLabel)
	}
	if math.Abs(d4.LastDeviation - (-0.2)) > 0.001 {
		t.Errorf("Expected -0.2s deviation relative to 60 BPM target, got %f", d4.LastDeviation)
	}
}
