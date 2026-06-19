package main

import (
	"bytes"
	"io"
	"math"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

type SoundID int

const (
	SoundDownbeat SoundID = iota
	SoundBeat
	SoundKick
	SoundSnare
	SoundHiHat
	SoundLevelUp
)

var (
	audioCtx *oto.Context
	audioMu  sync.Mutex
	players  map[SoundID]*oto.Player
	buffers  map[SoundID][]byte
	ready    bool
)

// InitAudio initializes the low-latency audio engine and pre-synthesizes the click & drum sounds.
func InitAudio() {
	audioMu.Lock()
	defer audioMu.Unlock()

	if ready {
		return
	}

	op := &oto.NewContextOptions{
		SampleRate:   44100,
		ChannelCount: 1, // Mono is sufficient for rhythmic training clicks/percussion
		Format:       oto.FormatSignedInt16LE,
	}

	ctx, readyChan, err := oto.NewContext(op)
	if err != nil {
		return
	}

	go func() {
		// Wait for the context to be ready (usually instantaneous on macOS) in a background goroutine
		<-readyChan

		audioMu.Lock()
		audioCtx = ctx

		players = make(map[SoundID]*oto.Player)
		buffers = make(map[SoundID][]byte)

		// Pre-synthesize all sounds to RAM buffers
		sampleRate := 44100
		buffers[SoundDownbeat] = generateSineWave(1000.0, 40*time.Millisecond, sampleRate, 0.4)
		buffers[SoundBeat] = generateSineWave(600.0, 40*time.Millisecond, sampleRate, 0.3)
		buffers[SoundKick] = generateBassDrum(120*time.Millisecond, sampleRate, 0.8)
		buffers[SoundSnare] = generateSnare(100*time.Millisecond, sampleRate, 0.6)
		buffers[SoundHiHat] = generateHiHat(40*time.Millisecond, sampleRate, 0.5)
		buffers[SoundLevelUp] = generateLevelUpChime(sampleRate)

		// Create reusable players for each sound source
		for id, buf := range buffers {
			players[id] = audioCtx.NewPlayer(bytes.NewReader(buf))
		}

		ready = true
		audioMu.Unlock()
	}()
}

// PlaySound triggers the sound corresponding to the SoundID in a non-blocking, low-latency manner.
func PlaySound(id SoundID) {
	audioMu.Lock()
	defer audioMu.Unlock()

	if !ready {
		return
	}

	p, exists := players[id]
	if !exists || p == nil {
		return
	}

	// Rewind the player to start and play
	p.Reset()
	_, _ = p.Seek(0, io.SeekStart)
	p.Play()
}

// generateSineWave synthesizes a basic sine wave click.
func generateSineWave(freq float64, duration time.Duration, sampleRate int, volume float64) []byte {
	numSamples := int(float64(sampleRate) * duration.Seconds())
	buf := make([]byte, numSamples*2)

	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		val := math.Sin(2.0 * math.Pi * freq * t)

		// Linear fade-out to prevent speaker pops/clicks
		fadeTime := 0.005 // 5ms fade
		fadeSamples := int(float64(sampleRate) * fadeTime)
		if i < fadeSamples {
			val *= float64(i) / float64(fadeSamples)
		} else if i > numSamples-fadeSamples {
			val *= float64(numSamples-i) / float64(fadeSamples)
		}

		sample := int16(val * volume * 32767.0)
		buf[2*i] = byte(sample)
		buf[2*i+1] = byte(sample >> 8)
	}
	return buf
}

// generateBassDrum synthesizes a kick drum: a pitch decay sweep from 150Hz down to 45Hz.
func generateBassDrum(duration time.Duration, sampleRate int, volume float64) []byte {
	numSamples := int(float64(sampleRate) * duration.Seconds())
	buf := make([]byte, numSamples*2)

	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)

		// Exponential amplitude decay
		decay := math.Exp(-12.0 * t)

		// Pitch sweep: frequency sweeps down very quickly
		freq := 45.0 + 105.0*math.Exp(-45.0*t)
		val := math.Sin(2.0 * math.Pi * freq * t) * decay

		sample := int16(val * volume * 32767.0)
		buf[2*i] = byte(sample)
		buf[2*i+1] = byte(sample >> 8)
	}
	return buf
}

// generateSnare synthesizes a snare drum: a 180Hz sine tone mixed with white noise.
func generateSnare(duration time.Duration, sampleRate int, volume float64) []byte {
	numSamples := int(float64(sampleRate) * duration.Seconds())
	buf := make([]byte, numSamples*2)

	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)

		// Tone component (body)
		toneDecay := math.Exp(-22.0 * t)
		tone := math.Sin(2.0*math.Pi*180.0*t) * toneDecay

		// Noise component (snare wires/crackle)
		noiseDecay := math.Exp(-14.0 * t)
		// Multi-congruential pseudo-random noise generator to avoid heavy math
		noiseVal := (float64((i*1103515245+12345)%65536)/32768.0 - 1.0) * noiseDecay

		val := 0.45*tone + 0.55*noiseVal
		// Limit signal to avoid clipping
		if val > 1.0 {
			val = 1.0
		} else if val < -1.0 {
			val = -1.0
		}

		sample := int16(val * volume * 32767.0)
		buf[2*i] = byte(sample)
		buf[2*i+1] = byte(sample >> 8)
	}
	return buf
}

// generateHiHat synthesizes a hi-hat: high-pass filtered white noise.
func generateHiHat(duration time.Duration, sampleRate int, volume float64) []byte {
	numSamples := int(float64(sampleRate) * duration.Seconds())
	buf := make([]byte, numSamples*2)

	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)

		// Very fast exponential decay
		decay := math.Exp(-45.0 * t)

		// High frequency simulation: alternate sign of random noise every sample
		sign := 1.0
		if i%2 == 0 {
			sign = -1.0
		}
		noiseVal := (float64((i*214013+2531011)%65536)/32768.0 - 1.0) * sign * decay

		sample := int16(noiseVal * volume * 32767.0)
		buf[2*i] = byte(sample)
		buf[2*i+1] = byte(sample >> 8)
	}
	return buf
}

// generateLevelUpChime synthesizes three rising notes: C5 (523Hz), E5 (659Hz), G5 (784Hz).
func generateLevelUpChime(sampleRate int) []byte {
	noteDuration := 90 * time.Millisecond
	numSamplesPerNote := int(float64(sampleRate) * noteDuration.Seconds())
	totalSamples := numSamplesPerNote * 3
	buf := make([]byte, totalSamples*2)

	freqs := []float64{523.25, 659.25, 783.99} // C5, E5, G5

	for noteIdx, freq := range freqs {
		for i := 0; i < numSamplesPerNote; i++ {
			t := float64(i) / float64(sampleRate)
			val := math.Sin(2.0 * math.Pi * freq * t)

			// Fast fade-in, slow fade-out for each note
			fadeTime := 0.005
			fadeSamples := int(float64(sampleRate) * fadeTime)
			if i < fadeSamples {
				val *= float64(i) / float64(fadeSamples)
			} else if i > numSamplesPerNote-fadeSamples*2 {
				val *= float64(numSamplesPerNote-i) / float64(fadeSamples*2)
			}

			sample := int16(val * 0.45 * 32767.0)
			absSampleIdx := noteIdx*numSamplesPerNote + i
			buf[2*absSampleIdx] = byte(sample)
			buf[2*absSampleIdx+1] = byte(sample >> 8)
		}
	}
	return buf
}
