package main

import (
	"context"
	"fmt"
	"net"
	goruntime "runtime"
	"os/exec"
	"sync"
	"time"

	"github.com/TomOdellSheetMusic/CatseMeow/internal/audio"
	"github.com/TomOdellSheetMusic/CatseMeow/internal/config"
	"github.com/TomOdellSheetMusic/CatseMeow/internal/crypto"
	netpeer "github.com/TomOdellSheetMusic/CatseMeow/internal/net"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const maxPeers = 8

// ChatMessage is the payload emitted to the frontend via Wails events.
type ChatMessage struct {
	From      string `json:"from"`
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
	IsSystem  bool   `json:"isSystem"`
}

// UserInfo describes a peer visible in the user list panel.
type UserInfo struct {
	Index    int    `json:"index"`
	Name     string `json:"name"`
	Speaking bool   `json:"speaking"`
}

// App holds all application state and exposes methods to the Wails frontend.
type App struct {
	ctx context.Context
	cfg *config.Config

	mu           sync.Mutex
	peers        [maxPeers]*netpeer.Peer
	session      *crypto.Session
	capturer     *audio.Capturer
	players      [maxPeers]*audio.Player
	localSeqNum  uint32
	speaking     bool
	noiseGateVol float32

	configPath    string
	stopDiscovery context.CancelFunc
}

// NewApp creates a new App instance.
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	path, err := config.DefaultPath()
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: config path: %v", err))
		return
	}
	a.configPath = path

	cfg, err := config.Load(path)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: load config: %v", err))
		return
	}
	a.cfg = cfg

	// Build crypto session (fixed zero IV, same as original)
	var iv [16]byte
	sess, err := crypto.New(cfg.Key, iv)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: crypto init: %v", err))
		return
	}
	a.session = sess

	a.emitSystem("Meow! Type /help for a list of commands.")
	runtime.EventsEmit(a.ctx, "userUpdate", UserInfo{Index: 0, Name: cfg.Nickname, Speaking: false})

	go a.runCapture()

	if cfg.ServerAddress != "" {
		go a.runDiscovery()
	}
}

func (a *App) shutdown(_ context.Context) {
	if a.stopDiscovery != nil {
		a.stopDiscovery()
	}
	a.mu.Lock()
	for _, p := range a.peers {
		if p != nil {
			p.SendExit()
		}
	}
	a.mu.Unlock()
	if a.capturer != nil {
		a.capturer.Stop()
		a.capturer.Close()
	}
}

// --- Wails-bound methods (callable from React) --------------------------------

// SendMessage processes a chat message or slash command.
func (a *App) SendMessage(msg string) {
	if len(msg) == 0 {
		return
	}
	if msg[0] == '/' {
		a.handleCommand(msg)
		return
	}
	a.broadcastChat(msg)
	a.emitChat(a.cfg.Nickname, msg, false)
}

// GetUsers returns the current list of connected users.
func (a *App) GetUsers() []UserInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	users := []UserInfo{{Index: 0, Name: a.cfg.Nickname, Speaking: a.speaking}}
	for i, p := range a.peers {
		if p != nil {
			users = append(users, UserInfo{
				Index:    i + 1,
				Name:     p.Info.Nickname,
				Speaking: p.IsSpeaking(),
			})
		}
	}
	return users
}

// SetVolume adjusts the playback volume (0.0–2.0) for a peer by nickname.
func (a *App) SetVolume(nickname string, volume float32) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.peers {
		if p != nil && p.Info.Nickname == nickname {
			p.Volume = volume
			return
		}
	}
}

// OpenConfig opens the config INI file in the system default text editor.
func (a *App) OpenConfig() {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "windows":
		cmd = exec.Command("notepad.exe", a.configPath)
	case "darwin":
		cmd = exec.Command("open", a.configPath)
	default:
		cmd = exec.Command("xdg-open", a.configPath)
	}
	_ = cmd.Start()
}

// GetConfig returns the active configuration for the settings panel.
func (a *App) GetConfig() *config.Config {
	return a.cfg
}

