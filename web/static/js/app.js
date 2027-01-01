// Core SPA shell, router, stats polling, modals, lightbox, clipboard & local recent history
(function () {
  const RECENT_KEY = 'vitoolbox_recent_items_v1';
  const THEME_KEY = 'droprelay_theme';

  const ViApp = {
    currentRoute: 'pan',
    theme: 'light',
    stats: null,
    ipQuota: null,
    siteConfig: {
      siteTitle: '',
      announcement: '',
      allowUpload: true,
      activeStorage: '',
      mcpEnabled: true,
      mcpRequireToken: false,
      ipUploadLimitCount: 20,
      ipUploadWindowSeconds: 60,
      ipMaxActiveItems: 30,
      ipMaxActiveMB: 6144,
      ipUploadMaxMB: 10240,
      ipExtractFailLimit: 15,
      ipExtractWindowSeconds: 60,
      pinCodeMode: '4d',
      feedbackEnabled: true,
      feedbackAutoPublic: true,
      feedbackMaxChars: 1000
    },
    cleanupCurrentView: null,
    lightboxList: [],
    lightboxIdx: 0,
    openModalStack: [],

    getFocusableElements(root) {
      if (!root) return [];
      const selector = 'button:not([disabled]), a[href], input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
      return Array.from(root.querySelectorAll(selector)).filter((el) => {
        if (el.getClientRects().length === 0) return false;
        const cs = window.getComputedStyle(el);
        return cs.display !== 'none' && cs.visibility !== 'hidden';
      });
    },

    activateModal(modal, { onClose = null, initialFocus = null, selectInitial = false } = {}) {
      if (!modal) return;
      const existingIdx = ViApp.openModalStack.findIndex((entry) => entry.modal === modal);
      if (existingIdx >= 0) {
        const entry = ViApp.openModalStack[existingIdx];
        entry.onClose = onClose;
        ViApp.openModalStack.splice(existingIdx, 1);
        ViApp.openModalStack.push(entry);
      } else {
        const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        ViApp.openModalStack.push({ modal, onClose, prevFocus });
      }
      modal.classList.add('open');

      setTimeout(() => {
        if (!modal.classList.contains('open')) return;
        let target = typeof initialFocus === 'function' ? initialFocus() : initialFocus;
        if (!target || !modal.contains(target) || target.disabled || target.getClientRects().length === 0) {
          const focusables = ViApp.getFocusableElements(modal);
          target = focusables[0] || modal.querySelector('.modal-dialog') || modal;
          if (target && !target.hasAttribute('tabindex') && target.tabIndex < 0) {
            target.setAttribute('tabindex', '-1');
          }
        }
        if (target && typeof target.focus === 'function') {
          target.focus();
          if (selectInitial && typeof target.select === 'function') {
            target.select();
          }
        }
      }, 20);
    },

    deactivateModal(modal, { restoreFocus = true } = {}) {
      if (!modal) return;
      modal.classList.remove('open');
      const idx = ViApp.openModalStack.findIndex((entry) => entry.modal === modal);
      const entry = idx >= 0 ? ViApp.openModalStack.splice(idx, 1)[0] : null;
      if (
        restoreFocus &&
        ViApp.openModalStack.length === 0 &&
        entry &&
        entry.prevFocus &&
        document.contains(entry.prevFocus) &&
        typeof entry.prevFocus.focus === 'function'
      ) {
        try {
          entry.prevFocus.focus();
        } catch (_) {}
      }
    },

    escapeHtml(str) {
      return String(str ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
    },

    formatBytes(bytes) {
      const b = Number(bytes || 0);
      if (b <= 0) return '0 B';
      const units = ['B', 'KB', 'MB', 'GB'];
      const idx = Math.min(Math.floor(Math.log(b) / Math.log(1024)), units.length - 1);
      const val = b / Math.pow(1024, idx);
      return `${val >= 100 || idx === 0 ? Math.round(val) : val.toFixed(val >= 10 ? 1 : 2)} ${units[idx]}`;
    },

    formatDuration(sec) {
      const s = Math.max(0, Math.floor(Number(sec || 0)));
      if (s === 0) return '已到期';
      const d = Math.floor(s / 86400);
      const h = Math.floor((s % 86400) / 3600);
      const m = Math.floor((s % 3600) / 60);
      const r = s % 60;
      if (d > 0) {
        if (h === 0 && m === 0) return `${d}天`;
        return `${d}天 ${h}小时 ${String(m).padStart(2, '0')}分`;
      }
      if (h > 0) {
        if (m === 0 && r === 0) return `${h}小时`;
        return `${h}小时 ${String(m).padStart(2, '0')}分`;
      }
      if (m > 0) return `${m}分 ${String(r).padStart(2, '0')}秒`;
      return `${r}秒`;
    },

    // Parses a relay extraction PIN ("4d" 4-digit, "6d" 6-digit, or "6a" 6-char alphanumeric)
    // AND any embedded #key=... E2EE fragment when the user pastes a full share URL.
    parseRelayPinAndKey(raw) {
      const s = String(raw || '').trim();
      if (!s) return { code: '', e2eeKey: '' };
      if (s.includes('://') || s.includes('?') || s.includes('#') || s.startsWith('/')) {
        try {
          const u = new URL(s, window.location.origin);
          const e2eeKey = window.ViE2EE ? window.ViE2EE.extractKeyStringFromHash(u.hash || '') : '';
          for (const k of ['code', 'id']) {
            const val = (u.searchParams.get(k) || '').trim().toUpperCase();
            const m = val.match(/^([0-9]{4}|[A-Z0-9]{6})\b/);
            if (m) return { code: m[1], e2eeKey };
          }
          if (u.hash && u.hash.length > 1) {
            const hashRaw = u.hash.slice(1).replace(/^[/?]+/, '');
            const hp = new URLSearchParams(hashRaw);
            for (const k of ['code', 'id']) {
              const val = (hp.get(k) || '').trim().toUpperCase();
              const m = val.match(/^([0-9]{4}|[A-Z0-9]{6})\b/);
              if (m) return { code: m[1], e2eeKey };
            }
          }
          return { code: '', e2eeKey };
        } catch (_) {}
      }
      const cleaned = s.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 6);
      return { code: cleaned, e2eeKey: '' };
    },

    isValidRelayCode(code) {
      return /^(\d{4}|[A-Z0-9]{6})$/.test(String(code || '').trim().toUpperCase());
    },

    pinModeSpec() {
      const mode = ViApp.siteConfig.pinCodeMode || '4d';
      if (mode === '6a') {
        return { mode: '6a', length: 6, inputMode: 'text', sample: 'K8M4X7', label: '6 位安全提取码' };
      }
      if (mode === '6d') {
        return { mode: '6d', length: 6, inputMode: 'numeric', sample: '123456', label: '6 位数字提取码' };
      }
      return { mode: '4d', length: 4, inputMode: 'numeric', sample: '1234', label: '4 位数字提取码' };
    },

    // Smartly parses 4-digit (or 6-digit) code even if user pasted a full share URL or hash link
    parsePinInput(raw, digits = 4) {
      const s = String(raw || '').trim();
      if (!s) return '';
      if (s.includes('://') || s.includes('?') || s.includes('#') || s.startsWith('/')) {
        try {
          const u = new URL(s, window.location.origin);
          const keys = digits === 6 ? ['connect', 'pair', 'id', 'code'] : ['code', 'id'];
          for (const k of keys) {
            const val = (u.searchParams.get(k) || '').trim();
            const m = val.match(new RegExp(`^(\\d{${digits}})\\b`));
            if (m) return m[1];
          }
          if (u.hash && u.hash.length > 1) {
            const hashRaw = u.hash.slice(1).replace(/^[/?]+/, '');
            const hp = new URLSearchParams(hashRaw);
            for (const k of keys) {
              const val = (hp.get(k) || '').trim();
              const m = val.match(new RegExp(`^(\\d{${digits}})\\b`));
              if (m) return m[1];
            }
          }
          // Do not scrape digits out of host IP addresses or ports when raw input is a URL
          return '';
        } catch (_) {}
      }
      return s.replace(/\D/g, '').slice(0, digits);
    },

    toast(message, type = 'info', durationMs = 2900) {
      const stack = document.getElementById('toastStack');
      if (!stack) return;
      const el = document.createElement('div');
      el.className = `toast-item ${type}`;
      const iconName = type === 'success' ? 'checkCircle' : type === 'error' ? 'alert' : 'microchip';
      el.innerHTML = `${viIcon(iconName, 16)}<span>${ViApp.escapeHtml(message)}</span>`;
      stack.appendChild(el);
      setTimeout(() => {
        el.style.opacity = '0';
        el.style.transition = 'opacity 0.25s ease';
        setTimeout(() => el.remove(), 260);
      }, durationMs);
    },

    formatApiError(data, fallback = '请求处理失败，请稍后重试') {
      if (!data || typeof data !== 'object') return fallback;
      const msg = String(data.error || fallback).trim();
      const code = String(data.error_code || '').trim();
      const hint = String(data.hint || '').trim();
      let full = code ? `[${code}] ${msg}` : msg;
      if (hint && !msg.includes(hint)) {
        full += `（${hint}）`;
      }
      return full;
    },

    toastApiError(data, fallback = '请求处理失败，请稍后重试') {
      ViApp.toast(ViApp.formatApiError(data, fallback), 'error', 4600);
    },

    async copyText(text, successMsg = '已复制到剪贴板') {
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(text);
          ViApp.toast(successMsg, 'success');
          return true;
        }
      } catch (_) {}

      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.top = '-9999px';
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      let ok = false;
      try {
        ok = document.execCommand('copy');
      } catch (_) {}
      ta.remove();
      if (ok) ViApp.toast(successMsg, 'success');
      else ViApp.toast('浏览器限制自动复制，请手动选中复制', 'error');
      return ok;
    },

    shareUrlFor(kind, code, e2eeKey = '') {
      const route = kind === 'img' ? '/img' : kind === 'txt' ? '/txt' : '/pan';
      const base = `${window.location.origin}${route}?code=${encodeURIComponent(code)}`;
      return e2eeKey ? `${base}#key=${encodeURIComponent(e2eeKey)}` : base;
    },

    // A nested URL in a QR request would turn its private #key fragment into
    // server-visible query data. Only allow locally encoded images, even on error.
    renderQR(img, url, maxSize = 198) {
      try {
        const qr = window.qrcode(0, 'M');
        qr.addData(url, 'Byte');
        qr.make();
        const src = qr.createDataURL(6, 24);
        if (!src.startsWith('data:image/gif;base64,')) throw new Error('Invalid QR image');
        // Size each module to whole CSS pixels, including the four-module quiet zone.
        const modules = qr.getModuleCount() + 8;
        img.width = modules * Math.max(2, Math.floor(maxSize / modules));
        img.src = src;
        img.parentElement.style.display = '';
        return true;
      } catch (_) {
        img.removeAttribute('src');
        img.parentElement.style.display = 'none';
        return false;
      }
    },

    showQRModal({ title = '手机扫码提取', subtitle = '', code = '', badgeLabel = '提取码', url = '', copyMsg = '专属直连链接已复制' }) {
      const modal = document.getElementById('qrModal');
      document.getElementById('qrModalTitle').textContent = title;
      const hasKey = url.includes('#key=');
      const ready = ViApp.renderQR(document.getElementById('qrModalImg'), url);
      const description = hasKey ? '链接和二维码含密钥。只分享提取码时，请另发密钥。' : subtitle || url;
      document.getElementById('qrModalSub').textContent = ready ? description : '二维码不可用，请复制链接';
      document.getElementById('qrModalCodeBadge').textContent = code ? `${badgeLabel}: ${code}` : '';
      const copyBtn = document.getElementById('qrModalCopyLinkBtn');
      copyBtn.textContent = hasKey ? '复制含密钥链接' : '复制专属直连链接';
      copyBtn.onclick = () => ViApp.copyText(url, copyMsg);
      ViApp.activateModal(modal, {
        onClose: () => ViApp.closeQRModal(),
        initialFocus: document.getElementById('qrModalClose')
      });
    },

    closeQRModal() {
      const modal = document.getElementById('qrModal');
      if (modal) ViApp.deactivateModal(modal);
      document.getElementById('qrModalImg').removeAttribute('src');
      document.getElementById('qrModalCopyLinkBtn').onclick = null;
    },

    confirmDialog({ title = '安全确认', message = '', confirmText = '确认执行', danger = true }) {
      return new Promise((resolve) => {
        const modal = document.getElementById('confirmModal');
        document.getElementById('confirmTitle').textContent = title;
        document.getElementById('confirmMessage').textContent = message;
        const okBtn = document.getElementById('confirmOkBtn');
        const cancelBtn = document.getElementById('confirmCancelBtn');
        okBtn.textContent = confirmText;
        okBtn.className = danger ? 'btn-outline danger' : 'btn-outline';

        let settled = false;
        const done = (val) => {
          if (settled) return;
          settled = true;
          okBtn.onclick = null;
          cancelBtn.onclick = null;
          modal.onclick = null;
          ViApp.deactivateModal(modal);
          resolve(val);
        };
        okBtn.onclick = () => done(true);
        cancelBtn.onclick = () => done(false);
        modal.onclick = (e) => {
          if (e.target === modal) done(false);
        };
        ViApp.activateModal(modal, {
          onClose: () => done(false),
          initialFocus: cancelBtn
        });
      });
    },

    promptDialog({ title = '修改昵称', initialValue = '', placeholder = '', maxLength = 16 }) {
      return new Promise((resolve) => {
        const modal = document.getElementById('promptModal');
        const input = document.getElementById('promptInput');
        const okBtn = document.getElementById('promptOkBtn');
        const cancelBtn = document.getElementById('promptCancelBtn');

        document.getElementById('promptTitle').textContent = title;
        input.value = initialValue;
        input.placeholder = placeholder;
        input.maxLength = maxLength;

        let settled = false;
        const done = (val) => {
          if (settled) return;
          settled = true;
          okBtn.onclick = null;
          cancelBtn.onclick = null;
          input.onkeydown = null;
          modal.onclick = null;
          ViApp.deactivateModal(modal);
          resolve(val);
        };
        okBtn.onclick = () => done(input.value.trim());
        cancelBtn.onclick = () => done(null);
        input.onkeydown = (e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            done(input.value.trim());
          }
        };
        modal.onclick = (e) => {
          if (e.target === modal) done(null);
        };
        ViApp.activateModal(modal, {
          onClose: () => done(null),
          initialFocus: input,
          selectInitial: true
        });
      });
    },

    openLightbox(items, startIndex = 0) {
      if (!items || !items.length) return;
      ViApp.lightboxList = items;
      ViApp.lightboxIdx = Math.max(0, Math.min(startIndex, items.length - 1));
      ViApp.renderLightboxSlide();
      const lbModal = document.getElementById('lightboxModal');
      ViApp.activateModal(lbModal, {
        onClose: () => ViApp.closeLightbox(),
        initialFocus: document.getElementById('lbCloseBtn')
      });
    },

    closeLightbox() {
      const lbModal = document.getElementById('lightboxModal');
      if (lbModal) ViApp.deactivateModal(lbModal);
    },

    renderLightboxSlide() {
      const item = ViApp.lightboxList[ViApp.lightboxIdx];
      if (!item) return;
      document.getElementById('lightboxImg').src = item.inlineUrl;
      document.getElementById('lbCaption').textContent = `${ViApp.lightboxIdx + 1}/${ViApp.lightboxList.length} · ${item.name}`;
      const dl = document.getElementById('lbDownloadBtn');
      dl.href = item.downloadUrl;
      dl.setAttribute('download', item.name);
      document.getElementById('lbPrevBtn').style.display = ViApp.lightboxList.length > 1 ? 'inline-flex' : 'none';
      document.getElementById('lbNextBtn').style.display = ViApp.lightboxList.length > 1 ? 'inline-flex' : 'none';
    },

    // Local Recent Uploads History (stored only in this browser)
    getRecentUploads() {
      try {
        const raw = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
        const now = Date.now();
        const valid = raw.filter((it) => it && it.code && it.expiresAtMs > now);
        if (valid.length !== raw.length) {
          localStorage.setItem(RECENT_KEY, JSON.stringify(valid));
        }
        return valid;
      } catch (_) {
        return [];
      }
    },

    saveRecentUpload(item, manageToken, label, e2eeKey = '') {
      const list = ViApp.getRecentUploads().filter((x) => x.code !== item.code);
      list.unshift({
        code: item.code,
        kind: item.kind,
        label: label || (item.kind === 'txt' ? '纯文本便签' : `${item.file_count} 个文件`),
        expiresAtMs: new Date(item.expires_at).getTime(),
        burn: Boolean(item.burn_after_read),
        hasPassword: Boolean(item.has_password),
        e2ee: Boolean(item.e2ee),
        e2eeKey: e2eeKey || '',
        manageToken: manageToken || ''
      });
      localStorage.setItem(RECENT_KEY, JSON.stringify(list.slice(0, 8)));
    },

    removeRecentUpload(code) {
      const list = ViApp.getRecentUploads().filter((x) => x.code !== code);
      localStorage.setItem(RECENT_KEY, JSON.stringify(list));
    },

    clearRecentUploads() {
      localStorage.removeItem(RECENT_KEY);
    },

    docsLink(topic, showLabel = false) {
      // A separate tab keeps unsent content and P2P transfers in place.
      return `<a class="docs-link" href="/docs#${topic}" target="_blank" rel="noopener noreferrer"
        title="使用文档" aria-label="使用文档">${viIcon('help', 18)}${showLabel ? '<span>使用文档</span>' : ''}</a>`;
    },

    syncGuideLinks() {
      // Preserve the selected locale across tabs, never the current share URL.
      const lang = window.ViI18n?.getLang() || 'zh-CN';
      document.querySelectorAll('.docs-link, .docs-section h2 a').forEach(link => {
        link.search = '?lang=' + encodeURIComponent(lang);
      });
    },

    updatePageTitle() {
      const brand = ViApp.siteConfig.siteTitle || 'DropRelay';
      const tr = window.ViI18n ? window.ViI18n.t : (s) => s;
      const titles = {
        pan: `文件临时中转站 - 不限文件类型 · 单文件默认2GB与批量打包 - ${brand}`,
        img: `临时图片中转站 - 剪贴板贴图与阅后自毁 - ${brand}`,
        txt: `文本临时中转站 - 纯文本与密码安全暂存 - ${brand}`,
        p2p: `局域网飞传 - P2P极速互传与同网设备发现 - ${brand}`,
        'mcp-hub': `MCP 智能接入中心 - AI 客户端一键接入文件中转站 - ${brand}`,
        docs: tr('使用文档') + ' - ' + brand,
        feedback: `游客反馈与功能建议 - 社区共建与采纳回复 - ${brand}`
      };
      const descriptions = {
        pan: '不限制文件格式类型 · 默认单文件上限 2 GB · 支持多文件与文件夹批量中转及勾选 ZIP 打包',
        img: '支持剪贴板 Ctrl+V 极速贴图、多图批量拖拽、高清在线画廊预览与一次性阅后自毁保护',
        txt: '原始字节流无损暂存代码片段、长密码与配置文件，4 位提取码直达，支持阅后即焚与密码保护',
        p2p: '免登录网页版局域网飞传，支持同网按需勾选免扫码自动发现直连、原生二进制 WebRTC 满速传输与手机熄屏断点续传，文件全程零落盘服务器',
        'mcp-hub': '原生内置 Streamable HTTP、SSE 与 CLI Stdio 三模式 Model Context Protocol 服务，一键生成主流 AI 客户端接入配置',
        docs: '文件、图片与文本中转、加密提取、设备互传和 MCP 接入指南。',
        feedback: '免登录提交功能许愿与问题反馈，自动脱敏保护访客隐私，实时查看管理员官方回复与采纳进度'
      };

      const route = ViApp.currentRoute || 'pan';
      const finalTitle = tr(titles[route] || titles.pan);
      const finalDesc = tr(descriptions[route] || descriptions.pan);
      document.title = finalTitle;

      try {
        if (!document.querySelector) return;
        const setMeta = (sel, val) => {
          const el = document.querySelector(sel);
          if (el && val) el.setAttribute('content', val);
        };
        setMeta('meta[name="description"]', finalDesc);
        setMeta('meta[property="og:title"]', finalTitle);
        setMeta('meta[property="og:description"]', finalDesc);
        setMeta('meta[name="twitter:title"]', finalTitle);
        setMeta('meta[name="twitter:description"]', finalDesc);

        const pathname = window.location.pathname === '/qq' ? '/p2p' : (window.location.pathname || '/');
        const sp = new URLSearchParams(window.location.search || '');
        const hasEphemeral = Boolean(sp.get('code') || sp.get('connect') || sp.get('pair') || sp.get('token'));
        const explicitLang = sp.get('lang') && sp.get('lang').toLowerCase() !== 'auto' ? sp.get('lang') : '';
        const canonicalHref = window.location.origin + pathname + (!hasEphemeral && explicitLang ? `?lang=${encodeURIComponent(explicitLang)}` : '');

        const canonEl = document.querySelector('link[rel="canonical"]');
        if (canonEl) canonEl.setAttribute('href', canonicalHref);
        setMeta('meta[property="og:url"]', canonicalHref);

        setMeta(
          'meta[name="robots"]',
          hasEphemeral
            ? 'noindex, nofollow, noarchive'
            : (window.location.pathname === '/qq'
              ? 'noindex, follow'
              : 'index, follow, max-image-preview:large, max-snippet:-1, max-video-preview:-1')
        );
      } catch (_) {}
    },

    getTheme() {
      const attr = document.documentElement.getAttribute('data-theme');
      if (attr === 'dark' || attr === 'light') return attr;
      try {
        return localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light';
      } catch (_) {
        return 'light';
      }
    },

    applyTheme(nextTheme, persist = false) {
      const theme = nextTheme === 'dark' ? 'dark' : 'light';
      ViApp.theme = theme;
      document.documentElement.setAttribute('data-theme', theme);
      if (persist) {
        try {
          localStorage.setItem(THEME_KEY, theme);
        } catch (_) {}
      }
      const isDark = theme === 'dark';
      const iconName = isDark ? 'sun' : 'moon';
      const tipRaw = isDark ? '切换为浅色模式' : '切换为深色模式';
      const tipText = window.ViI18n ? window.ViI18n.t(tipRaw) : tipRaw;
      ['desktopThemeBtn', 'mobileThemeBtn'].forEach((id) => {
        const btn = document.getElementById(id);
        if (!btn) return;
        btn.innerHTML = viIcon(iconName, 16);
        btn.setAttribute('title', tipText);
        btn.setAttribute('aria-label', tipText);
        btn.setAttribute('aria-pressed', String(isDark));
      });
    },

    toggleTheme() {
      const next = ViApp.getTheme() === 'dark' ? 'light' : 'dark';
      ViApp.applyTheme(next, true);
    },

    renderStageCallout() {
      const stage = document.getElementById('mainStage');
      if (!stage) return;
      const { announcement, allowUpload } = ViApp.siteConfig;
      const isMaintenance = allowUpload === false;
      const hasAnnouncement = Boolean(announcement);

      let bar = document.getElementById('siteStageCallout');
      if (!isMaintenance && !hasAnnouncement) {
        if (bar) bar.remove();
        return;
      }

      if (!bar) {
        bar = document.createElement('div');
        bar.id = 'siteStageCallout';
        bar.className = 'site-callout-stack';
        stage.insertBefore(bar, stage.firstChild);
      } else if (stage.firstChild !== bar) {
        stage.insertBefore(bar, stage.firstChild);
      }

      const blocks = [];
      if (isMaintenance) {
        blocks.push(`
          <div class="site-callout-banner maintenance" role="status">
            <span class="site-callout-icon">${viIcon('alert', 17)}</span>
            <div class="site-callout-body">
              维护中，暂停上传，仍可提取。
            </div>
          </div>
        `);
      }
      if (hasAnnouncement) {
        blocks.push(`
          <div class="site-callout-banner announcement" role="region" aria-label="站点公告">
            <span class="site-callout-icon">${viIcon('megaphone', 17)}</span>
            <div class="site-callout-body">${ViApp.escapeHtml(announcement)}</div>
          </div>
        `);
      }
      bar.innerHTML = blocks.join('');
    },

    async refreshStats() {
      try {
        const res = await fetch('/api/stats', { cache: 'no-store' });
        const data = await res.json();
        if (data && data.ok) {
          ViApp.stats = data.stats;
          ViApp.ipQuota = data.ip_quota || null;
          if (typeof data.site_title === 'string') {
            ViApp.siteConfig.siteTitle = data.site_title.trim();
          }
          if (typeof data.announcement === 'string') {
            ViApp.siteConfig.announcement = data.announcement.trim();
          }
          if (typeof data.allow_upload === 'boolean') {
            ViApp.siteConfig.allowUpload = data.allow_upload;
          }
          if (typeof data.active_storage === 'string') {
            ViApp.siteConfig.activeStorage = data.active_storage;
          }
          if (typeof data.mcp_enabled === 'boolean') {
            ViApp.siteConfig.mcpEnabled = data.mcp_enabled;
          }
          if (typeof data.mcp_require_token === 'boolean') {
            ViApp.siteConfig.mcpRequireToken = data.mcp_require_token;
          }
          if (typeof data.ip_upload_limit_count === 'number') {
            ViApp.siteConfig.ipUploadLimitCount = data.ip_upload_limit_count;
          }
          if (typeof data.ip_upload_window_seconds === 'number') {
            ViApp.siteConfig.ipUploadWindowSeconds = data.ip_upload_window_seconds;
          }
          if (typeof data.ip_max_active_items === 'number') {
            ViApp.siteConfig.ipMaxActiveItems = data.ip_max_active_items;
          }
          if (typeof data.ip_max_active_mb === 'number') {
            ViApp.siteConfig.ipMaxActiveMB = data.ip_max_active_mb;
          }
          if (typeof data.ip_upload_max_mb === 'number') {
            ViApp.siteConfig.ipUploadMaxMB = data.ip_upload_max_mb;
          }
          if (typeof data.ip_extract_fail_limit === 'number') {
            ViApp.siteConfig.ipExtractFailLimit = data.ip_extract_fail_limit;
          }
          if (typeof data.ip_extract_window_seconds === 'number') {
            ViApp.siteConfig.ipExtractWindowSeconds = data.ip_extract_window_seconds;
          }
          if (typeof data.pin_code_mode === 'string' && data.pin_code_mode) {
            ViApp.siteConfig.pinCodeMode = data.pin_code_mode;
            const qInp = document.getElementById('quickExtractInput');
            if (qInp) {
              qInp.setAttribute('inputmode', ViApp.pinModeSpec().inputMode);
            }
          }
          if (typeof data.feedback_enabled === 'boolean') {
            ViApp.siteConfig.feedbackEnabled = data.feedback_enabled;
          }
          if (typeof data.feedback_auto_public === 'boolean') {
            ViApp.siteConfig.feedbackAutoPublic = data.feedback_auto_public;
          }
          if (typeof data.feedback_max_chars === 'number') {
            ViApp.siteConfig.feedbackMaxChars = data.feedback_max_chars;
          }
          const fbNav = document.querySelector('.nav-item[data-route="feedback"]');
          if (fbNav) {
            fbNav.style.display = ViApp.siteConfig.feedbackEnabled === false && ViApp.currentRoute !== 'feedback' ? 'none' : '';
          }
          ViApp.updatePageTitle();
          ViApp.renderStageCallout();

          const q = ViApp.ipQuota || {
            active_items_used: 0,
            active_items_max: ViApp.siteConfig.ipMaxActiveItems,
            active_bytes_used: 0,
            active_bytes_max: Number(ViApp.siteConfig.ipMaxActiveMB || 0) * 1024 * 1024,
            window_count_used: 0,
            window_count_max: ViApp.siteConfig.ipUploadLimitCount,
            window_bytes_used: 0,
            window_bytes_max: Number(ViApp.siteConfig.ipUploadMaxMB || 0) * 1024 * 1024,
            window_seconds: ViApp.siteConfig.ipUploadWindowSeconds || 60
          };
          const elActBytes = document.getElementById('telIpActiveBytes');
          const elActItems = document.getElementById('telIpActiveItems');
          const elWinBytes = document.getElementById('telIpWinBytes');
          const elWinLabel = document.getElementById('telIpWinLabel');
          const elWinCount = document.getElementById('telIpWinCount');
          if (elActBytes) {
            elActBytes.textContent = q.active_bytes_max > 0
              ? `${ViApp.formatBytes(q.active_bytes_used)} / ${ViApp.formatBytes(q.active_bytes_max)}`
              : `${ViApp.formatBytes(q.active_bytes_used)} / 不限`;
          }
          if (elActItems) {
            elActItems.textContent = q.active_items_max > 0
              ? `${Number(q.active_items_used || 0)} / ${q.active_items_max} 项`
              : `${Number(q.active_items_used || 0)} 项 / 不限`;
          }
          if (elWinBytes) {
            elWinBytes.textContent = q.window_bytes_max > 0
              ? `${ViApp.formatBytes(q.window_bytes_used)} / ${ViApp.formatBytes(q.window_bytes_max)}`
              : `${ViApp.formatBytes(q.window_bytes_used)} / 不限`;
          }
          if (elWinLabel) {
            elWinLabel.textContent = `窗口频次 (${Number(q.window_seconds || 60)}s)`;
          }
          if (elWinCount) {
            elWinCount.textContent = q.window_count_max > 0
              ? `${Number(q.window_count_used || 0)} / ${q.window_count_max} 次`
              : `${Number(q.window_count_used || 0)} 次 / 不限`;
          }
          window.dispatchEvent(new CustomEvent('vi-stats-updated', { detail: data }));
        }
      } catch (_) {}
    },

    resolveRoute(pathname, search = window.location.search) {
      if (pathname === '/img') return 'img';
      if (pathname === '/txt') return 'txt';
      if (pathname === '/p2p' || pathname === '/qq') return 'p2p';
      if (pathname === '/mcp-hub') return 'mcp-hub';
      if (pathname === '/feedback') return 'feedback';
      if (pathname === '/docs') return 'docs';
      if (search) {
        try {
          const sp = new URLSearchParams(search);
          const conn = (sp.get('connect') || sp.get('pair') || '').trim();
          if (/^\d{6}$/.test(conn)) return 'p2p';
        } catch (_) {}
      }
      return 'pan';
    },

    navigate(url, replace = false) {
      const parsed = new URL(url, window.location.origin);
      const nextRel = parsed.pathname + parsed.search + parsed.hash;
      const curRel = window.location.pathname + window.location.search + window.location.hash;
      if (replace) {
        window.history.replaceState({}, '', nextRel);
      } else if (curRel !== nextRel) {
        window.history.pushState({}, '', nextRel);
      }
      ViApp.closeMobileSidebar();
      ViApp.mountRoute();
      if (!parsed.hash) window.scrollTo(0, 0);
    },

    mountRoute() {
      if (typeof ViApp.cleanupCurrentView === 'function') {
        ViApp.cleanupCurrentView();
        ViApp.cleanupCurrentView = null;
      }

      const route = ViApp.resolveRoute(window.location.pathname);
      ViApp.currentRoute = route;

      document.querySelectorAll('.nav-item[data-route]').forEach((el) => {
        const active = el.getAttribute('data-route') === route;
        el.classList.toggle('active', active);
        if (active) el.setAttribute('aria-current', 'page');
        else el.removeAttribute('aria-current');
      });

      const stage = document.getElementById('mainStage');
      stage.classList.toggle('wide', route === 'p2p' || route === 'mcp-hub' || route === 'feedback' || route === 'docs');
      stage.classList.toggle('route-p2p', route === 'p2p');

      ViApp.updatePageTitle();

      if (route === 'p2p') {
        ViApp.cleanupCurrentView = window.ViP2P.mount(stage);
      } else if (route === 'mcp-hub') {
        ViApp.cleanupCurrentView = window.ViMCP.mount(stage);
      } else if (route === 'docs') {
        ViApp.cleanupCurrentView = window.ViDocs.mount(stage);
      } else if (route === 'feedback' && window.ViFeedback) {
        ViApp.cleanupCurrentView = window.ViFeedback.mount(stage);
      } else {
        ViApp.cleanupCurrentView = window.ViRelay.mount(stage, route);
      }
      ViApp.syncGuideLinks();
      ViApp.renderStageCallout();
      ViApp.refreshStats();
    },

    async quickLookupAndRoute(rawCode, explicitE2eeKey = '') {
      const parsed = ViApp.parseRelayPinAndKey(rawCode);
      const code = parsed.code;
      const keyHash = (explicitE2eeKey || parsed.e2eeKey)
        ? `#key=${encodeURIComponent(explicitE2eeKey || parsed.e2eeKey)}`
        : '';
      if (!ViApp.isValidRelayCode(code)) {
        ViApp.toast('请输入有效的 4 位或 6 位提取码', 'error');
        return;
      }
      try {
        const res = await fetch(`/api/relay/${encodeURIComponent(code)}`);
        const data = await res.json();
        if (!res.ok || !data.ok) {
          ViApp.toastApiError(data, '提取码不存在或已过期销毁');
          return;
        }
        const kind = data.item.kind;
        const targetPath = kind === 'img' ? '/img' : kind === 'txt' ? '/txt' : '/pan';
        ViApp.navigate(`${targetPath}?code=${encodeURIComponent(code)}${keyHash}`);
      } catch (_) {
        ViApp.toast('网络请求失败，请检查服务连接', 'error');
      }
    },

    closeMobileSidebar({ restoreFocus = false } = {}) {
      const sb = document.getElementById('mainSidebar');
      const ov = document.getElementById('sidebarOverlay');
      const hb = document.getElementById('hamburgerBtn');
      if (sb) sb.classList.remove('open');
      if (ov) ov.classList.remove('show');
      if (hb) {
        hb.setAttribute('aria-expanded', 'false');
        if (restoreFocus && typeof hb.focus === 'function') {
          hb.focus();
        }
      }
    },

    initShell() {
      // Initialize default Light Mode & bind SVG theme toggle buttons
      ViApp.applyTheme(ViApp.getTheme(), false);
      ['desktopThemeBtn', 'mobileThemeBtn'].forEach((id) => {
        const btn = document.getElementById(id);
        if (btn) {
          btn.addEventListener('click', () => ViApp.toggleTheme());
        }
      });
      window.addEventListener('vi-lang-changed', () => {
        ViApp.syncGuideLinks();
        ViApp.applyTheme(ViApp.getTheme(), false);
        ViApp.updatePageTitle();
      });

      // Hydrate static shell SVG icons
      document.getElementById('desktopBrandIcon').innerHTML = viIcon('microchip', 20);
      document.getElementById('mobileBrandIcon').innerHTML = viIcon('microchip', 19);
      document.getElementById('dragOverlayIcon').innerHTML = viIcon('cloudUpload', 52);
      document.querySelectorAll('[data-icon]').forEach((el) => {
        const sz = Number(el.getAttribute('data-icon-size')) || 17;
        el.innerHTML = viIcon(el.getAttribute('data-icon'), sz);
      });

      // Sidebar navigation links
      document.querySelectorAll('[data-nav]').forEach((link) => {
        link.addEventListener('click', (e) => {
          if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
          e.preventDefault();
          ViApp.navigate(link.getAttribute('href'));
        });
      });

      // Mobile drawer toggles
      const sidebar = document.getElementById('mainSidebar');
      const overlay = document.getElementById('sidebarOverlay');
      const hamburgerBtn = document.getElementById('hamburgerBtn');
      hamburgerBtn.addEventListener('click', () => {
        const open = sidebar.classList.toggle('open');
        overlay.classList.toggle('show', open);
        hamburgerBtn.setAttribute('aria-expanded', String(open));
      });
      document.getElementById('sidebarCloseBtn').addEventListener('click', () => ViApp.closeMobileSidebar({ restoreFocus: true }));
      overlay.addEventListener('click', () => ViApp.closeMobileSidebar({ restoreFocus: true }));

      // Priority 2 keyboard manager: active modal Escape close, Tab focus trap, and lightbox arrows
      document.addEventListener('keydown', (e) => {
        if (e.defaultPrevented || ViApp.openModalStack.length === 0) return;
        while (ViApp.openModalStack.length > 0 && !ViApp.openModalStack[ViApp.openModalStack.length - 1].modal.classList.contains('open')) {
          ViApp.openModalStack.pop();
        }
        if (ViApp.openModalStack.length === 0) return;
        const top = ViApp.openModalStack[ViApp.openModalStack.length - 1];

        if (e.key === 'Escape') {
          e.preventDefault();
          e.stopPropagation();
          e.stopImmediatePropagation();
          if (typeof top.onClose === 'function') {
            top.onClose();
          } else {
            ViApp.deactivateModal(top.modal);
          }
          return;
        }

        if (e.key === 'Tab') {
          const focusables = ViApp.getFocusableElements(top.modal);
          if (focusables.length === 0) {
            e.preventDefault();
            return;
          }
          const first = focusables[0];
          const last = focusables[focusables.length - 1];
          if (!top.modal.contains(document.activeElement)) {
            e.preventDefault();
            (e.shiftKey ? last : first).focus();
          } else if (e.shiftKey && document.activeElement === first) {
            e.preventDefault();
            last.focus();
          } else if (!e.shiftKey && document.activeElement === last) {
            e.preventDefault();
            first.focus();
          }
          return;
        }

        if (top.modal.id === 'lightboxModal' && ViApp.lightboxList.length > 1) {
          if (e.key === 'ArrowLeft') {
            e.preventDefault();
            ViApp.lightboxIdx = (ViApp.lightboxIdx - 1 + ViApp.lightboxList.length) % ViApp.lightboxList.length;
            ViApp.renderLightboxSlide();
          } else if (e.key === 'ArrowRight') {
            e.preventDefault();
            ViApp.lightboxIdx = (ViApp.lightboxIdx + 1) % ViApp.lightboxList.length;
            ViApp.renderLightboxSlide();
          }
        }
      });

      // Priority 3 Escape handler: mobile sidebar drawer (only if no language menu or modal consumed Escape)
      window.addEventListener('keydown', (e) => {
        if (e.key !== 'Escape' || e.defaultPrevented) return;
        if (document.querySelector('.vi-lang-switcher.open, .modal-backdrop.open')) return;
        if (sidebar.classList.contains('open')) {
          e.preventDefault();
          ViApp.closeMobileSidebar({ restoreFocus: true });
        }
      });

      // Sidebar quick extract box (supports 4d, 6d, 6a PINs & full E2EE share URLs)
      const qInput = document.getElementById('quickExtractInput');
      let qPastedKey = '';
      qInput.addEventListener('input', () => {
        const parsed = ViApp.parseRelayPinAndKey(qInput.value);
        if (parsed.e2eeKey) qPastedKey = parsed.e2eeKey;
        else if (!parsed.code) qPastedKey = '';
        qInput.value = parsed.code;
      });
      document.getElementById('quickExtractForm').addEventListener('submit', (e) => {
        e.preventDefault();
        const val = qInput.value;
        const k = qPastedKey;
        qInput.value = '';
        qPastedKey = '';
        ViApp.quickLookupAndRoute(val, k);
      });

      // QR Modal close
      const qrModal = document.getElementById('qrModal');
      document.getElementById('qrModalClose').addEventListener('click', () => ViApp.closeQRModal());
      qrModal.addEventListener('click', (e) => {
        if (e.target === qrModal) ViApp.closeQRModal();
      });

      // Lightbox controls
      const lbModal = document.getElementById('lightboxModal');
      document.getElementById('lbCloseBtn').addEventListener('click', () => ViApp.closeLightbox());
      lbModal.addEventListener('click', (e) => {
        if (e.target === lbModal) ViApp.closeLightbox();
      });
      document.getElementById('lbPrevBtn').addEventListener('click', () => {
        ViApp.lightboxIdx = (ViApp.lightboxIdx - 1 + ViApp.lightboxList.length) % ViApp.lightboxList.length;
        ViApp.renderLightboxSlide();
      });
      document.getElementById('lbNextBtn').addEventListener('click', () => {
        ViApp.lightboxIdx = (ViApp.lightboxIdx + 1) % ViApp.lightboxList.length;
        ViApp.renderLightboxSlide();
      });

      window.addEventListener('popstate', () => {
        // Native jumps between guide sections should preserve open details.
        if (ViApp.currentRoute === 'docs' && window.location.pathname === '/docs') return;
        ViApp.mountRoute();
      });
      ViApp.mountRoute();
      setInterval(() => ViApp.refreshStats(), 15000);
    }
  };

  window.ViApp = ViApp;
  document.addEventListener('DOMContentLoaded', () => ViApp.initShell());
})();
