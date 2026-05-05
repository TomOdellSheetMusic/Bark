//go:build windows

// Package audio provides WASAPI exclusive-mode capture and playback.
// On non-Windows platforms a no-op stub is used instead (see audio_stub.go).
package audio

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
)

// Format describes the PCM audio format for capture/playback.
type Format struct {
	SampleRate  uint32
	BitDepth    uint32 // 16 or 24
	NumChannels uint32 // 1 or 2
}

// Capturer captures audio from the default input device using WASAPI exclusive mode.
type Capturer struct {
	client    *wca.IAudioClient
	captureClient *wca.IAudioCaptureClient
	format    Format
	frameSize int // bytes per frame
	bufFrames uint32
	period    time.Duration
}

// NewCapturer initialises WASAPI capture. Must be called from a COM-initialised thread.
func NewCapturer(f Format) (*Capturer, error) {
	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(
		wca.CLSID_MMDeviceEnumerator, 0,
		wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde,
	); err != nil {
		return nil, fmt.Errorf("audio: CoCreateInstance: %w", err)
	}
	defer mmde.Release()

	var device *wca.IMMDevice
	if err := mmde.GetDefaultAudioEndpoint(wca.ECapture, wca.EConsole, &device); err != nil {
		return nil, fmt.Errorf("audio: GetDefaultAudioEndpoint: %w", err)
	}
	defer device.Release()

	var client *wca.IAudioClient
	if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &client); err != nil {
		return nil, fmt.Errorf("audio: Activate: %w", err)
	}

	wfx := buildWaveFormat(f)
	period := reftime(10 * time.Millisecond) // 10 ms buffer period

	hr := client.Initialize(
		wca.AUDCLNT_SHAREMODE_EXCLUSIVE,
		wca.AUDCLNT_STREAMFLAGS_EVENTCALLBACK,
		period, period,
		(*wca.WAVEFORMATEX)(unsafe.Pointer(wfx)),
		nil,
	)
	if hr != nil {
		client.Release()
		return nil, fmt.Errorf("audio: capture Initialize: %w", hr)
	}

	var bufFrames uint32
	if err := client.GetBufferSize(&bufFrames); err != nil {
		client.Release()
		return nil, fmt.Errorf("audio: GetBufferSize: %w", err)
	}

	var captureClient *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &captureClient); err != nil {
		client.Release()
		return nil, fmt.Errorf("audio: GetService: %w", err)
	}

	// Set up event-driven callbacks
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		captureClient.Release()
		client.Release()
		return nil, fmt.Errorf("audio: CreateEvent: %w", err)
	}
	if hr := client.SetEventHandle(event); hr != nil {
		captureClient.Release()
		client.Release()
		return nil, fmt.Errorf("audio: SetEventHandle: %w", hr)
	}

	return &Capturer{
		client:        client,
		captureClient: captureClient,
		format:        f,
		frameSize:     int(f.NumChannels) * int(f.BitDepth/8),
		bufFrames:     bufFrames,
		period:        10 * time.Millisecond,
	}, nil
}

// Start begins capturing. Calls onFrames with each batch of PCM bytes.
// Blocks until Stop is called or a fatal error occurs.
func (c *Capturer) Start(onFrames func([]byte)) error {
	if err := c.client.Start(); err != nil {
		return fmt.Errorf("audio: capture Start: %w", err)
	}
	defer c.client.Stop()

	for {
		time.Sleep(c.period)

		var data *byte
		var frames, flags uint32
		if err := c.captureClient.GetBuffer(&data, &frames, &flags, nil, nil); err != nil {
			continue
		}
		if frames == 0 {
			_ = c.captureClient.ReleaseBuffer(0)
			continue
		}
		byteCount := int(frames) * c.frameSize
		buf := make([]byte, byteCount)
		src := unsafe.Slice((*byte)(unsafe.Pointer(data)), byteCount)
		copy(buf, src)
		_ = c.captureClient.ReleaseBuffer(frames)
		onFrames(buf)
	}
}

// Stop halts capture.
func (c *Capturer) Stop() {
	_ = c.client.Stop()
}

// Close releases all resources.
func (c *Capturer) Close() {
	c.captureClient.Release()
	c.client.Release()
}

// Player plays PCM audio through the default output device using WASAPI exclusive mode.
type Player struct {
	client        *wca.IAudioClient
	renderClient  *wca.IAudioRenderClient
	format        Format
	frameSize     int
	bufFrames     uint32
	period        time.Duration
	sampleRateHz  uint32
}

