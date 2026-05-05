// Package netpeer – server discovery client.
//
// The discovery server uses UDP. The client sends its 8-byte channel ID;
// the server responds with 6-byte peer info (4-byte IP + 2-byte port) when
// a matching peer registers. A single-byte 0x00 means "waiting, no peer yet".
package netpeer

import (
	"encoding/binary"
	"fmt"
	"net"
	"time"
)

const (
	discoveryInterval = 2 * time.Second
	discoveryTimeout  = 2500 * time.Millisecond
)

// PeerAddr is the raw peer address returned by the discovery server.
type PeerAddr struct {
	IP   net.IP
	Port uint16
}

// DiscoveryClient manages the UDP connection to the peer-discovery server.
type DiscoveryClient struct {
	conn      *net.UDPConn
	channelID [8]byte
}

// NewDiscoveryClient creates and connects a UDP socket to addr (e.g. "catse.net:64771").
func NewDiscoveryClient(addr string, channelID [8]byte) (*DiscoveryClient, error) {
	udpAddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil, fmt.Errorf("discovery: resolve %q: %w", addr, err)
	}
	conn, err := net.DialUDP("udp4", nil, udpAddr)
	if err != nil {
		return nil, fmt.Errorf("discovery: dial: %w", err)
	}
	return &DiscoveryClient{conn: conn, channelID: channelID}, nil
}

// Ping sends our channel ID to the server and returns a peer address if one
// was matched, or nil if we are still waiting.
func (d *DiscoveryClient) Ping() (*PeerAddr, error) {
	if _, err := d.conn.Write(d.channelID[:]); err != nil {
		return nil, fmt.Errorf("discovery: ping send: %w", err)
	}
	_ = d.conn.SetReadDeadline(time.Now().Add(discoveryTimeout))
	buf := make([]byte, 16)
	n, err := d.conn.Read(buf)
	_ = d.conn.SetReadDeadline(time.Time{})
	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return nil, nil // timeout = waiting
		}
		return nil, fmt.Errorf("discovery: ping recv: %w", err)
	}
	if n == 1 {
		return nil, nil // server says "waiting"
	}
	if n != 6 {
		return nil, fmt.Errorf("discovery: unexpected response length %d", n)
	}
	ip := make(net.IP, 4)
	copy(ip, buf[:4])
	port := binary.LittleEndian.Uint16(buf[4:6])
	return &PeerAddr{IP: ip, Port: port}, nil
}

// SendDisconnect notifies the server we are leaving.
func (d *DiscoveryClient) SendDisconnect() {
	_, _ = d.conn.Write([]byte{0})
}

// Close closes the UDP socket.
func (d *DiscoveryClient) Close() {
	_ = d.conn.Close()
}

// Interval is the recommended time between Ping calls.
func (d *DiscoveryClient) Interval() time.Duration {
	return discoveryInterval
}
