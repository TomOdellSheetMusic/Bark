// Package netpeer implements the CatseMeow peer-to-peer protocol.
//
// Protocol overview (clean break from v1 C binary layout):
//
//	Packet header (AES-CBC padded to multiple of 16):
//	  [0]    uint8  – packet type
//	  [1..4] uint32 – little-endian sequence number
//	  [5..]  payload (type-dependent)
//
//	PACKET_INFO    (0): [5..20] nickname (16 bytes), [21..32] numChannels u32, bitDepth u32, sampleRate u32
//	PACKET_CHAT    (1): [5..] null-terminated UTF-8 string (max 127 bytes incl. NUL)
//	PACKET_AUDIO   (2): [5..6] audio_len u16, [7..] raw PCM samples
//	PACKET_RESEND  (3): [5..8] requested seqnum u32
//	PACKET_KEEPALIVE (4): no payload
//	PACKET_EXIT    (5): no payload
package netpeer

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TomOdellSheetMusic/CatseMeow/internal/crypto"
)

const (
	PacketInfo      byte = 0
	PacketChat      byte = 1
	PacketAudio     byte = 2
	PacketResend    byte = 3
	PacketKeepalive byte = 4
	PacketExit      byte = 5

	MaxDroppedPackets = 6
	maxBufSize        = 65536
	infoPacketSize    = 48 // 1+4+16+4+4+4 rounded to 48 (3×16)
	minPacketSize     = 16

	keepAliveInterval = time.Second
	recvTimeout       = 5 * time.Second
)

// PeerInfo holds data received from a remote peer's INFO packet.
type PeerInfo struct {
	Nickname    string
	NumChannels uint32
	BitDepth    uint32
	SampleRate  uint32
}

// AudioCallback is called when audio samples arrive from a peer.
type AudioCallback func(samples []byte, peer *Peer)

// ChatCallback is called when a chat message arrives from a peer.
type ChatCallback func(msg string, peer *Peer)

// DisconnectCallback is called when a peer disconnects.
type DisconnectCallback func(peer *Peer)

// Peer represents an active TCP connection to one remote peer.
type Peer struct {
	Info    PeerInfo
	Index   int
	Volume  float32
	conn    net.Conn
	session *crypto.Session

	sentMu      sync.Mutex
	sentPackets [MaxDroppedPackets][maxBufSize]byte
	sentLengths [MaxDroppedPackets]int
	sentIndex   uint32 // next write slot (mod MaxDroppedPackets)
	sentSeqNum  uint32

	onAudio      AudioCallback
	onChat       ChatCallback
	onDisconnect DisconnectCallback

	speaking atomic.Bool
}

// NewPeer dials addr (TCP), performs the INFO handshake, and starts the
// receive loop. localInfo is our own PeerInfo to send to the remote side.
func NewPeer(
	conn net.Conn,
	session *crypto.Session,
	localInfo PeerInfo,
	seqNumStart uint32,
	onAudio AudioCallback,
	onChat ChatCallback,
	onDisconnect DisconnectCallback,
	peerIndex int,
) (*Peer, error) {
	p := &Peer{
		conn:         conn,
		session:      session,
		Volume:       1.0,
		Index:        peerIndex,
		onAudio:      onAudio,
		onChat:       onChat,
		onDisconnect: onDisconnect,
		sentSeqNum:   seqNumStart,
	}

	// Build and send INFO packet
	pkt := make([]byte, infoPacketSize)
	pkt[0] = PacketInfo
	binary.LittleEndian.PutUint32(pkt[1:], p.sentSeqNum)
	nick := []byte(localInfo.Nickname)
	if len(nick) > 16 {
		nick = nick[:16]
	}
	copy(pkt[5:21], nick)
	binary.LittleEndian.PutUint32(pkt[21:], localInfo.NumChannels)
	binary.LittleEndian.PutUint32(pkt[25:], localInfo.BitDepth)
	binary.LittleEndian.PutUint32(pkt[29:], localInfo.SampleRate)

	if err := session.Encrypt(pkt); err != nil {
		return nil, err
	}
	if _, err := conn.Write(pkt); err != nil {
		return nil, fmt.Errorf("peer info send: %w", err)
	}

	// Receive remote INFO
	recvBuf := make([]byte, infoPacketSize)
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return nil, err
	}
	if _, err := readFull(conn, recvBuf); err != nil {
		return nil, fmt.Errorf("peer info recv: %w", err)
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	if err := session.Decrypt(recvBuf); err != nil {
		return nil, err
	}
	if recvBuf[0] != PacketInfo {
		return nil, fmt.Errorf("peer: expected INFO packet, got %d", recvBuf[0])
	}

	nickBytes := recvBuf[5:21]
	i := 0
	for i < 16 && nickBytes[i] >= 32 && nickBytes[i] <= 126 {
		i++
	}
	name := string(nickBytes[:i])
	if name == "" {
		name = "Anonymous"
	}
	p.Info = PeerInfo{
		Nickname:    name,
		NumChannels: binary.LittleEndian.Uint32(recvBuf[21:]),
		BitDepth:    binary.LittleEndian.Uint32(recvBuf[25:]),
		SampleRate:  binary.LittleEndian.Uint32(recvBuf[29:]),
	}

	go p.recvLoop()
	go p.keepAliveLoop()
	return p, nil
}

