package p2p

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait              = 10 * time.Second
	pongWait               = 55 * time.Second
	pingPeriod             = 25 * time.Second
	enqueueWait            = 2 * time.Second
	defaultGracePeriod     = 180 * time.Second // 3-minute mobile screen-off / Wi-Fi sleep grace window
	maxGraceQueueLen       = 96
	sendBufferCap          = 512
	maxMessageSize         = 256 * 1024 // 256 KB max frame (supports WebRTC SDP + base64 fallback chunks)
	defaultMaxWSConnsPerIP = 32
)

// PeerInfo describes an online peer visible in LAN discovery or pairing events.
type PeerInfo struct {
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
}

type wsMessage struct {
	Type         string          `json:"type"`
	ID           string          `json:"id,omitempty"`
	To           string          `json:"to,omitempty"`
	From         string          `json:"from,omitempty"`
	Via          string          `json:"via,omitempty"`
	Silent       bool            `json:"silent,omitempty"`
	Discoverable *bool           `json:"discoverable,omitempty"`
	AutoPair     *bool           `json:"auto_pair,omitempty"`
	Nickname     string          `json:"nickname,omitempty"`
	LANPeers     []PeerInfo      `json:"lan_peers,omitempty"`
	PairedPeers  []PeerInfo      `json:"paired_peers,omitempty"`
	LANIPs       []string        `json:"lan_ips,omitempty"`
	Signal       json.RawMessage `json:"signal,omitempty"`
	Payload      json.RawMessage `json:"payload,omitempty"`
	Error        string          `json:"error,omitempty"`
}

type client struct {
	hub           *Hub
	conn          *websocket.Conn
	done          chan struct{}
	closeOnce     sync.Once
	send          chan []byte
	id            string
	token         string
	nickname      string
	clientIP      string
	lanGroup      string
	discoverable  bool
	autoPair      bool
	paired        map[string]bool
	autoPaired    map[string]bool
	explicitLeave bool
}

type graceSession struct {
	id           string
	token        string
	nickname     string
	lanGroup     string
	discoverable bool
	autoPair     bool
	paired       map[string]bool
	autoPaired   map[string]bool
	queued       []wsMessage
	timer        *time.Timer
}

type autoPairNotice struct {
	peer     *client
	peerID   string
	peerName string
}

// Hub coordinates 6-digit device IDs, same-LAN discovery, WebRTC SDP/ICE signaling,
// reconnect session preservation, and zero-disk memory relay fallback between paired peers.
type Hub struct {
	mu             sync.RWMutex
	clients        map[string]*client
	grace          map[string]*graceSession
	reconnectGrace time.Duration
	maxConnsPerIP  int
	publicOrigin   string
	upgrader       websocket.Upgrader
}

// NewHub creates a new P2P signaling hub with CSWSH origin verification and per-IP connection limits.
func NewHub() *Hub {
	h := &Hub{
		clients:        make(map[string]*client),
		grace:          make(map[string]*graceSession),
		reconnectGrace: defaultGracePeriod,
		maxConnsPerIP:  defaultMaxWSConnsPerIP,
	}
	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  32 * 1024,
		WriteBufferSize: 32 * 1024,
		CheckOrigin:     h.checkOrigin,
	}
	return h
}

// SetPublicBaseURL configures an optional canonical public origin URL (e.g. PUBLIC_BASE_URL)
// permitted during WebSocket Origin verification behind reverse proxies.
func (h *Hub) SetPublicBaseURL(rawURL string) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	var norm string
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		norm = normalizeOriginHostPort(u.Scheme, u.Host)
	}
	h.mu.Lock()
	h.publicOrigin = norm
	h.mu.Unlock()
}

// SetMaxConnsPerIP configures the maximum concurrent WebSocket signaling connections allowed per client IP
// (0 disables the per-IP limit).
func (h *Hub) SetMaxConnsPerIP(limit int) {
	h.mu.Lock()
	h.maxConnsPerIP = limit
	h.mu.Unlock()
}

