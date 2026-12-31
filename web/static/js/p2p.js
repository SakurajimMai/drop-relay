// LAN P2P Fast Transfer (/p2p & /qq): WebRTC DataChannel + Built-in Go WebSocket Signaling & LAN Discovery
(function () {
  const NICK_KEY = 'vitoolbox_p2p_nickname_v1';
  const ID_KEY = 'vitoolbox_p2p_device_id_v1';
  const ID_TS_KEY = 'vitoolbox_p2p_device_ts_v1';
  const CONFIRM_RECV_KEY = 'vitoolbox_p2p_confirm_recv_v1';

  const CHUNK_SIZE = 48 * 1024; // 48 KB raw -> ~64 KB base64 (well under 256 KB WS maxMessageSize & WebRTC 64 KB frame safe limit)
  const MAX_TOTAL_CHUNKS = 250000; // ~12 GB upper safety guard against malformed offers

  const ICE_CONFIG = {
    iceServers: [
      { urls: 'stun:stun.qq.com:3478' },
      { urls: 'stun:stun.miwifi.com:3478' },
      { urls: 'stun:stun.aliyun.com:3478' }
    ]
  };

  function generateNickname() {
    const adj = ['极速', '量子', '闪电', '星空', '隐秘', '光年', '赛博', '极客'];
    const noun = ['飞鸟', '海豚', '工匠', '旅人', '节点', '引擎', '猎鹰', '方舟'];
    const num = Math.floor(10 + Math.random() * 89);
    const pickAdj = adj[Math.floor(Math.random() * adj.length)];
    const pickNoun = noun[Math.floor(Math.random() * noun.length)];
    const tr = window.ViI18n ? window.ViI18n.t : (x) => x;
    return `${tr(pickAdj)}${tr(pickNoun)}${num}`;
  }

  function loadOrInitIdentity() {
    let nick = localStorage.getItem(NICK_KEY);
    if (!nick) {
      nick = generateNickname();
      localStorage.setItem(NICK_KEY, nick);
    }
    const now = Date.now();
    let devId = localStorage.getItem(ID_KEY);
    const ts = Number(localStorage.getItem(ID_TS_KEY) || 0);
    if (!devId || !/^\d{6}$/.test(devId) || now - ts > 24 * 3600 * 1000) {
      devId = String(Math.floor(100000 + Math.random() * 900000));
      localStorage.setItem(ID_KEY, devId);
      localStorage.setItem(ID_TS_KEY, String(now));
    }
    return { nick, devId };
  }

  function loadConfirmBeforeReceive() {
    const raw = localStorage.getItem(CONFIRM_RECV_KEY);
    if (raw === null) return true;
    return raw !== 'false' && raw !== '0';
  }

  function sanitizeTransferId(raw) {
    return String(raw || '').replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 64);
  }

  // Exact decoded byte count from a base64 string without allocating buffers (fallback if peer omits byteLen)
  function calcBase64DecodedBytes(b64) {
    const s = String(b64 || '');
    const len = s.length;
    if (len === 0) return 0;
    let pad = 0;
    if (s.endsWith('==')) pad = 2;
    else if (s.endsWith('=')) pad = 1;
    return Math.max(0, Math.floor((len * 3) / 4) - pad);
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

  // Safe completion speed formatter (clamps elapsed >= 0.05s; never produces NaN or Infinity)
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
    const ident = loadOrInitIdentity();
    let myId = ident.devId;
    let myNick = ident.nick;
    let confirmBeforeReceive = loadConfirmBeforeReceive();
    let ws = null;
    let reconnectTimer = null;
    let unmounted = false;

    // Map<peerId, { id, nickname, pc, dc, mode: 'webrtc'|'relay', unread: 0 }>
    const peers = new Map();
    let lanPeers = []; // [{ id, nickname }]
    let currentChat = 'all'; // 'all' or 6-digit peerId
    let unreadAll = 0;

    // Map<transferId, IncomingTransfer>
    const incomingTransfers = new Map();
    // Map<transferId, OutgoingTransfer>
    const outgoingTransfers = new Map();
    const blobUrls = [];

    container.innerHTML = `
      <div class="p2p-wrapper">
        <header class="p2p-header">
          <div class="p2p-title">${viIcon('bolt', 20)}<span>局域网飞传 · P2P 跨屏极速互传</span></div>
          <div style="display:flex;gap:8px;align-items:center;">
            <button type="button" class="chip-btn" id="p2pQrBtn">${viIcon('qr', 14)}<span>扫码配对</span></button>
            <button type="button" class="chip-btn" id="p2pLinkBtn">${viIcon('link', 14)}<span>复制直连链接</span></button>
          </div>
        </header>

        <div class="p2p-body">
          <aside class="p2p-left">
            <div class="p2p-card-sec">
              <div class="p2p-status-pill">
                <span class="status-dot" id="p2pStatusDot"></span>
                <span id="p2pStatusText">正在连接信令节点...</span>
              </div>

              <div class="my-device-card">
                <div class="avatar-circle" id="p2pMyAvatar">${ViApp.escapeHtml(myNick.slice(0, 1))}</div>
                <div class="my-device-info">
                  <div class="my-device-name">
                    <span id="p2pMyNick" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${ViApp.escapeHtml(myNick)}</span>
                    <button type="button" id="p2pEditNickBtn" style="background:none;border:none;color:var(--text-muted);cursor:pointer;padding:2px;" title="修改设备昵称">
                      ${viIcon('edit', 14)}
                    </button>
                  </div>
                  <div style="font-family:var(--font-mono);font-size:0.86rem;color:var(--primary);margin-top:2px;">
                    本机 ID: <strong id="p2pMyId">${ViApp.escapeHtml(myId)}</strong>
                  </div>
                </div>
                <button type="button" class="icon-action-sm" id="p2pCopyIdBtn" title="复制本机 6 位 ID">
                  ${viIcon('copy', 15)}
                </button>
              </div>

              <form class="pair-input-row" id="p2pPairForm">
                <input
                  type="text"
                  id="p2pPeerInput"
                  class="pair-input"
                  inputmode="numeric"
                  maxlength="80"
                  placeholder="输入对方 6 位 ID"
                  autocomplete="off"
                >
                <button type="submit" class="pair-btn">连接</button>
              </form>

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
                  <span class="p2p-confirm-pill-sub" id="p2pConfirmRecvSub">
                    ${confirmBeforeReceive ? '已开启：需确认后接收' : '已关闭：自动直接接收'}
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
              <div style="display:flex;align-items:center;gap:8px;">
                ${viIcon('users', 16)}
                <span id="p2pChatTitle">当前频道：群发 (所有已连设备)</span>
              </div>
              <span id="p2pTransportBadge" class="vi-badge" style="display:none;"></span>
            </div>

            <div class="p2p-messages" id="p2pMessages">
              <div class="p2p-guide-card" id="p2pEmptyGuide">
                <div style="font-weight:800;color:var(--text-main);font-size:0.98rem;margin-bottom:8px;display:flex;align-items:center;gap:7px;">
                  ${viIcon('wifi', 18)}<span>免登录跨屏极速互传</span>
                </div>
                <p style="margin:0 0 10px;">
                  内置本地信令与同网自动发现，文件与文字<strong>绝不落盘服务器</strong>：
                </p>
                <div style="display:flex;flex-direction:column;gap:6px;color:var(--text-main);font-size:0.82rem;">
                  <div><strong>1. 同网一键连：</strong>同一局域网设备打开本页后，会自动出现在左侧「附近同网设备」，点击即可配对。</div>
                  <div><strong>2. 跨网 6 位码 / 扫码：</strong>输入对方 6 位数字 ID，或手机扫描右上角「扫码配对」二维码自动直连。</div>
                  <div><strong>3. 拖拽与贴图：</strong>配对后支持发送文字、<strong>拖拽任意大文件</strong>，或直接按 <strong>Ctrl + V 发送剪贴板截图</strong>。</div>
                </div>
              </div>
            </div>

            <div class="p2p-compose">
              <input type="file" id="p2pFileInput" multiple style="display:none;">
              <button type="button" class="circle-btn" id="p2pAttachBtn" title="发送文件或图片">
                ${viIcon('plus', 19)}
              </button>
              <textarea
                id="p2pTextInput"
                class="p2p-input"
                rows="1"
                placeholder="输入消息 (Enter 发送，支持拖拽文件或 Ctrl+V 粘贴截图)..."
              ></textarea>
              <button type="button" class="circle-btn send" id="p2pSendBtn" title="发送消息">
                ${viIcon('send', 17)}
              </button>
            </div>
          </section>
        </div>
      </div>
    `;

    function magicLink() {
      return `${window.location.origin}/p2p?connect=${encodeURIComponent(myId)}`;
    }

    function setWsStatus(text, connected) {
      const dot = document.getElementById('p2pStatusDot');
      const txt = document.getElementById('p2pStatusText');
      if (dot) dot.classList.toggle('connected', Boolean(connected));
      if (txt) txt.textContent = text;
    }

    function connectSignaling() {
      if (unmounted) return;
      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      const url = `${proto}//${window.location.host}/api/p2p/ws?id=${encodeURIComponent(myId)}&nickname=${encodeURIComponent(myNick)}`;
      ws = new WebSocket(url);

      ws.onopen = () => {
        setWsStatus('信令网络已就绪', true);
      };

      ws.onmessage = (ev) => {
        let msg = null;
        try { msg = JSON.parse(ev.data); } catch (_) { return; }
        handleSignalingMessage(msg);
      };

      ws.onclose = () => {
        if (unmounted) return;
        setWsStatus('连接已断开，正在重连...', false);
        reconnectTimer = setTimeout(connectSignaling, 2000);
      };

      ws.onerror = () => {
        setWsStatus('网络异常', false);
      };
    }

    function wsSend(obj) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify(obj));
      }
    }

    function handleSignalingMessage(msg) {
      switch (msg.type) {
        case 'welcome': {
          myId = msg.id;
          localStorage.setItem(ID_KEY, myId);
          localStorage.setItem(ID_TS_KEY, String(Date.now()));
          const idEl = document.getElementById('p2pMyId');
          if (idEl) idEl.textContent = myId;
          lanPeers = msg.lan_peers || [];
          renderPeerLists();
          ViApp.refreshStats();

          // Auto-pair if opened via ?connect=654321
          const params = new URLSearchParams(window.location.search);
          const target = ViApp.parsePinInput(params.get('connect') || '', 6);
          if (target.length === 6 && target !== myId) {
            window.history.replaceState({}, '', window.location.pathname);
            requestPair(target);
          }
          break;
        }

        case 'lan-peers': {
          lanPeers = msg.lan_peers || [];
          renderPeerLists();
          break;
        }

        case 'pair-error': {
          ViApp.toast(msg.error || '配对失败', 'error');
          break;
        }

        case 'pair-ready': {
          const peerSession = ensurePeerSession(msg.from, msg.nickname);
          appendSysMsg(`已与 ${peerSession.nickname} (${msg.from}) 建立会话`);
          ViApp.toast(`已连接 ${peerSession.nickname}`, 'success');
          if (peers.size === 1) selectChat(msg.from);
          startWebRTC(peerSession, true);
          renderPeerLists();
          break;
        }

        case 'pair-incoming': {
          const peerSession = ensurePeerSession(msg.from, msg.nickname);
          appendSysMsg(`${peerSession.nickname} (${msg.from}) 已与您建立连接`);
          ViApp.toast(`${peerSession.nickname} 已连接`, 'success');
          if (peers.size === 1 && currentChat === 'all') selectChat(msg.from);
          startWebRTC(peerSession, false);
          renderPeerLists();
          break;
        }

        case 'peer-profile': {
          const p = peers.get(msg.from);
          if (p && msg.nickname) {
            p.nickname = msg.nickname;
            renderPeerLists();
            updateChatHeader();
          }
          break;
        }

        case 'peer-left': {
          const p = peers.get(msg.from);
          handlePeerDisconnectTransfers(msg.from);
          if (p) {
            closePeerWebRTC(p);
            peers.delete(msg.from);
            appendSysMsg(`${p.nickname} (${msg.from}) 已断开连接`);
            if (currentChat === msg.from) selectChat('all');
            renderPeerLists();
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
        p = {
          id: peerId,
          nickname: nickname || `设备 ${peerId}`,
          pc: null,
          dc: null,
          mode: 'relay',
          unread: 0
        };
        peers.set(peerId, p);
      } else if (nickname) {
        p.nickname = nickname;
      }
      return p;
    }

    function closePeerWebRTC(p) {
      try { if (p.dc) p.dc.close(); } catch (_) {}
      try { if (p.pc) p.pc.close(); } catch (_) {}
      p.dc = null;
      p.pc = null;
    }

    function startWebRTC(peerSession, isInitiator) {
      if (typeof RTCPeerConnection === 'undefined') return;
      closePeerWebRTC(peerSession);

      let pc;
      try {
        pc = new RTCPeerConnection(ICE_CONFIG);
      } catch (_) {
        return;
      }
      peerSession.pc = pc;

      pc.onicecandidate = (e) => {
        if (e.candidate) {
          wsSend({ type: 'signal', to: peerSession.id, signal: { candidate: e.candidate } });
        }
      };

      const bindChannel = (dc) => {
        peerSession.dc = dc;
        dc.onopen = () => {
          peerSession.mode = 'webrtc';
          renderPeerLists();
          updateChatHeader();
        };
        dc.onclose = () => {
          peerSession.mode = 'relay';
          renderPeerLists();
          updateChatHeader();
        };
        dc.onmessage = (ev) => {
          try {
            const payload = JSON.parse(ev.data);
            handlePeerPayload(peerSession.id, payload);
          } catch (_) {}
        };
      };

      if (isInitiator) {
        const dc = pc.createDataChannel('vitoolbox-p2p', { ordered: true });
        bindChannel(dc);
        pc.createOffer()
          .then((offer) => pc.setLocalDescription(offer))
          .then(() => {
            wsSend({ type: 'signal', to: peerSession.id, signal: { sdp: pc.localDescription } });
          })
          .catch(() => {});
      } else {
        pc.ondatachannel = (ev) => bindChannel(ev.channel);
      }
    }

    async function handleWebRTCSignal(fromId, sig) {
      const p = peers.get(fromId);
      if (!p || !p.pc || !sig) return;
      try {
        if (sig.sdp) {
          await p.pc.setRemoteDescription(new RTCSessionDescription(sig.sdp));
          if (sig.sdp.type === 'offer') {
            const answer = await p.pc.createAnswer();
            await p.pc.setLocalDescription(answer);
            wsSend({ type: 'signal', to: fromId, signal: { sdp: p.pc.localDescription } });
          }
        } else if (sig.candidate) {
          await p.pc.addIceCandidate(new RTCIceCandidate(sig.candidate));
        }
      } catch (_) {}
    }

    function sendPacketToPeer(peerSession, payloadObj) {
      if (peerSession.dc && peerSession.dc.readyState === 'open') {
        peerSession.dc.send(JSON.stringify(payloadObj));
        return 'webrtc';
      }
      wsSend({ type: 'relay-data', to: peerSession.id, payload: payloadObj });
      return 'relay';
    }

    function requestPair(targetId) {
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
        ViApp.toast('已在该设备的会话中', 'info');
        return;
      }
      wsSend({ type: 'pair-request', to: clean });
    }

    function selectChat(target) {
      currentChat = target;
      if (target === 'all') {
        unreadAll = 0;
      } else {
        const p = peers.get(target);
        if (p) p.unread = 0;
      }
      renderPeerLists();
      updateChatHeader();

      const msgBox = document.getElementById('p2pMessages');
      if (!msgBox) return;
      let visible = 0;
      msgBox.querySelectorAll('[data-chat]').forEach((el) => {
        const match = el.getAttribute('data-chat') === target;
        el.style.display = match ? 'flex' : 'none';
        if (match) visible++;
      });
      const guide = document.getElementById('p2pEmptyGuide');
      if (guide) guide.style.display = visible === 0 ? 'block' : 'none';
      msgBox.scrollTop = msgBox.scrollHeight;
    }

    function updateChatHeader() {
      const titleEl = document.getElementById('p2pChatTitle');
      const badgeEl = document.getElementById('p2pTransportBadge');
      const inputEl = document.getElementById('p2pTextInput');
      if (!titleEl || !badgeEl || !inputEl) return;

      if (currentChat === 'all') {
        titleEl.textContent = `当前频道：群发 (${peers.size} 台已连设备)`;
        badgeEl.style.display = 'none';
        inputEl.placeholder = '群发给所有已连设备 (Enter 发送，支持拖拽文件与 Ctrl+V 贴图)...';
      } else {
        const p = peers.get(currentChat);
        const name = p ? `${p.nickname} (${p.id})` : currentChat;
        titleEl.textContent = `私密会话：${name}`;
        badgeEl.style.display = 'inline-flex';
        badgeEl.className = p?.mode === 'webrtc' ? 'vi-badge ok' : 'vi-badge';
        badgeEl.textContent = p?.mode === 'webrtc' ? 'P2P 直连' : '极速通道';
        inputEl.placeholder = `发送给 ${p ? p.nickname : currentChat} (支持拖拽文件与 Ctrl+V 贴图)...`;
      }
    }

    function renderPeerLists() {
      const countEl = document.getElementById('p2pPairedCount');
      const listEl = document.getElementById('p2pPeersList');
      const lanHintEl = document.getElementById('p2pLanHint');
      if (!listEl) return;
      countEl.textContent = String(peers.size);

      let html = `
        <div class="peer-row ${currentChat === 'all' ? 'active' : ''}" data-sel="all">
          <div style="display:flex;align-items:center;gap:9px;">
            <div class="avatar-circle" style="width:34px;height:34px;font-size:0.85rem;background:linear-gradient(135deg,#059669,#10b981);">群</div>
            <div>
              <div style="font-size:0.88rem;font-weight:700;">群发 (所有人)</div>
              <div style="font-size:0.72rem;color:var(--text-muted);">向全部已配对设备广播</div>
            </div>
          </div>
          ${unreadAll > 0 ? `<span class="unread-pill">${unreadAll}</span>` : ''}
        </div>
      `;

      peers.forEach((p) => {
        const modeTxt = p.mode === 'webrtc' ? 'P2P直连' : '已配对';
        const safeId = ViApp.escapeHtml(p.id);
        html += `
          <div class="peer-row ${currentChat === p.id ? 'active' : ''}" data-sel="${safeId}">
            <div style="display:flex;align-items:center;gap:9px;min-width:0;">
              <div class="avatar-circle" style="width:34px;height:34px;font-size:0.88rem;">${ViApp.escapeHtml(p.nickname.slice(0, 1))}</div>
              <div style="min-width:0;">
                <div style="font-size:0.88rem;font-weight:700;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${ViApp.escapeHtml(p.nickname)}</div>
                <div style="font-size:0.72rem;color:var(--primary);font-family:var(--font-mono);">ID: ${safeId} · ${modeTxt}</div>
              </div>
            </div>
            ${p.unread > 0 ? `<span class="unread-pill">${p.unread}</span>` : ''}
          </div>
        `;
      });

      const unpairedLan = lanPeers.filter((lp) => lp.id !== myId && !peers.has(lp.id));
      lanHintEl.textContent = unpairedLan.length ? `附近发现 ${unpairedLan.length} 台` : '';

      if (unpairedLan.length > 0) {
        html += `<div style="font-size:0.72rem;color:var(--text-muted);font-weight:700;padding:8px 4px 2px;">附近同网在线设备 (点击即连)</div>`;
        unpairedLan.forEach((lp) => {
          const safeId = ViApp.escapeHtml(lp.id);
          html += `
            <div class="peer-row" data-pair="${safeId}" style="border-style:dashed;">
              <div style="display:flex;align-items:center;gap:9px;min-width:0;">
                <div class="avatar-circle" style="width:32px;height:32px;font-size:0.82rem;background:rgba(56,189,248,0.18);color:var(--primary);">${ViApp.escapeHtml(lp.nickname.slice(0, 1))}</div>
                <div style="min-width:0;">
                  <div style="font-size:0.85rem;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${ViApp.escapeHtml(lp.nickname)}</div>
                  <div style="font-size:0.72rem;color:var(--text-muted);font-family:var(--font-mono);">ID: ${safeId}</div>
                </div>
              </div>
              <span class="chip-btn" style="padding:2px 8px;font-size:0.74rem;">一键连接</span>
            </div>
          `;
        });
      }

      listEl.innerHTML = html;
      listEl.querySelectorAll('[data-sel]').forEach((el) => {
        el.onclick = () => selectChat(el.getAttribute('data-sel'));
      });
      listEl.querySelectorAll('[data-pair]').forEach((el) => {
        el.onclick = () => requestPair(el.getAttribute('data-pair'));
      });
      updateChatHeader();
    }

    // Message & File Rendering
    function appendSysMsg(text) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      const guide = document.getElementById('p2pEmptyGuide');
      if (guide) guide.style.display = 'none';
      const el = document.createElement('div');
      el.setAttribute('data-chat', currentChat);
      el.style.cssText = 'display:flex;justify-content:center;font-size:0.75rem;color:var(--text-muted);margin:4px 0;';
      el.textContent = text;
      box.appendChild(el);
      box.scrollTop = box.scrollHeight;
    }

    function appendTextBubble(chatKey, dir, sender, text) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      if (chatKey === currentChat) {
        const guide = document.getElementById('p2pEmptyGuide');
        if (guide) guide.style.display = 'none';
      }
      const row = document.createElement('div');
      row.className = `msg-row ${dir}`;
      row.setAttribute('data-chat', chatKey);
      if (chatKey !== currentChat) row.style.display = 'none';

      const time = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
      const meta = dir === 'sent' ? time : `${sender} · ${time}`;
      row.innerHTML = `
        <div class="msg-meta">${ViApp.escapeHtml(meta)}</div>
        <div class="msg-bubble">${ViApp.escapeHtml(text)}</div>
      `;
      box.appendChild(row);
      if (chatKey === currentChat) box.scrollTop = box.scrollHeight;
    }

    function appendFileBubble(chatKey, dir, sender, transferId, name, size, opts = {}) {
      const box = document.getElementById('p2pMessages');
      if (!box) return;
      if (chatKey === currentChat) {
        const guide = document.getElementById('p2pEmptyGuide');
        if (guide) guide.style.display = 'none';
      }
      const row = document.createElement('div');
      row.className = `msg-row ${dir}`;
      row.setAttribute('data-chat', chatKey);
      if (chatKey !== currentChat) row.style.display = 'none';

      const time = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
      const meta = dir === 'sent' ? time : `${sender} · ${time}`;
      const isImage = Boolean(opts.mime && String(opts.mime).startsWith('image/'));
      const initialStatus = opts.initialStatus || (dir === 'sent' ? '等待对方确认接收...' : '准备接收...');
      const statToneCls = opts.statTone ? ` ${opts.statTone}` : '';

      row.innerHTML = `
        <div class="msg-meta">${ViApp.escapeHtml(meta)}</div>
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

      if (chatKey === currentChat) box.scrollTop = box.scrollHeight;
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
        img.onclick = () => ViApp.openLightbox([{
          name: patch.fileName || '图片预览',
          inlineUrl: patch.blobUrl,
          downloadUrl: patch.blobUrl
        }], 0);
        imgSlot.appendChild(img);
      }
    }

    // Receiver handshake actions (Accept / Reject / Cancel mid-receive)
    function acceptIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr || tr.state !== 'awaiting-confirm') return;

      const peerSession = peers.get(tr.fromId);
      if (!peerSession) {
        incomingTransfers.delete(transferId);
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

      updateTransferCard(transferId, {
        pct: 0,
        label: '已确认，连接传输中...',
        statTone: '',
        showConfirm: false,
        showCancel: true
      });
      sendPacketToPeer(peerSession, { kind: 'file-accept', transferId });
    }

    function rejectIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr || tr.state !== 'awaiting-confirm') return;
      incomingTransfers.delete(transferId);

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
        sendPacketToPeer(peerSession, { kind: 'file-reject', transferId });
      }
    }

    function cancelIncomingTransfer(transferId) {
      const tr = incomingTransfers.get(transferId);
      if (!tr) return;
      tr.chunks = null;
      incomingTransfers.delete(transferId);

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
        sendPacketToPeer(peerSession, { kind: 'file-reject', transferId, midTransfer: true });
      }
    }

    // Sender cancellation & aggregate UI updater
    function cancelOutgoingTransfer(transferId) {
      const tx = outgoingTransfers.get(transferId);
      if (!tx || tx.cancelled) return;
      tx.cancelled = true;
      outgoingTransfers.delete(transferId);

      tx.peerStates.forEach((ps, peerId) => {
        if (ps.status === 'pending' || ps.status === 'streaming') {
          ps.status = 'cancelled';
          const peerSession = peers.get(peerId);
          if (peerSession) {
            sendPacketToPeer(peerSession, {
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

    function refreshOutgoingTransferUI(tx, force = false) {
      if (unmounted || tx.cancelled) return;
      const now = performance.now();
      if (!force && now - tx.lastUiAt < 50) return;
      tx.lastUiAt = now;

      const totalPeers = tx.peerStates.size;

      // Single-target transfer (1-on-1 private chat, or group broadcast with 1 connected device)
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
        if (ps.status === 'streaming') {
          const pct = tx.size > 0
            ? Math.min(100, Math.round((ps.sentBytes / tx.size) * 100))
            : Math.min(100, Math.round((ps.sentChunks / Math.max(1, tx.totalChunks)) * 100));
          updateTransferCard(tx.transferId, {
            pct,
            label: `发送中 ${pct}%`,
            statTone: '',
            sizeText: `${ViApp.formatBytes(ps.sentBytes)} / ${ViApp.formatBytes(tx.size)}`,
            speedText: ps.speedTracker.getDisplay(),
            showCancel: true
          });
          return;
        }
        if (ps.status === 'done') {
          outgoingTransfers.delete(tx.transferId);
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

      // Multi-peer group broadcast (currentChat === 'all' with >= 2 target devices)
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
        } else if (ps.status === 'streaming') {
          streamingCount++;
          singleStreamingPeer = ps;
          activeBytesSum += ps.sentBytes;
          activeChunksSum += ps.sentChunks;
          streamingBpsSum += ps.speedTracker.getBps();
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
          ? Math.min(100, Math.round((activeBytesSum / (participating * tx.size)) * 100))
          : Math.min(100, Math.round((activeChunksSum / (participating * Math.max(1, tx.totalChunks))) * 100));

        let speedDisplay = '';
        if (streamingCount === 1 && singleStreamingPeer) {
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

      // All target peers reached terminal states
      outgoingTransfers.delete(tx.transferId);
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

    function handlePeerDisconnectTransfers(peerId) {
      Array.from(incomingTransfers.values()).forEach((tr) => {
        if (tr.fromId === peerId) {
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

      Array.from(outgoingTransfers.values()).forEach((tx) => {
        const ps = tx.peerStates.get(peerId);
        if (ps && (ps.status === 'pending' || ps.status === 'streaming')) {
          ps.status = 'disconnected';
          refreshOutgoingTransferUI(tx, true);
        }
      });
    }

    async function streamTransferToPeer(tx, peerSession, peerState) {
      try {
        for (let i = 0; i < tx.totalChunks; i++) {
          if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
          if (!peers.has(peerSession.id)) {
            peerState.status = 'disconnected';
            refreshOutgoingTransferUI(tx, true);
            return;
          }

          const slice = tx.file.slice(i * tx.chunkSize, (i + 1) * tx.chunkSize);
          const b64 = await blobToBase64(slice);

          if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
          if (!peers.has(peerSession.id)) {
            peerState.status = 'disconnected';
            refreshOutgoingTransferUI(tx, true);
            return;
          }

          sendPacketToPeer(peerSession, {
            kind: 'file-chunk',
            transferId: tx.transferId,
            index: i,
            data: b64,
            byteLen: slice.size
          });

          peerState.sentChunks = i + 1;
          peerState.sentBytes += slice.size;
          peerState.speedTracker.record(slice.size);
          refreshOutgoingTransferUI(tx, i === 0 || i === tx.totalChunks - 1);

          // Backpressure check for both WebRTC DataChannel & WebSocket Relay fallback
          const isWebRTC = Boolean(peerSession.dc && peerSession.dc.readyState === 'open');
          const dcBuffered = isWebRTC && peerSession.dc.bufferedAmount > 1024 * 1024;
          const wsBuffered = !isWebRTC && ws && ws.bufferedAmount > 512 * 1024;
          if (dcBuffered || wsBuffered || i % 8 === 7) {
            await new Promise((r) => setTimeout(r, (dcBuffered || wsBuffered) ? 25 : 4));
          }
        }

        if (unmounted || tx.cancelled || peerState.status !== 'streaming') return;
        if (!peers.has(peerSession.id)) {
          peerState.status = 'disconnected';
          refreshOutgoingTransferUI(tx, true);
          return;
        }

        sendPacketToPeer(peerSession, { kind: 'file-end', transferId: tx.transferId });
        peerState.status = 'done';
        peerState.rawElapsedSec = Math.max(0, (performance.now() - peerState.startedAt) / 1000);
        refreshOutgoingTransferUI(tx, true);
      } catch (_) {
        if (unmounted || tx.cancelled) return;
        peerState.status = 'cancelled';
        if (peers.has(peerSession.id)) {
          sendPacketToPeer(peerSession, { kind: 'file-cancel', transferId: tx.transferId });
        }
        outgoingTransfers.delete(tx.transferId);
        updateTransferCard(tx.transferId, {
          barState: 'aborted',
          label: '读取本地文件失败，已中止',
          statTone: 'danger',
          sizeText: ViApp.formatBytes(tx.size),
          speedText: '',
          showCancel: false
        });
      }
    }

    function handlePeerPayload(fromId, data) {
      if (!data || typeof data !== 'object') return;
      const p = ensurePeerSession(fromId);
      const chatKey = data.isPrivate ? fromId : 'all';

      if (data.kind === 'text') {
        if (chatKey !== currentChat) {
          if (chatKey === 'all') unreadAll++;
          else p.unread++;
          renderPeerLists();
        }
        appendTextBubble(chatKey, 'received', p.nickname, String(data.text ?? ''));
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
        const totalChunks = (fileSize === 0 && rawChunks === 0)
          ? 0
          : Math.max(1, Math.floor(rawChunks || Math.ceil(fileSize / CHUNK_SIZE) || 1));

        if (totalChunks > MAX_TOTAL_CHUNKS) {
          sendPacketToPeer(p, { kind: 'file-reject', transferId });
          return;
        }

        if (chatKey !== currentChat) {
          if (chatKey === 'all') unreadAll++;
          else p.unread++;
          renderPeerLists();
        }

        if (!confirmBeforeReceive) {
          // Automatic receive mode: allocate chunk array immediately and reply file-accept
          incomingTransfers.set(transferId, {
            transferId,
            fromId,
            chatKey,
            name: fileName,
            size: fileSize,
            mime: fileMime,
            totalChunks,
            state: 'accepted',
            chunks: new Array(totalChunks),
            receivedChunks: 0,
            receivedBytes: 0,
            startedAt: performance.now(),
            lastUiAt: 0,
            speedTracker: createSpeedTracker()
          });
          appendFileBubble(chatKey, 'received', p.nickname, transferId, fileName, fileSize, {
            mime: fileMime,
            initialStatus: '准备接收...',
            showConfirmActions: false,
            showCancel: true,
            onCancel: () => cancelIncomingTransfer(transferId)
          });
          sendPacketToPeer(p, { kind: 'file-accept', transferId });
        } else {
          // Manual confirmation mode: store lightweight metadata only (zero chunk array allocation until accepted)
          incomingTransfers.set(transferId, {
            transferId,
            fromId,
            chatKey,
            name: fileName,
            size: fileSize,
            mime: fileMime,
            totalChunks,
            state: 'awaiting-confirm',
            chunks: null,
            receivedChunks: 0,
            receivedBytes: 0,
            startedAt: 0,
            lastUiAt: 0,
            speedTracker: null
          });
          appendFileBubble(chatKey, 'received', p.nickname, transferId, fileName, fileSize, {
            mime: fileMime,
            initialStatus: '等待您确认是否接收',
            statTone: 'pending',
            showConfirmActions: true,
            showCancel: false,
            onAccept: () => acceptIncomingTransfer(transferId),
            onReject: () => rejectIncomingTransfer(transferId),
            onCancel: () => cancelIncomingTransfer(transferId)
          });
          ViApp.toast(`${p.nickname} 请求发送文件: ${fileName} (${ViApp.formatBytes(fileSize)})`, 'info');
        }
        return;
      }

      if (data.kind === 'file-accept') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState || peerState.status !== 'pending') return;

        peerState.status = 'streaming';
        peerState.sentChunks = 0;
        peerState.sentBytes = 0;
        peerState.startedAt = performance.now();
        peerState.speedTracker = createSpeedTracker();
        refreshOutgoingTransferUI(tx, true);
        streamTransferToPeer(tx, p, peerState);
        return;
      }

      if (data.kind === 'file-reject') {
        const transferId = sanitizeTransferId(data.transferId);
        const tx = outgoingTransfers.get(transferId);
        if (!tx || tx.cancelled) return;
        const peerState = tx.peerStates.get(fromId);
        if (!peerState || (peerState.status !== 'pending' && peerState.status !== 'streaming')) return;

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
          tr.chunks = null;
          incomingTransfers.delete(transferId);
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
        const transferId = sanitizeTransferId(data.transferId);
        const tr = incomingTransfers.get(transferId);
        if (!tr || tr.fromId !== fromId || tr.state !== 'accepted' || !tr.chunks) return;

        const idx = Number(data.index);
        if (!Number.isInteger(idx) || idx < 0 || idx >= tr.totalChunks) return;
        if (tr.chunks[idx] !== undefined) return;

        const b64Str = typeof data.data === 'string' ? data.data : '';
        const chunkBytes = (typeof data.byteLen === 'number' && Number.isFinite(data.byteLen) && data.byteLen >= 0)
          ? data.byteLen
          : calcBase64DecodedBytes(b64Str);

        tr.chunks[idx] = b64Str;
        tr.receivedChunks++;
        tr.receivedBytes = tr.size > 0
          ? Math.min(tr.size, tr.receivedBytes + chunkBytes)
          : tr.receivedBytes + chunkBytes;
        tr.speedTracker.record(chunkBytes);

        const now = performance.now();
        if (tr.receivedChunks === 1 || tr.receivedChunks === tr.totalChunks || now - tr.lastUiAt >= 50) {
          tr.lastUiAt = now;
          const pct = tr.size > 0
            ? Math.min(100, Math.round((tr.receivedBytes / tr.size) * 100))
            : Math.min(100, Math.round((tr.receivedChunks / Math.max(1, tr.totalChunks)) * 100));
          updateTransferCard(transferId, {
            pct,
            label: `接收中 ${pct}%`,
            statTone: '',
            sizeText: `${ViApp.formatBytes(tr.receivedBytes)} / ${ViApp.formatBytes(tr.size)}`,
            speedText: tr.speedTracker.getDisplay()
          });
        }
        return;
      }

      if (data.kind === 'file-end') {
        const transferId = sanitizeTransferId(data.transferId);
        const tr = incomingTransfers.get(transferId);
        if (!tr || tr.fromId !== fromId || tr.state !== 'accepted' || !tr.chunks) return;
        incomingTransfers.delete(transferId);

        try {
          const byteParts = new Array(tr.chunks.length);
          let assembledBytes = 0;
          for (let i = 0; i < tr.chunks.length; i++) {
            const bin = atob(tr.chunks[i] || '');
            const arr = new Uint8Array(bin.length);
            for (let j = 0; j < bin.length; j++) arr[j] = bin.charCodeAt(j);
            byteParts[i] = arr;
            assembledBytes += arr.byteLength;
          }
          tr.chunks = null;

          const blob = new Blob(byteParts, { type: tr.mime });
          const url = URL.createObjectURL(blob);
          blobUrls.push(url);

          const rawElapsedSec = Math.max(0, (performance.now() - tr.startedAt) / 1000);
          const finalBytes = tr.size > 0 ? tr.size : assembledBytes;
          const speedSummary = formatAvgSpeedLabel(finalBytes, rawElapsedSec);

          updateTransferCard(transferId, {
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
          ViApp.toast(`已接收文件: ${tr.name}`, 'success');
        } catch (_) {
          tr.chunks = null;
          updateTransferCard(transferId, {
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
    }

    function activeTargets() {
      if (peers.size === 0) {
        ViApp.toast('请先连接至少一台设备（点击左侧同网设备或输入对方 6 位 ID）', 'error');
        return null;
      }
      if (currentChat === 'all') return Array.from(peers.values());
      const single = peers.get(currentChat);
      if (!single) {
        ViApp.toast('目标设备已离线', 'error');
        return null;
      }
      return [single];
    }

    function sendText() {
      const inp = document.getElementById('p2pTextInput');
      const text = inp.value.trim();
      if (!text) return;
      const targets = activeTargets();
      if (!targets) return;

      const pkt = { kind: 'text', text, isPrivate: currentChat !== 'all' };
      targets.forEach((t) => sendPacketToPeer(t, pkt));
      appendTextBubble(currentChat, 'sent', '我', text);
      inp.value = '';
      inp.style.height = 'auto';
    }

    function sendFiles(files) {
      const targets = activeTargets();
      if (!targets) return;

      const chatKey = currentChat;
      const isPrivate = chatKey !== 'all';

      for (const file of files) {
        const transferId = `t_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 8)}`;
        const mime = file.type || 'application/octet-stream';
        const totalChunks = Math.max(1, Math.ceil(file.size / CHUNK_SIZE));
        const localPreviewUrl = mime.startsWith('image/') ? URL.createObjectURL(file) : '';
        if (localPreviewUrl) blobUrls.push(localPreviewUrl);

        const peerStates = new Map();
        targets.forEach((t) => {
          peerStates.set(t.id, {
            peerId: t.id,
            status: 'pending',
            sentChunks: 0,
            sentBytes: 0,
            startedAt: 0,
            rawElapsedSec: 0,
            rejectedMidTransfer: false,
            speedTracker: null
          });
        });

        const tx = {
          transferId,
          file,
          name: file.name,
          size: file.size,
          mime,
          chunkSize: CHUNK_SIZE,
          totalChunks,
          chatKey,
          isPrivate,
          localPreviewUrl,
          cancelled: false,
          lastUiAt: 0,
          lastGroupSpeedAt: 0,
          groupSpeedDisplay: '',
          peerStates
        };
        outgoingTransfers.set(transferId, tx);

        const initialLabel = targets.length > 1
          ? `等待对方确认接收... (${targets.length} 台待确认)`
          : '等待对方确认接收...';

        appendFileBubble(chatKey, 'sent', '我', transferId, file.name, file.size, {
          mime,
          initialStatus: initialLabel,
          statTone: 'pending',
          showCancel: true,
          onCancel: () => cancelOutgoingTransfer(transferId)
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
        targets.forEach((t) => sendPacketToPeer(t, offerPkt));
      }
    }

    function blobToBase64(blob) {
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

    // Bind UI controls
    const peerInp = document.getElementById('p2pPeerInput');
    peerInp.addEventListener('input', () => {
      peerInp.value = ViApp.parsePinInput(peerInp.value, 6);
    });
    document.getElementById('p2pPairForm').addEventListener('submit', (e) => {
      e.preventDefault();
      const val = peerInp.value;
      peerInp.value = '';
      requestPair(val);
    });

    const confirmToggleEl = document.getElementById('p2pConfirmRecvToggle');
    const confirmSubEl = document.getElementById('p2pConfirmRecvSub');
    const toggleConfirmMode = () => {
      confirmBeforeReceive = !confirmBeforeReceive;
      localStorage.setItem(CONFIRM_RECV_KEY, confirmBeforeReceive ? 'true' : 'false');
      confirmToggleEl.classList.toggle('active', confirmBeforeReceive);
      confirmToggleEl.setAttribute('aria-checked', String(confirmBeforeReceive));
      confirmSubEl.textContent = confirmBeforeReceive ? '已开启：需确认后接收' : '已关闭：自动直接接收';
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
    document.getElementById('p2pLinkBtn').onclick = () => ViApp.copyText(magicLink(), '直连配对链接已复制，发给对方打开即连');
    document.getElementById('p2pQrBtn').onclick = () => ViApp.showQRModal({
      title: '手机扫码一键直连配对',
      subtitle: `扫描后自动与 ${myNick} (${myId}) 建立点对点飞传`,
      code: myId,
      url: magicLink()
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
        localStorage.setItem(NICK_KEY, myNick);
        document.getElementById('p2pMyNick').textContent = myNick;
        document.getElementById('p2pMyAvatar').textContent = myNick.slice(0, 1);
        wsSend({ type: 'update-profile', nickname: myNick });
        ViApp.toast('设备昵称已更新', 'success');
      }
    };

    const textInput = document.getElementById('p2pTextInput');
    textInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        sendText();
      }
    });
    textInput.addEventListener('input', () => {
      textInput.style.height = 'auto';
      textInput.style.height = `${Math.min(100, textInput.scrollHeight)}px`;
    });

    document.getElementById('p2pSendBtn').onclick = sendText;
    const fInput = document.getElementById('p2pFileInput');
    document.getElementById('p2pAttachBtn').onclick = () => fInput.click();
    fInput.addEventListener('change', () => {
      if (fInput.files.length) sendFiles(Array.from(fInput.files));
      fInput.value = '';
    });

    // Global drag & drop + Ctrl+V screenshot paste in P2P view
    let dragDepth = 0;
    const onDragEnter = (e) => {
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
        e.preventDefault();
        dragDepth++;
        const overlayTxt = document.getElementById('dragOverlayText');
        if (overlayTxt) overlayTxt.textContent = '松开鼠标即可向当前会话极速飞传文件';
        document.body.classList.add('global-dragging');
      }
    };
    const onDragOver = (e) => {
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) e.preventDefault();
    };
    const onDragLeave = (e) => {
      if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
        dragDepth = Math.max(0, dragDepth - 1);
        if (dragDepth === 0) document.body.classList.remove('global-dragging');
      }
    };
    const onDrop = (e) => {
      if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length) {
        e.preventDefault();
        dragDepth = 0;
        document.body.classList.remove('global-dragging');
        sendFiles(Array.from(e.dataTransfer.files));
      }
    };
    const onPaste = (e) => {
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

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    window.addEventListener('paste', onPaste);

    renderPeerLists();
    connectSignaling();

    return function cleanup() {
      unmounted = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      outgoingTransfers.forEach((tx) => {
        tx.cancelled = true;
      });
      outgoingTransfers.clear();
      incomingTransfers.forEach((tr) => {
        tr.chunks = null;
      });
      incomingTransfers.clear();
      peers.forEach((p) => closePeerWebRTC(p));
      peers.clear();
      try { if (ws) ws.close(); } catch (_) {}
      blobUrls.forEach((u) => URL.revokeObjectURL(u));
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
      window.removeEventListener('paste', onPaste);
      document.body.classList.remove('global-dragging');
    };
  }

  window.ViP2P = { mount };
})();
