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
	for i := 0; i < 16; i++ {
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

	// Pair c2 -> c1 via QR scan metadata
	if err := c2.WriteJSON(wsMessage{Type: "pair-request", To: "123456", Via: "qr"}); err != nil {
		t.Fatalf("pair-request: %v", err)
	}
	ready := readMsgType(t, c2, "pair-ready")
	if ready.From != "123456" || ready.Nickname != "Alice" || ready.Via != "qr" {
		t.Fatalf("unexpected pair-ready: %+v", ready)
	}
	inc := readMsgType(t, c1, "pair-incoming")
	if inc.From != "654321" || inc.Nickname != "Bob" || inc.Via != "qr" {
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

func TestHub_TokenSessionResume_ZombieSocketAndGraceQueue(t *testing.T) {
	hub := NewHub()
	hub.reconnectGrace = 2 * time.Second
	srv := httptest.NewServer(http.HandlerFunc(hub.HandleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	tokA := "tab_token_alice_0001"
	tokB := "tab_token_bob_000002"

	// 1. Alice connects with token
	cA1, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=222333&nickname=Alice&token="+tokA, nil)
	if err != nil {
		t.Fatalf("dial cA1: %v", err)
	}
	defer cA1.Close()
	wA1 := readMsgType(t, cA1, "welcome")
	if wA1.ID != "222333" {
		t.Fatalf("expected ID 222333, got %s", wA1.ID)
	}

	// 2. Second tab with DIFFERENT token requesting 222333 MUST get a different 6-digit ID
	cOther, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=222333&nickname=OtherTab&token=different_tab_token_99", nil)
	if err != nil {
		t.Fatalf("dial cOther: %v", err)
	}
	defer cOther.Close()
	wOther := readMsgType(t, cOther, "welcome")
	if wOther.ID == "222333" {
		t.Fatalf("expected distinct ID when token differs, got %s", wOther.ID)
	}
	_ = cOther.WriteJSON(wsMessage{Type: "leave"})
	_ = cOther.Close()

	// 3. Bob connects and pairs with Alice
	cB, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=444555&nickname=Bob&token="+tokB, nil)
	if err != nil {
		t.Fatalf("dial cB: %v", err)
	}
	defer cB.Close()
	_ = readMsgType(t, cB, "welcome")
	if err := cB.WriteJSON(wsMessage{Type: "pair-request", To: "222333"}); err != nil {
		t.Fatalf("pair: %v", err)
	}
	_ = readMsgType(t, cB, "pair-ready")
	_ = readMsgType(t, cA1, "pair-incoming")

	// 4. Zombie socket takeover: Alice reconnects with SAME token BEFORE cA1 closes
	cA2, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=222333&nickname=Alice&token="+tokA, nil)
	if err != nil {
		t.Fatalf("dial cA2: %v", err)
	}
	defer cA2.Close()
	wA2 := readMsgType(t, cA2, "welcome")
	if wA2.ID != "222333" {
		t.Fatalf("expected Alice takeover to preserve ID 222333, got %s", wA2.ID)
	}
	if len(wA2.PairedPeers) != 1 || wA2.PairedPeers[0].ID != "444555" || wA2.PairedPeers[0].Nickname != "Bob" {
		t.Fatalf("expected welcome paired_peers to restore Bob on page refresh, got %+v", wA2.PairedPeers)
	}
	recB := readMsgType(t, cB, "peer-reconnected")
	if recB.From != "222333" {
		t.Fatalf("expected Bob to receive peer-reconnected when Alice refreshed, got %+v", recB)
	}

	// Verify pairing survived zombie socket takeover without peer-left
	acceptPayload := json.RawMessage(`{"kind":"file-accept","transferId":"t_test_1"}`)
	if err := cA2.WriteJSON(wsMessage{Type: "relay-data", To: "444555", Payload: acceptPayload}); err != nil {
		t.Fatalf("relay-data after takeover: %v", err)
	}
	gotB := readMsgType(t, cB, "relay-data")
	if gotB.From != "222333" || string(gotB.Payload) != string(acceptPayload) {
		t.Fatalf("expected Bob to receive relay-data from 222333 after takeover, got %+v", gotB)
	}

	// 5. Abrupt disconnect grace period: Alice drops connection briefly while Bob sends file-offer & third peer QR-scans Alice
	_ = cA2.Close()
	time.Sleep(80 * time.Millisecond)

	cScanner, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=777888&nickname=Phone&token=phone_tok_123456", nil)
	if err != nil {
		t.Fatalf("dial cScanner: %v", err)
	}
	defer cScanner.Close()
	_ = readMsgType(t, cScanner, "welcome")

	// Phone scans Alice's QR code while Alice is mid-reconnect in grace window
	if err := cScanner.WriteJSON(wsMessage{Type: "pair-request", To: "222333", Via: "qr"}); err != nil {
		t.Fatalf("scanner pair-request: %v", err)
	}
	scanReady := readMsgType(t, cScanner, "pair-ready")
	if scanReady.From != "222333" || scanReady.Via != "qr" {
		t.Fatalf("expected scanner pair-ready during grace, got %+v", scanReady)
	}

	// Bob sends relay-data to Alice during grace window
	offerPayload := json.RawMessage(`{"kind":"file-offer","transferId":"t_grace_1"}`)
	if err := cB.WriteJSON(wsMessage{Type: "relay-data", To: "222333", Payload: offerPayload}); err != nil {
		t.Fatalf("bob relay during grace: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	// Alice reconnects within grace window and must receive both queued messages
	cA3, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=222333&nickname=Alice&token="+tokA, nil)
	if err != nil {
		t.Fatalf("dial cA3: %v", err)
	}
	defer cA3.Close()
	wA3 := readMsgType(t, cA3, "welcome")
	if wA3.ID != "222333" {
		t.Fatalf("expected Alice grace resume to preserve ID 222333, got %s", wA3.ID)
	}
	if len(wA3.PairedPeers) != 2 {
		t.Fatalf("expected Alice welcome to restore 2 paired peers (444555 & 777888), got %+v", wA3.PairedPeers)
	}
	queuedInc := readMsgType(t, cA3, "pair-incoming")
	if queuedInc.From != "777888" || queuedInc.Via != "qr" {
		t.Fatalf("expected queued pair-incoming from 777888, got %+v", queuedInc)
	}
	queuedOffer := readMsgType(t, cA3, "relay-data")
	if queuedOffer.From != "444555" || string(queuedOffer.Payload) != string(offerPayload) {
		t.Fatalf("expected queued relay-data from 444555, got %+v", queuedOffer)
	}

	// 6. Explicit leave immediately notifies peers without waiting for grace timeout
	if err := cA3.WriteJSON(wsMessage{Type: "leave"}); err != nil {
		t.Fatalf("write leave: %v", err)
	}
	leftB := readMsgType(t, cB, "peer-left")
	if leftB.From != "222333" {
		t.Fatalf("expected immediate peer-left from 222333, got %+v", leftB)
	}

	// 7. Auto-heal 1-on-1 relay-data even if pair state had expired between cB (444555) and cScanner (777888)
	directPayload := json.RawMessage(`{"kind":"text","text":"Direct 1-on-1 auto-heal","isPrivate":true}`)
	if err := cB.WriteJSON(wsMessage{Type: "relay-data", To: "777888", Payload: directPayload}); err != nil {
		t.Fatalf("direct relay-data: %v", err)
	}
	autoInc := readMsgType(t, cScanner, "pair-incoming")
	if autoInc.From != "444555" || !autoInc.Silent {
		t.Fatalf("expected silent auto-healed pair-incoming on 777888, got %+v", autoInc)
	}
	gotDirect := readMsgType(t, cScanner, "relay-data")
	if gotDirect.From != "444555" || string(gotDirect.Payload) != string(directPayload) {
		t.Fatalf("expected 1-on-1 relay-data delivered after auto-heal, got %+v", gotDirect)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestHub_ThreeDevicesOptInAutoDiscoverAndAutoPair(t *testing.T) {
	hub := NewHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.HandleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	sameNetHdr := http.Header{"X-Forwarded-For": []string{"203.0.113.50"}}
	neighborNetHdr := http.Header{"X-Forwarded-For": []string{"203.0.113.51"}}

	// Device 1 checks auto-discovery (discover=1&autopair=1)
	d1, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=111111&nickname=Dev1&token=tok_dev1_00000001&discover=1&autopair=1", sameNetHdr)
	if err != nil {
		t.Fatalf("dial d1: %v", err)
	}
	defer d1.Close()
	w1 := readMsgType(t, d1, "welcome")
	if len(w1.LANPeers) != 0 {
		t.Fatalf("expected 0 peers initially, got %+v", w1.LANPeers)
	}

	// Device 2 on SAME network checks auto-discovery -> must auto-discover AND auto-pair with Device 1 without QR/ID!
	d2, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=222222&nickname=Dev2&token=tok_dev2_00000002&discover=1&autopair=1", sameNetHdr)
	if err != nil {
		t.Fatalf("dial d2: %v", err)
	}
	defer d2.Close()
	w2 := readMsgType(t, d2, "welcome")
	if len(w2.LANPeers) != 1 || w2.LANPeers[0].ID != "111111" {
		t.Fatalf("expected d2 to discover d1, got %+v", w2.LANPeers)
	}
	ready2 := readMsgType(t, d2, "pair-ready")
	if ready2.From != "111111" || ready2.Via != "auto-lan" {
		t.Fatalf("expected d2 auto-lan pair-ready with 111111, got %+v", ready2)
	}
	inc1 := readMsgType(t, d1, "pair-incoming")
	if inc1.From != "222222" || inc1.Via != "auto-lan" {
		t.Fatalf("expected d1 auto-lan pair-incoming from 222222, got %+v", inc1)
	}

	// Device 3 on SAME network does NOT check auto-discovery (discover=0&autopair=0) -> invisible in both directions!
	d3, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=333333&nickname=Dev3&token=tok_dev3_00000003&discover=0&autopair=0", sameNetHdr)
	if err != nil {
		t.Fatalf("dial d3: %v", err)
	}
	defer d3.Close()
	w3 := readMsgType(t, d3, "welcome")
	if len(w3.LANPeers) != 0 || len(w3.PairedPeers) != 0 {
		t.Fatalf("expected unchecked d3 to neither discover nor auto-pair, got %+v", w3)
	}
	lp1 := readMsgType(t, d1, "lan-peers")
	for _, p := range lp1.LANPeers {
		if p.ID == "333333" {
			t.Fatalf("unchecked d3 must NOT appear in d1 lan-peers: %+v", lp1.LANPeers)
		}
	}

	// Device 4 on adjacent /24 IP (203.0.113.51) even with discover=1 must NOT be treated as same network
	d4, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=444444&nickname=Neighbor&token=tok_dev4_00000004&discover=1&autopair=1", neighborNetHdr)
	if err != nil {
		t.Fatalf("dial d4: %v", err)
	}
	defer d4.Close()
	w4 := readMsgType(t, d4, "welcome")
	if len(w4.LANPeers) != 0 {
		t.Fatalf("adjacent public IP must be isolated from 203.0.113.50 LAN group, got %+v", w4.LANPeers)
	}

	// Now Device 3 checks the box live -> immediately auto-pairs with d1 and d2!
	if err := d3.WriteJSON(wsMessage{
		Type:         "set-discoverable",
		Discoverable: boolPtr(true),
		AutoPair:     boolPtr(true),
	}); err != nil {
		t.Fatalf("d3 set-discoverable true: %v", err)
	}
	r3a := readMsgType(t, d3, "pair-ready")
	r3b := readMsgType(t, d3, "pair-ready")
	if r3a.From != "111111" || r3b.From != "222222" {
		t.Fatalf("expected d3 to auto-pair with 111111 and 222222, got %+v / %+v", r3a, r3b)
	}
	inc1From3 := readMsgType(t, d1, "pair-incoming")
	if inc1From3.From != "333333" || inc1From3.Via != "auto-lan" {
		t.Fatalf("expected d1 pair-incoming from 333333, got %+v", inc1From3)
	}

	// Now Device 2 unchecks auto-discovery -> cleanly unpairs its auto-lan sessions and goes hidden
	if err := d2.WriteJSON(wsMessage{
		Type:         "set-discoverable",
		Discoverable: boolPtr(false),
		AutoPair:     boolPtr(false),
	}); err != nil {
		t.Fatalf("d2 set-discoverable false: %v", err)
	}
	unp1 := readMsgType(t, d1, "peer-unpaired")
	if unp1.From != "222222" || unp1.Via != "auto-lan" {
		t.Fatalf("expected d1 to receive peer-unpaired for 222222, got %+v", unp1)
	}
}

func TestDeriveLANGroup_SpoofProtection(t *testing.T) {
	reqSpoof, _ := http.NewRequest(http.MethodGet, "http://example.com/api/p2p/ws", nil)
	reqSpoof.RemoteAddr = "198.51.100.99:54321"
	reqSpoof.Header.Set("X-Forwarded-For", "203.0.113.50")
	reqSpoof.Header.Set("CF-Connecting-IP", "203.0.113.50")

	if got := deriveLANGroup(reqSpoof); got != "pub-198.51.100.99" {
		t.Fatalf("expected untrusted public RemoteAddr to ignore forged XFF/CF-Connecting-IP, got %s", got)
	}

	// Two devices on the same home Wi-Fi routed via DIFFERENT Cloudflare edge IPs must share the same LAN room,
	// while a stranger routed via the SAME Cloudflare edge IP must be isolated.
	reqHomeA, _ := http.NewRequest(http.MethodGet, "http://www.denlu.top/api/p2p/ws", nil)
	reqHomeA.Host = "www.denlu.top"
	reqHomeA.RemoteAddr = "172.70.142.10:41000"
	reqHomeA.Header.Set("CF-Connecting-IP", "203.0.113.50")
	reqHomeA.Header.Set("Origin", "https://www.denlu.top")
	reqHomeA.Header.Set("Cf-Visitor", `{"scheme":"https"}`)

	reqHomeB, _ := http.NewRequest(http.MethodGet, "http://www.denlu.top/api/p2p/ws", nil)
	reqHomeB.Host = "www.denlu.top"
	reqHomeB.RemoteAddr = "104.21.7.148:42000"
	reqHomeB.Header.Set("CF-Connecting-IP", "203.0.113.50")

	reqStranger, _ := http.NewRequest(http.MethodGet, "http://www.denlu.top/api/p2p/ws", nil)
	reqStranger.Host = "www.denlu.top"
	reqStranger.RemoteAddr = "172.70.142.10:43000"
	reqStranger.Header.Set("CF-Connecting-IP", "198.51.100.77")

	if gA, gB := deriveLANGroup(reqHomeA), deriveLANGroup(reqHomeB); gA != "pub-203.0.113.50" || gA != gB {
		t.Fatalf("expected home Wi-Fi peers across Cloudflare edges to share pub-203.0.113.50, got %s vs %s", gA, gB)
	}
	if gS := deriveLANGroup(reqStranger); gS != "pub-198.51.100.77" {
		t.Fatalf("expected stranger on same Cloudflare edge to be isolated in pub-198.51.100.77, got %s", gS)
	}

	hub := NewHub()
	if !hub.checkOrigin(reqHomeA) {
		t.Fatalf("expected checkOrigin to accept https://www.denlu.top from Cloudflare edge with Cf-Visitor")
	}
}

func TestHub_WebSocketOriginCheckAndPerIPConnCap(t *testing.T) {
	hub := NewHub()
	hub.SetMaxConnsPerIP(2)
	hub.SetPublicBaseURL("https://drop.example.com")
	srv := httptest.NewServer(http.HandlerFunc(hub.HandleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	// 1. Cross-site CSWSH attempt from evil.attacker.com MUST be rejected with 403 Forbidden.
	badOriginHdr := http.Header{"Origin": []string{"https://evil.attacker.com"}}
	_, badResp, err := websocket.DefaultDialer.Dial(wsURL+"?id=111222", badOriginHdr)
	if err == nil {
		t.Fatalf("expected cross-site Origin to be rejected")
	}
	if badResp == nil || badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 Forbidden on cross-site Origin, got %+v", badResp)
	}

	// 2. Cross-port localhost Origin MUST also be rejected with 403 Forbidden.
	crossPortHdr := http.Header{"Origin": []string{"http://127.0.0.1:3000"}}
	_, cpResp, err := websocket.DefaultDialer.Dial(wsURL+"?id=111222", crossPortHdr)
	if err == nil || cpResp == nil || cpResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected cross-port localhost Origin to be rejected with 403, err=%v resp=%+v", err, cpResp)
	}

	// 3. Same-origin srv.URL AND configured PUBLIC_BASE_URL Origin MUST both succeed.
	ipHdr1 := http.Header{
		"Origin":          []string{srv.URL},
		"X-Forwarded-For": []string{"203.0.113.88"},
	}
	c1, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=800001&token=tok_cap_client_0001", ipHdr1)
	if err != nil {
		t.Fatalf("expected matching Origin to succeed: %v", err)
	}
	defer c1.Close()
	_ = readMsgType(t, c1, "welcome")

	ipHdr2 := http.Header{
		"Origin":          []string{"https://drop.example.com"},
		"X-Forwarded-For": []string{"203.0.113.88"},
	}
	c2, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=800002&token=tok_cap_client_0002", ipHdr2)
	if err != nil {
		t.Fatalf("expected PUBLIC_BASE_URL Origin to succeed: %v", err)
	}
	defer c2.Close()
	_ = readMsgType(t, c2, "welcome")

	// 4. Third distinct connection from SAME IP (203.0.113.88) exceeds cap=2 -> HTTP 429 Too Many Requests!
	_, capResp, err := websocket.DefaultDialer.Dial(wsURL+"?id=800003&token=tok_cap_client_0003", ipHdr1)
	if err == nil || capResp == nil || capResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 3rd connection from same IP to hit 429 cap, err=%v resp=%+v", err, capResp)
	}

	// 5. Zombie-socket takeover of c1 (same id + same token) from SAME IP must STILL succeed at cap!
	c1Resume, _, err := websocket.DefaultDialer.Dial(wsURL+"?id=800001&token=tok_cap_client_0001", ipHdr1)
	if err != nil {
		t.Fatalf("expected same-token takeover to bypass per-IP new-conn cap: %v", err)
	}
	defer c1Resume.Close()
	wResume := readMsgType(t, c1Resume, "welcome")
	if wResume.ID != "800001" {
		t.Fatalf("expected resumed ID 800001, got %s", wResume.ID)
	}
}