func normalizeOriginHostPort(scheme, hostPort string) string {
	hp := strings.ToLower(strings.TrimSpace(hostPort))
	if hp == "" {
		return ""
	}
	s := strings.ToLower(strings.TrimSpace(scheme))
	host, port, err := net.SplitHostPort(hp)
	if err != nil {
		// No explicit port; attach default port for scheme
		host = strings.Trim(hp, "[]")
		if s == "https" {
			return net.JoinHostPort(host, "443")
		}
		return net.JoinHostPort(host, "80")
	}
	host = strings.Trim(host, "[]")
	if port == "" {
		if s == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(host, port)
}

func (h *Hub) checkOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Non-browser WebSocket clients do not send an Origin header.
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	originHP := normalizeOriginHostPort(u.Scheme, u.Host)
	if originHP == "" {
		return false
	}

	h.mu.RLock()
	pubOrigin := h.publicOrigin
	h.mu.RUnlock()
	if pubOrigin != "" && originHP == pubOrigin {
		return true
	}

	reqScheme := "http"
	if r.TLS != nil {
		reqScheme = "https"
	}
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if rh, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = rh
	}
	remoteIP := net.ParseIP(strings.Trim(remoteHost, "[]"))
	trustProxy := remoteIP == nil || remoteIP.IsLoopback() || remoteIP.IsPrivate()

	if trustProxy {
		if xfp := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); xfp == "https" || xfp == "http" {
			reqScheme = xfp
		}
		if xfh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); xfh != "" {
			if originHP == normalizeOriginHostPort(reqScheme, xfh) || originHP == normalizeOriginHostPort(u.Scheme, xfh) {
				return true
			}
		}
	}

	if reqHost := strings.TrimSpace(r.Host); reqHost != "" {
		if originHP == normalizeOriginHostPort(reqScheme, reqHost) {
			return true
		}
		// Behind TLS-terminating proxy that forwards Host without X-Forwarded-Proto
		if trustProxy && !strings.Contains(reqHost, ":") && originHP == normalizeOriginHostPort(u.Scheme, reqHost) {
			return true
		}
	}
	return false
}

// OnlineCount returns the number of currently connected P2P devices.
func (h *Hub) OnlineCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients) + len(h.grace)
}

func constantTimeTokenMatch(a, b string) bool {
	if len(a) < 8 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func sanitizeToken(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) > 96 {
		s = s[:96]
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		valid := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-'
		if !valid {
			return ""
		}
	}
	return s
}

func parseBoolQuery(raw string, defaultVal bool) (val bool, explicit bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return defaultVal, false
	}
}

