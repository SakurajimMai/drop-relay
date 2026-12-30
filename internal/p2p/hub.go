package p2p

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 55 * time.Second
	pingPeriod     = 25 * time.Second
	maxMessageSize = 256 * 1024 // 256 KB max frame (supports WebRTC SDP + 64KB base64 fallback chunks)
)

// PeerInfo describes an online peer visible in LAN discovery or pairing events.
type PeerInfo struct {
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
}

type wsMessage struct {
	Type     string          `json:"type"`
	ID       string          `json:"id,omitempty"`
	To       string          `json:"to,omitempty"`
	From     string          `json:"from,omitempty"`
	Nickname string          `json:"nickname,omitempty"`
	LANPeers []PeerInfo      `json:"lan_peers,omitempty"`
	Signal   json.RawMessage `json:"signal,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	Error    string          `json:"error,omitempty"`
}

type client struct {
	hub      *Hub
	conn     *websocket.Conn
	sendMu   sync.Mutex
	closed   bool
	send     chan []byte
	id       string
	nickname string
	lanGroup string
	paired   map[string]bool
}

// Hub coordinates 6-digit device IDs, same-LAN discovery, WebRTC SDP/ICE signaling,
// and zero-disk memory relay fallback between paired peers.
type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*client
	upgrader websocket.Upgrader
}

// NewHub creates a new P2P signaling hub.
func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*client),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  16 * 1024,
			WriteBufferSize: 16 * 1024,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}
}

// OnlineCount returns the number of currently connected P2P devices.
func (h *Hub) OnlineCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// HandleWS upgrades HTTP requests to WebSocket for P2P signaling.
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	reqID := strings.TrimSpace(r.URL.Query().Get("id"))
	nickname := sanitizeNickname(r.URL.Query().Get("nickname"))
	lanGroup := deriveLANGroup(r)

	h.mu.Lock()
	assignedID := reqID
	if !isSixDigits(assignedID) || h.clients[assignedID] != nil {
		assignedID = h.allocateSixDigitLocked()
	}
	if nickname == "" {
		nickname = "极速设备" + assignedID[len(assignedID)-2:]
	}

	c := &client{
		hub:      h,
		conn:     conn,
		send:     make(chan []byte, 128),
		id:       assignedID,
		nickname: nickname,
		lanGroup: lanGroup,
		paired:   make(map[string]bool),
	}
	h.clients[assignedID] = c
	lanPeers := h.lanPeersForLocked(c)
	h.mu.Unlock()

	c.enqueue(wsMessage{
		Type:     "welcome",
		ID:       assignedID,
		Nickname: nickname,
		LANPeers: lanPeers,
	})
	h.broadcastLANGroup(lanGroup)

	go c.writePump()
	go c.readPump()
}

func (h *Hub) allocateSixDigitLocked() string {
	for i := 0; i < 60; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err == nil {
			id := fmt.Sprintf("%06d", 100000+n.Int64())
			if h.clients[id] == nil {
				return id
			}
		}
	}
	for i := 100000; i <= 999999; i++ {
		id := fmt.Sprintf("%06d", i)
		if h.clients[id] == nil {
			return id
		}
	}
	return fmt.Sprintf("%06d", time.Now().UnixNano()%900000+100000)
}

func (h *Hub) lanPeersForLocked(self *client) []PeerInfo {
	peers := make([]PeerInfo, 0, 8)
	for _, other := range h.clients {
		if other.id == self.id || other.lanGroup != self.lanGroup {
			continue
		}
		peers = append(peers, PeerInfo{
			ID:       other.id,
			Nickname: other.nickname,
		})
	}
	return peers
}

func (h *Hub) broadcastLANGroup(lanGroup string) {
	h.mu.RLock()
	targets := make([]*client, 0, 8)
	for _, c := range h.clients {
		if c.lanGroup == lanGroup {
			targets = append(targets, c)
		}
	}
	for _, c := range targets {
		peers := h.lanPeersForLocked(c)
		c.enqueue(wsMessage{
			Type:     "lan-peers",
			LANPeers: peers,
		})
	}
	h.mu.RUnlock()
}

func (h *Hub) removeClient(c *client) {
	var notifyPeers []*client
	h.mu.Lock()
	if cur, ok := h.clients[c.id]; ok && cur == c {
		delete(h.clients, c.id)
		for pid := range c.paired {
			if peerClient, exists := h.clients[pid]; exists {
				delete(peerClient.paired, c.id)
				notifyPeers = append(notifyPeers, peerClient)
			}
		}
	}
	h.mu.Unlock()

	for _, p := range notifyPeers {
		p.enqueue(wsMessage{
			Type: "peer-left",
			From: c.id,
		})
	}
	h.broadcastLANGroup(c.lanGroup)
	c.closeSend()
}

func (c *client) closeSend() {
	c.sendMu.Lock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
	c.sendMu.Unlock()
}

func (c *client) enqueue(msg wsMessage) {
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- raw:
	default:
		// Drop only if client receive buffer is completely stalled.
	}
}

func (c *client) readPump() {
	defer func() {
		c.hub.removeClient(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		var msg wsMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		c.handleMessage(msg)
	}
}

func (c *client) handleMessage(msg wsMessage) {
	switch msg.Type {
	case "ping":
		c.enqueue(wsMessage{Type: "pong"})

	case "update-profile":
		newName := sanitizeNickname(msg.Nickname)
		if newName == "" {
			return
		}
		var pairedTargets []*client
		c.hub.mu.Lock()
		c.nickname = newName
		for pid := range c.paired {
			if p, ok := c.hub.clients[pid]; ok {
				pairedTargets = append(pairedTargets, p)
			}
		}
		c.hub.mu.Unlock()

		for _, p := range pairedTargets {
			p.enqueue(wsMessage{
				Type:     "peer-profile",
				From:     c.id,
				Nickname: newName,
			})
		}
		c.hub.broadcastLANGroup(c.lanGroup)

	case "pair-request":
		targetID := strings.TrimSpace(msg.To)
		if targetID == "" || targetID == c.id {
			c.enqueue(wsMessage{Type: "pair-error", Error: "不能连接本机设备 ID"})
			return
		}

		c.hub.mu.Lock()
		target, ok := c.hub.clients[targetID]
		if !ok {
			c.hub.mu.Unlock()
			c.enqueue(wsMessage{
				Type:  "pair-error",
				From:  targetID,
				Error: fmt.Sprintf("设备 %s 当前不在线，请确认对方已打开页面", targetID),
			})
			return
		}
		c.paired[targetID] = true
		target.paired[c.id] = true
		myName := c.nickname
		targetName := target.nickname
		c.hub.mu.Unlock()

		// Notify initiator so it creates WebRTC offer and adds device to session list.
		c.enqueue(wsMessage{
			Type:     "pair-ready",
			From:     targetID,
			Nickname: targetName,
		})
		// Notify receiver so it prepares WebRTC answer and adds initiator to session list.
		target.enqueue(wsMessage{
			Type:     "pair-incoming",
			From:     c.id,
			Nickname: myName,
		})

	case "signal":
		targetID := strings.TrimSpace(msg.To)
		c.hub.mu.RLock()
		allowed := c.paired[targetID]
		target := c.hub.clients[targetID]
		c.hub.mu.RUnlock()
		if !allowed || target == nil {
			return
		}
		target.enqueue(wsMessage{
			Type:   "signal",
			From:   c.id,
			Signal: msg.Signal,
		})

	case "relay-data":
		targetID := strings.TrimSpace(msg.To)
		c.hub.mu.RLock()
		allowed := c.paired[targetID]
		target := c.hub.clients[targetID]
		c.hub.mu.RUnlock()
		if !allowed || target == nil {
			return
		}
		target.enqueue(wsMessage{
			Type:    "relay-data",
			From:    c.id,
			Payload: msg.Payload,
		})
	}
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func isSixDigits(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func sanitizeNickname(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 16 {
		runes = runes[:16]
	}
	return string(runes)
}

func deriveLANGroup(r *http.Request) string {
	ipStr := ""
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ipStr = strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if ipStr == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil {
			ipStr = host
		} else {
			ipStr = r.RemoteAddr
		}
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return "local-lan"
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return "local-lan"
	}
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("pub-%d.%d.%d", v4[0], v4[1], v4[2])
	}
	return "pub6-" + ip.Mask(net.CIDRMask(64, 128)).String()
}
