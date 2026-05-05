// Package config loads and persists the CatseMeow INI configuration file.
// It mirrors the original Meow.ini layout so existing config files keep working.
package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"gopkg.in/ini.v1"
)

const defaultConfig = `[General]
MicChannels            = 1
MicBitDepth            = 16
MicSampleRate          = 44100
MicToggleKey           = 120
MicHoldKey             = 121
MicNoiseGateThreshold  = 0
AudioTargetDelay       = 250
AudioTransmitInterval  = 40
Nickname               = Anonymous
DefaultChannel         = None

[Channels]
ExampleName = catse.net:64771:0000000000000000:0000000000000000000000000000000000000000000000000000000000000000
`

// Config holds the application configuration parsed from the INI file.
type Config struct {
	NumChannels          int
	BitDepth             int
	SampleRate           int
	ToggleKey            int
	HoldKey              int
	NoiseGateThreshold   int
	TargetDelayMs        int
	TransmitIntervalMs   int
	Nickname             string
	DefaultChannelName   string

	// Resolved channel fields (parsed from Channels section)
	ServerAddress string
	ServerPort    string
	ChannelID     [8]byte
	Key           [32]byte
}

// DefaultPath returns the platform-appropriate path for the config file.
func DefaultPath() (string, error) {
	switch runtime.GOOS {
	case "windows":
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return "", fmt.Errorf("APPDATA not set")
		}
		dir := filepath.Join(appdata, "Catse")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		return filepath.Join(dir, "Meow.ini"), nil
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir := filepath.Join(home, ".config", "catsemeow")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		return filepath.Join(dir, "Meow.ini"), nil
	}
}

// Load reads the INI file at path and returns a populated Config.
// If the file does not exist it is created with defaults.
func Load(path string) (*Config, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err2 := os.WriteFile(path, []byte(defaultConfig), 0600); err2 != nil {
			return nil, fmt.Errorf("config: create default: %w", err2)
		}
	}

	f, err := ini.Load(path)
	if err != nil {
		return nil, fmt.Errorf("config: parse: %w", err)
	}

	gen := f.Section("General")
	cfg := &Config{
		NumChannels:        gen.Key("MicChannels").MustInt(1),
		BitDepth:           gen.Key("MicBitDepth").MustInt(16),
		SampleRate:         gen.Key("MicSampleRate").MustInt(44100),
		ToggleKey:          gen.Key("MicToggleKey").MustInt(120),
		HoldKey:            gen.Key("MicHoldKey").MustInt(121),
		NoiseGateThreshold: gen.Key("MicNoiseGateThreshold").MustInt(0),
		TargetDelayMs:      gen.Key("AudioTargetDelay").MustInt(250),
		TransmitIntervalMs: gen.Key("AudioTransmitInterval").MustInt(40),
		Nickname:           gen.Key("Nickname").MustString("Anonymous"),
		DefaultChannelName: gen.Key("DefaultChannel").MustString("None"),
	}

	// Clamp nickname to 15 printable ASCII characters (original limit)
	cfg.Nickname = sanitizeNickname(cfg.Nickname, 15)

	// Parse channel string: host:port:channelid_hex:key_hex
	channels := f.Section("Channels")
	if channels != nil {
		channelVal := channels.Key(cfg.DefaultChannelName).String()
		if channelVal != "" {
			if err := parseChannel(channelVal, cfg); err != nil {
				return nil, fmt.Errorf("config: channel %q: %w", cfg.DefaultChannelName, err)
			}
		}
	}

	return cfg, nil
}

// parseChannel parses "host:port:channelid_hex:key_hex" into cfg.
func parseChannel(s string, cfg *Config) error {
	parts := strings.SplitN(s, ":", 4)
	if len(parts) != 4 {
		return fmt.Errorf("expected host:port:channelid:key, got %q", s)
	}
	cfg.ServerAddress = parts[0]
	cfg.ServerPort = parts[1]

	idHex := parts[2]
	if len(idHex) != 16 {
		return fmt.Errorf("channel id must be 16 hex chars, got %d", len(idHex))
	}
	idBytes, err := hex.DecodeString(idHex)
	if err != nil {
		return fmt.Errorf("channel id hex: %w", err)
	}
	copy(cfg.ChannelID[:], idBytes)

	keyHex := parts[3]
	if len(keyHex) != 64 {
		return fmt.Errorf("key must be 64 hex chars, got %d", len(keyHex))
	}
	keyBytes, err := hex.DecodeString(keyHex)
	if err != nil {
		return fmt.Errorf("key hex: %w", err)
	}
	copy(cfg.Key[:], keyBytes)

	return nil
}

// sanitizeNickname keeps only printable ASCII chars and truncates.
func sanitizeNickname(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
			if b.Len() == max {
				break
			}
		}
	}
	if b.Len() == 0 {
		return "Anonymous"
	}
	return b.String()
}

// IntToHex is a helper used by config generator utilities.
func IntToHex(n int) string {
	return strconv.FormatInt(int64(n), 16)
}