// SendChat encrypts and sends a chat message to this peer.
func (p *Peer) SendChat(msg string) error {
	if len(msg) > 127 {
		msg = msg[:127]
	}
	payload := []byte(msg)
	payload = append(payload, 0) // null-terminate
	pktLen := crypto.Ceil16(5 + len(payload))
	buf := make([]byte, pktLen)
	buf[0] = PacketChat
	binary.LittleEndian.PutUint32(buf[1:], p.sentSeqNum)
	copy(buf[5:], payload)
	if err := p.session.Encrypt(buf); err != nil {
		return err
	}
	return p.storeSend(buf)
}

// SendAudio encrypts and sends raw PCM samples to this peer.
func (p *Peer) SendAudio(samples []byte) error {
	audioLen := len(samples)
	pktLen := crypto.Ceil16(7 + audioLen)
	buf := make([]byte, pktLen)
	buf[0] = PacketAudio
	binary.LittleEndian.PutUint32(buf[1:], p.sentSeqNum)
	binary.LittleEndian.PutUint16(buf[5:], uint16(audioLen))
	copy(buf[7:], samples)
	if err := p.session.Encrypt(buf); err != nil {
		return err
	}
	return p.storeSend(buf)
}

// SendAudioStop sends an audio packet with zero samples to signal end-of-voice.
func (p *Peer) SendAudioStop() error {
	buf := make([]byte, 16)
	buf[0] = PacketAudio
	binary.LittleEndian.PutUint32(buf[1:], p.sentSeqNum)
	// audio_len = 0 at bytes [5..6], already zeroed
	if err := p.session.Encrypt(buf); err != nil {
		return err
	}
	return p.storeSend(buf)
}

// SendExit sends an EXIT packet and closes the connection.
func (p *Peer) SendExit() {
	buf := make([]byte, 16)
	buf[0] = PacketExit
	binary.LittleEndian.PutUint32(buf[1:], p.sentSeqNum)
	_ = p.session.Encrypt(buf)
	_, _ = p.conn.Write(buf)
	_ = p.conn.Close()
}

// IsSpeaking reports whether the peer is currently transmitting audio.
func (p *Peer) IsSpeaking() bool {
	return p.speaking.Load()
}

// storeSend stores the already-encrypted packet in the ring buffer and writes it.
func (p *Peer) storeSend(buf []byte) error {
	p.sentMu.Lock()
	idx := p.sentIndex % MaxDroppedPackets
	copy(p.sentPackets[idx][:], buf)
	p.sentLengths[idx] = len(buf)
	p.sentIndex++
	p.sentSeqNum++
	p.sentMu.Unlock()
	_, err := p.conn.Write(buf)
	return err
}

func (p *Peer) keepAliveLoop() {
	t := time.NewTicker(keepAliveInterval)
	defer t.Stop()
	for range t.C {
		buf := make([]byte, 16)
		buf[0] = PacketKeepalive
		binary.LittleEndian.PutUint32(buf[1:], p.sentSeqNum)
		if err := p.session.Encrypt(buf); err != nil {
			return
		}
		if _, err := p.conn.Write(buf); err != nil {
			return
		}
	}
}

