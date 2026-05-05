// CatseMeow peer-discovery server.
// Straight Go port of the original server.c.
//
// Protocol:
//   - Client sends 8-byte channel ID (keepalive/registration)
//   - Client sends single byte 0x00 to disconnect
//   - Server sends 6-byte peer info (4-byte IP + 2-byte port) when a match is found
//   - Server sends single byte 0x00 while waiting for a peer
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"net"
	"sync"
	"time"
)

const peerTimeout = 3 * time.Second

type peer struct {
	ip        [4]byte
	port      uint16
	timestamp time.Time
	id        [8]byte
	connected [][4]byte // IPs we have already been paired with
}

type server struct {
	mu       sync.Mutex
	peers    []*peer
	maxPeers int
}

func (s *server) findOrCreate(ip [4]byte, id [8]byte) *peer {
	for _, p := range s.peers {
		if p.ip == ip {
			return p
		}
	}
	if len(s.peers) >= s.maxPeers {
		return nil
	}
	p := &peer{ip: ip, id: id}
	s.peers = append(s.peers, p)
	return p
}

func (s *server) remove(idx int) {
	p := s.peers[idx]
	// Remove this peer from every other peer's connected list
	for _, other := range s.peers {
		for i := 0; i < len(other.connected); i++ {
			if other.connected[i] == p.ip {
				other.connected[i] = other.connected[len(other.connected)-1]
				other.connected = other.connected[:len(other.connected)-1]
				break
			}
		}
	}
	s.peers[idx] = s.peers[len(s.peers)-1]
	s.peers = s.peers[:len(s.peers)-1]
}

func (s *server) clearStale(now time.Time, srcIP [4]byte, disconnect bool) {
	for i := 0; i < len(s.peers); {
		p := s.peers[i]
		expired := now.After(p.timestamp.Add(peerTimeout))
		isDisconnect := disconnect && p.ip == srcIP
		if expired || isDisconnect {
			s.remove(i)
		} else {
			i++
		}
	}
}

func (s *server) tryMatch(sender *peer, conn *net.UDPConn, senderAddr *net.UDPAddr) {
	for _, other := range s.peers {
		if other.ip == sender.ip || other.port == 0 || other.id != sender.id {
			continue
		}
		// Check if already paired
		alreadyPaired := false
		for _, ip := range other.connected {
			if ip == sender.ip {
				alreadyPaired = true
				break
			}
		}
		if alreadyPaired {
			continue
		}

		// Build 6-byte peer info packets
		var senderInfo [6]byte
		copy(senderInfo[:4], sender.ip[:])
		binary.LittleEndian.PutUint16(senderInfo[4:], sender.port)

		var otherInfo [6]byte
		copy(otherInfo[:4], other.ip[:])
		binary.LittleEndian.PutUint16(otherInfo[4:], other.port)

		// Send other's info to sender
		_, _ = conn.WriteToUDP(otherInfo[:], senderAddr)

		// Send sender's info to other
		otherAddr := &net.UDPAddr{
			IP:   net.IP(other.ip[:]),
			Port: int(other.port),
		}
		_, _ = conn.WriteToUDP(senderInfo[:], otherAddr)

		// Mark as connected
		sender.connected = append(sender.connected, other.ip)
		sender.port = 0
		other.connected = append(other.connected, sender.ip)
		other.port = 0
		return
	}
	// Still waiting – send single-byte acknowledgement
	if sender.port != 0 {
		_, _ = conn.WriteToUDP([]byte{0}, senderAddr)
	}
}

func main() {
	portFlag := flag.Int("port", 64771, "UDP port to listen on")
	maxUsers := flag.Int("maxusers", 1024, "maximum number of registered peers")
	flag.Parse()

	addr := &net.UDPAddr{Port: *portFlag}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		panic(fmt.Sprintf("listen: %v", err))
	}
	defer conn.Close()

	s := &server{maxPeers: *maxUsers}
	buf := make([]byte, 65536)

	fmt.Printf("CatseMeow server started (-port %d, -maxusers %d)\n", *portFlag, *maxUsers)

	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		if n != 8 && n != 1 {
			continue
		}

		now := time.Now()
		var srcIP [4]byte
		copy(srcIP[:], remoteAddr.IP.To4())
		disconnect := n == 1

		s.mu.Lock()
		s.clearStale(now, srcIP, disconnect)

		if disconnect {
			s.mu.Unlock()
			continue
		}

		var id [8]byte
		copy(id[:], buf[:8])

		sender := s.findOrCreate(srcIP, id)
		if sender == nil {
			s.mu.Unlock()
			continue
		}
		sender.port = uint16(remoteAddr.Port)
		sender.timestamp = now
		sender.id = id

		s.tryMatch(sender, conn, &net.UDPAddr{IP: remoteAddr.IP, Port: remoteAddr.Port})
		s.mu.Unlock()
	}
}
