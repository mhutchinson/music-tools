package main

import (
	"encoding/json"
	"net/http"
	"sync"
)

// AppStateSnapshot represents a thread-safe snapshot of the metronome state.
type AppStateSnapshot struct {
	Mode             string       `json:"mode"`
	BPM              float64      `json:"bpm"`
	Consistency      float64      `json:"consistency"`
	TotalTaps        int          `json:"total_taps"`
	CurrentBeat      int          `json:"current_beat"`
	CurrentStep      int          `json:"current_step"`
	TimeSignature    string       `json:"time_signature"`
	Diagnostics      Diagnostics  `json:"diagnostics"`
	TapGrid          []int        `json:"tap_grid,omitempty"`
	Taps             []TapInfo    `json:"taps"`
}

var (
	stateMu       sync.RWMutex
	stateSnapshot AppStateSnapshot
)

// UpdateStateSnapshot updates the global thread-safe state snapshot from the model.
func UpdateStateSnapshot(m *model) {
	stateMu.Lock()
	defer stateMu.Unlock()

	sig := m.signatures[m.sigIndex]
	var targetBPM float64
	if m.mode == ModeLocked {
		targetBPM = m.bpm
	}

	var diags Diagnostics
	if m.tapper != nil {
		diags = m.tapper.GetDiagnostics(sig.BeatsPerMeasure, targetBPM)
	}

	// Copy tap grid
	var gridCopy []int
	if m.tapGrid != nil {
		gridCopy = make([]int, len(m.tapGrid))
		copy(gridCopy, m.tapGrid)
	}

	// Copy taps history
	var tapsCopy []TapInfo
	if m.tapper != nil && m.tapper.taps != nil {
		tapsCopy = make([]TapInfo, len(m.tapper.taps))
		copy(tapsCopy, m.tapper.taps)
	}

	var modeStr string
	switch m.mode {
	case ModeFollow:
		modeStr = "Follow"
	case ModeLocked:
		modeStr = "Locked"
	case ModeSetTempo:
		modeStr = "SetTempo"
	}

	stateSnapshot = AppStateSnapshot{
		Mode:             modeStr,
		BPM:              m.bpm,
		Consistency:      m.consistency,
		TotalTaps:        m.totalTaps,
		CurrentBeat:      m.currentBeat,
		CurrentStep:      m.currentStep,
		TimeSignature:    sig.Name,
		Diagnostics:      diags,
		TapGrid:          gridCopy,
		Taps:             tapsCopy,
	}
}

// UpdateStateSnapshotBeat updates only the beat and step fields, avoiding heavy allocations.
func UpdateStateSnapshotBeat(beat, step int) {
	stateMu.Lock()
	defer stateMu.Unlock()
	stateSnapshot.CurrentBeat = beat
	stateSnapshot.CurrentStep = step
}

// StartServer spins up the background HTTP stats server.
func StartServer(addr string) {
	go func() {
		http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			
			stateMu.RLock()
			snap := stateSnapshot
			stateMu.RUnlock()

			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(snap)
		})

		// Ignore errors on listening (e.g. port already in use)
		_ = http.ListenAndServe(addr, nil)
	}()
}
