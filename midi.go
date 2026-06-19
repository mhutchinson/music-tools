package main

import (
	"fmt"
	"sync"
	"time"

	"gitlab.com/gomidi/midi/v2"
	"gitlab.com/gomidi/midi/v2/drivers"
	_ "gitlab.com/gomidi/midi/v2/drivers/rtmididrv"
)

type VoiceType int

const (
	VoiceFoot VoiceType = iota
	VoiceLeftHand
	VoiceRightHand
)

func (v VoiceType) String() string {
	switch v {
	case VoiceFoot:
		return "Foot (K)"
	case VoiceLeftHand:
		return "Left Hand (L)"
	case VoiceRightHand:
		return "Right Hand (R)"
	default:
		return "Unknown"
	}
}

var (
	midiInPort   drivers.In
	midiInOpen   bool
	midiListener sync.Mutex
	stopListener func()
)

// ListMidiDevices returns a list of all available MIDI input device names.
func ListMidiDevices() []string {
	midiListener.Lock()
	defer midiListener.Unlock()

	// Gather ports
	ports := midi.GetInPorts()
	names := make([]string, len(ports))
	for i, p := range ports {
		names[i] = p.String()
	}
	return names
}

// StartMidiListener connects to the specified MIDI device and triggers onHit for MIDI NoteOn events.
func StartMidiListener(deviceName string, onHit func(voice VoiceType, timestamp time.Time)) error {
	midiListener.Lock()
	defer midiListener.Unlock()

	if midiInOpen {
		_ = midiInPort.Close()
		midiInOpen = false
	}

	ports := midi.GetInPorts()
	var selectedPort drivers.In
	found := false

	for _, p := range ports {
		if p.String() == deviceName {
			selectedPort = p
			found = true
			break
		}
	}

	if !found {
		if len(ports) > 0 {
			selectedPort = ports[0]
			found = true
		} else {
			return fmt.Errorf("no MIDI devices available")
		}
	}

	err := selectedPort.Open()
	if err != nil {
		return fmt.Errorf("failed to open MIDI port %s: %w", selectedPort.String(), err)
	}

	// Set up the receiver
	stopFn, err := midi.ListenTo(selectedPort, func(msg midi.Message, timestampms int32) {
		// Timestamp IMMEDIATELY upon callback entry for precision
		recvTime := time.Now()

		var channel, key, velocity uint8
		if msg.GetNoteOn(&channel, &key, &velocity) && velocity > 0 {
			voice, ok := MapMidiNoteToVoice(key)
			if ok {
				onHit(voice, recvTime)
			}
		}
	})

	if err != nil {
		_ = selectedPort.Close()
		return fmt.Errorf("failed to start MIDI listener: %w", err)
	}

	midiInPort = selectedPort
	midiInOpen = true
	stopListener = stopFn

	return nil
}

// StopMidiListener closes the active MIDI input port.
func StopMidiListener() {
	midiListener.Lock()
	defer midiListener.Unlock()

	if midiInOpen {
		if stopListener != nil {
			stopListener()
			stopListener = nil
		}
		_ = midiInPort.Close()
		midiInOpen = false
	}
}

// CloseMidiDriver shuts down the MIDI driver (should be called on app exit).
func CloseMidiDriver() {
	midi.CloseDriver()
}

// MapMidiNoteToVoice maps General MIDI percussion notes to Foot, Left Hand, and Right Hand.
func MapMidiNoteToVoice(note uint8) (VoiceType, bool) {
	switch note {
	// 1. Kick/Bass Drum notes -> VoiceFoot
	case 35, 36: // Acoustic Bass Drum, Bass Drum 1
		return VoiceFoot, true

	// 2. Snare Drum and Rimshot -> VoiceLeftHand
	case 37, 38, 40: // Side Stick, Acoustic Snare, Electric Snare
		return VoiceLeftHand, true

	// 3. Hi-Hat, Ride, Crash -> VoiceRightHand
	case 42, 44, 46, 49, 51, 55, 59: // Closed Hi-Hat, Pedal Hi-Hat, Open Hi-Hat, Crash Cymbal 1, Ride Cymbal 1, Splash Cymbal, Ride Cymbal 2
		return VoiceRightHand, true

	// Fallback mappings based on pitch ranges if using an unmapped drum pad/keyboard controller
	default:
		if note < 37 {
			return VoiceFoot, true // Low octave is bass foot
		} else if note >= 37 && note <= 41 {
			return VoiceLeftHand, true // Mid-low is snare/toms (left hand)
		} else {
			return VoiceRightHand, true // Anything higher is cymbals/hi-hats (right hand)
		}
	}
}
