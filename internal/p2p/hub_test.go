package p2p

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func readMsgType(t *testing.T, conn *websocket.Conn, wantType string) wsMessage {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 10; i++ {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read waiting for %s: %v", wantType, err)
		}
		var m wsMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if m.Type == wantType {
			return m
		}
	}
	t.Fatalf("did not receive message type %s", wantType)
	return wsMessage{}
}

func TestHub_LANDiscoveryPairingAndRelay(t *testing.T) {
	hub := NewHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.HandleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	c1, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=123456&nickname=Alice", nil)
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	defer c1.Close()
	w1 := readMsgType(t, c1, "welcome")
	if w1.ID != "123456" || w1.Nickname != "Alice" {
		t.Fatalf("unexpected welcome1: %+v", w1)
	}

	c2, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=654321&nickname=Bob", nil)
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	defer c2.Close()
	w2 := readMsgType(t, c2, "welcome")
	if w2.ID != "654321" || len(w2.LANPeers) != 1 || w2.LANPeers[0].ID != "123456" {
		t.Fatalf("expected c2 to auto-discover Alice on same LAN, got %+v", w2)
	}

	// Pair c1 -> c2
	if err := c1.WriteJSON(wsMessage{Type: "pair-request", To: "654321"}); err != nil {
		t.Fatalf("pair-request: %v", err)
	}
	ready := readMsgType(t, c1, "pair-ready")
	if ready.From != "654321" || ready.Nickname != "Bob" {
		t.Fatalf("unexpected pair-ready: %+v", ready)
	}
	inc := readMsgType(t, c2, "pair-incoming")
	if inc.From != "123456" || inc.Nickname != "Alice" {
		t.Fatalf("unexpected pair-incoming: %+v", inc)
	}

	// Relay payload c1 -> c2
	payload := json.RawMessage(`{"kind":"text","body":"Hello P2P!"}`)
	if err := c1.WriteJSON(wsMessage{Type: "relay-data", To: "654321", Payload: payload}); err != nil {
		t.Fatalf("relay-data: %v", err)
	}
	got := readMsgType(t, c2, "relay-data")
	if got.From != "123456" || string(got.Payload) != string(payload) {
		t.Fatalf("unexpected relay-data: %+v", got)
	}
}