// HandleWS upgrades HTTP requests to WebSocket for P2P signaling.
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(r) {
		http.Error(w, "Forbidden WebSocket Origin", http.StatusForbidden)
		return
	}

	reqID := strings.TrimSpace(r.URL.Query().Get("id"))
	reqToken := sanitizeToken(r.URL.Query().Get("token"))
	clientIP := extractWSClientIP(r)

	h.mu.RLock()
	maxPerIP := h.maxConnsPerIP
	if maxPerIP > 0 && clientIP != "" {
		isTakeover := false
		if isSixDigits(reqID) {
			if old, active := h.clients[reqID]; active && constantTimeTokenMatch(old.token, reqToken) {
				isTakeover = true
			}
		}
		if !isTakeover {
			activeForIP := 0
			for _, existing := range h.clients {
				if existing.clientIP == clientIP {
					activeForIP++
				}
			}
			if activeForIP >= maxPerIP {
				h.mu.RUnlock()
				http.Error(w, "Too Many P2P WebSocket Connections From This IP", http.StatusTooManyRequests)
				return
			}
		}
	}
	h.mu.RUnlock()

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	nickname := sanitizeNickname(r.URL.Query().Get("nickname"))
	discoverable, hasExplicitDiscover := parseBoolQuery(r.URL.Query().Get("discover"), true)
	autoPair, hasExplicitAutoPair := parseBoolQuery(r.URL.Query().Get("autopair"), false)
	lanGroup := deriveLANGroup(r)
	lanIPs := discoverLocalLANIPs()

	var evictedOld *client
	var queuedMsgs []wsMessage

	h.mu.Lock()
	assignedID := ""
	restoredPaired := make(map[string]bool)
	restoredAutoPaired := make(map[string]bool)

	if isSixDigits(reqID) {
		if gs, inGrace := h.grace[reqID]; inGrace && constantTimeTokenMatch(gs.token, reqToken) {
			// Same tab reconnected within grace window after mobile sleep / Wi-Fi blip
			if gs.timer != nil {
				gs.timer.Stop()
			}
			delete(h.grace, reqID)
			assignedID = reqID
			if nickname == "" {
				nickname = gs.nickname
			}
			if !hasExplicitDiscover {
				discoverable = gs.discoverable
			}
			if !hasExplicitAutoPair {
				autoPair = gs.autoPair
			}
			for pid := range gs.paired {
				if peer, ok := h.clients[pid]; ok {
					restoredPaired[pid] = true
					peer.paired[assignedID] = true
					if gs.autoPaired[pid] {
						restoredAutoPaired[pid] = true
						peer.autoPaired[assignedID] = true
					}
				} else if peerGrace, ok := h.grace[pid]; ok {
					restoredPaired[pid] = true
					peerGrace.paired[assignedID] = true
					if gs.autoPaired[pid] {
						restoredAutoPaired[pid] = true
						peerGrace.autoPaired[assignedID] = true
					}
				}
			}
			queuedMsgs = gs.queued
		} else if old, active := h.clients[reqID]; active && constantTimeTokenMatch(old.token, reqToken) {
			// Same tab reconnected before half-open old TCP socket hit pongWait
			assignedID = reqID
			if nickname == "" {
				nickname = old.nickname
			}
			if !hasExplicitDiscover {
				discoverable = old.discoverable
			}
			if !hasExplicitAutoPair {
				autoPair = old.autoPair
			}
			for pid := range old.paired {
				if pid == assignedID {
					continue
				}
				if peer, ok := h.clients[pid]; ok {
					restoredPaired[pid] = true
					peer.paired[assignedID] = true
					if old.autoPaired[pid] {
						restoredAutoPaired[pid] = true
						peer.autoPaired[assignedID] = true
					}
				} else if peerGrace, ok := h.grace[pid]; ok {
					restoredPaired[pid] = true
					peerGrace.paired[assignedID] = true
					if old.autoPaired[pid] {
						restoredAutoPaired[pid] = true
						peerGrace.autoPaired[assignedID] = true
					}
				}
			}
			evictedOld = old
		} else if h.clients[reqID] == nil && h.grace[reqID] == nil {
			assignedID = reqID
		}
	}

	if !discoverable {
		autoPair = false
	}

	if assignedID == "" {
		assignedID = h.allocateSixDigitLocked()
	}
	if nickname == "" {
		nickname = "Peer-" + assignedID[len(assignedID)-2:]
	}

	c := &client{
		hub:          h,
		conn:         conn,
		done:         make(chan struct{}),
		send:         make(chan []byte, sendBufferCap),
		id:           assignedID,
		token:        reqToken,
		nickname:     nickname,
		clientIP:     clientIP,
		lanGroup:     lanGroup,
		discoverable: discoverable,
		autoPair:     autoPair,
		paired:       restoredPaired,
		autoPaired:   restoredAutoPaired,
	}
	h.clients[assignedID] = c
	pairedPeers := make([]PeerInfo, 0, len(restoredPaired))
	reconnectedNotify := make([]*client, 0, len(restoredPaired))
	for pid := range restoredPaired {
		if peer, ok := h.clients[pid]; ok {
			pairedPeers = append(pairedPeers, PeerInfo{ID: peer.id, Nickname: peer.nickname})
			reconnectedNotify = append(reconnectedNotify, peer)
		} else if peerGrace, ok := h.grace[pid]; ok {
			pairedPeers = append(pairedPeers, PeerInfo{ID: peerGrace.id, Nickname: peerGrace.nickname})
		}
	}
	sort.Slice(pairedPeers, func(i, j int) bool {
		return pairedPeers[i].ID < pairedPeers[j].ID
	})

	autoNotices := h.autoPairLANLocked(c)
	lanPeers := h.lanPeersForLocked(c)
	myName := c.nickname
	h.mu.Unlock()

	if evictedOld != nil {
		evictedOld.closeDone()
		_ = evictedOld.conn.Close()
	}

	c.enqueue(wsMessage{
		Type:        "welcome",
		ID:          assignedID,
		Nickname:    nickname,
		LANPeers:    lanPeers,
		PairedPeers: pairedPeers,
		LANIPs:      lanIPs,
	})
	for _, qm := range queuedMsgs {
		c.enqueue(qm)
	}
	for _, ap := range autoNotices {
		c.enqueue(wsMessage{
			Type:     "pair-ready",
			From:     ap.peerID,
			Nickname: ap.peerName,
			Via:      "auto-lan",
		})
		if ap.peer != nil {
			ap.peer.enqueue(wsMessage{
				Type:     "pair-incoming",
				From:     assignedID,
				Nickname: myName,
				Via:      "auto-lan",
			})
		}
	}
	for _, peer := range reconnectedNotify {
		peer.enqueue(wsMessage{
			Type:     "peer-reconnected",
			From:     assignedID,
			Nickname: nickname,
		})
	}
	h.broadcastLANGroup(lanGroup)

	go c.writePump()
	go c.readPump()
}

