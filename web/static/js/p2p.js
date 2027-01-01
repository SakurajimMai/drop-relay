// LAN P2P Fast Transfer (/p2p & /qq): WebRTC DataChannel + Go WebSocket Signaling, Refresh-Persistent Pairing, QR Auto-Pair & 1-on-1 Direct Transfer
(function () {
  const NICK_KEY = 'vitoolbox_p2p_nickname_v1';
  const TAB_ID_KEY = 'droprelay_p2p_tab_id_v2';
  const TAB_TS_KEY = 'droprelay_p2p_tab_ts_v2';
  const TAB_TOKEN_KEY = 'droprelay_p2p_tab_token_v2';
  const SAVED_PEERS_KEY = 'droprelay_p2p_saved_peers_v2';
  const SAVED_CHAT_KEY = 'droprelay_p2p_saved_chat_v2';
  const CLOSED_SNAP_KEY = 'droprelay_p2p_closed_snap_v2';
  const CONFIRM_RECV_KEY = 'vitoolbox_p2p_confirm_recv_v1';
  const AUTO_DISCOVER_KEY = 'droprelay_p2p_auto_discover_v1';

  const SESSION_TTL_MS = 12 * 3600 * 1000; // 12 hours pairing & tab identity retention
  const MOBILE_SLEEP_RESUME_MS = 180 * 1000; // 3-minute mobile screen-off pause & chunk-resume window
  const WS_HEARTBEAT_MS = 22 * 1000; // Client keepalive ping while visible
  // 60 KB raw binary chunk:
  // - WebRTC binary frame: 61,440 B + ~26 B binary header = 61,466 B (< 65,536 B cross-browser 64 KB SCTP maxMessageSize)
  // - WebSocket relay fallback: 61,440 B (divisible by 3) -> 81,920 B base64 (~82 KB JSON, well below 256 KB WS maxMessageSize)
  const CHUNK_SIZE = 60 * 1024;
  const BLOCK_READ_CHUNKS = 64; // Read 3.84 MiB disk slabs with double-buffered prefetch (zero per-chunk IPC overhead)
  // Keep high watermark safely under Chromium dcSctp's 2,000,000-byte max_send_buffer_size while maintaining >=1.5 MiB BDP (saturates 10 Gbps LAN)
  const WEBRTC_HIGH_WATER = 1536 * 1024;
  const WEBRTC_LOW_WATER = 512 * 1024;
  const RELAY_WINDOW_CHUNKS = 48; // ~2.88 MiB sliding window used ONLY for WebSocket server-relay fallback
  const ACK_EVERY_CHUNKS = 32;    // Lightweight progress ACK every ~1.92 MiB
  const MAX_TOTAL_CHUNKS = 380000; // >22 GB upper safety guard against malformed offers

  const BIN_MAGIC_0 = 0x44; // 'D'
  const BIN_MAGIC_1 = 0x52; // 'R'
  const BIN_VERSION = 0x01;
  const BIN_VERSION_BATCH = 0x02;
  // Keep SCTP frames at 60 KiB so >=2 full frames pipeline continuously inside libwebrtc's 128 KiB SCTP a_rwnd without Partial Delivery stalls
  const MAX_SCTP_BATCH_CHUNKS = 1;

  const ICE_CONFIG = {
    iceServers: [
      { urls: 'stun:stun.cloudflare.com:3478' },
      { urls: 'stun:stun.miwifi.com:3478' },
      { urls: 'stun:stun.l.google.com:19302' }
    ]
  };

  function randomHex(byteLen = 16) {
    const arr = new Uint8Array(byteLen);
    if (window.crypto && typeof window.crypto.getRandomValues === 'function') {
      window.crypto.getRandomValues(arr);
    } else {
      for (let i = 0; i < byteLen; i++) arr[i] = Math.floor(Math.random() * 256);
    }
    let out = '';
    for (let i = 0; i < arr.length; i++) {
      out += arr[i].toString(16).padStart(2, '0');
    }
    return out;
  }

  function safeSessionGet(key) {
    try { return sessionStorage.getItem(key); } catch (_) { return null; }
  }

  function safeSessionSet(key, val) {
    try { sessionStorage.setItem(key, val); } catch (_) {}
  }

  function safeLocalGet(key) {
    try { return localStorage.getItem(key); } catch (_) { return null; }
  }

  function safeLocalSet(key, val) {
    try { localStorage.setItem(key, val); } catch (_) {}
  }

  const LEGACY_ZH_NICK_RE = /^(极速|量子|闪电|星空|隐秘|光年|赛博|极客)(飞鸟|海豚|工匠|旅人|节点|引擎|猎鹰|方舟)\d{2}$/;

  function generateNickname() {
    const adj = ['Swift', 'Nova', 'Orbit', 'Lunar', 'Sonic', 'Solar', 'Cyber', 'Apex'];
    const noun = ['Falcon', 'Dolphin', 'Craft', 'Rover', 'Node', 'Spark', 'Lynx', 'Ark'];
    const num = Math.floor(10 + Math.random() * 89);
    const pickAdj = adj[Math.floor(Math.random() * adj.length)];
    const pickNoun = noun[Math.floor(Math.random() * noun.length)];
    return `${pickAdj}${pickNoun}${num}`;
  }

  function loadOrInitIdentity() {
    let nick = safeLocalGet(NICK_KEY) || '';
    if (!nick || LEGACY_ZH_NICK_RE.test(nick)) {
      nick = generateNickname();
      safeLocalSet(NICK_KEY, nick);
    }

    const now = Date.now();
    let devId = safeSessionGet(TAB_ID_KEY) || '';
    let token = safeSessionGet(TAB_TOKEN_KEY) || '';
    const ts = Number(safeSessionGet(TAB_TS_KEY) || 0);

    // If opening a fresh tab after closing the previous tab (unloadedAt > 0), reclaim the closed tab's identity & pairings
    // while keeping simultaneous second tabs isolated (unloadedAt === 0 while Tab 1 is open).
    if ((!devId || !/^\d{6}$/.test(devId) || !token) && !extractInitialConnectTarget()) {
      try {
        const snap = JSON.parse(safeLocalGet(CLOSED_SNAP_KEY) || 'null');
        if (
          snap &&
          snap.unloadedAt > 0 &&
          now - snap.unloadedAt < SESSION_TTL_MS &&
          /^\d{6}$/.test(snap.devId) &&
          typeof snap.token === 'string' &&
          snap.token.length >= 16
        ) {
          devId = snap.devId;
          token = snap.token;
          safeSessionSet(TAB_ID_KEY, devId);
          safeSessionSet(TAB_TOKEN_KEY, token);
          safeSessionSet(TAB_TS_KEY, String(now));
          if (Array.isArray(snap.peers) && !safeSessionGet(SAVED_PEERS_KEY)) {
            safeSessionSet(SAVED_PEERS_KEY, JSON.stringify(snap.peers));
          }
          if (snap.currentChat && !safeSessionGet(SAVED_CHAT_KEY)) {
            safeSessionSet(SAVED_CHAT_KEY, snap.currentChat);
          }
          // Mark claimed so a second simultaneous tab opened while this tab is alive gets its own distinct ID
          snap.unloadedAt = 0;
          safeLocalSet(CLOSED_SNAP_KEY, JSON.stringify(snap));
        }
      } catch (_) {}
    }

    if (!devId || !/^\d{6}$/.test(devId) || (ts > 0 && now - ts > 24 * 3600 * 1000)) {
      devId = String(Math.floor(100000 + Math.random() * 900000));
      safeSessionSet(TAB_ID_KEY, devId);
      safeSessionSet(TAB_TS_KEY, String(now));
    }
    if (!token || token.length < 16) {
      token = `p2p_${randomHex(16)}`;
      safeSessionSet(TAB_TOKEN_KEY, token);
    }

    return { nick, devId, token };
  }

  function loadSavedPeersFromSession(myId) {
    try {
      const list = JSON.parse(safeSessionGet(SAVED_PEERS_KEY) || '[]');
      if (!Array.isArray(list)) return [];
      const now = Date.now();
      return list.filter((it) => (
        it &&
        typeof it.id === 'string' &&
        /^\d{6}$/.test(it.id) &&
        it.id !== myId &&
        (!it.ts || now - it.ts < SESSION_TTL_MS)
      ));
    } catch (_) {
      return [];
    }
  }

  function loadConfirmBeforeReceive() {
    const raw = safeLocalGet(CONFIRM_RECV_KEY);
    if (raw === null) return true;
    return raw !== 'false' && raw !== '0';
  }

  // Opt-in same-LAN auto-discovery & zero-QR/zero-ID P2P auto-pairing (unchecked by default for public-network privacy)
  function loadAutoDiscover() {
    const raw = safeLocalGet(AUTO_DISCOVER_KEY);
    return raw === 'true' || raw === '1';
  }

  function sanitizeTransferId(raw) {
    return String(raw || '').replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 64);
  }

  function decodeBase64ToUint8(b64) {
    const s = String(b64 || '');
    if (!s) return new Uint8Array(0);
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      out[i] = bin.charCodeAt(i);
    }
    return out;
  }

  function uint8ToBase64(u8) {
    if (!u8 || u8.byteLength === 0) return '';
    const STEP = 0x4000;
    let bin = '';
    for (let i = 0; i < u8.byteLength; i += STEP) {
      const sub = u8.subarray(i, Math.min(i + STEP, u8.byteLength));
      bin += String.fromCharCode.apply(null, sub);
    }
    return btoa(bin);
  }

  function encodeTransferIdBytes(transferId) {
    const clean = sanitizeTransferId(transferId);
    const out = new Uint8Array(clean.length);
    for (let i = 0; i < clean.length; i++) {
      out[i] = clean.charCodeAt(i) & 0x7f;
    }
    return out;
  }

  function buildTransferFrameScratch(idBytes, maxPayloadBytes) {
    const idLen = idBytes.length;
    // Reserve max header (11 + idLen) + max super-frame payload (4 * 60 KiB = 240 KiB)
    const scratch = new Uint8Array(11 + idLen + maxPayloadBytes);
    scratch[0] = BIN_MAGIC_0;
    scratch[1] = BIN_MAGIC_1;
    return scratch;
  }

  // Packs [0x44, 0x52, 0x01, idLen, uint32BE(chunkIndex), ...idBytes, ...payloadBytes] into a compact binary frame
  function packBinaryChunkFrame(idBytes, chunkIndex, payloadBytes) {
    const idLen = idBytes.length;
    const headerLen = 8 + idLen;
    const frame = new Uint8Array(headerLen + payloadBytes.byteLength);
    frame[0] = BIN_MAGIC_0;
    frame[1] = BIN_MAGIC_1;
    frame[2] = BIN_VERSION;
    frame[3] = idLen;
    frame[4] = (chunkIndex >>> 24) & 0xff;
    frame[5] = (chunkIndex >>> 16) & 0xff;
    frame[6] = (chunkIndex >>> 8) & 0xff;
    frame[7] = chunkIndex & 0xff;
    frame.set(idBytes, 8);
    frame.set(payloadBytes, headerLen);
    return frame;
  }

  let cachedUnpackIdBytes = null;
  let cachedUnpackTransferId = '';

  // Zero-copy binary chunk unpacker: supports single-chunk v1 frames and 4-chunk v2 super-frames
  function unpackBinaryChunkFrame(arrayBuf) {
    if (!(arrayBuf instanceof ArrayBuffer) || arrayBuf.byteLength < 9) return null;
    const hdr = new Uint8Array(arrayBuf, 0, Math.min(80, arrayBuf.byteLength));
    if (hdr[0] !== BIN_MAGIC_0 || hdr[1] !== BIN_MAGIC_1) return null;
    const ver = hdr[2];
    if (ver !== BIN_VERSION && ver !== BIN_VERSION_BATCH) return null;

    const idLen = hdr[3];
    const idOffset = ver === BIN_VERSION_BATCH ? 11 : 8;
    const headerLen = idOffset + idLen;
    if (idLen < 1 || idLen > 64 || arrayBuf.byteLength < headerLen) return null;
    const index = (((hdr[4] << 24) | (hdr[5] << 16) | (hdr[6] << 8) | hdr[7]) >>> 0);

    let transferId = '';
    if (cachedUnpackIdBytes && cachedUnpackIdBytes.length === idLen) {
      let same = true;
      for (let k = 0; k < idLen; k++) {
        if (hdr[idOffset + k] !== cachedUnpackIdBytes[k]) {
          same = false;
          break;
        }
      }
      if (same) transferId = cachedUnpackTransferId;
    }

    if (!transferId) {
      let rawId = '';
      for (let k = 0; k < idLen; k++) {
        rawId += String.fromCharCode(hdr[idOffset + k]);
      }
      transferId = sanitizeTransferId(rawId);
      if (!transferId) return null;
      cachedUnpackIdBytes = hdr.slice(idOffset, idOffset + idLen);
      cachedUnpackTransferId = transferId;
    }

    if (ver === BIN_VERSION_BATCH) {
      const count = hdr[8];
      const stride = ((hdr[9] << 8) | hdr[10]) >>> 0;
      if (count < 1 || count > 16 || stride < 1) return null;
      const items = new Array(count);
      let pos = headerLen;
      const bufLen = arrayBuf.byteLength;
      for (let c = 0; c < count; c++) {
        if (pos > bufLen) return null;
        const len = c === count - 1 ? (bufLen - pos) : Math.min(stride, bufLen - pos);
        items[c] = new Uint8Array(arrayBuf, pos, len);
        pos += len;
      }
      return { transferId, startIndex: index, batch: items, sanitized: true };
    }

    return {
      transferId,
      index,
      bytes: new Uint8Array(arrayBuf, headerLen),
      sanitized: true
    };
  }

  function isPrivateOrLocalCandidateAddr(addr) {
    const s = String(addr || '').trim().toLowerCase();
    if (!s) return false;
    if (s.endsWith('.local')) return true;
    if (s.startsWith('192.168.') || s.startsWith('10.') || s.startsWith('127.')) return true;
    if (s.startsWith('fe80:') || s.startsWith('fd') || s.startsWith('fc')) return true;
    const m172 = s.match(/^172\.(\d+)\./);
    if (m172) {
      const second = Number(m172[1]);
      if (second >= 16 && second <= 31) return true;
    }
    return false;
  }

  function isLoopbackHost(hostname) {
    const h = String(hostname || '').trim().toLowerCase();
    return h === 'localhost' || h === '127.0.0.1' || h === '::1' || h === '[::1]';
  }

  function extractInitialConnectTarget() {
    try {
      const code = ViApp.parsePinInput(window.location.href, 6);
      if (/^\d{6}$/.test(code)) return code;
    } catch (_) {}
    return '';
  }

  function stripConnectParamsFromUrl() {
    try {
      const u = new URL(window.location.href);
      let changed = false;
      ['connect', 'pair'].forEach((k) => {
        if (u.searchParams.has(k)) {
          u.searchParams.delete(k);
          changed = true;
        }
      });
      if (u.hash && (u.hash.includes('connect=') || u.hash.includes('pair='))) {
        u.hash = '';
        changed = true;
      }
      if (changed) {
        const cleanPath = u.pathname === '/' ? '/p2p' : u.pathname;
        const qs = u.searchParams.toString();
        window.history.replaceState({}, '', cleanPath + (qs ? `?${qs}` : '') + u.hash);
      }
    } catch (_) {}
  }

  // Sliding-window (~850ms) + EWMA throughput tracker operating strictly on raw file bytes
  function createSpeedTracker() {
    const WINDOW_MS = 850;
    const EMIT_MS = 140;
    const startTs = performance.now();
    const samples = [];
    let windowBytes = 0;
    let lastChunkTs = startTs;
    let smoothedBps = 0;
    let lastEmitTs = 0;
    let displayRate = '';

    return {
      record(rawBytes) {
        const b = Math.max(0, Number(rawBytes) || 0);
        const now = performance.now();
        const prevChunkTs = lastChunkTs;
        lastChunkTs = now;

        const cutoff = now - WINDOW_MS;
        while (samples.length > 0 && samples[0].ts < cutoff) {
          windowBytes -= samples[0].bytes;
          samples.shift();
        }
        if (windowBytes < 0) windowBytes = 0;

        const hadRecentSamples = samples.length > 0;
        samples.push({ ts: now, bytes: b });
        windowBytes += b;

        let instBps = 0;
        if (b > 0 || windowBytes > 0) {
          if (!hadRecentSamples && now - prevChunkTs > WINDOW_MS) {
            const gapMs = Math.max(60, now - prevChunkTs);
            instBps = (b * 1000) / gapMs;
          } else {
            const spanMs = Math.max(60, now - Math.max(startTs, cutoff));
            instBps = (windowBytes * 1000) / spanMs;
          }
        }
        if (!Number.isFinite(instBps) || instBps < 0) instBps = 0;

        smoothedBps = smoothedBps > 0 ? (smoothedBps * 0.35 + instBps * 0.65) : instBps;
        if (!Number.isFinite(smoothedBps) || smoothedBps < 0) smoothedBps = 0;

        if (!displayRate || now - lastEmitTs >= EMIT_MS) {
          lastEmitTs = now;
          displayRate = `${ViApp.formatBytes(smoothedBps)}/s`;
        }
        return smoothedBps;
      },
      getBps() {
        return Number.isFinite(smoothedBps) && smoothedBps > 0 ? smoothedBps : 0;
      },
      getDisplay() {
        return displayRate || `${ViApp.formatBytes(smoothedBps)}/s`;
      }
    };
  }

  function formatAvgSpeedLabel(totalBytes, rawElapsedSec) {
    const bytes = Math.max(0, Number(totalBytes) || 0);
    const rawSec = Math.max(0, Number(rawElapsedSec) || 0);
    if (bytes === 0) {
      return '极速秒传 (0 B/s)';
    }
    const clampedSec = Math.max(0.05, rawSec);
    const avgBps = bytes / clampedSec;
    if (!Number.isFinite(avgBps) || avgBps <= 0) {
      return '极速秒传';
    }
    if (bytes < 32 * 1024 && rawSec < 0.1) {
      return `极速秒传 · 平均 ${ViApp.formatBytes(avgBps)}/s`;
    }
    return `平均 ${ViApp.formatBytes(avgBps)}/s`;
  }

  function mount(container) {
    // Capture any ?connect=654321 QR target immediately before WebSocket handshake
    const initialConnectId = extractInitialConnectTarget();
    const ident = loadOrInitIdentity();
    let myId = ident.devId;
    let myNick = ident.nick;
    const myToken = ident.token;
    let confirmBeforeReceive = loadConfirmBeforeReceive();
    let autoDiscover = loadAutoDiscover();

    if (initialConnectId) {
      stripConnectParamsFromUrl();
    }
    let pendingAutoPair = initialConnectId
      ? { id: initialConnectId, attempts: 0, maxAttempts: 7, retryTimer: null, via: 'qr' }
      : null;

    let ws = null;
    let wsReadyWaiters = [];
    let resumeWaiters = [];
    const pendingWsMessages = [];
    let reconnectTimer = null;
    let wsHeartbeatTimer = null;
    let wsPongProbeTimer = null;
    let lastWsActivityAt = 0;
    let wakeLockSentinel = null;
    let unmounted = false;
    let serverLanIps = [];
    let selectedLanIp = '';

    // Pending 1-on-1 text / files queued for auto-send the moment pairing with a target peer finishes
    // Map<peerId, Array<{ kind: 'text', text: string } | { kind: 'files', files: File[] }>>
    const queuedDirectPayloads = new Map();
    // Optional target peer override when user clicks inline "发文件" on a specific peer row
    let filePickerTargetPeerId = '';

    // QR Pairing & Camera Scanner Modal state
    let qrModalTab = 'show'; // 'show' | 'scan'
    let scanStream = null;
    let scanTimer = null;
    let scanBusy = false;

    // Map<peerId, PeerSession>
    const peers = new Map();
    let lanPeers = []; // [{ id, nickname }]
    let currentChat = 'all'; // 'all' or 6-digit peerId
    let unreadAll = 0;
    let mobilePane = 'chat'; // 'chat' | 'peers' (<= 820px)
    const isMobilePeersPaneActive = () => window.innerWidth <= 820 && mobilePane === 'peers';

    function recalcUnreadAll() {
      let total = 0;
      peers.forEach((p) => {
        total += Number(p.unread || 0);
      });
      unreadAll = total;
      return unreadAll;
    }

    function clearVisibleChannelUnread() {
      let changed = false;
      if (currentChat === 'all') {
        peers.forEach((p) => {
          if (p.unread > 0) {
            p.unread = 0;
            changed = true;
          }
        });
      } else {
        const p = peers.get(currentChat);
        if (p && p.unread > 0) {
          p.unread = 0;
          changed = true;
        }
      }
      const prevAll = unreadAll;
      recalcUnreadAll();
      return changed || prevAll !== unreadAll;
    }

    // Deduplication ring for dual-path control packets
    const seenCtrlIds = new Set();
    const seenCtrlOrder = [];

    // Map<transferId, IncomingTransfer>
    const incomingTransfers = new Map();
    // Map<transferId, OutgoingTransfer>
    const outgoingTransfers = new Map();
    // Recently finalized incoming transfer IDs so a waking mobile sender can confirm completion without re-sending
    const completedIncomingIds = new Set();
    const completedIncomingOrder = [];
    const blobUrls = [];

    container.innerHTML = `
      <div class="p2p-wrapper" id="p2pWrapper" data-mobile-pane="chat">
        <header class="p2p-header">
          <div class="p2p-title">
            <span class="p2p-title-badge" aria-hidden="true">${viIcon('bolt', 16)}</span>
            <span class="p2p-title-text">设备互传</span>
          </div>
          <div class="p2p-header-actions">
            <button type="button" class="chip-btn" id="p2pQrBtn" title="扫码配对" aria-label="扫码配对">${viIcon('qr', 14)}<span>扫码配对</span></button>
            <button type="button" class="chip-btn" id="p2pLinkBtn" title="复制链接" aria-label="复制链接">${viIcon('link', 14)}<span>复制链接</span></button>
          </div>
        </header>

        <!-- 移动端快捷状态与面板切换栏（桌面端隐藏） -->
        <div class="p2p-mobile-bar" id="p2pMobileBar">
          <button
            type="button"
            class="p2p-mb-id-pill"
            id="p2pMobileCopyIdBtn"
            title="复制本机 6 位 ID"
          >
            <span class="status-dot" id="p2pMobileStatusDot" aria-hidden="true"></span>
            <span class="sr-only" id="p2pMobileConnStatus">信令未连接</span>
            <span class="p2p-mb-id-label" data-no-i18n="1">ID:</span>
            <strong class="p2p-mb-id-val" id="p2pMobileMyId" data-no-i18n="1">${ViApp.escapeHtml(myId)}</strong>
            ${viIcon('copy', 12)}
          </button>

          <button
            type="button"
            class="p2p-mb-discover-pill ${autoDiscover ? 'active' : ''}"
            id="p2pMobileAutoDiscoverBtn"
            aria-label="同网自动发现"
            role="checkbox"
            aria-checked="${autoDiscover}"
            title="勾选后同网同样勾选该项的设备将自动互相发现并建立 P2P 直连，免扫码免输 ID；未勾选设备互相不可见"
          >
            <span class="p2p-checkbox-box p2p-mb-check" aria-hidden="true">${viIcon('check', 11)}</span>
            ${viIcon('wifi', 13)}
            <span class="p2p-mb-discover-txt">同网发现</span>
          </button>

          <button
            type="button"
            class="p2p-mb-pane-btn"
            id="p2pMobilePaneToggleBtn"
            aria-expanded="false"
            aria-controls="p2pLeftPane"
          >
            ${viIcon('users', 14)}
            <span id="p2pMobilePaneLabel">设备</span>
            <span class="p2p-mb-count" id="p2pMobilePeerCount" data-no-i18n="1">0</span>
            <span class="sr-only">台已连设备</span>
            <span class="p2p-mb-unread-dot" id="p2pMobileUnreadDot" style="display:none;" aria-hidden="true"></span>
            <span class="sr-only" id="p2pMobileUnreadSr"></span>
          </button>
        </div>

        <div class="p2p-body">
          <aside class="p2p-left" id="p2pLeftPane">
            <div class="p2p-card-sec">
              <div class="p2p-status-pill" role="status" aria-live="polite">
                <span class="status-dot" id="p2pStatusDot" aria-hidden="true"></span>
                <span id="p2pStatusText">正在连接信令节点...</span>
              </div>

              <div class="my-device-card">
                <div class="avatar-circle" id="p2pMyAvatar">${ViApp.escapeHtml(myNick.slice(0, 1))}</div>
                <div class="my-device-info">
                  <div class="my-device-name">
                    <span id="p2pMyNick" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${ViApp.escapeHtml(myNick)}</span>
                    <button type="button" id="p2pEditNickBtn" class="p2p-edit-nick-btn" aria-label="修改设备昵称" title="修改设备昵称">
                      ${viIcon('edit', 14)}
                    </button>
                  </div>
                  <div style="font-family:var(--font-mono);font-size:0.86rem;color:var(--primary);margin-top:2px;">
                    本机 ID: <strong id="p2pMyId">${ViApp.escapeHtml(myId)}</strong>
                  </div>
                </div>
                <button type="button" class="icon-action-sm" id="p2pCopyIdBtn" aria-label="复制本机 6 位 ID" title="复制本机 6 位 ID">
                  ${viIcon('copy', 15)}
                </button>
              </div>

              <form class="pair-input-row" id="p2pPairForm">
                <input
                  type="text"
                  id="p2pPeerInput"
                  class="pair-input"
                  inputmode="numeric"
                  maxlength="512"
                  placeholder="输入对方 6 位 ID"
                  aria-label="输入对方 6 位 ID"
                  autocomplete="off"
                >
                <button type="submit" class="pair-btn">连接</button>
              </form>

              <div
                class="toggle-pill p2p-confirm-pill ${autoDiscover ? 'active' : ''}"
                id="p2pAutoDiscoverToggle"
                role="checkbox"
                aria-checked="${autoDiscover}"
                tabindex="0"
                title="勾选后同网同样勾选该项的设备将自动互相发现并建立 P2P 直连，免扫码免输 ID；未勾选设备互相不可见"
              >
                <div class="p2p-confirm-pill-info">
                  <span class="p2p-confirm-pill-title">
                    ${viIcon('wifi', 14)}
                    <span>同网自动发现</span>
                  </span>
                </div>
                <span class="toggle-switch"></span>
              </div>

              <div
                class="toggle-pill p2p-confirm-pill ${confirmBeforeReceive ? 'active' : ''}"
                id="p2pConfirmRecvToggle"
                role="switch"
                aria-checked="${confirmBeforeReceive}"
                tabindex="0"
                title="开启后收到文件需点击确认才开始传输；关闭后自动直接接收"
              >
                <div class="p2p-confirm-pill-info">
                  <span class="p2p-confirm-pill-title">
                    ${viIcon('shield', 14)}
                    <span>接收文件前需确认</span>
                  </span>
                </div>
                <span class="toggle-switch"></span>
              </div>
            </div>

            <div class="p2p-list-title">
              <span>已连接会话 (<span id="p2pPairedCount">0</span>)</span>
              <span id="p2pLanHint" style="color:var(--primary);"></span>
            </div>
            <div class="p2p-peers-scroll" id="p2pPeersList"></div>
          </aside>

          <section class="p2p-chat">
            <div class="p2p-chat-top">
              <div class="p2p-chat-title-wrap" id="p2pChatTitleWrap">
                ${viIcon('users', 16)}
                <span id="p2pChatTitle" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">当前频道：群发 (所有已连设备)</span>
              </div>
              <div class="p2p-chat-top-actions">
                <button type="button" class="chip-btn compact p2p-chat-peers-trigger" id="p2pChatPeersTrigger" aria-label="切换设备">
                  ${viIcon('users', 13)}<span>切换设备</span>
                </button>
                <button type="button" class="chip-btn compact" id="p2pBackToAllBtn" style="display:none;">
                  <span>切换群发</span>
                </button>
                <span id="p2pTransportBadge" class="vi-badge" style="display:none;"></span>
              </div>
            </div>

            <div class="p2p-autopair-banner" id="p2pAutoPairBanner" style="display:none;" role="status" aria-live="polite">
              <div class="p2p-autopair-info">
                <span class="p2p-pulse-dot"></span>
                <span id="p2pAutoPairText">正在与扫码设备自动配对连接...</span>
              </div>
              <button type="button" class="p2p-mini-cancel" id="p2pAutoPairCancelBtn">${viIcon('x', 11)}<span>取消</span></button>
            </div>

            <div class="p2p-pending-confirm-bar" id="p2pPendingConfirmBar" style="display:none;" role="status" aria-live="polite">
              <div class="p2p-pending-confirm-text">
                ${viIcon('shield', 15)}
                <span id="p2pPendingConfirmSummary">有待确认接收的文件</span>
              </div>
              <div class="p2p-pending-confirm-btns">
                <button type="button" class="p2p-act-btn accept compact" id="p2pAcceptAllBtn">
                  ${viIcon('check', 13)}<span>全部接收</span>
                </button>
                <button type="button" class="p2p-act-btn reject compact" id="p2pRejectAllBtn">
                  ${viIcon('x', 13)}<span>全部拒绝</span>
                </button>
                <button type="button" class="chip-btn compact" id="p2pFocusPendingBtn" style="display:none;">
                  <span>查看会话</span>
                </button>
              </div>
            </div>

            <div class="p2p-messages" id="p2pMessages">
              <div class="p2p-empty" id="p2pEmptyGuide">
                <div class="p2p-empty-radar" aria-hidden="true">${viIcon('wifi', 26)}</div>
                <p id="p2pEmptyText">扫码或输入对方 ID 配对</p>
                ${ViApp.docsLink('p2p', true)}
              </div>
            </div>

            <div class="p2p-compose" id="p2pComposeBar">
              <input type="file" id="p2pFileInput" multiple style="display:none;">
              <button type="button" class="circle-btn" id="p2pAttachBtn" aria-label="发送文件或图片" title="发送文件或图片">
                ${viIcon('plus', 19)}
              </button>
              <textarea
                id="p2pTextInput"
                class="p2p-input"
                rows="1"
                placeholder="输入消息"
                aria-label="输入消息"
              ></textarea>
              <button type="button" class="circle-btn send" id="p2pSendBtn" aria-label="发送消息" title="发送消息">
                ${viIcon('send', 17)}
              </button>
            </div>
          </section>
        </div>
      </div>

      <!-- P2P 专属扫码自动配对与扫一扫弹窗 -->
      <div class="modal-backdrop" id="p2pPairModal" role="dialog" aria-modal="true" aria-labelledby="p2pPairModalTitle">
        <div class="modal-dialog p2p-pair-dialog">
          <button type="button" class="modal-close" id="p2pPairModalClose" aria-label="关闭弹窗">✕</button>
          <h3 id="p2pPairModalTitle" class="p2p-pair-modal-title">扫码配对</h3>

          <div class="p2p-pair-tabs" role="tablist">
            <button type="button" class="p2p-pair-tab active" id="p2pTabShowBtn" role="tab" aria-selected="true">
              ${viIcon('qr', 14)}<span>我的配对码</span>
            </button>
            <button type="button" class="p2p-pair-tab" id="p2pTabScanBtn" role="tab" aria-selected="false">
              ${viIcon('scan', 14)}<span>扫一扫</span>
            </button>
          </div>

          <!-- 面板 1：展示本机二维码供手机/对端扫描 -->
          <div id="p2pPairShowPane" class="p2p-pair-pane">
            <div id="p2pLanHostSwitchWrap" class="p2p-lan-host-wrap" style="display:none;">
              <label for="p2pLanHostSelect" class="p2p-lan-host-label">扫码访问地址：</label>
              <select id="p2pLanHostSelect" class="vi-select compact"></select>
            </div>
            <div class="qr-modal-frame p2p-qr-frame">
              <img id="p2pPairQrImg" alt="P2P 自动配对二维码">
            </div>
            <div class="p2p-pair-id-row">
              <span class="p2p-pair-id-label">配对 ID:</span>
              <strong class="p2p-pair-id-code" id="p2pPairIdBadge" data-no-i18n="1">${ViApp.escapeHtml(myId)}</strong>
              <button type="button" class="icon-action-sm" id="p2pModalCopyIdBtn" aria-label="复制本机 6 位 ID" title="复制本机 6 位 ID">
                ${viIcon('copy', 14)}
              </button>
            </div>
            <div class="p2p-pair-wait-hint">
              <span class="p2p-pulse-dot"></span>
              <span id="p2pPairQrStatus">等待对方扫码</span>
            </div>
            <button type="button" class="btn-outline" id="p2pModalCopyLinkBtn" style="width:100%;justify-content:center;">
              ${viIcon('link', 15)}<span>复制链接</span>
            </button>
          </div>

          <!-- 面板 2：调用摄像头或识别二维码图片连接对端 -->
          <div id="p2pPairScanPane" class="p2p-pair-pane" style="display:none;">
            <div class="p2p-scan-stage" id="p2pScanStage">
              <video id="p2pQrVideo" class="p2p-scan-video" autoplay playsinline muted style="display:none;"></video>
              <div class="p2p-scan-placeholder" id="p2pScanPlaceholder">
                ${viIcon('camera', 32)}
                <span id="p2pScanHintText">扫描对方的配对码</span>
              </div>
            </div>
            <div class="p2p-scan-actions">
              <button type="button" class="btn-outline" id="p2pStartCamBtn">
                ${viIcon('camera', 15)}<span id="p2pStartCamBtnLabel">启动摄像头扫码</span>
              </button>
              <input type="file" id="p2pQrImgInput" accept="image/*" capture="environment" style="display:none;">
              <button type="button" class="btn-outline" id="p2pPickQrImgBtn">
                ${viIcon('image', 15)}<span>拍照 / 选图识别</span>
              </button>
            </div>
            <form class="pair-input-row" id="p2pModalQuickPairForm" style="margin-top:10px;width:100%;">
              <input
                type="text"
                id="p2pModalPeerInput"
                class="pair-input modal-pair-input"
                maxlength="512"
                placeholder="粘贴配对链接或输入对方 6 位 ID"
                aria-label="粘贴配对链接或输入对方 6 位 ID"
                autocomplete="off"
              >
              <button type="submit" class="pair-btn">立即配对</button>
            </form>
          </div>
        </div>
      </div>
    `;

    function persistSessionState(markUnloaded = false) {
      const now = Date.now();
      const peerArr = [];
      peers.forEach((p) => {
        if (p && /^\d{6}$/.test(p.id) && p.id !== myId) {
          peerArr.push({ id: p.id, nickname: p.nickname, ts: now });
        }
      });
      safeSessionSet(SAVED_PEERS_KEY, JSON.stringify(peerArr));
      safeSessionSet(SAVED_CHAT_KEY, currentChat);

      if (markUnloaded) {
        safeLocalSet(CLOSED_SNAP_KEY, JSON.stringify({
          devId: myId,
          token: myToken,
          peers: peerArr,
          currentChat,
          unloadedAt: now
        }));
      }
    }

    function buildReachableOrigin() {
      if (isLoopbackHost(window.location.hostname) && selectedLanIp) {
        const portPart = window.location.port ? `:${window.location.port}` : '';
        return `${window.location.protocol}//${selectedLanIp}${portPart}`;
      }
      return window.location.origin;
    }

    function magicLink() {
      return `${buildReachableOrigin()}/p2p?connect=${encodeURIComponent(myId)}`;
    }

    function isPairModalOpen() {
      const m = document.getElementById('p2pPairModal');
      return Boolean(m && m.classList.contains('open'));
    }

    function stopQrScanner() {
      if (scanTimer) {
        clearInterval(scanTimer);
        scanTimer = null;
      }
      scanBusy = false;
      if (scanStream) {
        try {
          scanStream.getTracks().forEach((tr) => tr.stop());
        } catch (_) {}
        scanStream = null;
      }
      const video = document.getElementById('p2pQrVideo');
      const placeholder = document.getElementById('p2pScanPlaceholder');
      const btnLabel = document.getElementById('p2pStartCamBtnLabel');
      if (video) {
        try { video.srcObject = null; } catch (_) {}
        video.style.display = 'none';
      }
      if (placeholder) placeholder.style.display = 'flex';
      if (btnLabel) btnLabel.textContent = '启动摄像头扫码';
    }

    function refreshPairModalShowPane() {
      const img = document.getElementById('p2pPairQrImg');
      const badge = document.getElementById('p2pPairIdBadge');
      const hostWrap = document.getElementById('p2pLanHostSwitchWrap');
      const hostSelect = document.getElementById('p2pLanHostSelect');

      if (badge) {
        badge.textContent = myId;
      }

      if (hostWrap && hostSelect) {
        if (isLoopbackHost(window.location.hostname) && serverLanIps.length > 0) {
          if (!selectedLanIp || !serverLanIps.includes(selectedLanIp)) {
            selectedLanIp = serverLanIps[0];
          }
          const portPart = window.location.port ? `:${window.location.port}` : '';
          hostSelect.innerHTML = serverLanIps.map((ip) => (
            `<option value="${ViApp.escapeHtml(ip)}" ${ip === selectedLanIp ? 'selected' : ''}>${ViApp.escapeHtml(ip + portPart)}</option>`
          )).join('');
          hostWrap.style.display = 'flex';
        } else {
          hostWrap.style.display = 'none';
        }
      }

      if (img) {
        const ready = ViApp.renderQR(img, magicLink());
        document.getElementById('p2pPairQrStatus').textContent = ready ? '等待对方扫码' : '二维码不可用，请复制链接';
      }
    }

    function switchPairModalTab(nextTab) {
      qrModalTab = nextTab === 'scan' ? 'scan' : 'show';
      const showBtn = document.getElementById('p2pTabShowBtn');
      const scanBtn = document.getElementById('p2pTabScanBtn');
      const showPane = document.getElementById('p2pPairShowPane');
      const scanPane = document.getElementById('p2pPairScanPane');

      if (showBtn) {
        showBtn.classList.toggle('active', qrModalTab === 'show');
        showBtn.setAttribute('aria-selected', String(qrModalTab === 'show'));
      }
      if (scanBtn) {
        scanBtn.classList.toggle('active', qrModalTab === 'scan');
        scanBtn.setAttribute('aria-selected', String(qrModalTab === 'scan'));
      }
      if (showPane) showPane.style.display = qrModalTab === 'show' ? 'flex' : 'none';
      if (scanPane) scanPane.style.display = qrModalTab === 'scan' ? 'flex' : 'none';

      if (qrModalTab === 'show') {
        stopQrScanner();
        refreshPairModalShowPane();
      } else {
        const hint = document.getElementById('p2pScanHintText');
        if (hint && typeof window.BarcodeDetector === 'undefined') {
          hint.textContent = '当前浏览器暂不支持页内摄像头解码，请直接用手机系统相机扫码，或在下方输入对方 6 位 ID';
        }
      }
    }

    function openPairModal(defaultTab = 'show') {
      const modal = document.getElementById('p2pPairModal');
      if (!modal) return;
      refreshPairModalShowPane();
      switchPairModalTab(defaultTab);
      ViApp.activateModal(modal, {
        onClose: () => closePairModal(),
        initialFocus: document.getElementById('p2pPairModalClose')
      });
    }

    function closePairModal({ restoreFocus = true } = {}) {
      stopQrScanner();
      const modal = document.getElementById('p2pPairModal');
      if (modal) ViApp.deactivateModal(modal, { restoreFocus });
    }

    function handleDecodedQrText(rawText) {
      const code = ViApp.parsePinInput(rawText, 6);
      if (code.length !== 6) {
        ViApp.toast('未在二维码中识别到有效的 6 位配对 ID', 'error');
        return false;
      }
      if (code === myId) {
        ViApp.toast('不能扫描本机自己的配对二维码', 'error');
        return false;
      }
      closePairModal();
      startAutoPairFlow(code, 'qr');
      return true;
    }

    async function toggleCameraScanner() {
      if (scanStream) {
        stopQrScanner();
        return;
      }
      if (typeof window.BarcodeDetector === 'undefined') {
        ViApp.toast('当前浏览器不支持页内扫码，请使用手机系统相机扫码或直接输入 6 位 ID', 'info', 3800);
        return;
      }
      if (!navigator.mediaDevices || typeof navigator.mediaDevices.getUserMedia !== 'function') {
        ViApp.toast('当前环境无法访问摄像头（需 HTTPS 或本地安全上下文），请使用系统相机扫码', 'error', 4200);
        return;
      }

      let detector;
      try {
        detector = new window.BarcodeDetector({ formats: ['qr_code'] });
      } catch (_) {
        try {
          detector = new window.BarcodeDetector();
        } catch (__) {
          ViApp.toast('当前浏览器不支持二维码硬件识别，请使用手机系统相机直接扫码', 'info', 3800);
          return;
        }
      }

      try {
        scanStream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: 'environment' } },
          audio: false
        });
        const video = document.getElementById('p2pQrVideo');
        const placeholder = document.getElementById('p2pScanPlaceholder');
        const btnLabel = document.getElementById('p2pStartCamBtnLabel');
        if (!video) {
          stopQrScanner();
          return;
        }
        video.srcObject = scanStream;
        video.style.display = 'block';
        if (placeholder) placeholder.style.display = 'none';
        if (btnLabel) btnLabel.textContent = '停止摄像头';
        await video.play().catch(() => {});

        scanTimer = setInterval(async () => {
          if (scanBusy || !scanStream || !video || video.readyState < 2) return;
          scanBusy = true;
          try {
            const codes = await detector.detect(video);
            if (Array.isArray(codes) && codes.length > 0) {
              for (const item of codes) {
                if (item && item.rawValue && handleDecodedQrText(item.rawValue)) {
                  return;
                }
              }
            }
          } catch (_) {
          } finally {
            scanBusy = false;
          }
        }, 220);
      } catch (_) {
        stopQrScanner();
        ViApp.toast('无法启动摄像头，请检查摄像头权限或直接使用系统相机扫码', 'error', 3800);
      }
    }

    async function decodeQrImageFile(file) {
      if (!file) return;
      if (typeof window.BarcodeDetector === 'undefined') {
        ViApp.toast('当前浏览器暂不支持图片二维码识别，请使用手机相机扫码或输入 6 位 ID', 'info', 3800);
        return;
      }
      try {
        const detector = new window.BarcodeDetector({ formats: ['qr_code'] });
        const bmp = await createImageBitmap(file);
        const codes = await detector.detect(bmp);
        if (typeof bmp.close === 'function') bmp.close();
        if (Array.isArray(codes) && codes.length > 0 && codes[0].rawValue) {
          handleDecodedQrText(codes[0].rawValue);
          return;
        }
        ViApp.toast('图片中未识别到有效配对二维码，请重试或输入 6 位 ID', 'error');
      } catch (_) {
        ViApp.toast('二维码图片解析失败，请直接输入对方 6 位 ID', 'error');
      }
    }

    function updateAutoPairBanner() {
      const bar = document.getElementById('p2pAutoPairBanner');
      const txt = document.getElementById('p2pAutoPairText');
      if (!bar || !txt) return;
      if (!pendingAutoPair) {
        bar.style.display = 'none';
        return;
      }
      bar.style.display = 'flex';
      if (pendingAutoPair.attempts <= 1) {
        txt.textContent = `正在与设备 (${pendingAutoPair.id}) 自动配对连接...`;
      } else {
        txt.textContent = `等待设备 (${pendingAutoPair.id}) 响应，正在自动重试配对 (${pendingAutoPair.attempts}/${pendingAutoPair.maxAttempts})...`;
      }
    }

    function clearPendingAutoPair() {
      if (pendingAutoPair && pendingAutoPair.retryTimer) {
        clearTimeout(pendingAutoPair.retryTimer);
      }
      pendingAutoPair = null;
      updateAutoPairBanner();
    }

    function startAutoPairFlow(targetId, via = 'qr') {
      const clean = ViApp.parsePinInput(targetId, 6);
      if (clean.length !== 6) return;
      if (clean === myId) {
        clearPendingAutoPair();
        ViApp.toast('不能连接本机自己的设备 ID', 'error');
        return;
      }
      if (peers.has(clean)) {
        clearPendingAutoPair();
        selectChat(clean);
        flushQueuedDirectPayloads(clean);
        ViApp.toast('已自动切换至该设备会话', 'success');
        return;
      }
      clearPendingAutoPair();
      pendingAutoPair = {
        id: clean,
        via,
        attempts: 0,
        maxAttempts: 7,
        retryTimer: null
      };
      updateAutoPairBanner();
      attemptPendingAutoPair();
    }

    function attemptPendingAutoPair() {
      if (unmounted || !pendingAutoPair) return;
      if (pendingAutoPair.id === myId) {
        clearPendingAutoPair();
        ViApp.toast('不能连接本机自己的设备 ID', 'error');
        return;
      }
      if (peers.has(pendingAutoPair.id)) {
        const pid = pendingAutoPair.id;
        clearPendingAutoPair();
        selectChat(pid);
        flushQueuedDirectPayloads(pid);
        return;
      }
      if (!ws || ws.readyState !== WebSocket.OPEN) {
        updateAutoPairBanner();
        return;
      }
      pendingAutoPair.attempts++;
      updateAutoPairBanner();
      wsSend({
        type: 'pair-request',
        to: pendingAutoPair.id,
        via: pendingAutoPair.via || 'qr'
      });
    }

    function queueDirectSendAndPair(targetId, item, via = 'lan') {
      const clean = ViApp.parsePinInput(targetId, 6);
      if (clean.length !== 6 || clean === myId) return false;
      if (peers.has(clean)) {
        selectChat(clean);
        if (item.kind === 'text') {
          dispatchTextToTargets([peers.get(clean)], item.text, true, clean);
        } else if (item.kind === 'files') {
          dispatchFilesToTargets([peers.get(clean)], item.files, true, clean);
        }
        return true;
      }
      if (!queuedDirectPayloads.has(clean)) {
        queuedDirectPayloads.set(clean, []);
      }
      queuedDirectPayloads.get(clean).push(item);
      startAutoPairFlow(clean, via);
      return true;
    }

    function flushQueuedDirectPayloads(peerId) {
      const queue = queuedDirectPayloads.get(peerId);
      if (!queue || !queue.length) return;
      const peerSession = peers.get(peerId);
      if (!peerSession) return;
      queuedDirectPayloads.delete(peerId);
      selectChat(peerId);
      for (const item of queue) {
        if (item.kind === 'text' && item.text) {
          dispatchTextToTargets([peerSession], item.text, true, peerId);
        } else if (item.kind === 'files' && item.files && item.files.length) {
          dispatchFilesToTargets([peerSession], item.files, true, peerId);
        }
      }
    }

    function setWsStatus(text, connected) {
      const dot = document.getElementById('p2pStatusDot');
      const mobileDot = document.getElementById('p2pMobileStatusDot');
      const mobileStatusSr = document.getElementById('p2pMobileConnStatus');
      const txt = document.getElementById('p2pStatusText');
      if (dot) dot.classList.toggle('connected', Boolean(connected));
      if (mobileDot) mobileDot.classList.toggle('connected', Boolean(connected));
      if (mobileStatusSr) mobileStatusSr.textContent = connected ? '信令已连接' : '信令未连接';
      if (txt) txt.textContent = text;
    }

    function setMobilePane(nextPane) {
      mobilePane = nextPane === 'peers' ? 'peers' : 'chat';
      const wrapper = document.getElementById('p2pWrapper');
      const btn = document.getElementById('p2pMobilePaneToggleBtn');
      const label = document.getElementById('p2pMobilePaneLabel');
      const isPeers = mobilePane === 'peers';
      if (wrapper) wrapper.setAttribute('data-mobile-pane', mobilePane);
      if (btn) {
        btn.classList.toggle('active', isPeers);
        btn.setAttribute('aria-expanded', String(isPeers));
      }
      if (label) {
        label.textContent = isPeers ? '聊天' : '设备';
      }
      if (!isPeers) {
        const unreadChanged = clearVisibleChannelUnread();
        if (unreadChanged) {
          renderPeerLists();
        } else {
          syncMobileBarMeta();
        }
        const msgBox = document.getElementById('p2pMessages');
        if (msgBox) msgBox.scrollTop = msgBox.scrollHeight;
      }
    }

    function syncMobileBarMeta() {
      const idEl = document.getElementById('p2pMobileMyId');
      if (idEl) idEl.textContent = myId;
      const cntEl = document.getElementById('p2pMobilePeerCount');
      if (cntEl) cntEl.textContent = String(peers.size);
      const totalUnread = recalcUnreadAll();
      const unreadDot = document.getElementById('p2pMobileUnreadDot');
      if (unreadDot) {
        unreadDot.style.display = totalUnread > 0 ? 'inline-block' : 'none';
      }
      const unreadSr = document.getElementById('p2pMobileUnreadSr');
      if (unreadSr) {
        unreadSr.textContent = totalUnread > 0 ? '有未读消息' : '';
      }
      const discoverBtn = document.getElementById('p2pMobileAutoDiscoverBtn');
      if (discoverBtn) {
        discoverBtn.classList.toggle('active', Boolean(autoDiscover));
        discoverBtn.setAttribute('aria-checked', String(Boolean(autoDiscover)));
      }
    }

    function resolveWsWaiters(ok) {
      if (!wsReadyWaiters.length) return;
      const list = wsReadyWaiters;
      wsReadyWaiters = [];
      list.forEach((fn) => fn(ok));
    }

    function wakeAllResumeWaiters() {
      if (!resumeWaiters.length) return;
      const list = resumeWaiters;
      resumeWaiters = [];
      list.forEach((fn) => {
        try { fn(); } catch (_) {}
      });
    }

    function hasActiveTransfers() {
      if (outgoingTransfers.size > 0) return true;
      for (const tr of incomingTransfers.values()) {
        if (tr && tr.state === 'accepted' && !tr.finalized) return true;
      }
      return false;
    }

    function hasActiveTransferWithPeer(peerId) {
      if (!peerId) return false;
      for (const tx of outgoingTransfers.values()) {
        if (tx.cancelled) continue;
        const ps = tx.peerStates.get(peerId);
        if (ps && (ps.status === 'streaming' || ps.status === 'awaiting-complete')) return true;
      }
      for (const tr of incomingTransfers.values()) {
        if (tr.fromId === peerId && tr.state === 'accepted' && !tr.finalized && tr.receivedChunks > 0) return true;
      }
      return false;
    }

    function rememberCompletedIncoming(transferId) {
      if (!transferId || completedIncomingIds.has(transferId)) return;
      completedIncomingIds.add(transferId);
      completedIncomingOrder.push(transferId);
      if (completedIncomingOrder.length > 200) {
        const old = completedIncomingOrder.shift();
        completedIncomingIds.delete(old);
      }
    }

    function computeContiguousChunks(tr) {
      if (!tr || !tr.chunks) return 0;
      let k = 0;
      while (k < tr.totalChunks && (tr.chunks[k] instanceof Uint8Array)) {
        k++;
      }
      return k;
    }

    // Acquire Screen Wake Lock during active P2P file transfers (supported on HTTPS & localhost mobile browsers)
    async function syncTransferWakeLock() {
      const needLock = !unmounted &&
        (typeof document === 'undefined' || document.visibilityState !== 'hidden') &&
        hasActiveTransfers();

      if (needLock) {
        if (wakeLockSentinel) return;
        try {
          if (typeof navigator !== 'undefined' && navigator.wakeLock && typeof navigator.wakeLock.request === 'function') {
            const sentinel = await navigator.wakeLock.request('screen');
            if (unmounted || !hasActiveTransfers()) {
              try { await sentinel.release(); } catch (_) {}
              return;
            }
            wakeLockSentinel = sentinel;
            if (typeof sentinel.addEventListener === 'function') {
              sentinel.addEventListener('release', () => {
                if (wakeLockSentinel === sentinel) wakeLockSentinel = null;
              });
            }
          }
        } catch (_) {}
      } else if (wakeLockSentinel) {
        const cur = wakeLockSentinel;
        wakeLockSentinel = null;
        try { await cur.release(); } catch (_) {}
      }
    }

    function waitForWsOpen(timeoutMs = 5000) {
      if (ws && ws.readyState === WebSocket.OPEN) return Promise.resolve(true);
      if (unmounted) return Promise.resolve(false);
      return new Promise((resolve) => {
        let settled = false;
        const done = (val) => {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          resolve(val);
        };
        const timer = setTimeout(() => done(Boolean(ws && ws.readyState === WebSocket.OPEN)), timeoutMs);
        wsReadyWaiters.push(done);
      });
    }

    function startWsHeartbeat() {
      if (wsHeartbeatTimer) clearInterval(wsHeartbeatTimer);
      wsHeartbeatTimer = setInterval(() => {
        if (unmounted) return;
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
        if (ws && ws.readyState === WebSocket.OPEN) {
          wsSend({ type: 'ping' }, false);
        }
      }, WS_HEARTBEAT_MS);
    }

    function connectSignaling() {
      if (unmounted) return;
      if (reconnectTimer) {
        clearTimeout(reconnectTimer);
        reconnectTimer = null;
      }
      if (wsPongProbeTimer) {
        clearTimeout(wsPongProbeTimer);
        wsPongProbeTimer = null;
      }
      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      const discFlag = autoDiscover ? '1' : '0';
      const url = `${proto}//${window.location.host}/api/p2p/ws?id=${encodeURIComponent(myId)}&nickname=${encodeURIComponent(myNick)}&token=${encodeURIComponent(myToken)}&discover=${discFlag}&autopair=${discFlag}`;
      const sock = new WebSocket(url);
      ws = sock;

      sock.onopen = () => {
        if (ws !== sock) return;
        lastWsActivityAt = Date.now();
        setWsStatus('信令网络已就绪', true);
        startWsHeartbeat();
        resolveWsWaiters(true);
        wakeAllResumeWaiters();
      };

      sock.onmessage = (ev) => {
        if (ws !== sock) return;
        lastWsActivityAt = Date.now();
        let msg = null;
        try { msg = JSON.parse(ev.data); } catch (_) { return; }
        handleSignalingMessage(msg);
      };

      sock.onclose = () => {
        if (ws !== sock || unmounted) return;
        setWsStatus('连接已断开，正在重连...', false);
        if (reconnectTimer) clearTimeout(reconnectTimer);
        reconnectTimer = setTimeout(connectSignaling, 1200);
      };

      sock.onerror = () => {
        if (ws !== sock || unmounted) return;
        setWsStatus('网络异常', false);
      };
    }

    // Immediate liveness probe & auto-recovery when a mobile phone screen turns back on or Wi-Fi wakes up
    function handleDeviceWakeOrOnline() {
      if (unmounted) return;
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;

      syncTransferWakeLock();
      wakeAllResumeWaiters();

      if (!ws || ws.readyState === WebSocket.CLOSED || ws.readyState === WebSocket.CLOSING) {
        connectSignaling();
        return;
      }

      if (ws.readyState === WebSocket.OPEN) {
        const beforePingTs = lastWsActivityAt;
        const probedSock = ws;
        const sent = wsSend({ type: 'ping' }, false);
        if (!sent) {
          try { probedSock.close(); } catch (_) {}
          connectSignaling();
          return;
        }
        if (wsPongProbeTimer) clearTimeout(wsPongProbeTimer);
        wsPongProbeTimer = setTimeout(() => {
          wsPongProbeTimer = null;
          if (unmounted || ws !== probedSock) return;
          if (lastWsActivityAt <= beforePingTs) {
            // Mobile OS left a dead half-open TCP socket during screen sleep -> reconnect immediately!
            try { probedSock.close(); } catch (_) {}
            connectSignaling();
          }
        }, 1600);

        // Nudge any relay-mode peers back onto direct WebRTC P2P and notify sender of active incoming resume offsets
        peers.forEach((p) => {
          p.rtcRetryCount = 0;
          if (p.mode !== 'webrtc') {
            ensureWebRTCConnected(p, String(myId) < String(p.id));
          }
        });
        incomingTransfers.forEach((tr) => {
          if (tr && tr.state === 'accepted' && !tr.finalized) {
            tr.nackRounds = 0;
            const senderPeer = peers.get(tr.fromId);
            if (senderPeer) {
              sendControlToPeer(senderPeer, {
                kind: 'file-resume-state',
                transferId: tr.transferId,
                contiguousChunks: computeContiguousChunks(tr),
                receivedChunks: tr.receivedChunks
              });
            }
          }
        });
      }
    }

    function wsSend(obj, queueIfOffline = false) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        try {
          ws.send(JSON.stringify(obj));
          return true;
        } catch (_) {}
      }
      if (queueIfOffline && pendingWsMessages.length < 128) {
        pendingWsMessages.push(obj);
      }
      return false;
    }

    function flushPendingWsMessages() {
      if (!ws || ws.readyState !== WebSocket.OPEN || !pendingWsMessages.length) return;
      const batch = pendingWsMessages.splice(0, pendingWsMessages.length);
      for (const m of batch) {
        try { ws.send(JSON.stringify(m)); } catch (_) {}
      }
    }

    function handleSignalingMessage(msg) {
      switch (msg.type) {
        case 'welcome': {
          myId = msg.id;
          safeSessionSet(TAB_ID_KEY, myId);
          safeSessionSet(TAB_TS_KEY, String(Date.now()));
          if (peers.has(myId)) {
            peers.delete(myId);
          }
          const idEl = document.getElementById('p2pMyId');
          if (idEl) idEl.textContent = myId;
          syncMobileBarMeta();

          if (Array.isArray(msg.lan_ips) && msg.lan_ips.length > 0) {
            serverLanIps = msg.lan_ips;
            if (!selectedLanIp || !serverLanIps.includes(selectedLanIp)) {
              selectedLanIp = serverLanIps[0];
            }
          }
          if (isPairModalOpen() && qrModalTab === 'show') {
            refreshPairModalShowPane();
          }

          lanPeers = autoDiscover ? (msg.lan_peers || []) : [];

          // 1. Hydrate server-confirmed active pairings immediately (survives page refresh F5 / mobile screen-off)
          const serverPairedSet = new Set();
          if (Array.isArray(msg.paired_peers)) {
            msg.paired_peers.forEach((pp) => {
              if (pp && /^\d{6}$/.test(pp.id) && pp.id !== myId) {
                serverPairedSet.add(pp.id);
                const ps = ensurePeerSession(pp.id, pp.nickname);
                ps.rtcRetryCount = 0;
                ensureWebRTCConnected(ps, true);
              }
            });
          }

          // 2. Re-verify any locally persisted peers (e.g. page refreshed or mobile woke after server grace expired)
          peers.forEach((p) => {
            if (!serverPairedSet.has(p.id)) {
              wsSend({ type: 'pair-request', to: p.id, via: 'resume', silent: true });
            }
          });

          // Restore active 1-on-1 chat selection if valid
          if (currentChat !== 'all' && !peers.has(currentChat)) {
            const savedChat = safeSessionGet(SAVED_CHAT_KEY) || 'all';
            if (savedChat !== 'all' && peers.has(savedChat)) {
              currentChat = savedChat;
            } else if (peers.size === 1) {
              currentChat = peers.keys().next().value;
            } else {
              currentChat = 'all';
            }
          } else if (currentChat === 'all') {
            const savedChat = safeSessionGet(SAVED_CHAT_KEY) || '';
            if (savedChat && savedChat !== 'all' && peers.has(savedChat)) {
              currentChat = savedChat;
            }
          }

          persistSessionState(false);
          renderPeerLists();
          syncMessagesVisibility();
          ViApp.refreshStats();
          flushPendingWsMessages();
          wakeAllResumeWaiters();

          // Notify senders of our exact contiguous chunk progress for any accepted incoming transfer after sleep
          incomingTransfers.forEach((tr) => {
            if (tr && tr.state === 'accepted' && !tr.finalized) {
              tr.nackRounds = 0;
              const senderPeer = peers.get(tr.fromId);
              if (senderPeer) {
                sendControlToPeer(senderPeer, {
                  kind: 'file-resume-state',
                  transferId: tr.transferId,
                  contiguousChunks: computeContiguousChunks(tr),
                  receivedChunks: tr.receivedChunks
                });
              }
            }
          });

          // Trigger QR / magic-link auto-pairing immediately once signaling is ready
          if (pendingAutoPair) {
            attemptPendingAutoPair();
          }
          break;
        }

        case 'lan-peers': {
          lanPeers = autoDiscover ? (msg.lan_peers || []) : [];
          renderPeerLists();
          if (pendingAutoPair && lanPeers.some((lp) => lp.id === pendingAutoPair.id)) {
            if (pendingAutoPair.retryTimer) {
              clearTimeout(pendingAutoPair.retryTimer);
              pendingAutoPair.retryTimer = null;
            }
            attemptPendingAutoPair();
          }
          break;
        }

        case 'peer-reconnected': {
          // Remote peer refreshed or woke up from mobile screen-off: tear down stale pre-sleep RTCPeerConnection
          // and schedule clean WebRTC re-upgrade if their fresh offer hasn't arrived within 1.1s.
          const p = ensurePeerSession(msg.from, msg.nickname);
          closePeerWebRTC(p);
          p.rtcRetryCount = 0;
          scheduleWebRTCUpgradeRetry(p, 1100);
          persistSessionState(false);
          renderPeerLists();
          updateChatHeader();
          wakeAllResumeWaiters();
          break;
        }

        case 'pair-error': {
          if (msg.silent && msg.from) {
            queuedDirectPayloads.delete(msg.from);
            const stale = peers.get(msg.from);
            handlePeerDisconnectTransfers(msg.from);
            if (stale) {
              closePeerWebRTC(stale);
              peers.delete(msg.from);
              persistSessionState(false);
              if (currentChat === msg.from) {
                selectChat(peers.size === 1 ? peers.keys().next().value : 'all');
              } else {
                renderPeerLists();
              }
            }
            return;
          }

          if (pendingAutoPair && msg.from === pendingAutoPair.id) {
            if (pendingAutoPair.attempts < pendingAutoPair.maxAttempts) {
              if (pendingAutoPair.retryTimer) clearTimeout(pendingAutoPair.retryTimer);
              pendingAutoPair.retryTimer = setTimeout(attemptPendingAutoPair, 1500);
              updateAutoPairBanner();
              return;
            }
            queuedDirectPayloads.delete(msg.from);
            clearPendingAutoPair();
          }
          ViApp.toast(msg.error || '配对失败', 'error');
          break;
        }

        case 'pair-ready': {
          const alreadyExisted = peers.has(msg.from);
          const peerSession = ensurePeerSession(msg.from, msg.nickname);
          if (msg.via === 'qr' || msg.via === 'manual' || msg.via === 'lan') {
            peerSession.pairedVia = msg.via;
          } else if (!peerSession.pairedVia) {
            peerSession.pairedVia = msg.via || 'manual';
          }
          const isAutoQr = Boolean((pendingAutoPair && pendingAutoPair.id === msg.from && pendingAutoPair.via === 'qr') || msg.via === 'qr');
          const isAutoLan = msg.via === 'auto-lan';
          if (pendingAutoPair && pendingAutoPair.id === msg.from) {
            clearPendingAutoPair();
          }
          if (isPairModalOpen() && !isAutoLan) {
            closePairModal();
          }

          persistSessionState(false);

          if (!msg.silent && !alreadyExisted) {
            if (!isAutoLan || peers.size === 1) {
              selectChat(msg.from);
            }
            if (!isAutoLan) setMobilePane('chat');
            appendSysMsg(
              msg.from,
              isAutoQr
                ? `扫码自动配对成功：已与 ${peerSession.nickname} (${msg.from}) 建立连接`
                : (isAutoLan
                  ? `同网自动发现：已与 ${peerSession.nickname} (${msg.from}) 自动建立连接`
                  : `已与 ${peerSession.nickname} (${msg.from}) 建立会话`)
            );
            ViApp.toast(
              isAutoQr
                ? `已自动配对 ${peerSession.nickname}`
                : (isAutoLan ? `同网自动发现：已连接 ${peerSession.nickname}` : `已连接 ${peerSession.nickname}`),
              'success'
            );
          } else if (!msg.silent && !isAutoLan) {
            selectChat(msg.from);
            setMobilePane('chat');
          }

          peerSession.rtcRetryCount = 0;
          ensureWebRTCConnected(peerSession, true);
          renderPeerLists();
          flushQueuedDirectPayloads(msg.from);
          wakeAllResumeWaiters();
          break;
        }

        case 'pair-incoming': {
          const alreadyExisted = peers.has(msg.from);
          const peerSession = ensurePeerSession(msg.from, msg.nickname);
          if (msg.via === 'qr' || msg.via === 'manual' || msg.via === 'lan') {
            peerSession.pairedVia = msg.via;
          } else if (!peerSession.pairedVia) {
            peerSession.pairedVia = msg.via || 'manual';
          }
          const isAutoLan = msg.via === 'auto-lan';
          const modalWasOpen = isPairModalOpen() && !isAutoLan;
          if (modalWasOpen) {
            closePairModal();
          }
          if (pendingAutoPair && pendingAutoPair.id === msg.from) {
            clearPendingAutoPair();
          }

          persistSessionState(false);

          const isQrScan = modalWasOpen || msg.via === 'qr';
          if (!msg.silent && !alreadyExisted) {
            if (isQrScan || peers.size === 1) {
              selectChat(msg.from);
            }
            appendSysMsg(
              msg.from,
              isQrScan
                ? `${peerSession.nickname} (${msg.from}) 已扫码与您自动配对`
                : (isAutoLan
                  ? `同网自动发现：已与 ${peerSession.nickname} (${msg.from}) 自动建立连接`
                  : `${peerSession.nickname} (${msg.from}) 已与您建立连接`)
            );
            ViApp.toast(
              isQrScan
                ? `${peerSession.nickname} 已扫码自动配对`
                : (isAutoLan ? `同网自动发现：已连接 ${peerSession.nickname}` : `${peerSession.nickname} 已连接`),
              'success'
            );
          }

          // Do NOT clobber an already-connecting RTCPeerConnection (fixes dual-reconnect & simultaneous resume deadlock!);
          // instead arm a backup upgrade check in case the initiator's offer was lost.
          peerSession.rtcRetryCount = 0;
          if (!isWebRTCHealthyOrConnecting(peerSession)) {
            scheduleWebRTCUpgradeRetry(peerSession, 2800);
          }
          renderPeerLists();
          flushQueuedDirectPayloads(msg.from);
          wakeAllResumeWaiters();
          break;
        }

        case 'peer-unpaired': {
          const p = peers.get(msg.from);
          if (!p) break;
          if (hasActiveTransferWithPeer(msg.from)) {
            // Preserve session until active file transfer finishes
            break;
          }
          queuedDirectPayloads.delete(msg.from);
          handlePeerDisconnectTransfers(msg.from, true);
          closePeerWebRTC(p, true);
          peers.delete(msg.from);
          persistSessionState(false);
          if (currentChat === msg.from) {
            selectChat(peers.size === 1 ? peers.keys().next().value : 'all');
          } else {
            renderPeerLists();
          }
          break;
        }

        case 'peer-profile': {
          const p = peers.get(msg.from);
          if (p && msg.nickname) {
            p.nickname = msg.nickname;
            persistSessionState(false);
            renderPeerLists();
            updateChatHeader();
            refreshPendingConfirmBar();
          }
          break;
        }

        case 'peer-left': {
          const p = peers.get(msg.from);
          if (hasActiveTransferWithPeer(msg.from)) {
            // Hold mid-flight transfers in sleep-pause mode so if the peer's phone screen was turned off,
            // unlocking and reconnecting resumes from the exact saved chunk offset!
            pauseTransfersForPeerSleep(msg.from);
            if (p) {
              closePeerWebRTC(p, true);
              peers.delete(msg.from);
              renderPeerLists();
            }
            break;
          }
          queuedDirectPayloads.delete(msg.from);
          handlePeerDisconnectTransfers(msg.from, true);
          if (p) {
            closePeerWebRTC(p, true);
            peers.delete(msg.from);
            persistSessionState(false);
            appendSysMsg(msg.from, `${p.nickname} (${msg.from}) 已断开连接`);
            if (currentChat === msg.from) {
              selectChat(peers.size === 1 ? peers.keys().next().value : 'all');
            } else {
              renderPeerLists();
            }
          }
          break;
        }

        case 'signal': {
          handleWebRTCSignal(msg.from, msg.signal);
          break;
        }

        case 'relay-data': {
          if (msg.payload) {
            handlePeerPayload(msg.from, msg.payload);
          }
          break;
        }
      }
    }

    function ensurePeerSession(peerId, nickname) {
      let p = peers.get(peerId);
      if (!p) {
        const lanMatch = lanPeers.find((lp) => lp.id === peerId);
        p = {
          id: peerId,
          nickname: nickname || (lanMatch ? lanMatch.nickname : `设备 ${peerId}`),
          pairedVia: '',
          pc: null,
          dc: null,
          mode: 'relay',
          rtcRoute: '', // '' | 'lan' | 'wan'
          rtcConnectStartedAt: 0,
          rtcRetryCount: 0,
          rtcRetryTimer: null,
          makingOffer: false,
          ignoreOffer: false,
          isSettingRemoteAnswerPending: false,
          unread: 0,
          remoteDescSet: false,
          pendingCandidates: [],
          sigQueue: Promise.resolve()
        };
        peers.set(peerId, p);
      } else if (nickname) {
        p.nickname = nickname;
      }
      return p;
    }

    function clearWebRTCRetryTimer(p) {
      if (p && p.rtcRetryTimer) {
        clearTimeout(p.rtcRetryTimer);
        p.rtcRetryTimer = null;
      }
    }

    function closePeerWebRTC(p, stopRetry = false) {
      if (stopRetry) {
        clearWebRTCRetryTimer(p);
      }
      try { if (p.dc) p.dc.close(); } catch (_) {}
      try { if (p.pc) p.pc.close(); } catch (_) {}
      p.dc = null;
      p.pc = null;
      p.mode = 'relay';
      p.rtcRoute = '';
      p.rtcConnectStartedAt = 0;
      p.makingOffer = false;
      p.ignoreOffer = false;
      p.isSettingRemoteAnswerPending = false;
      p.remoteDescSet = false;
      p.pendingCandidates = [];
    }

    function isWebRTCHealthyOrConnecting(p) {
      if (!p) return false;
      if (p.dc && p.dc.readyState === 'open') return true;
      if (!p.pc) return false;
      const st = p.pc.connectionState || p.pc.iceConnectionState || 'new';
      if (st === 'connected' || st === 'completed') {
        return Boolean(p.dc && (p.dc.readyState === 'open' || p.dc.readyState === 'connecting'));
      }
      if (st === 'failed' || st === 'closed' || st === 'disconnected') return false;
      const ageMs = Date.now() - (p.rtcConnectStartedAt || 0);
      return ageMs >= 0 && ageMs < 8500;
    }

    function ensureWebRTCConnected(peerSession, preferInitiator = true) {
      if (unmounted || !peerSession || typeof RTCPeerConnection === 'undefined') return;
      if (isWebRTCHealthyOrConnecting(peerSession)) return;
      if (preferInitiator) {
        startWebRTC(peerSession, true);
      } else {
        scheduleWebRTCUpgradeRetry(peerSession, 2500);
      }
    }

    function scheduleWebRTCUpgradeRetry(peerSession, customDelayMs = 0) {
      if (unmounted || !peerSession || typeof RTCPeerConnection === 'undefined') return;
      if (peerSession.mode === 'webrtc' && peerSession.dc && peerSession.dc.readyState === 'open') return;
      if (peerSession.rtcRetryTimer) return;
      if ((peerSession.rtcRetryCount || 0) >= 6 && !customDelayMs) return;

      const baseDelay = customDelayMs > 0
        ? customDelayMs
        : Math.min(25000, 3800 * Math.pow(1.7, peerSession.rtcRetryCount || 0));
      // Add deterministic asymmetry so smaller-ID peer probes slightly earlier than larger-ID peer
      const roleJitter = String(myId) < String(peerSession.id) ? 0 : 900;

      peerSession.rtcRetryTimer = setTimeout(() => {
        peerSession.rtcRetryTimer = null;
        if (unmounted || !peers.has(peerSession.id)) return;
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
        if (!ws || ws.readyState !== WebSocket.OPEN) {
          scheduleWebRTCUpgradeRetry(peerSession, 3000);
          return;
        }
        if (isWebRTCHealthyOrConnecting(peerSession)) return;
        peerSession.rtcRetryCount = (peerSession.rtcRetryCount || 0) + 1;
        startWebRTC(peerSession, true);
      }, Math.round(baseDelay + roleJitter));
    }

    function formatPeerWebRTCBadge(p, compact = false) {
      if (!p || p.mode !== 'webrtc') return '极速通道';
      if (p.rtcRoute === 'lan') return compact ? '局域网直连' : 'P2P 局域网直连';
      if (p.rtcRoute === 'wan') return compact ? '跨网直连' : 'P2P 跨网直连';
      return compact ? 'P2P直连' : 'P2P 直连';
    }

    async function probeWebRTCRoute(peerSession, pc) {
      if (unmounted || !pc || peerSession.pc !== pc || typeof pc.getStats !== 'function') return;
      try {
        const stats = await pc.getStats();
        if (!stats || peerSession.pc !== pc || peerSession.mode !== 'webrtc') return;
        const localCands = new Map();
        const remoteCands = new Map();
        let activePair = null;

        stats.forEach((rep) => {
          if (!rep) return;
          if (rep.type === 'local-candidate') localCands.set(rep.id, rep);
          else if (rep.type === 'remote-candidate') remoteCands.set(rep.id, rep);
          else if (rep.type === 'candidate-pair' && rep.state === 'succeeded') {
            if (!activePair || rep.nominated || rep.selected) activePair = rep;
          }
        });

        if (!activePair) return;
        const loc = localCands.get(activePair.localCandidateId);
        const rem = remoteCands.get(activePair.remoteCandidateId);
        if (!loc && !rem) return;

        const locIsLan = loc && (loc.candidateType === 'host' || isPrivateOrLocalCandidateAddr(loc.ip || loc.address));
        const remIsLan = rem && (rem.candidateType === 'host' || isPrivateOrLocalCandidateAddr(rem.ip || rem.address));
        const nextRoute = (locIsLan && remIsLan) ? 'lan' : 'wan';
        if (peerSession.rtcRoute !== nextRoute) {
          peerSession.rtcRoute = nextRoute;
          renderPeerLists();
          updateChatHeader();
        }
      } catch (_) {}
    }

    function startWebRTC(peerSession, isInitiator) {
      if (typeof RTCPeerConnection === 'undefined') return;
      closePeerWebRTC(peerSession, false);

      let pc;
      try {
        pc = new RTCPeerConnection(ICE_CONFIG);
      } catch (_) {
        return;
      }
      peerSession.pc = pc;
      peerSession.rtcConnectStartedAt = Date.now();
      peerSession.makingOffer = false;
      peerSession.ignoreOffer = false;
      peerSession.isSettingRemoteAnswerPending = false;
      peerSession.remoteDescSet = false;
      peerSession.pendingCandidates = [];

      pc.onicecandidate = (e) => {
        if (peerSession.pc !== pc) return;
        if (e.candidate) {
          wsSend({ type: 'signal', to: peerSession.id, signal: { candidate: e.candidate } });
        }
      };

      const checkConnFallback = () => {
        if (peerSession.pc !== pc) return;
        const st = pc.connectionState || pc.iceConnectionState || '';
        if (st === 'disconnected' || st === 'failed' || st === 'closed') {
          if (peerSession.mode !== 'relay') {
            peerSession.mode = 'relay';
            peerSession.rtcRoute = '';
            renderPeerLists();
            updateChatHeader();
          }
          if (st === 'failed' || st === 'disconnected') {
            scheduleWebRTCUpgradeRetry(peerSession);
          }
        }
      };
      pc.onconnectionstatechange = checkConnFallback;
      pc.oniceconnectionstatechange = checkConnFallback;

      const bindChannel = (dc) => {
        peerSession.dc = dc;
        try { dc.binaryType = 'arraybuffer'; } catch (_) {}
        try { dc.bufferedAmountLowThreshold = WEBRTC_LOW_WATER; } catch (_) {}

        dc.onopen = () => {
          if (peerSession.dc !== dc) return;
          try { dc.binaryType = 'arraybuffer'; } catch (_) {}
          try { dc.bufferedAmountLowThreshold = WEBRTC_LOW_WATER; } catch (_) {}
          clearWebRTCRetryTimer(peerSession);
          peerSession.rtcRetryCount = 0;
          peerSession.mode = 'webrtc';
          renderPeerLists();
          updateChatHeader();
          wakeAllResumeWaiters();
          probeWebRTCRoute(peerSession, pc);
          setTimeout(() => probeWebRTCRoute(peerSession, pc), 700);
        };
        dc.onclose = () => {
          if (peerSession.dc !== dc) return;
          peerSession.mode = 'relay';
          peerSession.rtcRoute = '';
          renderPeerLists();
          updateChatHeader();
          scheduleWebRTCUpgradeRetry(peerSession);
        };
        dc.onerror = () => {
          if (peerSession.dc !== dc) return;
          peerSession.mode = 'relay';
          peerSession.rtcRoute = '';
          renderPeerLists();
          updateChatHeader();
          scheduleWebRTCUpgradeRetry(peerSession);
        };
        dc.onmessage = (ev) => {
          const raw = ev.data;
          const dispatchUnpacked = (unpacked) => {
            if (!unpacked) return;
            if (unpacked.batch) {
              for (let c = 0; c < unpacked.batch.length; c++) {
                ingestIncomingChunkBytes(peerSession.id, unpacked.transferId, unpacked.startIndex + c, unpacked.batch[c], true);
              }
            } else {
              ingestIncomingChunkBytes(peerSession.id, unpacked.transferId, unpacked.index, unpacked.bytes, true);
            }
          };
          if (raw instanceof ArrayBuffer) {
            dispatchUnpacked(unpackBinaryChunkFrame(raw));
            return;
          }
          if (typeof Blob !== 'undefined' && raw instanceof Blob && typeof raw.arrayBuffer === 'function') {
            raw.arrayBuffer().then((ab) => dispatchUnpacked(unpackBinaryChunkFrame(ab))).catch(() => {});
            return;
          }
          try {
            const payload = JSON.parse(raw);
            handlePeerPayload(peerSession.id, payload);
          } catch (_) {}
        };
      };

      if (isInitiator) {
        try {
          const dc = pc.createDataChannel('vitoolbox-p2p', { ordered: true });
          bindChannel(dc);
          peerSession.makingOffer = true;
          pc.createOffer()
            .then((offer) => {
              if (peerSession.pc !== pc) return null;
              return pc.setLocalDescription(offer);
            })
            .then(() => {
              if (peerSession.pc !== pc || !pc.localDescription) return;
              wsSend({ type: 'signal', to: peerSession.id, signal: { sdp: pc.localDescription } });
            })
            .catch(() => {
              scheduleWebRTCUpgradeRetry(peerSession);
            })
            .finally(() => {
              if (peerSession.pc === pc) {
                peerSession.makingOffer = false;
              }
            });
          // Schedule automatic background retry if initial ICE handshake does not open within retry window
          scheduleWebRTCUpgradeRetry(peerSession, 9500);
        } catch (_) {
          peerSession.makingOffer = false;
        }
      } else {
        pc.ondatachannel = (ev) => bindChannel(ev.channel);
      }
    }

    // W3C Perfect Negotiation signaling handler: deterministically resolves simultaneous offer glare without deadlock
    function handleWebRTCSignal(fromId, sig) {
      const p = ensurePeerSession(fromId);
      if (!sig) return;
      const polite = String(myId) > String(fromId);

      p.sigQueue = p.sigQueue.then(async () => {
        try {
          if (sig.sdp) {
            const isOffer = sig.sdp.type === 'offer';
            if (isOffer) {
              if (!p.pc || p.pc.signalingState === 'closed') {
                startWebRTC(p, false);
              } else {
                const readyForOffer = !p.makingOffer &&
                  (p.pc.signalingState === 'stable' || p.isSettingRemoteAnswerPending);
                const offerCollision = !readyForOffer;
                p.ignoreOffer = !polite && offerCollision;
                if (p.ignoreOffer) {
                  return;
                }
                if (offerCollision) {
                  // Polite peer cleanly replaces colliding outgoing PC with a clean responder PC
                  startWebRTC(p, false);
                }
              }

              const activePc = p.pc;
              if (!activePc) return;
              await activePc.setRemoteDescription(new RTCSessionDescription(sig.sdp));
              p.remoteDescSet = true;

              while (p.pendingCandidates.length > 0) {
                const cand = p.pendingCandidates.shift();
                try {
                  await activePc.addIceCandidate(new RTCIceCandidate(cand));
                } catch (_) {}
              }

              const answer = await activePc.createAnswer();
              if (p.pc !== activePc) return;
              await activePc.setLocalDescription(answer);
              if (p.pc === activePc && activePc.localDescription) {
                wsSend({ type: 'signal', to: fromId, signal: { sdp: activePc.localDescription } });
              }
            } else {
              // Answer received
              p.ignoreOffer = false;
              const activePc = p.pc;
              if (!activePc || activePc.signalingState !== 'have-local-offer') return;
              p.isSettingRemoteAnswerPending = true;
              try {
                await activePc.setRemoteDescription(new RTCSessionDescription(sig.sdp));
              } finally {
                p.isSettingRemoteAnswerPending = false;
              }
              p.remoteDescSet = true;

              while (p.pendingCandidates.length > 0) {
                const cand = p.pendingCandidates.shift();
                try {
                  await activePc.addIceCandidate(new RTCIceCandidate(cand));
                } catch (_) {}
              }
            }
          } else if (sig.candidate) {
            if (p.ignoreOffer) return;
            const activePc = p.pc;
            if (!activePc || !p.remoteDescSet || !activePc.remoteDescription || !activePc.remoteDescription.type) {
              if (p.pendingCandidates.length < 64) {
                p.pendingCandidates.push(sig.candidate);
              }
            } else {
              await activePc.addIceCandidate(new RTCIceCandidate(sig.candidate));
            }
          }
        } catch (_) {
          p.isSettingRemoteAnswerPending = false;
          scheduleWebRTCUpgradeRetry(p);
        }
      });
    }

    function rememberCtrlId(cid) {
      if (!cid) return false;
      if (seenCtrlIds.has(cid)) return true;
      seenCtrlIds.add(cid);
      seenCtrlOrder.push(cid);
      if (seenCtrlOrder.length > 600) {
        const oldest = seenCtrlOrder.shift();
        seenCtrlIds.delete(oldest);
      }
      return false;
    }

    function sendControlToPeer(peerSession, payloadObj) {
      const cid = payloadObj._cid || `c_${Date.now().toString(36)}_${randomHex(5)}`;
      const enriched = Object.assign({}, payloadObj, { _cid: cid });
      const wsOk = wsSend({ type: 'relay-data', to: peerSession.id, payload: enriched }, true);
      if (peerSession.dc && peerSession.dc.readyState === 'open') {
        try {
          peerSession.dc.send(JSON.stringify(enriched));
          if (wsOk) return 'dual';
          return 'webrtc';
        } catch (_) {
          peerSession.mode = 'relay';
        }
      }
      return 'relay';
    }

    // Lightweight fast-path ACK: prefers low-latency local DataChannel when open to avoid cloud WS roundtrips
    function sendFastAckToPeer(peerSession, ackObj) {
      if (peerSession.dc && peerSession.dc.readyState === 'open') {
        try {
          peerSession.dc.send(JSON.stringify(ackObj));
          return;
        } catch (_) {}
      }
      wsSend({ type: 'relay-data', to: peerSession.id, payload: ackObj }, false);
    }

    // Synchronous zero-allocation WebRTC binary fast-path: supports 1-chunk v1 frames and multi-chunk v2 super-frames.
    // Returns 'sent', 'backpressure' (queue momentarily full while dc stays open), or 'unavailable'.
    function trySendWebRTCBinaryChunk(peerSession, tx, startChunkIndex, payloadBytes, forceRelay, chunkCount = 1) {
      if (forceRelay || !peerSession.dc || peerSession.dc.readyState !== 'open') return 'unavailable';
      const rawMax = Number(peerSession.pc?.sctp?.maxMessageSize);
      const sctpMax = Number.isFinite(rawMax) && rawMax > 0 ? rawMax : 65536;
      const idLen = tx.idBytes.length;
      const isBatch = chunkCount > 1;
      const headerLen = (isBatch ? 11 : 8) + idLen;
      const totalLen = headerLen + payloadBytes.byteLength;
      if (totalLen > sctpMax) return 'unavailable';

      try {
        const scratch = tx.frameScratch;
        if (scratch && totalLen <= scratch.byteLength) {
          scratch[2] = isBatch ? BIN_VERSION_BATCH : BIN_VERSION;
          scratch[3] = idLen;
          scratch[4] = (startChunkIndex >>> 24) & 0xff;
          scratch[5] = (startChunkIndex >>> 16) & 0xff;
          scratch[6] = (startChunkIndex >>> 8) & 0xff;
          scratch[7] = startChunkIndex & 0xff;
          if (isBatch) {
            scratch[8] = chunkCount & 0xff;
            scratch[9] = (tx.chunkSize >>> 8) & 0xff;
            scratch[10] = tx.chunkSize & 0xff;
            scratch.set(tx.idBytes, 11);
          } else {
            scratch.set(tx.idBytes, 8);
          }
          scratch.set(payloadBytes, headerLen);
          if (totalLen === scratch.byteLength) {
            peerSession.dc.send(scratch.buffer);
          } else {
            peerSession.dc.send(scratch.subarray(0, totalLen));
          }
        } else {
          const frame = packBinaryChunkFrame(tx.idBytes, startChunkIndex, payloadBytes);
          peerSession.dc.send(frame.buffer);
        }
        return 'sent';
      } catch (_) {
        if (peerSession.dc && peerSession.dc.readyState === 'open' && peerSession.dc.bufferedAmount > 0) {
          return 'backpressure';
        }
        closePeerWebRTC(peerSession);
        renderPeerLists();
        updateChatHeader();
        return 'unavailable';
      }
    }

    // Native binary ArrayBuffer chunk sender with automatic fallback to WebSocket Base64 relay
    async function sendBinaryOrRelayChunk(peerSession, tx, chunkIndex, chunkBytes, forceRelay = false, peerState = null) {
      let fast = trySendWebRTCBinaryChunk(peerSession, tx, chunkIndex, chunkBytes, forceRelay);
      if (fast === 'sent') return 'webrtc';
      if (fast === 'backpressure' && peerSession.dc) {
        await waitForDataChannelDrain(peerSession, peerSession.dc, peerState);
        fast = trySendWebRTCBinaryChunk(peerSession, tx, chunkIndex, chunkBytes, forceRelay);
        if (fast === 'sent') return 'webrtc';
        if (fast === 'backpressure') {
          closePeerWebRTC(peerSession);
          renderPeerLists();
          updateChatHeader();
        }
      }

      if (!ws || ws.readyState !== WebSocket.OPEN) {
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
          throw new Error('signaling_disconnected');
        }
        const ready = await waitForWsOpen(220);
        if (!ready) throw new Error('signaling_disconnected');
      }
      const payloadObj = {
        kind: 'file-chunk',
        transferId: tx.transferId,
        index: chunkIndex,
        data: uint8ToBase64(chunkBytes),
        byteLen: chunkBytes.byteLength
      };
      if (!wsSend({ type: 'relay-data', to: peerSession.id, payload: payloadObj }, false)) {
        throw new Error('ws_send_failed');
      }
      return 'relay';
    }

    function requestPair(targetId, opts = {}) {
      const clean = ViApp.parsePinInput(targetId, 6);
      if (clean.length !== 6) {
        ViApp.toast('请输入有效的 6 位数字设备 ID', 'error');
        return;
      }
      if (clean === myId) {
        ViApp.toast('不能连接本机自己的设备 ID', 'error');
        return;
      }
      if (peers.has(clean)) {
        selectChat(clean);
        flushQueuedDirectPayloads(clean);
        ViApp.toast('已切换至该设备的单独发送会话', 'info');
        return;
      }
      if (opts.via === 'qr' || opts.autoRetry) {
        startAutoPairFlow(clean, opts.via || 'manual');
        return;
      }
      wsSend({ type: 'pair-request', to: clean, via: opts.via || 'manual' }, true);
    }

    function isRowVisibleForChat(el, targetChat) {
      if (targetChat === 'all') return true;
      const rowPeer = el.getAttribute('data-peer') || '';
      const rowScope = el.getAttribute('data-scope') || 'all';
      if (rowPeer === targetChat) return true;
      if (rowScope === 'all' && !rowPeer) return true;
      return false;
    }

    function syncMessagesVisibility() {
      const msgBox = document.getElementById('p2pMessages');
      if (!msgBox) return;
      let visible = 0;
      msgBox.querySelectorAll('[data-chat-row="1"]').forEach((el) => {
        const show = isRowVisibleForChat(el, currentChat);
        el.style.display = show ? 'flex' : 'none';
        if (show) visible++;
      });
      const guide = document.getElementById('p2pEmptyGuide');
      if (guide) guide.style.display = visible === 0 ? '' : 'none';
      msgBox.scrollTop = msgBox.scrollHeight;
    }

    function selectChat(target) {
      currentChat = target || 'all';
      clearVisibleChannelUnread();
      persistSessionState(false);
      renderPeerLists();
      updateChatHeader();
      syncMessagesVisibility();
      refreshPendingConfirmBar();
    }

    function updateChatHeader() {
      const titleEl = document.getElementById('p2pChatTitle');
      const badgeEl = document.getElementById('p2pTransportBadge');
      const backAllBtn = document.getElementById('p2pBackToAllBtn');
      const inputEl = document.getElementById('p2pTextInput');
      if (!titleEl || !badgeEl || !inputEl) return;

      const emptyText = document.getElementById('p2pEmptyText');
      if (emptyText) emptyText.textContent = peers.size ? '暂无消息' : '扫码或输入对方 ID 配对';

      if (currentChat === 'all') {
        titleEl.textContent = `当前频道：群发 (${peers.size} 台已连设备)`;
        badgeEl.style.display = 'none';
        badgeEl.removeAttribute('role');
        badgeEl.removeAttribute('tabindex');
        badgeEl.removeAttribute('title');
        badgeEl.onclick = null;
        badgeEl.onkeydown = null;
        if (backAllBtn) backAllBtn.style.display = 'none';
        inputEl.placeholder = '发送给所有设备';
      } else {
        const p = peers.get(currentChat);
        const name = p ? `${p.nickname} (${p.id})` : currentChat;
        titleEl.textContent = `单独发送：${name}`;
        badgeEl.style.display = 'inline-flex';
        const isWebRTC = p?.mode === 'webrtc';
        badgeEl.className = isWebRTC ? 'vi-badge ok' : 'vi-badge clickable-badge';
        badgeEl.textContent = formatPeerWebRTCBadge(p, false);
        if (!isWebRTC && p) {
          const retryWebRTC = () => {
            p.rtcRetryCount = 0;
            clearWebRTCRetryTimer(p);
            startWebRTC(p, true);
            ViApp.toast('正在重新尝试建立 P2P 直连通道...', 'info');
          };
          badgeEl.setAttribute('role', 'button');
          badgeEl.setAttribute('tabindex', '0');
          badgeEl.title = '当前走服务器内存极速中转，点击可立即重新尝试建立 P2P 直连';
          badgeEl.onclick = retryWebRTC;
          badgeEl.onkeydown = (e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              retryWebRTC();
            }
          };
        } else {
          badgeEl.removeAttribute('role');
          badgeEl.removeAttribute('tabindex');
          if (typeof badgeEl.removeAttribute === 'function') badgeEl.removeAttribute('title');
          badgeEl.onclick = null;
          badgeEl.onkeydown = null;
        }
        if (backAllBtn) backAllBtn.style.display = peers.size > 1 ? 'inline-flex' : 'none';
        inputEl.placeholder = '输入消息';
      }
    }

    function getPendingConfirmEntries() {
      const list = [];
      incomingTransfers.forEach((tr) => {
        if (tr.state === 'awaiting-confirm') list.push(tr);
      });
      return list;
    }

    function refreshPendingConfirmBar() {
      const bar = document.getElementById('p2pPendingConfirmBar');
      const summaryEl = document.getElementById('p2pPendingConfirmSummary');
      const focusBtn = document.getElementById('p2pFocusPendingBtn');
      if (!bar || !summaryEl || !focusBtn) return;

      const pending = getPendingConfirmEntries();
      if (pending.length === 0) {
        bar.style.display = 'none';
        return;
      }

      let totalBytes = 0;
      const hiddenPeers = new Set();
      pending.forEach((tr) => {
        totalBytes += tr.size;
        if (currentChat !== 'all' && currentChat !== tr.fromId) {
          hiddenPeers.add(tr.fromId);
        }
      });

      summaryEl.textContent = `收到 ${pending.length} 个待确认文件 (${ViApp.formatBytes(totalBytes)})`;
      if (hiddenPeers.size > 0) {
        const firstPeer = Array.from(hiddenPeers)[0];
        focusBtn.style.display = 'inline-flex';
        focusBtn.onclick = () => {
          selectChat(firstPeer);
          setMobilePane('chat');
        };
      } else {
        focusBtn.style.display = 'none';
        focusBtn.onclick = null;
      }
      bar.style.display = 'flex';
    }

    function acceptAllPendingTransfers() {
      const ids = getPendingConfirmEntries().map((tr) => tr.transferId);
      ids.forEach((id) => acceptIncomingTransfer(id));
    }

    function rejectAllPendingTransfers() {
      const ids = getPendingConfirmEntries().map((tr) => tr.transferId);
      ids.forEach((id) => rejectIncomingTransfer(id));
    }

    function renderPeerLists() {
      const countEl = document.getElementById('p2pPairedCount');
      const listEl = document.getElementById('p2pPeersList');
      const lanHintEl = document.getElementById('p2pLanHint');
      if (!listEl) return;
      recalcUnreadAll();
      countEl.textContent = String(peers.size);

      let html = `
        <div class="peer-row ${currentChat === 'all' ? 'active' : ''}" data-sel="all" role="button" tabindex="0"${currentChat === 'all' ? ' aria-current="true"' : ''}>
          <div style="display:flex;align-items:center;gap:9px;min-width:0;">
            <div class="avatar-circle" style="width:34px;height:34px;font-size:0.85rem;background:linear-gradient(135deg,#047857,#065f46);">群</div>
            <div style="min-width:0;">
              <div style="font-size:0.88rem;font-weight:700;">群发 (所有人)</div>
            </div>
          </div>
          ${unreadAll > 0 ? `<span class="unread-pill">${unreadAll}</span>` : ''}
        </div>
      `;

      peers.forEach((p) => {
        const modeTxt = formatPeerWebRTCBadge(p, true);
        const safeId = ViApp.escapeHtml(p.id);
        html += `
          <div class="peer-row ${currentChat === p.id ? 'active' : ''}" data-sel="${safeId}" data-drop-peer="${safeId}" role="button" tabindex="0"${currentChat === p.id ? ' aria-current="true"' : ''}>
            <div style="display:flex;align-items:center;gap:9px;min-width:0;flex:1;">
              <div class="avatar-circle" style="width:34px;height:34px;font-size:0.88rem;">${ViApp.escapeHtml(p.nickname.slice(0, 1))}</div>
              <div style="min-width:0;">
                <div style="font-size:0.88rem;font-weight:700;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;" data-no-i18n="1">${ViApp.escapeHtml(p.nickname)}</div>
                <div style="font-size:0.72rem;color:var(--primary);font-family:var(--font-mono);">ID: ${safeId} · ${modeTxt}</div>
              </div>
            </div>
            <div class="peer-row-actions">
              ${p.unread > 0 ? `<span class="unread-pill">${p.unread}</span>` : ''}
              <button
                type="button"
                class="chip-btn peer-direct-btn"
                data-direct-file="${safeId}"
                title="单独发送文件给该用户"
              >${viIcon('send', 11)}<span>发文件</span></button>
            </div>
          </div>
        `;
      });

      const unpairedLan = lanPeers.filter((lp) => lp.id !== myId && !peers.has(lp.id));
      lanHintEl.textContent = unpairedLan.length ? `附近发现 ${unpairedLan.length} 台` : '';

      if (unpairedLan.length > 0) {
        html += `<div style="font-size:0.72rem;color:var(--text-muted);font-weight:700;padding:8px 4px 2px;">附近设备</div>`;
        unpairedLan.forEach((lp) => {
          const safeId = ViApp.escapeHtml(lp.id);
          html += `
            <div class="peer-row" data-pair="${safeId}" data-drop-peer="${safeId}" role="button" tabindex="0" style="border-style:dashed;">
              <div style="display:flex;align-items:center;gap:9px;min-width:0;flex:1;">
                <div class="avatar-circle" style="width:32px;height:32px;font-size:0.82rem;background:rgba(56,189,248,0.18);color:var(--primary);">${ViApp.escapeHtml(lp.nickname.slice(0, 1))}</div>
                <div style="min-width:0;">
                  <div style="font-size:0.85rem;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;" data-no-i18n="1">${ViApp.escapeHtml(lp.nickname)}</div>
                  <div style="font-size:0.72rem;color:var(--text-muted);font-family:var(--font-mono);">ID: ${safeId}</div>
                </div>
              </div>
              <div class="peer-row-actions">
                <span class="chip-btn" style="padding:2px 8px;font-size:0.74rem;">一键连接</span>
                <button
                  type="button"
                  class="chip-btn peer-direct-btn"
                  data-pair-file="${safeId}"
                  title="自动连接并单独发送文件给该用户"
                >${viIcon('send', 11)}<span>发文件</span></button>
              </div>
            </div>
          `;
        });
      }

      listEl.innerHTML = html;
      updateChatHeader();
      syncMobileBarMeta();
    }

    // Message & File Bubble Rendering
    function appendSysMsg(peerId, text) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      const el = document.createElement('div');
      el.setAttribute('data-chat-row', '1');
      el.setAttribute('data-scope', peerId && peerId !== 'all' ? 'private' : 'all');
      if (peerId && peerId !== 'all') {
        el.setAttribute('data-peer', peerId);
      }
      const visible = isRowVisibleForChat(el, currentChat);
      el.style.cssText = `display:${visible ? 'flex' : 'none'};justify-content:center;font-size:0.75rem;color:var(--text-muted);margin:4px 0;text-align:center;`;
      el.textContent = text;
      box.appendChild(el);
      if (visible) {
        const guide = document.getElementById('p2pEmptyGuide');
        if (guide) guide.style.display = 'none';
        box.scrollTop = box.scrollHeight;
      }
    }

    function buildBubbleMetaHtml({ dir, sender, scope, targetNickname }) {
      const time = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
      const base = dir === 'sent' ? time : `${ViApp.escapeHtml(sender)} · ${time}`;
      if (scope === 'private') {
        const tagTxt = dir === 'sent' && targetNickname
          ? `单独发送 → ${ViApp.escapeHtml(targetNickname)}`
          : '单独发送';
        return `<div class="msg-meta"><span class="p2p-private-tag">${tagTxt}</span><span>${base}</span></div>`;
      }
      return `<div class="msg-meta">${base}</div>`;
    }

    function appendTextBubble({ scope, peerId, dir, sender, targetNickname, text }) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      const row = document.createElement('div');
      row.className = `msg-row ${dir}`;
      row.setAttribute('data-chat-row', '1');
      row.setAttribute('data-scope', scope);
      if (peerId) row.setAttribute('data-peer', peerId);

      const visible = isRowVisibleForChat(row, currentChat);
      if (!visible) row.style.display = 'none';

      row.innerHTML = `
        ${buildBubbleMetaHtml({ dir, sender, scope, targetNickname })}
        <div class="msg-bubble">${ViApp.escapeHtml(text)}</div>
      `;
      box.appendChild(row);
      if (visible) {
        const guide = document.getElementById('p2pEmptyGuide');
        if (guide) guide.style.display = 'none';
        box.scrollTop = box.scrollHeight;
      }
    }

    function appendFileBubble({ scope, peerId, dir, sender, targetNickname, transferId, name, size, opts = {} }) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      const row = document.createElement('div');
      row.className = `msg-row ${dir}`;
      row.setAttribute('data-chat-row', '1');
      row.setAttribute('data-scope', scope);
      if (peerId) row.setAttribute('data-peer', peerId);

      const visible = isRowVisibleForChat(row, currentChat);
      if (!visible) row.style.display = 'none';

      const isImage = Boolean(opts.mime && String(opts.mime).startsWith('image/'));
      const initialStatus = opts.initialStatus || (dir === 'sent' ? '等待对方确认接收...' : '准备接收...');
      const statToneCls = opts.statTone ? ` ${opts.statTone}` : '';

      row.innerHTML = `
        ${buildBubbleMetaHtml({ dir, sender, scope, targetNickname })}
        <div class="p2p-file-card" id="p2pCard_${transferId}">
          <div id="p2pImgSlot_${transferId}"></div>
          <div class="p2p-file-head">
            <div class="p2p-file-icon">${viIcon(isImage ? 'image' : 'file', 19)}</div>
            <div class="p2p-file-meta">
              <div class="p2p-file-name" title="${ViApp.escapeHtml(name)}">${ViApp.escapeHtml(name)}</div>
              <div class="p2p-file-subrow">
                <span id="p2pSize_${transferId}">${ViApp.formatBytes(size)}</span>
                <span class="p2p-speed-badge" id="p2pSpeed_${transferId}" style="display:none;">
                  ${viIcon('bolt', 11)}<span id="p2pSpeedVal_${transferId}">0 B/s</span>
                </span>
              </div>
            </div>
          </div>
          <div class="cap-track" style="height:4px;">
            <div class="cap-fill" id="p2pProg_${transferId}" style="width:0%"></div>
          </div>
          <div class="p2p-file-foot">
            <span class="p2p-stat-text${statToneCls}" id="p2pStat_${transferId}">${ViApp.escapeHtml(initialStatus)}</span>
            <button
              type="button"
              class="p2p-mini-cancel"
              id="p2pCancelBtn_${transferId}"
              style="display:${opts.showCancel ? 'inline-flex' : 'none'};"
            >${viIcon('x', 11)}<span>取消</span></button>
            <a
              class="p2p-dl-link"
              id="p2pDl_${transferId}"
              style="display:none;"
              download="${ViApp.escapeHtml(name)}"
            >${viIcon('download', 12)}<span>保存文件</span></a>
          </div>
          <div
            class="p2p-confirm-actions"
            id="p2pConfirmRow_${transferId}"
            style="display:${opts.showConfirmActions ? 'flex' : 'none'};"
          >
            <button type="button" class="p2p-act-btn accept" id="p2pAcceptBtn_${transferId}">
              ${viIcon('check', 13)}<span>接收</span>
            </button>
            <button type="button" class="p2p-act-btn reject" id="p2pRejectBtn_${transferId}">
              ${viIcon('x', 13)}<span>拒绝</span>
            </button>
          </div>
        </div>
      `;
      box.appendChild(row);

      if (typeof opts.onAccept === 'function') {
        const acceptBtn = document.getElementById(`p2pAcceptBtn_${transferId}`);
        if (acceptBtn) acceptBtn.onclick = opts.onAccept;
      }
      if (typeof opts.onReject === 'function') {
        const rejectBtn = document.getElementById(`p2pRejectBtn_${transferId}`);
        if (rejectBtn) rejectBtn.onclick = opts.onReject;
      }
      if (typeof opts.onCancel === 'function') {
        const cancelBtn = document.getElementById(`p2pCancelBtn_${transferId}`);
        if (cancelBtn) cancelBtn.onclick = opts.onCancel;
      }

      if (visible) {
        const guide = document.getElementById('p2pEmptyGuide');
        if (guide) guide.style.display = 'none';
        box.scrollTop = box.scrollHeight;
      }
    }

    function updateTransferCard(transferId, patch = {}) {
      const bar = document.getElementById(`p2pProg_${transferId}`);
      const stat = document.getElementById(`p2pStat_${transferId}`);
      const sizeEl = document.getElementById(`p2pSize_${transferId}`);
      const speedWrap = document.getElementById(`p2pSpeed_${transferId}`);
      const speedVal = document.getElementById(`p2pSpeedVal_${transferId}`);
      const confirmRow = document.getElementById(`p2pConfirmRow_${transferId}`);
      const cancelBtn = document.getElementById(`p2pCancelBtn_${transferId}`);
      const dl = document.getElementById(`p2pDl_${transferId}`);
      const imgSlot = document.getElementById(`p2pImgSlot_${transferId}`);

      if (bar && typeof patch.pct === 'number') {
        bar.style.width = `${Math.max(0, Math.min(100, patch.pct))}%`;
      }
      if (bar && patch.barState !== undefined) {
        bar.className = patch.barState ? `cap-fill ${patch.barState}` : 'cap-fill';
      }
      if (stat && patch.label !== undefined) {
        stat.textContent = patch.label;
      }
      if (stat && patch.statTone !== undefined) {
        stat.className = patch.statTone ? `p2p-stat-text ${patch.statTone}` : 'p2p-stat-text';
      }
      if (sizeEl && patch.sizeText !== undefined) {
        sizeEl.textContent = patch.sizeText;
      }
      if (speedWrap && patch.speedText !== undefined) {
        if (patch.speedText) {
          if (speedVal) speedVal.textContent = patch.speedText;
          speedWrap.style.display = 'inline-flex';
        } else {
          speedWrap.style.display = 'none';
        }
      }
      if (confirmRow && patch.showConfirm !== undefined) {
        confirmRow.style.display = patch.showConfirm ? 'flex' : 'none';
      }
      if (cancelBtn && patch.showCancel !== undefined) {
        cancelBtn.style.display = patch.showCancel ? 'inline-flex' : 'none';
      }
      if (patch.blobUrl && dl && patch.showDownload !== false) {
        dl.href = patch.blobUrl;
        if (patch.fileName) dl.setAttribute('download', patch.fileName);
        dl.style.display = 'inline-flex';
      }
      if (patch.blobUrl && patch.mime && patch.mime.startsWith('image/') && imgSlot && !imgSlot.hasChildNodes()) {
        const img = document.createElement('img');
        img.src = patch.blobUrl;
        img.alt = patch.fileName || '图片预览';
        img.className = 'p2p-img-preview';
        img.setAttribute('role', 'button');
        img.setAttribute('tabindex', '0');
        img.title = '点击放大查看原图';
        const openPreview = () => ViApp.openLightbox([{
          name: patch.fileName || '图片预览',
          inlineUrl: patch.blobUrl,
          downloadUrl: patch.blobUrl
        }], 0);
        img.onclick = openPreview;
        img.onkeydown = (e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            openPreview();
          }
        };
        imgSlot.appendChild(img);
      }
    }

    function clearIncomingTimers(tr) {
      if (!tr) return;
      if (tr.acceptRetryTimer) {
        clearInterval(tr.acceptRetryTimer);
        tr.acceptRetryTimer = null;
      }
      if (tr.nackTimer) {
        clearInterval(tr.nackTimer);
        tr.nackTimer = null;
      }
      if (tr.sleepHoldTimer) {
        clearTimeout(tr.sleepHoldTimer);
        tr.sleepHoldTimer = null;
      }
    }

    function clearPeerStateTimers(ps) {
      if (!ps) return;
      if (ps.completeFallbackTimer) {
        clearTimeout(ps.completeFallbackTimer);
        ps.completeFallbackTimer = null;
      }
      if (ps.dcBackupEndTimer) {
        clearTimeout(ps.dcBackupEndTimer);
        ps.dcBackupEndTimer = null;
      }
      if (ps.watchdogTimer) {
        clearTimeout(ps.watchdogTimer);
        ps.watchdogTimer = null;
      }
      if (typeof ps.wakeAck === 'function') {
        const fn = ps.wakeAck;
        ps.wakeAck = null;
        fn();
      }
      if (typeof ps.wakeDrain === 'function') {
        const fn = ps.wakeDrain;
        ps.wakeDrain = null;
        fn();
      }
      if (typeof ps.wakeResumeSync === 'function') {
        const fn = ps.wakeResumeSync;
        ps.wakeResumeSync = null;
        fn(null);
      }
    }

    function startAcceptHandshakeGuard(tr) {
      clearIncomingTimers(tr);
      if (tr.totalChunks === 0) return;
      let retries = 0;
      tr.acceptRetryTimer = setInterval(() => {
        if (unmounted || tr.state !== 'accepted' || tr.receivedChunks > 0 || !incomingTransfers.has(tr.transferId)) {
          if (tr.acceptRetryTimer) {
            clearInterval(tr.acceptRetryTimer);
            tr.acceptRetryTimer = null;
          }
          return;
        }
        const peerSession = peers.get(tr.fromId);
        if (!peerSession || retries >= 5) {
          if (tr.acceptRetryTimer) {
            clearInterval(tr.acceptRetryTimer);
            tr.acceptRetryTimer = null;
          }
          return;
        }
        retries++;
        sendControlToPeer(peerSession, { kind: 'file-accept', transferId: tr.transferId });
      }, 2200);
    }

    function finalizeIncomingTransfer(tr) {
      if (!tr || tr.finalized) return;
      tr.finalized = true;
      clearIncomingTimers(tr);
      incomingTransfers.delete(tr.transferId);
      rememberCompletedIncoming(tr.transferId);
      refreshPendingConfirmBar();
      syncTransferWakeLock();

      try {
        let assembledBytes = 0;
        const parts = new Array(tr.totalChunks);
        for (let i = 0; i < tr.totalChunks; i++) {
          const chunk = tr.chunks ? tr.chunks[i] : null;
          if (!(chunk instanceof Uint8Array)) {
            throw new Error(`missing_chunk_${i}`);
          }
          parts[i] = chunk;
          assembledBytes += chunk.byteLength;
        }
        tr.chunks = null;

        const blob = new Blob(parts, { type: tr.mime });
        const url = URL.createObjectURL(blob);
        blobUrls.push(url);

        const rawElapsedSec = Math.max(0, (performance.now() - tr.startedAt) / 1000);
        const finalBytes = tr.size > 0 ? tr.size : assembledBytes;
        const speedSummary = formatAvgSpeedLabel(finalBytes, rawElapsedSec);

        updateTransferCard(tr.transferId, {
          pct: 100,
          barState: 'done',
          label: `接收完成 · ${speedSummary}`,
          statTone: 'done',
          sizeText: ViApp.formatBytes(finalBytes),
          speedText: '',
          showConfirm: false,
          showCancel: false,
          blobUrl: url,
          showDownload: true,
          mime: tr.mime,
          fileName: tr.name
        });

        const peerSession = peers.get(tr.fromId);
        if (peerSession) {
          sendControlToPeer(peerSession, { kind: 'file-complete', transferId: tr.transferId });
        }
        ViApp.toast(`已接收文件: ${tr.name}`, 'success');
      } catch (_) {
        tr.chunks = null;
        updateTransferCard(tr.transferId, {
          pct: 100,
          barState: 'aborted',
          label: '重组文件失败',
          statTone: 'danger',
          speedText: '',
          showConfirm: false,
          showCancel: false
        });
      }
    }

    function pauseIncomingForPeerSleep(tr) {
      if (!tr || tr.finalized || tr.state !== 'accepted') return;
      if (tr.nackTimer) {
        clearInterval(tr.nackTimer);
        tr.nackTimer = null;
      }
      const pct = tr.size > 0
        ? Math.min(99, Math.round((tr.receivedBytes / tr.size) * 100))
        : Math.min(99, Math.round((tr.receivedChunks / Math.max(1, tr.totalChunks)) * 100));
      updateTransferCard(tr.transferId, {
        pct,
        label: `暂停接收 ${pct}% · 等待发送方亮屏重连续传...`,
        statTone: 'pending',
        sizeText: `${ViApp.formatBytes(tr.receivedBytes)} / ${ViApp.formatBytes(tr.size)}`,
        speedText: ''
      });
      if (!tr.sleepHoldTimer) {
        tr.sleepHoldTimer = setTimeout(() => {
          tr.sleepHoldTimer = null;
          if (unmounted || tr.finalized || !incomingTransfers.has(tr.transferId)) return;
          clearIncomingTimers(tr);
          tr.chunks = null;
          incomingTransfers.delete(tr.transferId);
          syncTransferWakeLock();
          updateTransferCard(tr.transferId, {
            barState: 'aborted',
            label: '连接已断开，传输中断',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tr.size),
            speedText: '',
            showConfirm: false,
            showCancel: false
          });
        }, MOBILE_SLEEP_RESUME_MS);
      }
    }

    function scheduleMissingChunksRecovery(tr) {
      if (!tr || tr.finalized || tr.nackTimer) return;
      tr.nackRounds = 0;
      const checkMissing = () => {
        if (unmounted || tr.finalized || !incomingTransfers.has(tr.transferId) || !tr.chunks) {
          if (tr.nackTimer) {
            clearInterval(tr.nackTimer);
            tr.nackTimer = null;
          }
          return;
        }
        if (tr.receivedChunks >= tr.totalChunks) {
          finalizeIncomingTransfer(tr);
          return;
        }
        const peerSession = peers.get(tr.fromId);
        if (!peerSession || (tr.nackRounds || 0) >= 12) {
          // Hold partial chunks in sleep-resume buffer instead of nuking them immediately when mobile peer sleeps
          if (tr.receivedChunks > 0) {
            pauseIncomingForPeerSleep(tr);
            return;
          }
          clearIncomingTimers(tr);
          tr.chunks = null;
          incomingTransfers.delete(tr.transferId);
          syncTransferWakeLock();
          updateTransferCard(tr.transferId, {
            barState: 'aborted',
            label: '连接已断开，传输中断',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tr.size),
            speedText: '',
            showConfirm: false,
            showCancel: false
          });
          return;
        }
        tr.nackRounds = (tr.nackRounds || 0) + 1;
        const missing = [];
        for (let i = 0; i < tr.totalChunks && missing.length < 24; i++) {
          if (!(tr.chunks[i] instanceof Uint8Array)) {
            missing.push(i);
          }
        }
        if (missing.length === 0) {
          finalizeIncomingTransfer(tr);
          return;
        }
        sendControlToPeer(peerSession, {
          kind: 'file-nack',
          transferId: tr.transferId,
          missing
        });
      };
      tr.nackTimer = setInterval(checkMissing, 750);
    }

    function acceptIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr || tr.state !== 'awaiting-confirm') return;

      const peerSession = peers.get(tr.fromId);
      if (!peerSession) {
        clearIncomingTimers(tr);
        incomingTransfers.delete(transferId);
        refreshPendingConfirmBar();
        updateTransferCard(transferId, {
          label: '连接已断开，传输中断',
          statTone: 'danger',
          barState: 'aborted',
          speedText: '',
          showConfirm: false,
          showCancel: false
        });
        ViApp.toast('发送方已断开连接，无法接收', 'error');
        return;
      }

      tr.state = 'accepted';
      tr.chunks = new Array(tr.totalChunks);
      tr.receivedChunks = 0;
      tr.receivedBytes = 0;
      tr.startedAt = performance.now();
      tr.lastUiAt = 0;
      tr.speedTracker = createSpeedTracker();
      refreshPendingConfirmBar();
      syncTransferWakeLock();

      updateTransferCard(transferId, {
        pct: 0,
        label: '已确认，连接传输中...',
        statTone: '',
        showConfirm: false,
        showCancel: true
      });
      sendControlToPeer(peerSession, { kind: 'file-accept', transferId });
      startAcceptHandshakeGuard(tr);
    }

    function rejectIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr || tr.state !== 'awaiting-confirm') return;
      clearIncomingTimers(tr);
      incomingTransfers.delete(transferId);
      refreshPendingConfirmBar();

      updateTransferCard(transferId, {
        pct: 0,
        label: '已拒绝接收',
        statTone: 'danger',
        barState: 'aborted',
        speedText: '',
        showConfirm: false,
        showCancel: false
      });

      const peerSession = peers.get(tr.fromId);
      if (peerSession) {
        sendControlToPeer(peerSession, { kind: 'file-reject', transferId });
      }
    }

    function cancelIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr) return;
      clearIncomingTimers(tr);
      tr.chunks = null;
      incomingTransfers.delete(transferId);
      refreshPendingConfirmBar();
      syncTransferWakeLock();

      updateTransferCard(transferId, {
        label: '已取消接收',
        statTone: 'danger',
        barState: 'aborted',
        sizeText: ViApp.formatBytes(tr.size),
        speedText: '',
        showConfirm: false,
        showCancel: false
      });

      const peerSession = peers.get(tr.fromId);
      if (peerSession) {
        sendControlToPeer(peerSession, { kind: 'file-reject', transferId, midTransfer: true });
      }
    }

    function cancelOutgoingTransfer(transferId) {
      const tx = outgoingTransfers.get(transferId);
      if (!tx || tx.cancelled) return;
      tx.cancelled = true;
      outgoingTransfers.delete(transferId);
      wakeAllResumeWaiters();
      syncTransferWakeLock();

      tx.peerStates.forEach((ps, peerId) => {
        clearPeerStateTimers(ps);
        if (ps.status === 'pending' || ps.status === 'streaming' || ps.status === 'awaiting-complete') {
          ps.status = 'cancelled';
          const peerSession = peers.get(peerId);
          if (peerSession) {
            sendControlToPeer(peerSession, {
              kind: 'file-cancel',
              transferId,
              isPrivate: tx.isPrivate
            });
          }
        }
      });

      updateTransferCard(transferId, {
        label: '已取消发送',
        statTone: 'danger',
        barState: 'aborted',
        sizeText: ViApp.formatBytes(tx.size),
        speedText: '',
        showCancel: false
      });
    }

    function markPeerTransferDone(tx, ps) {
      if (!ps || ps.status === 'done') return;
      clearPeerStateTimers(ps);
      ps.status = 'done';
      if (!ps.rawElapsedSec) {
        ps.rawElapsedSec = Math.max(0, (performance.now() - ps.startedAt) / 1000);
      }
      refreshOutgoingTransferUI(tx, true);
    }

    function refreshOutgoingTransferUI(tx, force = false) {
      if (unmounted || tx.cancelled) return;
      const now = performance.now();
      if (!force && now - tx.lastUiAt < 50) return;
      tx.lastUiAt = now;

      const totalPeers = tx.peerStates.size;

      if (totalPeers === 1) {
        const ps = tx.peerStates.values().next().value;
        if (ps.status === 'pending') {
          updateTransferCard(tx.transferId, {
            pct: 0,
            label: '等待对方确认接收...',
            statTone: 'pending',
            sizeText: ViApp.formatBytes(tx.size),
            speedText: '',
            showCancel: true
          });
          return;
        }
        if (ps.status === 'streaming' || ps.status === 'awaiting-complete') {
          const pct = ps.status === 'awaiting-complete'
            ? 99
            : (tx.size > 0
              ? Math.min(99, Math.round((ps.sentBytes / tx.size) * 100))
              : Math.min(99, Math.round((ps.sentChunks / Math.max(1, tx.totalChunks)) * 100)));
          if (ps.pausedForSleep) {
            updateTransferCard(tx.transferId, {
              pct,
              label: `暂停发送 ${pct}% · 亮屏或重连后自动续传...`,
              statTone: 'pending',
              sizeText: `${ViApp.formatBytes(ps.sentBytes)} / ${ViApp.formatBytes(tx.size)}`,
              speedText: '',
              showCancel: true
            });
            return;
          }
          updateTransferCard(tx.transferId, {
            pct,
            label: `发送中 ${pct}%`,
            statTone: '',
            sizeText: `${ViApp.formatBytes(ps.sentBytes)} / ${ViApp.formatBytes(tx.size)}`,
            speedText: ps.speedTracker ? ps.speedTracker.getDisplay() : '',
            showCancel: true
          });
          return;
        }
        if (ps.status === 'done') {
          outgoingTransfers.delete(tx.transferId);
          syncTransferWakeLock();
          const speedSummary = formatAvgSpeedLabel(tx.size, ps.rawElapsedSec);
          updateTransferCard(tx.transferId, {
            pct: 100,
            barState: 'done',
            label: `发送完成 · ${speedSummary}`,
            statTone: 'done',
            sizeText: ViApp.formatBytes(tx.size),
            speedText: '',
            showCancel: false,
            blobUrl: tx.localPreviewUrl,
            showDownload: false,
            mime: tx.mime,
            fileName: tx.name
          });
          return;
        }
        if (ps.status === 'rejected') {
          outgoingTransfers.delete(tx.transferId);
          syncTransferWakeLock();
          updateTransferCard(tx.transferId, {
            barState: 'aborted',
            label: ps.rejectedMidTransfer ? '对方已取消接收' : '对方已拒绝接收',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tx.size),
            speedText: '',
            showCancel: false
          });
          return;
        }
        if (ps.status === 'disconnected') {
          outgoingTransfers.delete(tx.transferId);
          syncTransferWakeLock();
          updateTransferCard(tx.transferId, {
            barState: 'aborted',
            label: '连接已断开，传输中断',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tx.size),
            speedText: '',
            showCancel: false
          });
        }
        return;
      }

      // Multi-peer group broadcast
      let pendingCount = 0;
      let streamingCount = 0;
      let doneCount = 0;
      let rejectedCount = 0;
      let disconnectedCount = 0;
      let activeBytesSum = 0;
      let activeChunksSum = 0;
      let streamingBpsSum = 0;
      let singleStreamingPeer = null;
      let doneRawSecSum = 0;

      tx.peerStates.forEach((ps) => {
        if (ps.status === 'pending') {
          pendingCount++;
        } else if (ps.status === 'streaming' || ps.status === 'awaiting-complete') {
          streamingCount++;
          singleStreamingPeer = ps;
          activeBytesSum += ps.sentBytes;
          activeChunksSum += ps.sentChunks;
          streamingBpsSum += ps.speedTracker ? ps.speedTracker.getBps() : 0;
        } else if (ps.status === 'done') {
          doneCount++;
          activeBytesSum += tx.size;
          activeChunksSum += tx.totalChunks;
          doneRawSecSum += ps.rawElapsedSec;
        } else if (ps.status === 'rejected') {
          rejectedCount++;
        } else if (ps.status === 'disconnected') {
          disconnectedCount++;
        }
      });

      if (streamingCount > 0) {
        const participating = Math.max(1, streamingCount + doneCount + pendingCount);
        const pct = tx.size > 0
          ? Math.min(99, Math.round((activeBytesSum / (participating * tx.size)) * 100))
          : Math.min(99, Math.round((activeChunksSum / (participating * Math.max(1, tx.totalChunks))) * 100));

        let speedDisplay = '';
        if (streamingCount === 1 && singleStreamingPeer && singleStreamingPeer.speedTracker) {
          speedDisplay = singleStreamingPeer.speedTracker.getDisplay();
        } else {
          if (!tx.groupSpeedDisplay || now - tx.lastGroupSpeedAt >= 140) {
            tx.lastGroupSpeedAt = now;
            tx.groupSpeedDisplay = `${ViApp.formatBytes(streamingBpsSum)}/s`;
          }
          speedDisplay = tx.groupSpeedDisplay;
        }

        const shownBytes = streamingCount === 1 && singleStreamingPeer
          ? singleStreamingPeer.sentBytes
          : Math.min(tx.size, Math.round(activeBytesSum / Math.max(1, streamingCount + doneCount)));

        updateTransferCard(tx.transferId, {
          pct,
          label: `发送中 ${pct}% (${doneCount}/${participating} 台完成)`,
          statTone: '',
          sizeText: `${ViApp.formatBytes(shownBytes)} / ${ViApp.formatBytes(tx.size)}`,
          speedText: speedDisplay,
          showCancel: true
        });
        return;
      }

      if (pendingCount > 0) {
        const pct = doneCount > 0 ? Math.round((doneCount / (doneCount + pendingCount)) * 100) : 0;
        const label = doneCount > 0
          ? `已发送 ${doneCount} 台，等待其余 ${pendingCount} 台确认...`
          : `等待对方确认接收... (${pendingCount} 台待确认)`;
        updateTransferCard(tx.transferId, {
          pct,
          label,
          statTone: 'pending',
          sizeText: ViApp.formatBytes(tx.size),
          speedText: '',
          showCancel: true
        });
        return;
      }

      outgoingTransfers.delete(tx.transferId);
      syncTransferWakeLock();
      if (doneCount > 0) {
        const avgRawSec = doneRawSecSum / doneCount;
        const speedSummary = formatAvgSpeedLabel(tx.size, avgRawSec);
        const countTag = doneCount === totalPeers ? `${doneCount} 台` : `${doneCount}/${totalPeers} 台接收`;
        updateTransferCard(tx.transferId, {
          pct: 100,
          barState: 'done',
          label: `发送完成 (${countTag}) · ${speedSummary}`,
          statTone: 'done',
          sizeText: ViApp.formatBytes(tx.size),
          speedText: '',
          showCancel: false,
          blobUrl: tx.localPreviewUrl,
          showDownload: false,
          mime: tx.mime,
          fileName: tx.name
        });
        return;
      }

      if (rejectedCount > 0 && disconnectedCount === 0) {
        updateTransferCard(tx.transferId, {
          barState: 'aborted',
          label: '对方已拒绝接收',
          statTone: 'danger',
          sizeText: ViApp.formatBytes(tx.size),
          speedText: '',
          showCancel: false
        });
        return;
      }

      updateTransferCard(tx.transferId, {
        barState: 'aborted',
        label: '连接已断开，传输中断',
        statTone: 'danger',
        sizeText: ViApp.formatBytes(tx.size),
        speedText: '',
        showCancel: false
      });
    }

    function pauseTransfersForPeerSleep(peerId) {
      incomingTransfers.forEach((tr) => {
        if (tr.fromId === peerId) {
          if (tr.state === 'accepted' && !tr.finalized && tr.receivedChunks > 0) {
            pauseIncomingForPeerSleep(tr);
          }
        }
      });
      outgoingTransfers.forEach((tx) => {
        if (tx.cancelled) return;
        const ps = tx.peerStates.get(peerId);
        if (ps && (ps.status === 'streaming' || ps.status === 'awaiting-complete')) {
          ps.pausedForSleep = true;
          if (typeof ps.wakeDrain === 'function') {
            const fn = ps.wakeDrain;
            ps.wakeDrain = null;
            fn();
          }
          if (typeof ps.wakeAck === 'function') {
            const fn = ps.wakeAck;
            ps.wakeAck = null;
            fn();
          }
          refreshOutgoingTransferUI(tx, true);
        }
      });
    }

    function handlePeerDisconnectTransfers(peerId, forceAbort = false) {
      Array.from(incomingTransfers.values()).forEach((tr) => {
        if (tr.fromId === peerId) {
          if (!forceAbort && tr.state === 'accepted' && !tr.finalized && tr.receivedChunks > 0) {
            pauseIncomingForPeerSleep(tr);
            return;
          }
          clearIncomingTimers(tr);
          tr.chunks = null;
          incomingTransfers.delete(tr.transferId);
          updateTransferCard(tr.transferId, {
            barState: 'aborted',
            label: '连接已断开，传输中断',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tr.size),
            speedText: '',
            showConfirm: false,
            showCancel: false
          });
        }
      });
      refreshPendingConfirmBar();

      Array.from(outgoingTransfers.values()).forEach((tx) => {
        const ps = tx.peerStates.get(peerId);
        if (ps && (ps.status === 'pending' || ps.status === 'streaming' || ps.status === 'awaiting-complete')) {
          if (!forceAbort && (ps.status === 'streaming' || ps.status === 'awaiting-complete')) {
            ps.pausedForSleep = true;
            refreshOutgoingTransferUI(tx, true);
            return;
          }
          clearPeerStateTimers(ps);
          ps.status = 'disconnected';
          refreshOutgoingTransferUI(tx, true);
        }
      });
      syncTransferWakeLock();
    }

    function waitForReceiverWindow(peerState, timeoutMs = 2200) {
      return new Promise((resolve) => {
        let done = false;
        const finish = () => {
          if (done) return;
          done = true;
          clearTimeout(timer);
          if (peerState.wakeAck === finish) peerState.wakeAck = null;
          resolve();
        };
        const timer = setTimeout(finish, timeoutMs);
        peerState.wakeAck = finish;
      });
    }

    function readBlobBytes(blob) {
      if (!blob || blob.size === 0) return Promise.resolve(new Uint8Array(0));
      if (typeof blob.arrayBuffer === 'function') {
        return blob.arrayBuffer().then((ab) => new Uint8Array(ab));
      }
      return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          if (reader.result instanceof ArrayBuffer) {
            resolve(new Uint8Array(reader.result));
            return;
          }
          const str = String(reader.result || '');
          const comma = str.indexOf(',');
          resolve(decodeBase64ToUint8(comma >= 0 ? str.slice(comma + 1) : str));
        };
        reader.onerror = reject;
        if (typeof reader.readAsArrayBuffer === 'function') {
          reader.readAsArrayBuffer(blob);
        } else {
          reader.readAsDataURL(blob);
        }
      });
    }

    function waitForDataChannelDrain(peerSession, dc, peerState) {
      if (!dc || dc.readyState !== 'open' || dc.bufferedAmount <= WEBRTC_HIGH_WATER) {
        return Promise.resolve();
      }
      return new Promise((resolve) => {
        let settled = false;
        const done = () => {
          if (settled) return;
          settled = true;
          clearInterval(poll);
          try { if (typeof dc.removeEventListener === 'function') dc.removeEventListener('bufferedamountlow', onLow); } catch (_) {}
          try { if (typeof dc.removeEventListener === 'function') dc.removeEventListener('close', done); } catch (_) {}
          if (peerState && peerState.wakeDrain === done) peerState.wakeDrain = null;
          resolve();
        };
        const onLow = () => {
          if (!dc || dc.readyState !== 'open' || dc.bufferedAmount <= WEBRTC_HIGH_WATER) {
            done();
          }
        };
        if (peerState) peerState.wakeDrain = done;
        try {
          if (typeof dc.addEventListener === 'function') {
            dc.addEventListener('bufferedamountlow', onLow);
            dc.addEventListener('close', done);
          }
        } catch (_) {}
        const poll = setInterval(() => {
          if (!dc || dc.readyState !== 'open' || peerSession.dc !== dc || dc.bufferedAmount <= WEBRTC_LOW_WATER) {
            done();
          }
        }, 12);
      });
    }

    async function retransmitMissingChunks(tx, peerSession, indices) {
      if (unmounted || tx.cancelled || !Array.isArray(indices)) return;
      if (peerSession.mode === 'webrtc') {
        closePeerWebRTC(peerSession);
        renderPeerLists();
        updateChatHeader();
      }
      for (const idx of indices) {
        if (unmounted || tx.cancelled || !peers.has(peerSession.id)) return;
        const i = Number(idx);
        if (!Number.isInteger(i) || i < 0 || i >= tx.totalChunks) continue;
        try {
          const slice = tx.file.slice(i * tx.chunkSize, (i + 1) * tx.chunkSize);
          const bytes = await readBlobBytes(slice);
          wsSend({
            type: 'relay-data',
            to: peerSession.id,
            payload: {
              kind: 'file-chunk',
              transferId: tx.transferId,
              index: i,
              data: uint8ToBase64(bytes),
              byteLen: bytes.byteLength
            }
          }, true);
        } catch (_) {
          return;
        }
      }
      sendControlToPeer(peerSession, {
        kind: 'file-end',
        transferId: tx.transferId,
        totalChunks: tx.totalChunks
      });
    }

    // Holds an in-flight sender loop paused during mobile screen-off / Wi-Fi blip and auto-resumes when online
    function waitForPeerAndSignalingResume(tx, peerId, peerState, maxWaitMs = MOBILE_SLEEP_RESUME_MS) {
      if (unmounted || tx.cancelled) return Promise.resolve(null);
      const existing = peers.get(peerId);
      if (existing && ws && ws.readyState === WebSocket.OPEN) {
        return Promise.resolve(existing);
      }
      peerState.pausedForSleep = true;
      refreshOutgoingTransferUI(tx, true);

      return new Promise((resolve) => {
        let settled = false;
        const started = Date.now();
        let lastRepairAt = 0;

        const finish = (val) => {
          if (settled) return;
          settled = true;
          clearInterval(poll);
          resolve(val);
        };

        const check = () => {
          if (settled) return;
          if (unmounted || tx.cancelled || (peerState.status !== 'streaming' && peerState.status !== 'awaiting-complete')) {
            finish(null);
            return;
          }
          if (Date.now() - started >= maxWaitMs) {
            finish(null);
            return;
          }
          const wsOpen = Boolean(ws && ws.readyState === WebSocket.OPEN);
          if (!wsOpen) {
            if ((!ws || ws.readyState === WebSocket.CLOSED) && !reconnectTimer &&
                (typeof document === 'undefined' || document.visibilityState !== 'hidden')) {
              connectSignaling();
            }
            return;
          }
          const livePeer = peers.get(peerId);
          if (livePeer) {
            finish(livePeer);
            return;
          }
          if (Date.now() - lastRepairAt >= 2000) {
            lastRepairAt = Date.now();
            wsSend({ type: 'pair-request', to: peerId, via: 'resume', silent: true }, false);
          }
        };

        resumeWaiters.push(check);
        const poll = setInterval(check, 600);
        check();
      });
    }

    // Queries the receiver for its exact contiguous chunk offset so mobile wake-up never drops or re-sends early chunks
    function syncReceiverResumeOffset(tx, peerSession, peerState, timeoutMs = 1500) {
      if (unmounted || tx.cancelled || !peerSession) return Promise.resolve(null);
      return new Promise((resolve) => {
        let done = false;
        const finish = (info) => {
          if (done) return;
          done = true;
          clearTimeout(timer);
          if (peerState.wakeResumeSync === finish) peerState.wakeResumeSync = null;
          resolve(info);
        };
        peerState.wakeResumeSync = finish;
        const timer = setTimeout(() => finish(null), timeoutMs);
        sendControlToPeer(peerSession, {
          kind: 'file-resume-sync',
          transferId: tx.transferId,
          totalChunks: tx.totalChunks
        });
      });
    }

    async function streamTransferToPeer(tx, initialPeerSession, peerState) {
      const peerId = initialPeerSession.id;
      let peerSession = initialPeerSession;
      let forceRelay = false;
      let watchdogArmed = false;
      let blackholeTriggered = false;
      let lastSentTransport = 'relay';

      const armFirstAckWatchdog = () => {
        if (watchdogArmed || peerState.watchdogTimer) return;
        watchdogArmed = true;
        // Parallel non-blocking watchdog: ZERO pause on healthy WebRTC, auto-falls back to WS relay in 3.2s if DataChannel is a blackhole
        peerState.watchdogTimer = setTimeout(() => {
          peerState.watchdogTimer = null;
          if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
          if (peerState.ackedChunks === 0 && !forceRelay) {
            blackholeTriggered = true;
            forceRelay = true;
            closePeerWebRTC(peerSession);
            renderPeerLists();
            updateChatHeader();
            if (typeof peerState.wakeDrain === 'function') {
              const fn = peerState.wakeDrain;
              peerState.wakeDrain = null;
              fn();
            }
          }
        }, 3200);
      };

      // Handles mobile screen-off / network pause mid-transfer and rewinds to receiver's exact contiguous chunk offset
      const recoverFromMobileSleepOrDrop = async () => {
        if (peerState.watchdogTimer) {
          clearTimeout(peerState.watchdogTimer);
          peerState.watchdogTimer = null;
        }
        watchdogArmed = false;
        const restoredPeer = await waitForPeerAndSignalingResume(tx, peerId, peerState);
        if (!restoredPeer || unmounted || tx.cancelled || peerState.status !== 'streaming') {
          if (!unmounted && !tx.cancelled && peerState.status === 'streaming') {
            peerState.status = 'disconnected';
            refreshOutgoingTransferUI(tx, true);
          }
          return null;
        }
        peerSession = restoredPeer;
        peerSession.rtcRetryCount = 0;
        ensureWebRTCConnected(peerSession, true);

        const syncInfo = await syncReceiverResumeOffset(tx, peerSession, peerState, 1600);
        if (unmounted || tx.cancelled || peerState.status !== 'streaming') return null;
        if (syncInfo && syncInfo.completed) {
          peerState.pausedForSleep = false;
          markPeerTransferDone(tx, peerState);
          return null;
        }
        if (syncInfo && syncInfo.aborted) {
          peerState.pausedForSleep = false;
          peerState.status = 'disconnected';
          refreshOutgoingTransferUI(tx, true);
          return null;
        }

        const resumeChunk = (syncInfo && Number.isInteger(syncInfo.contiguousChunks) && syncInfo.contiguousChunks >= 0)
          ? Math.min(tx.totalChunks, syncInfo.contiguousChunks)
          : Math.min(tx.totalChunks, Math.max(0, peerState.ackedChunks));

        peerState.pausedForSleep = false;
        peerState.ackedChunks = resumeChunk;
        peerState.sentChunks = resumeChunk;
        peerState.sentBytes = Math.min(tx.size, resumeChunk * tx.chunkSize);
        forceRelay = false; // Re-allow upgraded WebRTC P2P binary channel as soon as it opens
        refreshOutgoingTransferUI(tx, true);
        return resumeChunk;
      };

      let chunkIdx = 0;
      let prefetchedBlock = null; // { startChunk, endChunk, promise }

      const readChunkSlab = (startChunk) => {
        const endChunk = Math.min(tx.totalChunks, startChunk + BLOCK_READ_CHUNKS);
        const bStart = startChunk * tx.chunkSize;
        const bEnd = Math.min(tx.size, endChunk * tx.chunkSize);
        const prom = readBlobBytes(tx.file.slice(bStart, bEnd));
        prom.catch(() => {});
        return { startChunk, endChunk, promise: prom };
      };

      while (chunkIdx < tx.totalChunks) {
        if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
        peerSession = peers.get(peerId) || null;
        if (!peerSession || (!peerSession.dc || peerSession.dc.readyState !== 'open') && (!ws || ws.readyState !== WebSocket.OPEN)) {
          prefetchedBlock = null;
          const resumedIdx = await recoverFromMobileSleepOrDrop();
          if (resumedIdx === null) return;
          chunkIdx = resumedIdx;
          if (chunkIdx >= tx.totalChunks) break;
        }

        if (blackholeTriggered) {
          blackholeTriggered = false;
          prefetchedBlock = null;
          chunkIdx = peerState.ackedChunks;
          peerState.sentChunks = chunkIdx;
          peerState.sentBytes = Math.min(tx.size, chunkIdx * tx.chunkSize);
        }

        // Consume prefetched 3.84 MiB disk slab if aligned, else read immediately
        let activeSlab;
        if (prefetchedBlock && prefetchedBlock.startChunk === chunkIdx) {
          activeSlab = prefetchedBlock;
          prefetchedBlock = null;
        } else {
          activeSlab = readChunkSlab(chunkIdx);
        }
        const blockEndChunk = activeSlab.endChunk;

        let blockBytes;
        try {
          blockBytes = await activeSlab.promise;
        } catch (_) {
          if (unmounted || tx.cancelled) return;
          clearPeerStateTimers(peerState);
          peerState.status = 'cancelled';
          if (peers.has(peerId)) {
            sendControlToPeer(peers.get(peerId), { kind: 'file-cancel', transferId: tx.transferId });
          }
          outgoingTransfers.delete(tx.transferId);
          syncTransferWakeLock();
          updateTransferCard(tx.transferId, {
            barState: 'aborted',
            label: '读取本地文件失败，已中止',
            statTone: 'danger',
            sizeText: ViApp.formatBytes(tx.size),
            speedText: '',
            showCancel: false
          });
          return;
        }

        // Double-buffer prefetch: start reading the NEXT 3.84 MiB slab from disk while NIC streams this slab!
        if (blockEndChunk < tx.totalChunks) {
          prefetchedBlock = readChunkSlab(blockEndChunk);
        }

        let needSleepResume = false;
        let i = chunkIdx;
        while (i < blockEndChunk) {
          if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
          peerSession = peers.get(peerId) || null;
          if (!peerSession) {
            needSleepResume = true;
            break;
          }
          if (blackholeTriggered) break;

          const canUseWebRTC = !forceRelay && Boolean(peerSession.dc && peerSession.dc.readyState === 'open');
          if (canUseWebRTC) {
            if (peerSession.dc.bufferedAmount > WEBRTC_HIGH_WATER) {
              await waitForDataChannelDrain(peerSession, peerSession.dc, peerState);
              if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
              if (blackholeTriggered) break;
              if (!peers.has(peerId)) {
                needSleepResume = true;
                break;
              }
            }
          } else if (i - peerState.ackedChunks >= RELAY_WINDOW_CHUNKS) {
            // Sliding-window flow control needed only on WebSocket relay path
            await waitForReceiverWindow(peerState, 2200);
            if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
            if (!peers.has(peerId) || (!ws || ws.readyState !== WebSocket.OPEN)) {
              needSleepResume = true;
              break;
            }
          }

          // When WebRTC negotiated >= 256 KiB SCTP maxMessageSize (Chromium / Edge / Firefox),
          // pack up to 4 contiguous 60 KiB chunks (240 KiB) into a single zero-copy SCTP super-frame!
          const rawMax = Number(peerSession.pc?.sctp?.maxMessageSize);
          const sctpMax = Number.isFinite(rawMax) && rawMax > 0 ? rawMax : 65536;
          const maxBatch = (canUseWebRTC && sctpMax >= 11 + tx.idBytes.length + MAX_SCTP_BATCH_CHUNKS * tx.chunkSize)
            ? Math.min(MAX_SCTP_BATCH_CHUNKS, blockEndChunk - i)
            : 1;

          const relStart = (i - chunkIdx) * tx.chunkSize;
          const relEnd = Math.min(blockBytes.byteLength, relStart + maxBatch * tx.chunkSize);
          const payloadView = blockBytes.subarray(relStart, relEnd);

          let usedTransport = 'relay';
          let sentCount = 1;
          const fastRes = trySendWebRTCBinaryChunk(peerSession, tx, i, payloadView, forceRelay, maxBatch);
          if (fastRes === 'sent') {
            usedTransport = 'webrtc';
            sentCount = maxBatch;
          } else {
            const singleEnd = Math.min(blockBytes.byteLength, relStart + tx.chunkSize);
            const singleBytes = blockBytes.subarray(relStart, singleEnd);
            try {
              usedTransport = await sendBinaryOrRelayChunk(peerSession, tx, i, singleBytes, forceRelay, peerState);
            } catch (_) {
              if (unmounted || tx.cancelled) return;
              needSleepResume = true;
              break;
            }
          }

          const sentByteLen = sentCount === maxBatch
            ? payloadView.byteLength
            : Math.min(blockBytes.byteLength - relStart, tx.chunkSize);

          if (peerState.pausedForSleep) {
            peerState.pausedForSleep = false;
          }
          lastSentTransport = usedTransport;
          if (usedTransport === 'webrtc') {
            armFirstAckWatchdog();
          } else if (ws && ws.bufferedAmount > 512 * 1024) {
            await new Promise((r) => setTimeout(r, 12));
          }

          i += sentCount;
          peerState.sentChunks = i;
          peerState.sentBytes = Math.min(tx.size, peerState.sentBytes + sentByteLen);
          peerState.speedTracker.record(sentByteLen);
          refreshOutgoingTransferUI(tx, i === sentCount || i >= tx.totalChunks);
        }

        if (needSleepResume) {
          prefetchedBlock = null;
          const resumedIdx = await recoverFromMobileSleepOrDrop();
          if (resumedIdx === null) return;
          chunkIdx = resumedIdx;
          continue;
        }

        if (!blackholeTriggered) {
          chunkIdx = blockEndChunk;
        }
      }

      if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
      peerSession = peers.get(peerId) || null;
      if (!peerSession) {
        const resumedIdx = await recoverFromMobileSleepOrDrop();
        if (resumedIdx === null) return;
        peerSession = peers.get(peerId);
        if (!peerSession) return;
      }

      // If WebRTC sent the payload but still has 0 ACKs at EOF (e.g. small <1.9MB file sent into a blackholed DataChannel),
      // wait briefly for first ACK and seamlessly rewind over WebSocket relay if DataChannel was dead!
      if (lastSentTransport === 'webrtc' && peerState.ackedChunks === 0 && tx.totalChunks > 0 && !forceRelay) {
        await waitForReceiverWindow(peerState, 1800);
        if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
        if (peerState.ackedChunks === 0 && peerState.status === 'streaming') {
          forceRelay = true;
          closePeerWebRTC(peerSession);
          renderPeerLists();
          updateChatHeader();
          peerState.sentChunks = 0;
          peerState.sentBytes = 0;
          for (let rIdx = 0; rIdx < tx.totalChunks; rIdx++) {
            if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
            const slice = tx.file.slice(rIdx * tx.chunkSize, (rIdx + 1) * tx.chunkSize);
            const bytes = await readBlobBytes(slice);
            try {
              await sendBinaryOrRelayChunk(peerSession, tx, rIdx, bytes, true);
            } catch (_) {
              const resumedIdx = await recoverFromMobileSleepOrDrop();
              if (resumedIdx === null) return;
              rIdx = resumedIdx - 1;
              continue;
            }
            peerState.sentChunks = rIdx + 1;
            peerState.sentBytes = Math.min(tx.size, peerState.sentBytes + bytes.byteLength);
            peerState.speedTracker.record(bytes.byteLength);
          }
          lastSentTransport = 'relay';
        }
      }

      if (peerState.watchdogTimer) {
        clearTimeout(peerState.watchdogTimer);
        peerState.watchdogTimer = null;
      }

      peerState.rawElapsedSec = Math.max(0, (performance.now() - peerState.startedAt) / 1000);
      peerState.status = 'awaiting-complete';
      refreshOutgoingTransferUI(tx, true);

      const eofMsg = {
        kind: 'file-end',
        transferId: tx.transferId,
        totalChunks: tx.totalChunks
      };

      // Send file-end in-order over ordered WebRTC DataChannel first so EOF never overtakes queued SCTP binary frames!
      if (lastSentTransport === 'webrtc' && peerSession.dc && peerSession.dc.readyState === 'open') {
        try {
          peerSession.dc.send(JSON.stringify(eofMsg));
          peerState.dcBackupEndTimer = setTimeout(() => {
            peerState.dcBackupEndTimer = null;
            if (!unmounted && !tx.cancelled && peerState.status === 'awaiting-complete' && peers.has(peerSession.id)) {
              sendControlToPeer(peerSession, eofMsg);
            }
          }, 900);
        } catch (_) {
          sendControlToPeer(peerSession, eofMsg);
        }
      } else {
        sendControlToPeer(peerSession, eofMsg);
      }

      peerState.completeFallbackTimer = setTimeout(() => {
        if (unmounted || tx.cancelled || peerState.status !== 'awaiting-complete') return;
        markPeerTransferDone(tx, peerState);
      }, 6500);
    }

    // Shared zero-copy incoming chunk processor used by both binary ArrayBuffer WebRTC frames and Base64 WS fallback frames
    function ingestIncomingChunkBytes(fromId, rawTransferId, idx, bytes, alreadySanitized = false) {
      const transferId = alreadySanitized ? rawTransferId : sanitizeTransferId(rawTransferId);
      const tr = incomingTransfers.get(transferId);
      if (!tr || tr.fromId !== fromId || tr.state !== 'accepted' || !tr.chunks) return;

      if (tr.acceptRetryTimer) {
        clearInterval(tr.acceptRetryTimer);
        tr.acceptRetryTimer = null;
      }
      if (tr.sleepHoldTimer) {
        clearTimeout(tr.sleepHoldTimer);
        tr.sleepHoldTimer = null;
      }
      tr.nackRounds = 0;

      if (!Number.isInteger(idx) || idx < 0 || idx >= tr.totalChunks) return;
      if (tr.chunks[idx] instanceof Uint8Array) return;

      tr.chunks[idx] = bytes;
      tr.receivedChunks++;
      tr.receivedBytes = tr.size > 0
        ? Math.min(tr.size, tr.receivedBytes + bytes.byteLength)
        : tr.receivedBytes + bytes.byteLength;
      tr.speedTracker.record(bytes.byteLength);

      const p = peers.get(fromId);
      if (p && (tr.receivedChunks === 1 || tr.receivedChunks % ACK_EVERY_CHUNKS === 0 || tr.receivedChunks === tr.totalChunks)) {
        sendFastAckToPeer(p, {
          kind: 'file-ack',
          transferId,
          receivedChunks: tr.receivedChunks
        });
      }

      const now = performance.now();
      if (tr.receivedChunks === 1 || tr.receivedChunks === tr.totalChunks || now - tr.lastUiAt >= 60) {
        tr.lastUiAt = now;
        const pct = tr.size > 0
          ? Math.min(99, Math.round((tr.receivedBytes / tr.size) * 100))
          : Math.min(99, Math.round((tr.receivedChunks / Math.max(1, tr.totalChunks)) * 100));
        updateTransferCard(transferId, {
          pct,
          label: `接收中 ${pct}%`,
          statTone: '',
          sizeText: `${ViApp.formatBytes(tr.receivedBytes)} / ${ViApp.formatBytes(tr.size)}`,
          speedText: tr.speedTracker.getDisplay()
        });
      }

      if (tr.eofReceived && tr.receivedChunks >= tr.totalChunks) {
        finalizeIncomingTransfer(tr);
      }
    }

    function handlePeerPayload(fromId, data) {
      if (!data || typeof data !== 'object') return;
      if (data._cid && data.kind !== 'file-chunk') {
        if (rememberCtrlId(`${fromId}:${data._cid}`)) return;
      }

      const wasNewPeer = !peers.has(fromId);
      const p = ensurePeerSession(fromId);
      if (wasNewPeer) {
        persistSessionState(false);
        renderPeerLists();
      }
      const scope = data.isPrivate ? 'private' : 'all';

      if (data.kind === 'text') {
        const msgText = String(data.text ?? '');
        if ((currentChat !== 'all' && currentChat !== fromId) || isMobilePeersPaneActive()) {
          p.unread++;
          recalcUnreadAll();
          renderPeerLists();
          if (data.isPrivate) {
            ViApp.toast(`收到来自 ${p.nickname} 的单独消息`, 'info');
          }
        }
        appendTextBubble({
          scope,
          peerId: fromId,
          dir: 'received',
          sender: p.nickname,
          text: msgText
        });
        return;
      }

      if (data.kind === 'file-offer') {
        const transferId = sanitizeTransferId(data.transferId);
        if (!transferId || incomingTransfers.has(transferId) || document.getElementById(`p2pCard_${transferId}`)) {
          return;
        }

        const fileName = String(data.name || '未命名文件').slice(0, 260);
        const fileSize = Math.max(0, Number(data.size) || 0);
        const fileMime = String(data.mime || 'application/octet-stream').slice(0, 120);
        const rawChunks = Number(data.totalChunks);
        const totalChunks = fileSize === 0
          ? 0
          : Math.max(1, Math.floor(rawChunks || Math.ceil(fileSize / CHUNK_SIZE) || 1));

        if (totalChunks > MAX_TOTAL_CHUNKS) {
          sendControlToPeer(p, { kind: 'file-reject', transferId });
          return;
        }

        if ((currentChat !== 'all' && currentChat !== fromId) || isMobilePeersPaneActive()) {
          p.unread++;
          recalcUnreadAll();
          renderPeerLists();
        }

        if (!confirmBeforeReceive) {
          const tr = {
            transferId,
            fromId,
            scope,
            name: fileName,
            size: fileSize,
            mime: fileMime,
            totalChunks,
            state: 'accepted',
            chunks: new Array(totalChunks),
            receivedChunks: 0,
            receivedBytes: 0,
            eofReceived: false,
            finalized: false,
            nackRounds: 0,
            acceptRetryTimer: null,
            nackTimer: null,
            sleepHoldTimer: null,
            startedAt: performance.now(),
            lastUiAt: 0,
            speedTracker: createSpeedTracker()
          };
          incomingTransfers.set(transferId, tr);
          syncTransferWakeLock();
          appendFileBubble({
            scope,
            peerId: fromId,
            dir: 'received',
            sender: p.nickname,
            transferId,
            name: fileName,
            size: fileSize,
            opts: {
              mime: fileMime,
              initialStatus: '准备接收...',
              showConfirmActions: false,
              showCancel: true,
              onCancel: () => cancelIncomingTransfer(transferId)
            }
          });
          sendControlToPeer(p, { kind: 'file-accept', transferId });
          startAcceptHandshakeGuard(tr);
        } else {
          incomingTransfers.set(transferId, {
            transferId,
            fromId,
            scope,
            name: fileName,
            size: fileSize,
            mime: fileMime,
            totalChunks,
            state: 'awaiting-confirm',
            chunks: null,
            receivedChunks: 0,
            receivedBytes: 0,
            eofReceived: false,
            finalized: false,
            nackRounds: 0,
            acceptRetryTimer: null,
            nackTimer: null,
            sleepHoldTimer: null,
            startedAt: 0,
            lastUiAt: 0,
            speedTracker: null
          });
          appendFileBubble({
            scope,
            peerId: fromId,
            dir: 'received',
            sender: p.nickname,
            transferId,
            name: fileName,
            size: fileSize,
            opts: {
              mime: fileMime,
              initialStatus: '等待您确认是否接收',
              statTone: 'pending',
              showConfirmActions: true,
              showCancel: false,
              onAccept: () => acceptIncomingTransfer(transferId),
              onReject: () => rejectIncomingTransfer(transferId),
              onCancel: () => cancelIncomingTransfer(transferId)
            }
          });
          refreshPendingConfirmBar();
          ViApp.toast(`${p.nickname} 请求发送文件: ${fileName} (${ViApp.formatBytes(fileSize)})`, 'info');
        }
        return;
      }

      if (data.kind === 'file-accept') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState) return;
        if (peerState.status === 'awaiting-complete') {
          sendControlToPeer(p, { kind: 'file-end', transferId, totalChunks: tx.totalChunks });
          return;
        }
        if (peerState.status !== 'pending') return;

        peerState.status = 'streaming';
        peerState.pausedForSleep = false;
        peerState.sentChunks = 0;
        peerState.sentBytes = 0;
        peerState.ackedChunks = 0;
        peerState.startedAt = performance.now();
        peerState.speedTracker = createSpeedTracker();
        syncTransferWakeLock();
        refreshOutgoingTransferUI(tx, true);
        streamTransferToPeer(tx, p, peerState);
        return;
      }

      if (data.kind === 'file-resume-sync') {
        const transferId = sanitizeTransferId(data.transferId);
        if (!transferId) return;
        if (completedIncomingIds.has(transferId)) {
          sendControlToPeer(p, {
            kind: 'file-resume-state',
            transferId,
            completed: true
          });
          return;
        }
        const tr = incomingTransfers.get(transferId);
        if (!tr || tr.fromId !== fromId) {
          sendControlToPeer(p, {
            kind: 'file-resume-state',
            transferId,
            aborted: true
          });
          return;
        }
        if (tr.sleepHoldTimer) {
          clearTimeout(tr.sleepHoldTimer);
          tr.sleepHoldTimer = null;
        }
        tr.nackRounds = 0;
        sendControlToPeer(p, {
          kind: 'file-resume-state',
          transferId,
          awaitingConfirm: tr.state === 'awaiting-confirm',
          contiguousChunks: tr.state === 'accepted' ? computeContiguousChunks(tr) : 0,
          receivedChunks: tr.receivedChunks
        });
        return;
      }

      if (data.kind === 'file-resume-state') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState) return;
        if (data.completed) {
          markPeerTransferDone(tx, peerState);
          return;
        }
        if (typeof peerState.wakeResumeSync === 'function') {
          const fn = peerState.wakeResumeSync;
          peerState.wakeResumeSync = null;
          fn(data);
        } else if (Number.isInteger(data.contiguousChunks) && data.contiguousChunks > peerState.ackedChunks) {
          peerState.ackedChunks = data.contiguousChunks;
          if (typeof peerState.wakeAck === 'function') {
            const fn = peerState.wakeAck;
            peerState.wakeAck = null;
            fn();
          }
        }
        return;
      }

      if (data.kind === 'file-ack') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState) return;
        const acked = Math.max(0, Number(data.receivedChunks) || 0);
        if (acked > peerState.ackedChunks) {
          peerState.ackedChunks = acked;
          if (peerState.watchdogTimer) {
            clearTimeout(peerState.watchdogTimer);
            peerState.watchdogTimer = null;
          }
        }
        if (typeof peerState.wakeAck === 'function' && peerState.sentChunks - peerState.ackedChunks < RELAY_WINDOW_CHUNKS) {
          const fn = peerState.wakeAck;
          peerState.wakeAck = null;
          fn();
        }
        return;
      }

      if (data.kind === 'file-nack') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState || (peerState.status !== 'streaming' && peerState.status !== 'awaiting-complete')) return;
        retransmitMissingChunks(tx, p, data.missing);
        return;
      }

      if (data.kind === 'file-complete') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState) return;
        markPeerTransferDone(tx, peerState);
        return;
      }

      if (data.kind === 'file-reject') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState || (peerState.status !== 'pending' && peerState.status !== 'streaming' && peerState.status !== 'awaiting-complete')) return;

        clearPeerStateTimers(peerState);
        peerState.status = 'rejected';
        peerState.rejectedMidTransfer = Boolean(data.midTransfer);
        refreshOutgoingTransferUI(tx, true);
        return;
      }

      if (data.kind === 'file-cancel') {
        const transferId = sanitizeTransferId(data.transferId);
        const tr = incomingTransfers.get(transferId);
        if (tr && tr.fromId !== fromId) return;
        const sizeBytes = tr ? tr.size : undefined;
        if (tr) {
          clearIncomingTimers(tr);
          tr.chunks = null;
          incomingTransfers.delete(transferId);
          refreshPendingConfirmBar();
          syncTransferWakeLock();
        }
        if (tr || document.getElementById(`p2pCard_${transferId}`)) {
          updateTransferCard(transferId, {
            barState: 'aborted',
            label: '对方已取消发送',
            statTone: 'danger',
            sizeText: sizeBytes !== undefined ? ViApp.formatBytes(sizeBytes) : undefined,
            speedText: '',
            showConfirm: false,
            showCancel: false
          });
        }
        return;
      }

      if (data.kind === 'file-chunk') {
        const idx = Number(data.index);
        let bytes;
        try {
          bytes = decodeBase64ToUint8(data.data);
        } catch (_) {
          return;
        }
        ingestIncomingChunkBytes(fromId, data.transferId, idx, bytes);
        return;
      }

      if (data.kind === 'file-end') {
        const transferId = sanitizeTransferId(data.transferId);
        const tr = incomingTransfers.get(transferId);
        if (!tr || tr.fromId !== fromId || tr.state !== 'accepted' || !tr.chunks) return;

        tr.eofReceived = true;
        if (tr.receivedChunks >= tr.totalChunks) {
          finalizeIncomingTransfer(tr);
        } else {
          scheduleMissingChunksRecovery(tr);
        }
      }
    }

    function dispatchTextToTargets(targets, text, isPrivate, explicitPeerId = '') {
      const pkt = { kind: 'text', text, isPrivate };
      targets.forEach((t) => sendControlToPeer(t, pkt));
      const singlePeer = isPrivate ? targets[0] : (targets.length === 1 ? targets[0] : null);
      appendTextBubble({
        scope: isPrivate ? 'private' : 'all',
        peerId: isPrivate ? (explicitPeerId || targets[0].id) : (singlePeer ? singlePeer.id : ''),
        dir: 'sent',
        sender: '我',
        targetNickname: isPrivate && singlePeer ? singlePeer.nickname : '',
        text
      });
    }

    function dispatchFilesToTargets(targets, files, isPrivate, explicitPeerId = '') {
      const scope = isPrivate ? 'private' : 'all';
      const singlePeer = isPrivate ? targets[0] : (targets.length === 1 ? targets[0] : null);
      const singlePeerId = isPrivate ? (explicitPeerId || targets[0].id) : (singlePeer ? singlePeer.id : '');

      for (const file of files) {
        const transferId = `t_${Date.now().toString(36)}_${randomHex(4)}`;
        const mime = file.type || 'application/octet-stream';
        const totalChunks = file.size === 0 ? 0 : Math.max(1, Math.ceil(file.size / CHUNK_SIZE));
        const localPreviewUrl = mime.startsWith('image/') ? URL.createObjectURL(file) : '';
        if (localPreviewUrl) blobUrls.push(localPreviewUrl);

        const peerStates = new Map();
        targets.forEach((t) => {
          peerStates.set(t.id, {
            peerId: t.id,
            status: 'pending',
            pausedForSleep: false,
            sentChunks: 0,
            sentBytes: 0,
            ackedChunks: 0,
            wakeAck: null,
            wakeDrain: null,
            wakeResumeSync: null,
            watchdogTimer: null,
            dcBackupEndTimer: null,
            completeFallbackTimer: null,
            startedAt: 0,
            rawElapsedSec: 0,
            rejectedMidTransfer: false,
            speedTracker: null
          });
        });

        const idBytes = encodeTransferIdBytes(transferId);
        const tx = {
          transferId,
          idBytes,
          frameScratch: buildTransferFrameScratch(idBytes, CHUNK_SIZE * MAX_SCTP_BATCH_CHUNKS),
          file,
          name: file.name,
          size: file.size,
          mime,
          chunkSize: CHUNK_SIZE,
          totalChunks,
          isPrivate,
          localPreviewUrl,
          cancelled: false,
          lastUiAt: 0,
          lastGroupSpeedAt: 0,
          groupSpeedDisplay: '',
          peerStates
        };
        outgoingTransfers.set(transferId, tx);
        syncTransferWakeLock();

        const initialLabel = targets.length > 1
          ? `等待对方确认接收... (${targets.length} 台待确认)`
          : '等待对方确认接收...';

        appendFileBubble({
          scope,
          peerId: singlePeerId,
          dir: 'sent',
          sender: '我',
          targetNickname: isPrivate && singlePeer ? singlePeer.nickname : '',
          transferId,
          name: file.name,
          size: file.size,
          opts: {
            mime,
            initialStatus: initialLabel,
            statTone: 'pending',
            showCancel: true,
            onCancel: () => cancelOutgoingTransfer(transferId)
          }
        });

        const offerPkt = {
          kind: 'file-offer',
          transferId,
          name: file.name,
          size: file.size,
          mime,
          totalChunks,
          isPrivate
        };
        targets.forEach((t) => {
          if (t.mode !== 'webrtc') {
            t.rtcRetryCount = 0;
            ensureWebRTCConnected(t, true);
          }
          sendControlToPeer(t, offerPkt);
        });
      }
    }

    // Resolves target(s) for sending, including auto-pairing if user typed a 6-digit ID in #p2pPeerInput
    // without clicking "连接", or if only 1 nearby LAN device exists when 0 peers are paired.
    function resolveOrQueueSend(payloadItem, overridePeerId = '') {
      if (overridePeerId && /^\d{6}$/.test(overridePeerId) && overridePeerId !== myId) {
        if (peers.has(overridePeerId)) {
          selectChat(overridePeerId);
          return { targets: [peers.get(overridePeerId)], isPrivate: true, peerId: overridePeerId };
        }
        queueDirectSendAndPair(overridePeerId, payloadItem, 'lan');
        return null;
      }

      const peerInpEl = document.getElementById('p2pPeerInput');
      const pendingTypedId = peerInpEl ? ViApp.parsePinInput(peerInpEl.value, 6) : '';
      if (pendingTypedId.length === 6 && pendingTypedId !== myId && !peers.has(pendingTypedId)) {
        peerInpEl.value = '';
        queueDirectSendAndPair(pendingTypedId, payloadItem, 'manual');
        return null;
      }

      if (currentChat !== 'all') {
        const single = peers.get(currentChat);
        if (single) {
          if (peerInpEl && pendingTypedId === currentChat) peerInpEl.value = '';
          return { targets: [single], isPrivate: true, peerId: currentChat };
        }
        // Selected peer temporarily reconnecting or LAN-visible: auto-repair & send!
        if (/^\d{6}$/.test(currentChat) && currentChat !== myId) {
          queueDirectSendAndPair(currentChat, payloadItem, 'resume');
          return null;
        }
      }

      if (peers.size === 0) {
        const unpairedLan = lanPeers.filter((lp) => lp.id !== myId && !peers.has(lp.id));
        if (unpairedLan.length === 1) {
          queueDirectSendAndPair(unpairedLan[0].id, payloadItem, 'lan');
          return null;
        }
        ViApp.toast('请先连接至少一台设备（点击左侧设备、扫码配对或输入对方 6 位 ID）', 'error');
        return null;
      }

      return { targets: Array.from(peers.values()), isPrivate: false, peerId: '' };
    }

    function sendText() {
      const inp = document.getElementById('p2pTextInput');
      const text = inp.value.trim();
      if (!text) return;

      const resolved = resolveOrQueueSend({ kind: 'text', text });
      inp.value = '';
      inp.style.height = 'auto';
      if (!resolved) return;

      dispatchTextToTargets(resolved.targets, text, resolved.isPrivate, resolved.peerId);
    }

    function sendFiles(files, overridePeerId = '') {
      const fileList = Array.from(files || []);
      if (!fileList.length) return;
      const resolved = resolveOrQueueSend({ kind: 'files', files: fileList }, overridePeerId);
      if (!resolved) return;

      dispatchFilesToTargets(resolved.targets, fileList, resolved.isPrivate, resolved.peerId);
    }

    function blobToBase64(blob) {
      if (!blob || blob.size === 0) return Promise.resolve('');
      return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          const res = String(reader.result || '');
          const comma = res.indexOf(',');
          resolve(comma >= 0 ? res.slice(comma + 1) : res);
        };
        reader.onerror = reject;
        reader.readAsDataURL(blob);
      });
    }

    // Pre-hydrate saved peers & selected chat from sessionStorage BEFORE first render so page refresh has zero UI flicker
    const preSavedPeers = loadSavedPeersFromSession(myId);
    preSavedPeers.forEach((sp) => {
      ensurePeerSession(sp.id, sp.nickname);
    });
    const preSavedChat = safeSessionGet(SAVED_CHAT_KEY) || '';
    if (preSavedChat && preSavedChat !== 'all' && peers.has(preSavedChat)) {
      currentChat = preSavedChat;
    }

    // Persistent delegated event handling on #p2pPeersList (immune to renderPeerLists DOM re-renders!)
    const peersListEl = document.getElementById('p2pPeersList');
    const fInput = document.getElementById('p2pFileInput');

    function findAncestorAttr(startEl, attrName, boundaryEl) {
      let cur = startEl;
      while (cur && cur !== boundaryEl && cur.nodeType === 1) {
        if (cur.hasAttribute && cur.hasAttribute(attrName)) {
          return { el: cur, val: cur.getAttribute(attrName) || '' };
        }
        cur = cur.parentElement;
      }
      return null;
    }

    peersListEl.addEventListener('click', (e) => {
      const directFileHit = findAncestorAttr(e.target, 'data-direct-file', peersListEl);
      if (directFileHit && directFileHit.val) {
        e.stopPropagation();
        filePickerTargetPeerId = directFileHit.val;
        selectChat(directFileHit.val);
        setMobilePane('chat');
        fInput.click();
        return;
      }

      const pairFileHit = findAncestorAttr(e.target, 'data-pair-file', peersListEl);
      if (pairFileHit && pairFileHit.val) {
        e.stopPropagation();
        filePickerTargetPeerId = pairFileHit.val;
        setMobilePane('chat');
        fInput.click();
        return;
      }

      const selHit = findAncestorAttr(e.target, 'data-sel', peersListEl);
      if (selHit && selHit.val) {
        selectChat(selHit.val);
        setMobilePane('chat');
        return;
      }

      const pairHit = findAncestorAttr(e.target, 'data-pair', peersListEl);
      if (pairHit && pairHit.val) {
        requestPair(pairHit.val, { via: 'lan' });
        setMobilePane('chat');
      }
    });

    peersListEl.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      if (e.target && e.target.closest('button')) return;
      const selHit = findAncestorAttr(e.target, 'data-sel', peersListEl);
      if (selHit && selHit.val) {
        e.preventDefault();
        selectChat(selHit.val);
        setMobilePane('chat');
        return;
      }
      const pairHit = findAncestorAttr(e.target, 'data-pair', peersListEl);
      if (pairHit && pairHit.val) {
        e.preventDefault();
        requestPair(pairHit.val, { via: 'lan' });
        setMobilePane('chat');
      }
    });

    // Bind UI controls
    const backAllBtn = document.getElementById('p2pBackToAllBtn');
    if (backAllBtn) {
      backAllBtn.onclick = () => selectChat('all');
    }

    const mobileCopyIdBtn = document.getElementById('p2pMobileCopyIdBtn');
    if (mobileCopyIdBtn) {
      mobileCopyIdBtn.onclick = () => ViApp.copyText(myId, `本机 ID ${myId} 已复制`);
    }

    const mobilePaneToggleBtn = document.getElementById('p2pMobilePaneToggleBtn');
    if (mobilePaneToggleBtn) {
      mobilePaneToggleBtn.onclick = () => setMobilePane(mobilePane === 'peers' ? 'chat' : 'peers');
    }

    const chatPeersTrigger = document.getElementById('p2pChatPeersTrigger');
    if (chatPeersTrigger) {
      chatPeersTrigger.onclick = () => setMobilePane('peers');
    }

    const chatTitleWrap = document.getElementById('p2pChatTitleWrap');
    if (chatTitleWrap) {
      chatTitleWrap.addEventListener('click', () => {
        if (window.innerWidth <= 820) {
          setMobilePane('peers');
        }
      });
    }

    const peerInp = document.getElementById('p2pPeerInput');
    peerInp.addEventListener('input', () => {
      const raw = peerInp.value;
      const parsed = ViApp.parsePinInput(raw, 6);
      peerInp.value = parsed;
      if ((raw.includes('://') || raw.includes('connect=') || raw.includes('pair=')) && parsed.length === 6) {
        peerInp.value = '';
        requestPair(parsed, { via: 'qr' });
        if (parsed !== myId) setMobilePane('chat');
      }
    });
    document.getElementById('p2pPairForm').addEventListener('submit', (e) => {
      e.preventDefault();
      const val = peerInp.value;
      const clean = ViApp.parsePinInput(val, 6);
      peerInp.value = '';
      requestPair(val, { via: 'manual' });
      if (clean.length === 6 && clean !== myId) {
        setMobilePane('chat');
      }
    });

    document.getElementById('p2pAutoPairCancelBtn').onclick = () => {
      clearPendingAutoPair();
      ViApp.toast('已取消自动配对', 'info');
    };

    document.getElementById('p2pAcceptAllBtn').onclick = acceptAllPendingTransfers;
    document.getElementById('p2pRejectAllBtn').onclick = rejectAllPendingTransfers;

    const autoDiscoverToggleEl = document.getElementById('p2pAutoDiscoverToggle');
    const mobileAutoDiscoverBtn = document.getElementById('p2pMobileAutoDiscoverBtn');
    const toggleAutoDiscoverMode = () => {
      autoDiscover = !autoDiscover;
      safeLocalSet(AUTO_DISCOVER_KEY, autoDiscover ? 'true' : 'false');
      autoDiscoverToggleEl.classList.toggle('active', autoDiscover);
      autoDiscoverToggleEl.setAttribute('aria-checked', String(autoDiscover));
      syncMobileBarMeta();

      if (!autoDiscover) {
        lanPeers = [];
        renderPeerLists();
      }
      wsSend({
        type: 'set-discoverable',
        discoverable: autoDiscover,
        auto_pair: autoDiscover
      }, true);
      ViApp.toast(
        autoDiscover
          ? '已开启同网自动发现：同网已勾选设备将自动建立 P2P 直连'
          : '已关闭同网自动发现：本机已对同网设备隐身',
        'info'
      );
    };
    autoDiscoverToggleEl.addEventListener('click', toggleAutoDiscoverMode);
    autoDiscoverToggleEl.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        toggleAutoDiscoverMode();
      }
    });
    if (mobileAutoDiscoverBtn) {
      mobileAutoDiscoverBtn.addEventListener('click', toggleAutoDiscoverMode);
    }

    const confirmToggleEl = document.getElementById('p2pConfirmRecvToggle');
    const toggleConfirmMode = () => {
      confirmBeforeReceive = !confirmBeforeReceive;
      safeLocalSet(CONFIRM_RECV_KEY, confirmBeforeReceive ? 'true' : 'false');
      confirmToggleEl.classList.toggle('active', confirmBeforeReceive);
      confirmToggleEl.setAttribute('aria-checked', String(confirmBeforeReceive));
      if (!confirmBeforeReceive) {
        const waiting = getPendingConfirmEntries();
        if (waiting.length > 0) {
          acceptAllPendingTransfers();
        }
      }
      ViApp.toast(
        confirmBeforeReceive ? '已开启：接收文件前需手动确认' : '已关闭：收到文件将自动直接接收',
        'info'
      );
    };
    confirmToggleEl.addEventListener('click', toggleConfirmMode);
    confirmToggleEl.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        toggleConfirmMode();
      }
    });

    document.getElementById('p2pCopyIdBtn').onclick = () => ViApp.copyText(myId, `本机 ID ${myId} 已复制`);
    document.getElementById('p2pLinkBtn').onclick = () => ViApp.copyText(magicLink(), '直连配对链接已复制，发给对方打开即自动配对');
    document.getElementById('p2pQrBtn').onclick = () => openPairModal('show');

    // QR Pairing Modal bindings
    const pairModalEl = document.getElementById('p2pPairModal');
    document.getElementById('p2pPairModalClose').onclick = () => closePairModal();
    pairModalEl.addEventListener('click', (e) => {
      if (e.target === pairModalEl) closePairModal();
    });
    document.getElementById('p2pTabShowBtn').onclick = () => switchPairModalTab('show');
    document.getElementById('p2pTabScanBtn').onclick = () => switchPairModalTab('scan');
    document.getElementById('p2pLanHostSelect').addEventListener('change', (e) => {
      selectedLanIp = e.target.value;
      refreshPairModalShowPane();
    });
    document.getElementById('p2pModalCopyIdBtn').onclick = () => ViApp.copyText(myId, `本机 ID ${myId} 已复制`);
    document.getElementById('p2pModalCopyLinkBtn').onclick = () => ViApp.copyText(magicLink(), '直连配对链接已复制，打开即可自动配对');
    document.getElementById('p2pStartCamBtn').onclick = toggleCameraScanner;

    const qrImgInput = document.getElementById('p2pQrImgInput');
    document.getElementById('p2pPickQrImgBtn').onclick = () => qrImgInput.click();
    qrImgInput.addEventListener('change', () => {
      if (qrImgInput.files && qrImgInput.files[0]) {
        decodeQrImageFile(qrImgInput.files[0]);
      }
      qrImgInput.value = '';
    });

    const modalPeerInp = document.getElementById('p2pModalPeerInput');
    modalPeerInp.addEventListener('input', () => {
      const raw = modalPeerInp.value;
      const parsed = ViApp.parsePinInput(raw, 6);
      if ((raw.includes('://') || raw.includes('connect=') || raw.includes('pair=')) && parsed.length === 6) {
        modalPeerInp.value = '';
        closePairModal();
        requestPair(parsed, { via: 'qr' });
      }
    });
    document.getElementById('p2pModalQuickPairForm').addEventListener('submit', (e) => {
      e.preventDefault();
      const parsed = ViApp.parsePinInput(modalPeerInp.value, 6);
      modalPeerInp.value = '';
      if (parsed.length === 6) {
        closePairModal();
        requestPair(parsed, { via: 'qr' });
      } else {
        ViApp.toast('请输入有效的 6 位配对 ID 或直连配对链接', 'error');
      }
    });

    document.getElementById('p2pEditNickBtn').onclick = async () => {
      const next = await ViApp.promptDialog({
        title: '修改本机飞传昵称',
        initialValue: myNick,
        placeholder: '输入设备昵称 (最多 16 字)',
        maxLength: 16
      });
      if (next) {
        myNick = next;
        safeLocalSet(NICK_KEY, myNick);
        document.getElementById('p2pMyNick').textContent = myNick;
        document.getElementById('p2pMyAvatar').textContent = myNick.slice(0, 1);
        if (isPairModalOpen()) refreshPairModalShowPane();
        wsSend({ type: 'update-profile', nickname: myNick }, true);
        ViApp.toast('设备昵称已更新', 'success');
      }
    };

    const textInput = document.getElementById('p2pTextInput');
    const composeBar = document.getElementById('p2pComposeBar');
    const p2pWrapperEl = document.getElementById('p2pWrapper');
    if (composeBar && p2pWrapperEl) {
      composeBar.addEventListener('focusin', () => {
        p2pWrapperEl.classList.add('p2p-kb-focus');
      });
      composeBar.addEventListener('focusout', (e) => {
        if (!composeBar.contains(e.relatedTarget)) {
          p2pWrapperEl.classList.remove('p2p-kb-focus');
        }
      });
    }
    textInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        sendText();
      }
    });
    textInput.addEventListener('input', () => {
      textInput.style.height = 'auto';
      textInput.style.height = `${Math.min(100, textInput.scrollHeight)}px`;
      textInput.style.overflowY = textInput.scrollHeight > 100 ? 'auto' : 'hidden';
    });

    document.getElementById('p2pSendBtn').onclick = sendText;
    document.getElementById('p2pAttachBtn').onclick = () => {
      filePickerTargetPeerId = '';
      fInput.click();
    };
    fInput.addEventListener('change', () => {
      const targetPeer = filePickerTargetPeerId;
      filePickerTargetPeerId = '';
      if (fInput.files && fInput.files.length) {
        sendFiles(Array.from(fInput.files), targetPeer);
      }
      fInput.value = '';
    });

    // Global drag & drop (including dropping directly onto a specific peer card!) + Ctrl+V screenshot paste
    let dragDepth = 0;
    const onDragEnter = (e) => {
      if (isPairModalOpen()) return;
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
        e.preventDefault();
        dragDepth++;
        const overlayTxt = document.getElementById('dragOverlayText');
        if (overlayTxt) {
          const targetPeer = currentChat !== 'all' ? peers.get(currentChat) : null;
          overlayTxt.textContent = targetPeer
            ? `松开鼠标即可单独发送给 ${targetPeer.nickname}`
            : '松开鼠标即可向当前会话极速飞传文件';
        }
        document.body.classList.add('global-dragging');
      }
    };
    const onDragOver = (e) => {
      if (isPairModalOpen()) return;
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) e.preventDefault();
    };
    const onDragLeave = (e) => {
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
        dragDepth = Math.max(0, dragDepth - 1);
        if (dragDepth === 0) document.body.classList.remove('global-dragging');
      }
    };
    const onDrop = (e) => {
      if (isPairModalOpen()) return;
      if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length) {
        e.preventDefault();
        dragDepth = 0;
        document.body.classList.remove('global-dragging');
        const dropPeerHit = findAncestorAttr(e.target, 'data-drop-peer', document.body);
        const targetOverride = dropPeerHit && dropPeerHit.val ? dropPeerHit.val : '';
        sendFiles(Array.from(e.dataTransfer.files), targetOverride);
      }
    };
    const onPaste = (e) => {
      if (isPairModalOpen()) return;
      const items = e.clipboardData?.items || [];
      const pasted = [];
      for (const it of items) {
        if (it.kind === 'file') {
          const blob = it.getAsFile();
          if (blob) {
            const ext = (blob.type.split('/')[1] || 'png').replace(/[^a-z0-9]/gi, '');
            const ts = new Date().toTimeString().slice(0, 8).replace(/:/g, '');
            pasted.push(new File([blob], `飞传截图_${ts}.${ext}`, { type: blob.type || 'image/png' }));
          }
        }
      }
      if (pasted.length) {
        e.preventDefault();
        sendFiles(pasted);
      }
    };
    const onPageHide = () => {
      persistSessionState(true);
    };
    const onVisibilityChange = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'visible') {
        handleDeviceWakeOrOnline();
      }
    };
    const onOnline = () => {
      handleDeviceWakeOrOnline();
    };
    const onPageShow = () => {
      handleDeviceWakeOrOnline();
    };

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    window.addEventListener('paste', onPaste);
    window.addEventListener('pagehide', onPageHide);
    window.addEventListener('beforeunload', onPageHide);
    window.addEventListener('online', onOnline);
    window.addEventListener('pageshow', onPageShow);
    if (typeof document !== 'undefined' && typeof document.addEventListener === 'function') {
      document.addEventListener('visibilitychange', onVisibilityChange);
    }

    updateAutoPairBanner();
    renderPeerLists();
    connectSignaling();

    return function cleanup() {
      unmounted = true;
      persistSessionState(false);
      closePairModal({ restoreFocus: false });
      clearPendingAutoPair();
      queuedDirectPayloads.clear();
      resolveWsWaiters(false);
      wakeAllResumeWaiters();
      if (reconnectTimer) clearTimeout(reconnectTimer);
      if (wsHeartbeatTimer) clearInterval(wsHeartbeatTimer);
      if (wsPongProbeTimer) clearTimeout(wsPongProbeTimer);
      if (wakeLockSentinel) {
        const cur = wakeLockSentinel;
        wakeLockSentinel = null;
        try { cur.release(); } catch (_) {}
      }
      outgoingTransfers.forEach((tx) => {
        tx.cancelled = true;
        tx.peerStates.forEach((ps) => clearPeerStateTimers(ps));
      });
      outgoingTransfers.clear();
      incomingTransfers.forEach((tr) => {
        clearIncomingTimers(tr);
        tr.chunks = null;
      });
      incomingTransfers.clear();
      peers.forEach((p) => closePeerWebRTC(p, true));
      peers.clear();
      // Do NOT send { type: 'leave' } on SPA route switch so pairings stay warm in server grace period!
      try {
        if (ws) ws.close();
      } catch (_) {}
      blobUrls.forEach((u) => URL.revokeObjectURL(u));
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
      window.removeEventListener('paste', onPaste);
      window.removeEventListener('pagehide', onPageHide);
      window.removeEventListener('beforeunload', onPageHide);
      window.removeEventListener('online', onOnline);
      window.removeEventListener('pageshow', onPageShow);
      if (typeof document !== 'undefined' && typeof document.removeEventListener === 'function') {
        document.removeEventListener('visibilitychange', onVisibilityChange);
      }
      document.body.classList.remove('global-dragging');
    };
  }

  window.ViP2P = { mount };
})();
