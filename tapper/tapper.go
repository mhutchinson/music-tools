package main

import (
	"math"
	"time"
)

// TapInfo stores detailed timing information for a single tap event.
type TapInfo struct {
	Time      time.Time
	Interval  time.Duration // Time since the previous tap (0 for the first tap)
	BeatIndex int           // 0-indexed beat index in the measure (0 = Beat 1)
}

// Tapper handles the tap history and calculates the tempo and timing stats.
type Tapper struct {
	taps    []TapInfo
	maxTaps int
	timeout time.Duration
}

// NewTapper creates a new Tapper.
func NewTapper(maxTaps int, timeout time.Duration) *Tapper {
	return &Tapper{
		taps:    make([]TapInfo, 0, maxTaps),
		maxTaps: maxTaps,
		timeout: timeout,
	}
}

// Tap registers a new tap event and returns the current BPM and consistency metrics.
func (t *Tapper) Tap(now time.Time, beatIndex int) (bpm float64, consistency float64, totalTaps int) {
	// If the last tap was too long ago, reset the history
	if len(t.taps) > 0 && now.Sub(t.taps[len(t.taps)-1].Time) > t.timeout {
		t.Reset()
	}

	var interval time.Duration
	if len(t.taps) > 0 {
		interval = now.Sub(t.taps[len(t.taps)-1].Time)
	}

	// Append the new tap info
	t.taps = append(t.taps, TapInfo{
		Time:      now,
		Interval:  interval,
		BeatIndex: beatIndex,
	})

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
	// We need at least 2 taps (1 interval) to calculate stats
	if len(t.taps) < 2 {
		return 0, 0
	}

	// We count intervals, which exclude the very first tap if it has interval 0
	var intervals []float64
	var sum float64
	for _, tap := range t.taps {
		if tap.Interval > 0 {
			diff := tap.Interval.Seconds()
			intervals = append(intervals, diff)
			sum += diff
		}
	}

	if len(intervals) == 0 {
		return 0, 0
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

// BeatDiag represents the averaged timing diagnostics for a specific beat in the measure.
type BeatDiag struct {
	BeatNum      int     // 1-indexed beat number (1, 2, 3...)
	AvgDeviation float64 // average deviation in seconds (negative is early/pushing, positive is late/pulling)
	Label        string  // "Steady", "Rushing", "Dragging", or "No Data"
}

// Diagnostics holds all timing analysis.
type Diagnostics struct {
	LastDeviation float64    // last tap deviation in seconds
	LastDevPct    float64    // last tap deviation as percentage of average interval
	LastLabel     string     // "Steady", "Early", "Late", "Rushing", "Dragging", or "N/A"
	BeatDiags     []BeatDiag // diagnostics for each beat position
}

// GetDiagnostics calculates push/pull stats and beat-by-beat drift.
func (t *Tapper) GetDiagnostics(beatsPerMeasure int, targetBPM float64) Diagnostics {
	var diags Diagnostics
	if len(t.taps) < 2 {
		diags.LastLabel = "N/A"
		return diags
	}

	// 1. Calculate the reference interval
	var avgIntervalSecs float64
	if targetBPM > 0 {
		avgIntervalSecs = 60.0 / targetBPM
	} else {
		var totalInterval time.Duration
		var intervalCount int
		for _, tap := range t.taps {
			if tap.Interval > 0 {
				totalInterval += tap.Interval
				intervalCount++
			}
		}
		if intervalCount == 0 {
			diags.LastLabel = "N/A"
			return diags
		}
		avgIntervalSecs = totalInterval.Seconds() / float64(intervalCount)
	}

	// 2. Compute last tap deviation
	lastTap := t.taps[len(t.taps)-1]
	if lastTap.Interval > 0 {
		lastDev := lastTap.Interval.Seconds() - avgIntervalSecs
		diags.LastDeviation = lastDev

		devPct := lastDev / avgIntervalSecs
		diags.LastDevPct = devPct
		switch {
		case devPct < -0.06:
			diags.LastLabel = "Rushing"
		case devPct < -0.02:
			diags.LastLabel = "Early"
		case devPct > 0.06:
			diags.LastLabel = "Dragging"
		case devPct > 0.02:
			diags.LastLabel = "Late"
		default:
			diags.LastLabel = "Steady"
		}
	} else {
		diags.LastLabel = "N/A"
	}

	// 3. Compute beat-by-beat averages
	beatSums := make([]float64, beatsPerMeasure)
	beatCounts := make([]int, beatsPerMeasure)

	for _, tap := range t.taps {
		if tap.Interval == 0 {
			continue // skip initial tap anchor
		}
		dev := tap.Interval.Seconds() - avgIntervalSecs
		beatSums[tap.BeatIndex] += dev
		beatCounts[tap.BeatIndex]++
	}

	diags.BeatDiags = make([]BeatDiag, beatsPerMeasure)
	for i := 0; i < beatsPerMeasure; i++ {
		bd := BeatDiag{BeatNum: i + 1}
		if beatCounts[i] > 0 {
			bd.AvgDeviation = beatSums[i] / float64(beatCounts[i])
			devPct := bd.AvgDeviation / avgIntervalSecs

			// Slightly tighter thresholds for averaged drift
			switch {
			case devPct < -0.025:
				bd.Label = "Rushing"
			case devPct > 0.025:
				bd.Label = "Dragging"
			default:
				bd.Label = "Steady"
			}
		} else {
			bd.Label = "No Data"
		}
		diags.BeatDiags[i] = bd
	}

	return diags
}