func (h *Hub) allocateSixDigitLocked() string {
	for i := 0; i < 60; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err == nil {
			id := fmt.Sprintf("%06d", 100000+n.Int64())
			if h.clients[id] == nil && h.grace[id] == nil {
				return id
			}
		}
	}
	for i := 100000; i <= 999999; i++ {
		id := fmt.Sprintf("%06d", i)
		if h.clients[id] == nil && h.grace[id] == nil {
			return id
		}
	}
	return fmt.Sprintf("%06d", time.Now().UnixNano()%900000+100000)
}

// autoPairLANLocked automatically pairs self with all other online/grace devices in the same LAN group
// that have BOTH opted into discoverable + autoPair. Caller must hold h.mu.Lock().
func (h *Hub) autoPairLANLocked(self *client) []autoPairNotice {
	if !self.discoverable || !self.autoPair {
		return nil
	}
	notices := make([]autoPairNotice, 0, 4)
	for _, other := range h.clients {
		if other.id == self.id || other.lanGroup != self.lanGroup || !other.discoverable || !other.autoPair {
			continue
		}
		if self.paired[other.id] {
			continue
		}
		self.paired[other.id] = true
		self.autoPaired[other.id] = true
		other.paired[self.id] = true
		other.autoPaired[self.id] = true
		notices = append(notices, autoPairNotice{
			peer:     other,
			peerID:   other.id,
			peerName: other.nickname,
		})
	}
	for _, gs := range h.grace {
		if gs.id == self.id || gs.lanGroup != self.lanGroup || !gs.discoverable || !gs.autoPair {
			continue
		}
		if self.paired[gs.id] {
			continue
		}
		self.paired[gs.id] = true
		self.autoPaired[gs.id] = true
		gs.paired[self.id] = true
		if gs.autoPaired == nil {
			gs.autoPaired = make(map[string]bool)
		}
		gs.autoPaired[self.id] = true
		if len(gs.queued) < maxGraceQueueLen {
			gs.queued = append(gs.queued, wsMessage{
				Type:     "pair-incoming",
				From:     self.id,
				Nickname: self.nickname,
				Via:      "auto-lan",
			})
		}
		notices = append(notices, autoPairNotice{
			peer:     nil,
			peerID:   gs.id,
			peerName: gs.nickname,
		})
	}
	sort.Slice(notices, func(i, j int) bool {
		return notices[i].peerID < notices[j].peerID
	})
	return notices
}

func (h *Hub) lanPeersForLocked(self *client) []PeerInfo {
	if !self.discoverable {
		return []PeerInfo{}
	}
	peers := make([]PeerInfo, 0, 8)
	for _, other := range h.clients {
		if other.id == self.id || !other.discoverable || other.lanGroup != self.lanGroup {
			continue
		}
		peers = append(peers, PeerInfo{
			ID:       other.id,
			Nickname: other.nickname,
		})
	}
	for _, gs := range h.grace {
		if gs.id == self.id || !gs.discoverable || gs.lanGroup != self.lanGroup {
			continue
		}
		peers = append(peers, PeerInfo{
			ID:       gs.id,
			Nickname: gs.nickname,
		})
	}
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].ID < peers[j].ID
	})
	return peers
}