// NewPlayer initialises WASAPI playback.
func NewPlayer(f Format) (*Player, error) {
	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(
		wca.CLSID_MMDeviceEnumerator, 0,
		wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde,
	); err != nil {
		return nil, fmt.Errorf("audio: CoCreateInstance: %w", err)
	}
	defer mmde.Release()

	var device *wca.IMMDevice
	if err := mmde.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &device); err != nil {
		return nil, fmt.Errorf("audio: GetDefaultAudioEndpoint: %w", err)
	}
	defer device.Release()

	var client *wca.IAudioClient
	if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &client); err != nil {
		return nil, fmt.Errorf("audio: Activate: %w", err)
	}

	wfx := buildWaveFormat(f)
	period := reftime(10 * time.Millisecond)

	hr := client.Initialize(
		wca.AUDCLNT_SHAREMODE_EXCLUSIVE,
		wca.AUDCLNT_STREAMFLAGS_EVENTCALLBACK,
		period, period,
		(*wca.WAVEFORMATEX)(unsafe.Pointer(wfx)),
		nil,
	)
	if hr != nil {
		// Fall back to shared mode if exclusive is taken
		hr = client.Initialize(
			wca.AUDCLNT_SHAREMODE_SHARED,
			wca.AUDCLNT_STREAMFLAGS_EVENTCALLBACK,
			period, 0,
			(*wca.WAVEFORMATEX)(unsafe.Pointer(wfx)),
			nil,
		)
		if hr != nil {
			client.Release()
			return nil, fmt.Errorf("audio: player Initialize: %w", hr)
		}
	}

	var bufFrames uint32
	if err := client.GetBufferSize(&bufFrames); err != nil {
		client.Release()
		return nil, fmt.Errorf("audio: GetBufferSize: %w", err)
	}

	var renderClient *wca.IAudioRenderClient
	if err := client.GetService(wca.IID_IAudioRenderClient, &renderClient); err != nil {
		client.Release()
		return nil, fmt.Errorf("audio: GetService render: %w", err)
	}

	return &Player{
		client:       client,
		renderClient: renderClient,
		format:       f,
		frameSize:    int(f.NumChannels) * int(f.BitDepth/8),
		bufFrames:    bufFrames,
		period:       10 * time.Millisecond,
		sampleRateHz: f.SampleRate,
	}, nil
}

// Write submits PCM samples for playback. samples must be a multiple of frameSize.
func (p *Player) Write(samples []byte) error {
	if len(samples)%p.frameSize != 0 {
		return fmt.Errorf("audio: samples not aligned to frame size")
	}
	frames := uint32(len(samples) / p.frameSize)

	var buf *byte
	if err := p.renderClient.GetBuffer(frames, &buf); err != nil {
		return fmt.Errorf("audio: GetBuffer: %w", err)
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(buf)), len(samples))
	copy(dst, samples)
	return p.renderClient.ReleaseBuffer(frames, 0)
}

// Start starts the render client.
func (p *Player) Start() error {
	return p.client.Start()
}

// Stop stops the render client.
func (p *Player) Stop() {
	_ = p.client.Stop()
}

// Close releases all resources.
func (p *Player) Close() {
	p.renderClient.Release()
	p.client.Release()
}

// FrameSize returns bytes per audio frame.
func (p *Player) FrameSize() int { return p.frameSize }

// --- helpers -----------------------------------------------------------------

type pcmWaveFormat struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

func buildWaveFormat(f Format) *pcmWaveFormat {
	blockAlign := uint16(f.NumChannels) * uint16(f.BitDepth/8)
	return &pcmWaveFormat{
		wFormatTag:      1, // WAVE_FORMAT_PCM
		nChannels:       uint16(f.NumChannels),
		nSamplesPerSec:  f.SampleRate,
		nAvgBytesPerSec: f.SampleRate * uint32(blockAlign),
		nBlockAlign:     blockAlign,
		wBitsPerSample:  uint16(f.BitDepth),
	}
}

// reftime converts a Go duration to a Windows REFERENCE_TIME (100-ns units).
func reftime(d time.Duration) int64 {
	return int64(d / 100)
}

// NoiseGate applies a simple noise gate to 16-bit PCM samples in-place.
// threshold is the sample amplitude threshold (0 = disabled).
func NoiseGate(samples []byte, threshold int, volume *float32) {
	if threshold == 0 {
		return
	}
	for i := 0; i+1 < len(samples); i += 2 {
		s := int16(uint16(samples[i]) | uint16(samples[i+1])<<8)
		amp := int(s)
		if amp < 0 {
			amp = -amp
		}
		if amp > threshold {
			*volume += 0.0005
		} else {
			*volume -= 0.0002
		}
		if *volume > 1.0 {
			*volume = 1.0
		}
		if *volume < 0.0 {
			*volume = 0.0
		}
		scaled := int16(float32(s) * (*volume))
		samples[i] = byte(uint16(scaled))
		samples[i+1] = byte(uint16(scaled) >> 8)
	}
}
