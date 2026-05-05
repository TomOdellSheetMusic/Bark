//go:build !windows

// Package audio provides a no-op stub on non-Windows platforms.
// The real WASAPI implementation lives in audio_windows.go.
package audio

import "fmt"

// Format describes the PCM audio format.
type Format struct {
	SampleRate  uint32
	BitDepth    uint32
	NumChannels uint32
}

// Capturer is a no-op on non-Windows platforms.
type Capturer struct{}

// NewCapturer returns an error on non-Windows platforms.
func NewCapturer(_ Format) (*Capturer, error) {
	return nil, fmt.Errorf("audio: WASAPI capture not supported on this platform")
}

// Start is a no-op.
func (c *Capturer) Start(_ func([]byte)) error { return nil }

// Stop is a no-op.
func (c *Capturer) Stop() {}

// Close is a no-op.
func (c *Capturer) Close() {}

// Player is a no-op on non-Windows platforms.
type Player struct{}

// NewPlayer returns an error on non-Windows platforms.
func NewPlayer(_ Format) (*Player, error) {
	return nil, fmt.Errorf("audio: WASAPI playback not supported on this platform")
}

// Write is a no-op.
func (p *Player) Write(_ []byte) error { return nil }

// Start is a no-op.
func (p *Player) Start() error { return nil }

// Stop is a no-op.
func (p *Player) Stop() {}

// Close is a no-op.
func (p *Player) Close() {}

// FrameSize returns 0.
func (p *Player) FrameSize() int { return 0 }

// NoiseGate is a no-op on non-Windows platforms.
func NoiseGate(_ []byte, _ int, _ *float32) {}