func (h *Hub) broadcastLANGroup(lanGroup string) {
	type lanUpdate struct {
		target *client
		peers  []PeerInfo
	}
	h.mu.RLock()
	updates := make([]lanUpdate, 0, 8)
	for _, c := range h.clients {
		if c.lanGroup == lanGroup {
			updates = append(updates, lanUpdate{
				target: c,
				peers:  h.lanPeersForLocked(c),
			})
		}
	}
	h.mu.RUnlock()

	for _, u := range updates {
		u.target.enqueue(wsMessage{
			Type:     "lan-peers",
			LANPeers: u.peers,
		})
	}
}

func (h *Hub) removeClient(c *client) {
	var notifyPeers []*client
	heldInGrace := false

	h.mu.Lock()
	if cur, ok := h.clients[c.id]; ok && cur == c {
		delete(h.clients, c.id)
		if c.token != "" && !c.explicitLeave && h.reconnectGrace > 0 {
			pairedCopy := make(map[string]bool, len(c.paired))
			for pid := range c.paired {
				pairedCopy[pid] = true
			}
			autoPairedCopy := make(map[string]bool, len(c.autoPaired))
			for pid := range c.autoPaired {
				autoPairedCopy[pid] = true
			}
			gs := &graceSession{
				id:           c.id,
				token:        c.token,
				nickname:     c.nickname,
				lanGroup:     c.lanGroup,
				discoverable: c.discoverable,
				autoPair:     c.autoPair,
				paired:       pairedCopy,
				autoPaired:   autoPairedCopy,
			}
			gs.timer = time.AfterFunc(h.reconnectGrace, func() {
				h.expireGrace(c.id, gs)
			})
			h.grace[c.id] = gs
			heldInGrace = true
		} else {
			for pid := range c.paired {
				if peerClient, exists := h.clients[pid]; exists {
					delete(peerClient.paired, c.id)
					delete(peerClient.autoPaired, c.id)
					notifyPeers = append(notifyPeers, peerClient)
				} else if peerGrace, exists := h.grace[pid]; exists {
					delete(peerGrace.paired, c.id)
					delete(peerGrace.autoPaired, c.id)
				}
			}
		}
	}
	h.mu.Unlock()

	c.closeDone()
	if heldInGrace {
		return
	}

	for _, p := range notifyPeers {
		p.enqueue(wsMessage{
			Type: "peer-left",
			From: c.id,
		})
	}
	h.broadcastLANGroup(c.lanGroup)
}

func (h *Hub) expireGrace(id string, gs *graceSession) {
	var notifyPeers []*client
	h.mu.Lock()
	cur, ok := h.grace[id]
	if !ok || cur != gs {
		h.mu.Unlock()
		return
	}
	delete(h.grace, id)
	for pid := range gs.paired {
		if peerClient, exists := h.clients[pid]; exists {
			delete(peerClient.paired, id)
			delete(peerClient.autoPaired, id)
			notifyPeers = append(notifyPeers, peerClient)
		} else if peerGrace, exists := h.grace[pid]; exists {
			delete(peerGrace.paired, id)
			delete(peerGrace.autoPaired, id)
		}
	}
	h.mu.Unlock()

	for _, p := range notifyPeers {
		p.enqueue(wsMessage{
			Type: "peer-left",
			From: id,
		})
	}
	h.broadcastLANGroup(gs.lanGroup)
}

func (c *client) closeDone() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
}

func isDroppableBroadcast(msgType string) bool {
	return msgType == "lan-peers" || msgType == "pong"
}

