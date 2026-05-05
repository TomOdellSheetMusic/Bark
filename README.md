# CatseMeow

A peer-to-peer voice and text chat application with a Discord-style GUI. Fully rewritten in Go with a React/TypeScript frontend.

## Features
- Voice chat with **lossless / raw audio quality** via WASAPI exclusive mode (Windows)
- Encrypted peer-to-peer communication — AES-256-CBC (server is used for peer discovery only)
- Configurable audio parameters (mono/stereo, bit depth, sample rate)
- Noise gate
- Text chat with coloured usernames, grouped messages and timestamps
- Speaking indicator (pulsing mic icon in user list)
- Per-peer volume control via `/vol` command
- Supports up to 8 users per channel
- Packet loss recovery via sequence numbers and resend requests
- Settings panel showing current configuration
- Config file auto-created on first launch; editable in any text editor

## GUI overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│  Sidebar (channels)  │  # general                             ⚙ Settings   │
│  ─────────────────   │  ─────────────────────────────────────────────────  │
│  VOICE CHANNELS      │  Message log (grouped by author,                    │
│  # General           │  coloured usernames, timestamps)                    │
│                      │  ───────────────────── ────────────────────────────  │
│                      │                        MEMBERS — 2                  │
│                      │                        🟢 Alice (speaking 🎤)      │
│                      │                        🟢 You                      │
│                      │  ─────────────────────────────────────────────────  │
│                      │  🎤  Message #general …                         ➤  │
└─────────────────────────────────────────────────────────────────────────────┘
```

## Setup

### Prerequisites
- Windows 10/11 (for WASAPI audio; UI works on any OS via WebView2)
- [Go 1.21+](https://go.dev/dl/)
- [Node.js 18+](https://nodejs.org/)
- [Wails v2](https://wails.io) — install with:
  ```
  go install github.com/wailsapp/wails/v2/cmd/wails@latest
  ```

### Build the client
```bat
cd frontend && npm install && npm run build && cd ..
wails build
```
Produces `build/bin/CatseMeow.exe` — a self-contained Windows executable.

### Build the server (Windows or Linux)
```
go build -o meow_server ./cmd/server
```

### Development (hot-reload)
```
wails dev
```

## Configuration

On first launch the app creates `%APPDATA%\Catse\Meow.ini` with defaults.  
Open it with the **Settings → Open config file in editor** button or the `/cfg` command.

```ini
[General]
MicChannels            = 1
MicBitDepth            = 16
MicSampleRate          = 44100
MicToggleKey           = 120   ; F9 (virtual key code)
MicHoldKey             = 121   ; F10
MicNoiseGateThreshold  = 0
AudioTargetDelay       = 250
AudioTransmitInterval  = 40
Nickname               = Anonymous
DefaultChannel         = None

[Channels]
ExampleName = catse.net:64771:0000000000000000:0000000000000000000000000000000000000000000000000000000000000000
```

**Channel format:** `ChannelName = host:port:channelID_hex:key_hex`  
- `channelID` — 8 random bytes in hex (16 chars)  
- `key` — 32 random bytes in hex (64 chars)  
- Share channel details securely with friends

## In-app commands

| Command | Effect |
|---|---|
| `/help` | Show all commands |
| `/cfg` | Open config file in text editor |
| `/vol <name> <volume>` | Set peer volume (e.g. `/vol Alice 0.5`) |
| `/ng <threshold>` | Set noise gate threshold (0 = off) |

## Hosting a server

Forward the desired UDP port and run:
```
./meow_server -port 64771 -maxusers 1024
```

A public server is available at `catse.net:64771`.

## Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│  Wails App (WebView2 window, Windows 10/11)                      │
│  ┌───────────────────────────────────────────────────────────┐   │
│  │ React + TypeScript frontend                               │   │
│  └──────────────────────┬────────────────────────────────────┘   │
│                         │ Wails event/RPC bindings                │
│  ┌──────────────────────▼────────────────────────────────────┐   │
│  │ Go backend (app.go)                                       │   │
│  │  internal/audio   – WASAPI exclusive-mode capture/play    │   │
│  │  internal/crypto  – AES-256-CBC (stdlib crypto/aes)       │   │
│  │  internal/net     – P2P peer protocol + discovery client  │   │
│  │  internal/config  – INI config (gopkg.in/ini.v1)          │   │
│  └───────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────┘

cmd/server/  – standalone UDP peer-discovery server (cross-platform)
legacy/      – original C source files (reference only)
```

## Network bandwidth

16-bit 44100 Hz Mono (default) requires ~0.7 Mbps per peer. No compression.