// ToggleMic toggles microphone transmission on/off and returns the new state.
func (a *App) ToggleMic() bool {
	a.mu.Lock()
	a.speaking = !a.speaking
	speaking := a.speaking
	peers := a.peers
	a.mu.Unlock()

	if !speaking {
		for _, p := range peers {
			if p != nil {
				_ = p.SendAudioStop()
			}
		}
	}
	runtime.EventsEmit(a.ctx, "userUpdate", UserInfo{Index: 0, Name: a.cfg.Nickname, Speaking: speaking})
	return speaking
}

// --- internal helpers --------------------------------------------------------

func (a *App) handleCommand(msg string) {
	switch {
	case msg == "/help":
		a.emitSystem(
			"/vol <name> <volume>  – set peer volume (e.g. /vol Alice 0.5)\n" +
				"/ng <threshold>       – set noise gate threshold (0 = off)\n" +
				"/cfg                  – open config file in text editor\n" +
				"/help                 – show this message",
		)
	case len(msg) > 4 && msg[:4] == "/vol":
		var name string
		var vol float32
		if _, err := fmt.Sscanf(msg[5:], "%s %f", &name, &vol); err == nil {
			a.SetVolume(name, vol)
		}
	case len(msg) >= 3 && msg[:3] == "/ng":
		var threshold int
		if _, err := fmt.Sscanf(msg[3:], "%d", &threshold); err == nil {
			a.mu.Lock()
			a.cfg.NoiseGateThreshold = threshold
			a.mu.Unlock()
		}
	case msg == "/cfg":
		a.OpenConfig()
	default:
		a.emitSystem(fmt.Sprintf("Unknown command: %s", msg))
	}
}

func (a *App) broadcastChat(text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.peers {
		if p != nil {
			_ = p.SendChat(text)
		}
	}
}

func (a *App) emitChat(from, text string, isSystem bool) {
	runtime.EventsEmit(a.ctx, "chatMessage", ChatMessage{
		From:      from,
		Text:      text,
		Timestamp: time.Now().Format("15:04"),
		IsSystem:  isSystem,
	})
}

func (a *App) emitSystem(text string) {
	a.emitChat("", text, true)
}

func (a *App) runCapture() {
	if a.cfg == nil {
		return
	}
	f := audio.Format{
		SampleRate:  uint32(a.cfg.SampleRate),
		BitDepth:    uint32(a.cfg.BitDepth),
		NumChannels: uint32(a.cfg.NumChannels),
	}
	capturer, err := audio.NewCapturer(f)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Audio capture unavailable: %v", err))
		return
	}
	a.capturer = capturer

	_ = capturer.Start(func(samples []byte) {
		a.mu.Lock()
		if !a.speaking {
			a.mu.Unlock()
			return
		}
		ngThreshold := a.cfg.NoiseGateThreshold
		a.mu.Unlock()

		// Noise gate (modifies samples in-place)
		audio.NoiseGate(samples, ngThreshold, &a.noiseGateVol)

		a.mu.Lock()
		for _, p := range a.peers {
			if p != nil {
				_ = p.SendAudio(samples)
			}
		}
		a.mu.Unlock()
	})
}