func (c *client) enqueue(msg wsMessage) {
	select {
	case <-c.done:
		return
	default:
	}

	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}

	select {
	case c.send <- raw:
		return
	case <-c.done:
		return
	default:
	}

	if isDroppableBroadcast(msg.Type) {
		return
	}

	// Apply bounded backpressure for signaling & relay-data frames so bursts never silently drop chunks or ACKs.
	timer := time.NewTimer(enqueueWait)
	defer timer.Stop()
	select {
	case c.send <- raw:
	case <-c.done:
	case <-timer.C:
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

	case "leave":
		c.hub.mu.Lock()
		c.explicitLeave = true
		c.hub.mu.Unlock()
		_ = c.conn.Close()

	case "set-discoverable":
		nextDisc := msg.Discoverable != nil && *msg.Discoverable
		nextAuto := nextDisc
		if msg.AutoPair != nil {
			nextAuto = nextDisc && *msg.AutoPair
		}

		type unpairNotice struct {
			peer   *client
			peerID string
		}
		var autoNotices []autoPairNotice
		var unpairNotices []unpairNotice

		c.hub.mu.Lock()
		c.discoverable = nextDisc
		c.autoPair = nextAuto
		myName := c.nickname
		if nextDisc && nextAuto {
			autoNotices = c.hub.autoPairLANLocked(c)
		} else if !nextDisc {
			for pid := range c.autoPaired {
				delete(c.autoPaired, pid)
				delete(c.paired, pid)
				if peer, ok := c.hub.clients[pid]; ok {
					delete(peer.paired, c.id)
					delete(peer.autoPaired, c.id)
					unpairNotices = append(unpairNotices, unpairNotice{peer: peer, peerID: pid})
				} else if gs, ok := c.hub.grace[pid]; ok {
					delete(gs.paired, c.id)
					delete(gs.autoPaired, c.id)
					unpairNotices = append(unpairNotices, unpairNotice{peer: nil, peerID: pid})
				}
			}
		}
		c.hub.mu.Unlock()

		for _, ap := range autoNotices {
			c.enqueue(wsMessage{
				Type:     "pair-ready",
				From:     ap.peerID,
				Nickname: ap.peerName,
				Via:      "auto-lan",
			})
			if ap.peer != nil {
				ap.peer.enqueue(wsMessage{
					Type:     "pair-incoming",
					From:     c.id,
					Nickname: myName,
					Via:      "auto-lan",
				})
			}
		}
		for _, up := range unpairNotices {
			c.enqueue(wsMessage{
				Type: "peer-unpaired",
				From: up.peerID,
				Via:  "auto-lan",
			})
			if up.peer != nil {
				up.peer.enqueue(wsMessage{
					Type: "peer-unpaired",
					From: c.id,
					Via:  "auto-lan",
				})
			}
		}
		c.hub.broadcastLANGroup(c.lanGroup)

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
			if !msg.Silent {
				c.enqueue(wsMessage{Type: "pair-error", Error: "不能连接本机设备 ID"})
			}
			return
		}

		via := sanitizeVia(msg.Via)

		c.hub.mu.Lock()
		target, ok := c.hub.clients[targetID]
		if ok {
			c.paired[targetID] = true
			target.paired[c.id] = true
			if via == "qr" || via == "manual" || via == "lan" {
				delete(c.autoPaired, targetID)
				delete(target.autoPaired, c.id)
			} else if via == "auto-lan" {
				c.autoPaired[targetID] = true
				target.autoPaired[c.id] = true
			}
			myName := c.nickname
			targetName := target.nickname
			c.hub.mu.Unlock()

			// Notify initiator so it creates WebRTC offer and adds device to session list.
			c.enqueue(wsMessage{
				Type:     "pair-ready",
				From:     targetID,
				Nickname: targetName,
				Via:      via,
				Silent:   msg.Silent,
			})
			// Notify receiver so it prepares WebRTC answer, closes QR modal if open, and adds initiator to session list.
			target.enqueue(wsMessage{
				Type:     "pair-incoming",
				From:     c.id,
				Nickname: myName,
				Via:      via,
				Silent:   msg.Silent,
			})
			return
		}

		if gs, inGrace := c.hub.grace[targetID]; inGrace {
			c.paired[targetID] = true
			gs.paired[c.id] = true
			if via == "qr" || via == "manual" || via == "lan" {
				delete(c.autoPaired, targetID)
				delete(gs.autoPaired, c.id)
			} else if via == "auto-lan" {
				c.autoPaired[targetID] = true
				if gs.autoPaired == nil {
					gs.autoPaired = make(map[string]bool)
				}
				gs.autoPaired[c.id] = true
			}
			myName := c.nickname
			targetName := gs.nickname
			if len(gs.queued) < maxGraceQueueLen {
				gs.queued = append(gs.queued, wsMessage{
					Type:     "pair-incoming",
					From:     c.id,
					Nickname: myName,
					Via:      via,
					Silent:   msg.Silent,
				})
			}
			c.hub.mu.Unlock()

			c.enqueue(wsMessage{
				Type:     "pair-ready",
				From:     targetID,
				Nickname: targetName,
				Via:      via,
				Silent:   msg.Silent,
			})
			return
		}

		c.hub.mu.Unlock()
		c.enqueue(wsMessage{
			Type:   "pair-error",
			From:   targetID,
			Via:    via,
			Silent: msg.Silent,
			Error:  fmt.Sprintf("设备 %s 当前不在线，请确认对方已打开页面", targetID),
		})

	case "signal":
		targetID := strings.TrimSpace(msg.To)
		if targetID == "" || targetID == c.id {
			return
		}
		c.hub.mu.Lock()
		target := c.hub.clients[targetID]
		gs, inGrace := c.hub.grace[targetID]
		if target == nil && !inGrace {
			c.hub.mu.Unlock()
			return
		}
		var autoNotifyTarget *client
		myName := c.nickname
		if !c.paired[targetID] {
			c.paired[targetID] = true
			if target != nil {
				target.paired[c.id] = true
				autoNotifyTarget = target
			} else if inGrace {
				gs.paired[c.id] = true
				if len(gs.queued) < maxGraceQueueLen {
					gs.queued = append(gs.queued, wsMessage{
						Type:     "pair-incoming",
						From:     c.id,
						Nickname: myName,
						Via:      "resume",
						Silent:   true,
					})
				}
			}
		}
		if target == nil && inGrace {
			if len(gs.queued) < maxGraceQueueLen {
				gs.queued = append(gs.queued, wsMessage{
					Type:   "signal",
					From:   c.id,
					Signal: msg.Signal,
				})
			}
			c.hub.mu.Unlock()
			return
		}
		c.hub.mu.Unlock()

		if autoNotifyTarget != nil {
			autoNotifyTarget.enqueue(wsMessage{
				Type:     "pair-incoming",
				From:     c.id,
				Nickname: myName,
				Via:      "resume",
				Silent:   true,
			})
		}
		target.enqueue(wsMessage{
			Type:   "signal",
			From:   c.id,
			Signal: msg.Signal,
		})

	case "relay-data":
		targetID := strings.TrimSpace(msg.To)
		if targetID == "" || targetID == c.id {
			return
		}
		c.hub.mu.Lock()
		target := c.hub.clients[targetID]
		gs, inGrace := c.hub.grace[targetID]
		if target == nil && !inGrace {
			delete(c.paired, targetID)
			c.hub.mu.Unlock()
			c.enqueue(wsMessage{
				Type:   "pair-error",
				From:   targetID,
				Silent: true,
				Error:  fmt.Sprintf("设备 %s 当前已离线", targetID),
			})
			return
		}

		var autoNotifyTarget *client
		var autoTargetName string
		myName := c.nickname
		autoHealed := false
		if !c.paired[targetID] {
			autoHealed = true
			c.paired[targetID] = true
			if target != nil {
				target.paired[c.id] = true
				autoNotifyTarget = target
				autoTargetName = target.nickname
			} else if inGrace {
				gs.paired[c.id] = true
				autoTargetName = gs.nickname
				if len(gs.queued) < maxGraceQueueLen {
					gs.queued = append(gs.queued, wsMessage{
						Type:     "pair-incoming",
						From:     c.id,
						Nickname: myName,
						Via:      "resume",
						Silent:   true,
					})
				}
			}
		}

		if target == nil && inGrace {
			if len(gs.queued) < maxGraceQueueLen {
				gs.queued = append(gs.queued, wsMessage{
					Type:    "relay-data",
					From:    c.id,
					Payload: msg.Payload,
				})
			}
			c.hub.mu.Unlock()
			if autoHealed {
				c.enqueue(wsMessage{
					Type:     "pair-ready",
					From:     targetID,
					Nickname: autoTargetName,
					Via:      "resume",
					Silent:   true,
				})
			}
			return
		}
		c.hub.mu.Unlock()

		if autoHealed {
			c.enqueue(wsMessage{
				Type:     "pair-ready",
				From:     targetID,
				Nickname: autoTargetName,
				Via:      "resume",
				Silent:   true,
			})
		}
		if autoNotifyTarget != nil {
			autoNotifyTarget.enqueue(wsMessage{
				Type:     "pair-incoming",
				From:     c.id,
				Nickname: myName,
				Via:      "resume",
				Silent:   true,
			})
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
		case <-c.done:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
			return
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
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

func sanitizeVia(s string) string {
	switch strings.TrimSpace(s) {
	case "qr", "lan", "auto-lan", "manual", "resume":
		return strings.TrimSpace(s)
	default:
		return ""
	}
}

func sanitizeNickname(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 16 {
		runes = runes[:16]
	}
	return string(runes)
}

func extractWSClientIP(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}
	remoteIP := net.ParseIP(strings.Trim(remoteHost, "[]"))
	trustForwarded := remoteIP == nil || remoteIP.IsLoopback() || remoteIP.IsPrivate()

	ipStr := ""
	if trustForwarded {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			ipStr = strings.TrimSpace(strings.Split(xff, ",")[0])
		}
		if ipStr == "" {
			if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				ipStr = xri
			}
		}
	}
	if ipStr == "" {
		ipStr = remoteHost
	}
	if host, _, err := net.SplitHostPort(ipStr); err == nil {
		ipStr = host
	}
	ip := net.ParseIP(strings.Trim(ipStr, "[]"))
	if ip == nil {
		return strings.TrimSpace(ipStr)
	}
	return ip.String()
}