func (p *Peer) recvLoop() {
	defer func() {
		p.speaking.Store(false)
		if p.onDisconnect != nil {
			p.onDisconnect(p)
		}
	}()

	var recvBuf [MaxDroppedPackets][maxBufSize]byte
	var recvLengths [MaxDroppedPackets]int
	var recvBufCount, recvBufIdx uint32
	var expectedSeqNum uint32

	for {
		_ = p.conn.SetDeadline(time.Now().Add(recvTimeout))
		rawBuf := make([]byte, maxBufSize)
		n, err := p.conn.Read(rawBuf)
		if err != nil {
			return
		}
		if n%16 != 0 || n < minPacketSize {
			continue
		}
		pkt := rawBuf[:n]
		if err := p.session.Decrypt(pkt); err != nil {
			continue
		}

		receivedSeqNum := binary.LittleEndian.Uint32(pkt[1:])
		if receivedSeqNum < expectedSeqNum {
			continue
		}

		// Store out-of-order packet
		if receivedSeqNum > expectedSeqNum {
			prevIdx := (recvBufIdx + recvBufCount - 1) % MaxDroppedPackets
			prevSeq := binary.LittleEndian.Uint32(recvBuf[prevIdx][1:])
			if recvBufCount == 0 || receivedSeqNum > prevSeq {
				storeIdx := (recvBufIdx + recvBufCount) % MaxDroppedPackets
				copy(recvBuf[storeIdx][:n], pkt)
				recvLengths[storeIdx] = n
				recvBufCount++
			}
		}

		// Too many dropped packets – skip ahead
		if (receivedSeqNum-expectedSeqNum) >= MaxDroppedPackets || recvBufCount >= MaxDroppedPackets {
			expectedSeqNum = receivedSeqNum
			recvBufCount = 0
			p.speaking.Store(false)
		}

		// Process current packet (if seqnum matches), then drain backlog
		for first := receivedSeqNum == expectedSeqNum; (recvBufCount + boolInt(first)) > 0; first = false {
			var cur []byte
			if first {
				cur = pkt
			} else {
				cur = recvBuf[recvBufIdx][:recvLengths[recvBufIdx]]
			}
			if binary.LittleEndian.Uint32(cur[1:]) != expectedSeqNum {
				// Request resend
				req := make([]byte, 16)
				req[0] = PacketResend
				binary.LittleEndian.PutUint32(req[1:], p.sentSeqNum)
				binary.LittleEndian.PutUint32(req[5:], expectedSeqNum)
				_ = p.session.Encrypt(req)
				_, _ = p.conn.Write(req)
				break
			}

			// Advance expected seqnum for sequenced packet types
			if cur[0] == PacketChat || cur[0] == PacketAudio {
				expectedSeqNum++
			}
			if !first {
				recvBufIdx = (recvBufIdx + 1) % MaxDroppedPackets
				recvBufCount--
			}

			p.handlePacket(cur)
		}
	}
}

func (p *Peer) handlePacket(pkt []byte) {
	switch pkt[0] {
	case PacketChat:
		// find null terminator
		payload := pkt[5:]
		end := 0
		for end < len(payload) && payload[end] != 0 {
			end++
		}
		if end > 0 && p.onChat != nil {
			p.onChat(string(payload[:end]), p)
		}
	case PacketAudio:
		audioLen := int(binary.LittleEndian.Uint16(pkt[5:]))
		if audioLen == 0 {
			p.speaking.Store(false)
			if p.onAudio != nil {
				p.onAudio(nil, p) // signals end-of-voice
			}
		} else {
			end := 7 + audioLen
			if end > len(pkt) {
				return
			}
			samples := pkt[7:end]
			// Per-peer volume scaling (16-bit only)
			if p.Volume != 1.0 && p.Info.BitDepth == 16 {
				applyVolume16(samples, p.Volume)
			}
			p.speaking.Store(true)
			if p.onAudio != nil {
				p.onAudio(samples, p)
			}
		}
	case PacketResend:
		requestedSeqNum := binary.LittleEndian.Uint32(pkt[5:])
		p.sentMu.Lock()
		snDiff := p.sentSeqNum - requestedSeqNum
		if snDiff < MaxDroppedPackets {
			idx := (p.sentIndex + uint32(MaxDroppedPackets) - snDiff) % MaxDroppedPackets
			buf := p.sentPackets[idx][:p.sentLengths[idx]]
			p.sentMu.Unlock()
			_, _ = p.conn.Write(buf)
		} else {
			p.sentMu.Unlock()
		}
	case PacketExit:
		_ = p.conn.Close()
	}
}

func applyVolume16(samples []byte, vol float32) {
	for i := 0; i+1 < len(samples); i += 2 {
		s := int16(binary.LittleEndian.Uint16(samples[i:]))
		scaled := int16(float32(s) * vol)
		binary.LittleEndian.PutUint16(samples[i:], uint16(scaled))
	}
}

func boolInt(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