func (a *App) runDiscovery() {
	serverAddr := net.JoinHostPort(a.cfg.ServerAddress, a.cfg.ServerPort)
	dc, err := netpeer.NewDiscoveryClient(serverAddr, a.cfg.ChannelID)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: discovery init: %v", err))
		return
	}
	defer dc.Close()

	ctx, cancel := context.WithCancel(context.Background())
	a.stopDiscovery = cancel
	defer cancel()

	offlineNotified := false
	t := time.NewTicker(dc.Interval())
	defer t.Stop()

	knownPeerIPs := map[string]bool{}

	for {
		select {
		case <-ctx.Done():
			dc.SendDisconnect()
			return
		case <-t.C:
		}

		peerAddr, err := dc.Ping()
		if err != nil {
			if !offlineNotified {
				a.emitSystem("Peer discovery server offline")
				offlineNotified = true
			}
			continue
		}
		if offlineNotified {
			a.emitSystem("Peer discovery server online")
			offlineNotified = false
		}
		if peerAddr == nil {
			continue
		}

		addrStr := fmt.Sprintf("%s:%d", peerAddr.IP.String(), peerAddr.Port)
		if knownPeerIPs[addrStr] {
			continue
		}

		// Find a free peer slot
		a.mu.Lock()
		slot := -1
		for i, p := range a.peers {
			if p == nil {
				slot = i
				break
			}
		}
		a.mu.Unlock()

		if slot == -1 {
			a.emitSystem("Max peers reached, ignoring new peer")
			continue
		}

		knownPeerIPs[addrStr] = true
		go a.connectPeer(addrStr, slot)
	}
}

func (a *App) connectPeer(addr string, slot int) {
	a.emitSystem(fmt.Sprintf("Connecting to peer %s …", addr))

	conn, err := net.DialTimeout("tcp4", addr, 10*time.Second)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: connect %s: %v", addr, err))
		return
	}

	a.mu.Lock()
	localInfo := netpeer.PeerInfo{
		Nickname:    a.cfg.Nickname,
		NumChannels: uint32(a.cfg.NumChannels),
		BitDepth:    uint32(a.cfg.BitDepth),
		SampleRate:  uint32(a.cfg.SampleRate),
	}
	localSeq := a.localSeqNum
	a.mu.Unlock()

	p, err := netpeer.NewPeer(
		conn, a.session, localInfo, localSeq,
		a.onAudio, a.onChat, a.onDisconnect,
		slot,
	)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Error: peer handshake with %s: %v", addr, err))
		_ = conn.Close()
		return
	}

	a.mu.Lock()
	a.peers[slot] = p
	a.mu.Unlock()

	runtime.EventsEmit(a.ctx, "userUpdate", UserInfo{Index: slot + 1, Name: p.Info.Nickname, Speaking: false})
	a.emitSystem(fmt.Sprintf("%s joined", p.Info.Nickname))

	// Start a playback player for this peer
	playerFmt := audio.Format{
		SampleRate:  p.Info.SampleRate,
		BitDepth:    p.Info.BitDepth,
		NumChannels: p.Info.NumChannels,
	}
	player, err := audio.NewPlayer(playerFmt)
	if err != nil {
		a.emitSystem(fmt.Sprintf("Warning: playback init for %s: %v", p.Info.Nickname, err))
		return
	}
	if err := player.Start(); err != nil {
		a.emitSystem(fmt.Sprintf("Warning: playback start for %s: %v", p.Info.Nickname, err))
		return
	}
	a.mu.Lock()
	a.players[slot] = player
	a.mu.Unlock()
}

func (a *App) onAudio(samples []byte, p *netpeer.Peer) {
	a.mu.Lock()
	player := a.players[p.Index]
	a.mu.Unlock()

	if player == nil {
		return
	}
	if samples == nil {
		// End of voice
		player.Stop()
		runtime.EventsEmit(a.ctx, "userUpdate", UserInfo{Index: p.Index + 1, Name: p.Info.Nickname, Speaking: false})
		return
	}
	_ = player.Write(samples)
	runtime.EventsEmit(a.ctx, "speakingUpdate", map[string]interface{}{
		"index":    p.Index + 1,
		"speaking": true,
	})
}

func (a *App) onChat(msg string, p *netpeer.Peer) {
	a.emitChat(p.Info.Nickname, msg, false)
}

func (a *App) onDisconnect(p *netpeer.Peer) {
	a.mu.Lock()
	a.peers[p.Index] = nil
	player := a.players[p.Index]
	a.players[p.Index] = nil
	a.mu.Unlock()

	if player != nil {
		player.Stop()
		player.Close()
	}
	runtime.EventsEmit(a.ctx, "userLeft", p.Index+1)
	a.emitSystem(fmt.Sprintf("%s disconnected", p.Info.Nickname))
}