func deriveLANGroup(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}
	remoteIP := net.ParseIP(strings.Trim(remoteHost, "[]"))
	trustForwarded := remoteIP == nil || remoteIP.IsLoopback() || remoteIP.IsPrivate()

	ipStr := ""
	if trustForwarded {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			ipStr = strings.TrimSpace(strings.Split(xff, ",")[0])
		}
		if ipStr == "" {
			if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				ipStr = xri
			}
		}
	}
	if ipStr == "" {
		ipStr = remoteHost
	}
	if host, _, err := net.SplitHostPort(ipStr); err == nil {
		ipStr = host
	}
	ip := net.ParseIP(strings.Trim(ipStr, "[]"))
	if ip == nil {
		return "local-lan"
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return "local-lan"
	}
	if v4 := ip.To4(); v4 != nil {
		return "pub-" + v4.String()
	}
	return "pub6-" + ip.Mask(net.CIDRMask(64, 128)).String()
}

func isVirtualInterfaceName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	prefixes := []string{"lo", "docker", "br-", "veth", "virbr", "cni", "flannel", "calico", "tun", "tap", "wg", "tailscale", "utun"}
	for _, p := range prefixes {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

func lanIPPriority(ip net.IP, ifaceName string) int {
	score := 100
	if isVirtualInterfaceName(ifaceName) {
		score += 500
	}
	v4 := ip.To4()
	if v4 == nil {
		return score + 900
	}
	switch {
	case v4[0] == 192 && v4[1] == 168:
		score += 10
	case v4[0] == 10:
		score += 20
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		score += 30
	default:
		score += 60
	}
	return score
}

func discoverLocalLANIPs() []string {
	type cand struct {
		ip   string
		prio int
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	cands := make([]cand, 0, 4)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			v4 := ip.To4()
			if v4 == nil || v4.IsLinkLocalUnicast() {
				continue
			}
			s := v4.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			cands = append(cands, cand{
				ip:   s,
				prio: lanIPPriority(v4, iface.Name),
			})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].prio != cands[j].prio {
			return cands[i].prio < cands[j].prio
		}
		return cands[i].ip < cands[j].ip
	})
	if len(cands) > 6 {
		cands = cands[:6]
	}
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.ip)
	}
	return out
}
