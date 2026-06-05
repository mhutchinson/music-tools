package main

import (
	"math"
	"time"
)

// Tapper handles the tap history and calculates the tempo.
type Tapper struct {
	taps       []time.Time
	maxTaps    int
	timeout    time.Duration
}

// NewTapper creates a new Tapper.
func NewTapper(maxTaps int, timeout time.Duration) *Tapper {
	return &Tapper{
		taps:    make([]time.Time, 0, maxTaps),
		maxTaps: maxTaps,
		timeout: timeout,
	}
}

// Tap registers a new tap event and returns the current BPM and consistency metrics.
func (t *Tapper) Tap(now time.Time) (bpm float64, consistency float64, totalTaps int) {
	// If the last tap was too long ago, reset the history
	if len(t.taps) > 0 && now.Sub(t.taps[len(t.taps)-1]) > t.timeout {
		t.Reset()
	}

	// Append the new tap
	t.taps = append(t.taps, now)
	if len(t.taps) > t.maxTaps {
		t.taps = t.taps[1:]
	}

	bpm, consistency = t.Stats()
	return bpm, consistency, len(t.taps)
}

// Reset clears the tap history.
func (t *Tapper) Reset() {
	t.taps = t.taps[:0]
}

// HistoryCount returns the number of taps currently stored.
func (t *Tapper) HistoryCount() int {
	return len(t.taps)
}

// Stats calculates the current BPM and standard deviation of tap intervals.
func (t *Tapper) Stats() (bpm float64, consistency float64) {
	if len(t.taps) < 2 {
		return 0, 0
	}

	intervals := make([]float64, len(t.taps)-1)
	var sum float64
	for i := 1; i < len(t.taps); i++ {
		diff := t.taps[i].Sub(t.taps[i-1]).Seconds()
		intervals[i-1] = diff
		sum += diff
	}
	mean := sum / float64(len(intervals))

	var varianceSum float64
	for _, diff := range intervals {
		varianceSum += (diff - mean) * (diff - mean)
	}
	variance := varianceSum / float64(len(intervals))
	stdDev := math.Sqrt(variance)

	// Coefficient of variation (CV) as percentage
	cvPercent := 0.0
	if mean > 0 {
		cvPercent = (stdDev / mean) * 100.0
	}

	bpm = 60.0 / mean
	return bpm, cvPercent
}

// ConsistencyLabel returns a human-readable description of tapping stability.
func ConsistencyLabel(cv float64) (label string, color string) {
	switch {
	case cv == 0:
		return "N/A", "#7f8c8d" // Grey
	case cv < 1.5:
		return "Excellent", "#2ecc71" // Green
	case cv < 3.5:
		return "Good", "#3498db" // Blue
	case cv < 6.0:
		return "Okay", "#f1c40f" // Yellow
	default:
		return "Loose", "#e74c3c" // Red
	}
}
