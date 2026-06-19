package main

import (
	"bytes"
	"io"
	"math"
	"time"

	"github.com/ebitengine/oto/v3"
)

var (
	audioCtx       *oto.Context
	playerDownbeat *oto.Player
	playerBeat     *oto.Player
	audioReady     bool
)

// InitAudio initializes the low-latency audio engine and synthesizes metronome clicks.
func InitAudio() {
	op := &oto.NewContextOptions{
		SampleRate:   44100,
		ChannelCount: 1, // Mono is sufficient for clicks
		Format:       oto.FormatSignedInt16LE,
	}

	ctx, ready, err := oto.NewContext(op)
	if err != nil {
		// Fallback to no audio if context initialization fails
		return
	}

	// Wait for the context to be ready (usually instantaneous on macOS)
	<-ready

	audioCtx = ctx

	// Generate click sounds
	downbeatPCM := generateSineWave(950.0, 50*time.Millisecond, 44100)
	beatPCM := generateSineWave(600.0, 50*time.Millisecond, 44100)

	playerDownbeat = ctx.NewPlayer(bytes.NewReader(downbeatPCM))
	playerBeat = ctx.NewPlayer(bytes.NewReader(beatPCM))

	audioReady = true
}

// generateSineWave synthesizes a sine wave and returns the 16-bit PCM bytes.
func generateSineWave(freq float64, duration time.Duration, sampleRate int) []byte {
	numSamples := int(float64(sampleRate) * duration.Seconds())
	buf := make([]byte, numSamples*2)

	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		val := math.Sin(2.0 * math.Pi * freq * t)

		// Fade-in/out to prevent speaker pops/clicks
		fadeTime := 0.006 // 6ms fade
		fadeSamples := int(float64(sampleRate) * fadeTime)
		if i < fadeSamples {
			val *= float64(i) / float64(fadeSamples)
		} else if i > numSamples-fadeSamples {
			val *= float64(numSamples-i) / float64(fadeSamples)
		}

		// Scale to a comfortable volume
		sample := int16(val * 11000.0)

		buf[2*i] = byte(sample)
		buf[2*i+1] = byte(sample >> 8)
	}
	return buf
}

// PlayDownbeat triggers the downbeat sound instantly.
func PlayDownbeat() {
	if !audioReady || playerDownbeat == nil {
		return
	}
	playerDownbeat.Reset()
	_, _ = playerDownbeat.Seek(0, io.SeekStart)
	playerDownbeat.Play()
}

// PlayBeat triggers the normal beat sound instantly.
func PlayBeat() {
	if !audioReady || playerBeat == nil {
		return
	}
	playerBeat.Reset()
	_, _ = playerBeat.Seek(0, io.SeekStart)
	playerBeat.Play()
}
