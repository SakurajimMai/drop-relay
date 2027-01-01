// DropRelay Admin Console (/admin) — Zero external dependency SPA for storage backends, database engine, audit logs, items & policy
(function () {
  const SECRET_MASK = '********';

  const PROVIDERS = [
    {
      type: 'local',
      code: 'LOCAL',
      name: '本地磁盘存储',
      shortName: 'Local 本地磁盘',
      icon: 'hardDrive',
      tagline: '零覆写安全物理擦除 · 离线零外部依赖',
      desc: '直接存储在服务器本地文件系统。文件到期或销毁时自动执行零字节覆写 + fsync 同步后再 unlink 擦除。'
    },
    {
      type: 's3',
      code: 'S3',
      name: 'S3 兼容对象存储',
      shortName: 'S3 / MinIO',
      icon: 'cloud',
      tagline: 'AWS S3 · 自建 MinIO · 其他兼容存储',
      desc: '支持标准 AWS S3 以及自建 MinIO、Ceph RGW、华为云 OBS 等任意 S3 兼容协议存储桶。'
    },
    {
      type: 'r2',
      code: 'R2',
      name: 'Cloudflare R2',
      shortName: 'Cloudflare R2',
      icon: 'cloud',
      tagline: '零出口流量费 · Account ID 自动拼装端点',
      desc: '专为高频分发优化的 Cloudflare R2 对象存储，填写 Account ID 即可自动推导 R2 S3 API Endpoint。'
    },
    {
      type: 'oss',
      code: 'OSS',
      name: '阿里云对象存储 OSS',
      shortName: '阿里云 OSS',
      icon: 'cloud',
      tagline: 'Virtual-Hosted 寻址 · Region 自动推导',
      desc: '原生适配阿里云 OSS Virtual-Hosted 域名寻址规范，支持公网或 ECS 内网 Endpoint 高速传输。'
    },
    {
      type: 'cos',
      code: 'COS',
      name: '腾讯云对象存储 COS',
      shortName: '腾讯云 COS',
      icon: 'cloud',
      tagline: 'BucketName-AppID · Region 自动拼装',
      desc: '原生适配腾讯云 COS 虚拟主机域名寻址，支持 ap-guangzhou / ap-shanghai 等全地域自动拼装端点。'
    },
    {
      type: 'sftp',
      code: 'SFTP',
      name: 'SFTP 远程服务器',
      shortName: 'SFTP 远程主机',
      icon: 'server',
      tagline: 'SSH 密码或 PEM 私钥认证 · 流式传输',
      desc: '通过加密 SSH/SFTP 通道将中转文件流式存取在任意 Linux 远程存储主机或 NAS 目录上。'
    }
  ];

  const PROVIDER_MAP = Object.fromEntries(PROVIDERS.map((p) => [p.type, p]));

  const AUDIT_CATEGORY_META = {
    admin: { label: '后台运维', cls: 'admin' },
    security: { label: '安全', cls: 'security' },
    relay: { label: '前台中转', cls: 'relay' }
  };

  const AUDIT_STATUS_META = {
    success: { label: '成功', cls: 'success' },
    failed: { label: '失败', cls: 'failed' }
  };

  const state = {
    authenticated: false,
    sessionToken: '',
    defaultPasswordInUse: false,
    adminPath: '',
    adminPathPinnedByEnv: false,
    currentView: 'overview',
    activeStorage: 'local',
    overview: null,
    policy: null,
    profiles: {},
    draftProfiles: {},
    selectedProvider: 'local',
    selectedProviderInitialized: false,
    writeProbe: true,
    allowUpload: true,
    items: [],
    itemsFilterKind: '',
    itemsSearchQuery: '',
    expandedItems: new Set(),
    selectedItemCodes: new Set(),
    pollTimer: null,
    // Audit logs view state
    auditItems: [],
    auditTotal: 0,
    auditPage: 1,
    auditPageSize: 20,
    auditCategory: '',
    auditStatus: '',
    auditQuery: '',
    // Database engine view state
    dbInfo: null,
    dbDriver: 'sqlite',
    dbHotSwitch: true,
    dbDraft: null,
    dbDrafts: { sqlite: null, mysql: null },
    // MCP service & access tokens state
    mcpEnabled: true,
    mcpRequireToken: false,
    mcpTokens: [],
    lastCreatedPlainToken: null,
    // Guest feedback management state
    feedbackEnabled: true,
    feedbackAutoPublic: true,
    feedbackItems: [],
    feedbackTotal: 0,
    feedbackPage: 1,
    feedbackPageSize: 20,
    feedbackStatus: '',
    feedbackVis: '',
    feedbackCategory: '',
    feedbackQuery: '',
    feedbackStats: { total: 0, public: 0, pending: 0, replied: 0, adopted: 0, closed: 0, hidden: 0 },
    editingFeedbackItem: null,
    selectedFeedbackIds: new Set()
  };

  // ================= Utility Helpers =================
  function escapeHtml(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function formatBytes(bytes) {
    const b = Number(bytes || 0);
    if (b <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const idx = Math.min(Math.floor(Math.log(b) / Math.log(1024)), units.length - 1);
    const val = b / Math.pow(1024, idx);
    return `${val >= 100 || idx === 0 ? Math.round(val) : val.toFixed(val >= 10 ? 1 : 2)} ${units[idx]}`;
  }

  function formatDuration(sec) {
    const s = Math.max(0, Math.floor(Number(sec || 0)));
    if (s === 0) return '已到期';
    const d = Math.floor(s / 86400);
    const h = Math.floor((s % 86400) / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    if (d > 0) return `${d}天 ${h}小时 ${m}分`;
    if (h > 0) return `${h}小时 ${String(m).padStart(2, '0')}分`;
    if (m > 0) return `${m}分 ${String(r).padStart(2, '0')}秒`;
    return `${r}秒`;
  }

  function formatUptime(sec) {
    const s = Math.max(0, Math.floor(Number(sec || 0)));
    const d = Math.floor(s / 86400);
    const h = Math.floor((s % 86400) / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    if (d > 0) return `${d}天 ${h}小时 ${m}分`;
    if (h > 0) return `${h}小时 ${m}分 ${r}秒`;
    if (m > 0) return `${m}分 ${r}秒`;
    return `${r}秒`;
  }

  function formatDateTime(isoStr) {
    if (!isoStr) return '-';
    const dt = new Date(isoStr);
    if (Number.isNaN(dt.getTime())) return String(isoStr);
    const pad = (n) => String(n).padStart(2, '0');
    return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}:${pad(dt.getSeconds())}`;
  }

  function toast(message, type = 'info') {
    const stack = document.getElementById('toastStack');
    if (!stack) return;
    const el = document.createElement('div');
    el.className = `toast-item ${type}`;
    const iconName = type === 'success' ? 'checkCircle' : type === 'error' ? 'alert' : 'microchip';
    el.innerHTML = `${viIcon(iconName, 16)}<span>${escapeHtml(message)}</span>`;
    stack.appendChild(el);
    setTimeout(() => {
      el.style.opacity = '0';
      el.style.transition = 'opacity 0.25s ease';
      setTimeout(() => el.remove(), 260);
    }, 3000);
  }

  async function copyText(text, okMsg = '已复制到剪贴板') {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
        toast(okMsg, 'success');
        return;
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
    try { ok = document.execCommand('copy'); } catch (_) {}
    ta.remove();
    if (ok) toast(okMsg, 'success');
    else toast('复制受浏览器限制，请手动复制', 'error');
  }

  function hydrateIcons(root = document) {
    root.querySelectorAll('[data-admin-icon]').forEach((el) => {
      const name = el.getAttribute('data-admin-icon');
      const size = Number(el.getAttribute('data-size')) || 17;
      el.innerHTML = viIcon(name, size);
    });
  }

  function bindSwitchElement(el, getVal, setVal) {
    if (!el) return;
    const toggle = () => {
      const next = !getVal();
      setVal(next);
      el.classList.toggle('active', next);
      el.setAttribute('aria-checked', String(next));
    };
    el.onclick = toggle;
    el.onkeydown = (e) => {
      if (e.key === ' ' || e.key === 'Enter') {
        e.preventDefault();
        toggle();
      }
    };
  }

  const openModalStack = [];

  function getFocusableElements(root) {
    if (!root) return [];
    const selector = 'button:not([disabled]), a[href], input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
    return Array.from(root.querySelectorAll(selector)).filter((el) => {
      if (el.getClientRects().length === 0) return false;
      const cs = window.getComputedStyle(el);
      return cs.display !== 'none' && cs.visibility !== 'hidden';
    });
  }

  function activateModal(modal, { onClose = null, initialFocus = null } = {}) {
    if (!modal) return;
    const existingIdx = openModalStack.findIndex((entry) => entry.modal === modal);
    if (existingIdx >= 0) {
      const entry = openModalStack[existingIdx];
      entry.onClose = onClose;
      openModalStack.splice(existingIdx, 1);
      openModalStack.push(entry);
    } else {
      const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      openModalStack.push({ modal, onClose, prevFocus });
    }
    modal.classList.add('open');

    setTimeout(() => {
      if (!modal.classList.contains('open')) return;
      let target = typeof initialFocus === 'function' ? initialFocus() : initialFocus;
      if (!target || !modal.contains(target) || target.disabled || target.getClientRects().length === 0) {
        const focusables = getFocusableElements(modal);
        target = focusables[0] || modal.querySelector('.modal-dialog') || modal;
        if (target && !target.hasAttribute('tabindex') && target.tabIndex < 0) {
          target.setAttribute('tabindex', '-1');
        }
      }
      if (target && typeof target.focus === 'function') {
        target.focus();
      }
    }, 20);
  }

  function deactivateModal(modal, { restoreFocus = true } = {}) {
    if (!modal) return;
    modal.classList.remove('open');
    const idx = openModalStack.findIndex((entry) => entry.modal === modal);
    const entry = idx >= 0 ? openModalStack.splice(idx, 1)[0] : null;
    if (
      restoreFocus &&
      openModalStack.length === 0 &&
      entry &&
      entry.prevFocus &&
      document.contains(entry.prevFocus) &&
      typeof entry.prevFocus.focus === 'function'
    ) {
      try {
        entry.prevFocus.focus();
      } catch (_) {}
    }
  }

  function confirmDialog({ title = '安全操作确认', message = '', confirmText = '确认执行', danger = true }) {
    return new Promise((resolve) => {
      const modal = document.getElementById('adminConfirmModal');
      document.getElementById('adminConfirmTitle').textContent = title;
      document.getElementById('adminConfirmMessage').textContent = message;
      const okBtn = document.getElementById('adminConfirmOkBtn');
      const cancelBtn = document.getElementById('adminConfirmCancelBtn');
      okBtn.textContent = confirmText;
      okBtn.className = danger ? 'btn-outline danger' : 'btn-outline';

      let settled = false;
      const done = (val) => {
        if (settled) return;
        settled = true;
        okBtn.onclick = null;
        cancelBtn.onclick = null;
        modal.onclick = null;
        deactivateModal(modal);
        resolve(val);
      };
      okBtn.onclick = () => done(true);
      cancelBtn.onclick = () => done(false);
      modal.onclick = (e) => {
        if (e.target === modal) done(false);
      };
      activateModal(modal, {
        onClose: () => done(false),
        initialFocus: cancelBtn
      });
    });
  }

  function purgeConfirmDialog() {
    return new Promise((resolve) => {
      const modal = document.getElementById('adminPurgeModal');
      const input = document.getElementById('purgeConfirmInput');
      const okBtn = document.getElementById('adminPurgeOkBtn');
      const cancelBtn = document.getElementById('adminPurgeCancelBtn');

      input.value = '';
      okBtn.disabled = true;

      const onInput = () => {
        okBtn.disabled = input.value.trim() !== 'PURGE';
      };
      input.oninput = onInput;

      let settled = false;
      const done = (confirmed) => {
        if (settled) return;
        settled = true;
        input.oninput = null;
        input.onkeydown = null;
        okBtn.onclick = null;
        cancelBtn.onclick = null;
        modal.onclick = null;
        deactivateModal(modal);
        resolve(confirmed);
      };

      input.onkeydown = (e) => {
        if (e.key === 'Enter' && input.value.trim() === 'PURGE') {
          e.preventDefault();
          done(true);
        }
      };
      okBtn.onclick = () => {
        if (input.value.trim() === 'PURGE') done(true);
      };
      cancelBtn.onclick = () => done(false);
      modal.onclick = (e) => {
        if (e.target === modal) done(false);
      };
      activateModal(modal, {
        onClose: () => done(false),
        initialFocus: input
      });
    });
  }

  function auditCleanupDialog() {
    return new Promise((resolve) => {
      const modal = document.getElementById('adminAuditCleanupModal');
      const daysInput = document.getElementById('auditKeepDaysInput');
      const clearCheck = document.getElementById('auditClearAllCheck');
      const okBtn = document.getElementById('auditCleanupOkBtn');
      const cancelBtn = document.getElementById('auditCleanupCancelBtn');

      daysInput.value = '7';
      clearCheck.checked = false;

      let settled = false;
      const done = (val) => {
        if (settled) return;
        settled = true;
        okBtn.onclick = null;
        cancelBtn.onclick = null;
        modal.onclick = null;
        deactivateModal(modal);
        resolve(val);
      };
      okBtn.onclick = () => {
        const keepDays = Math.max(0, Math.min(3650, Math.floor(Number(daysInput.value || 0))));
        done({ confirmed: true, keepDays, clearAll: clearCheck.checked });
      };
      cancelBtn.onclick = () => done({ confirmed: false });
      modal.onclick = (e) => {
        if (e.target === modal) done({ confirmed: false });
      };
      activateModal(modal, {
        onClose: () => done({ confirmed: false }),
        initialFocus: daysInput
      });
    });
  }

  // ================= Dynamic Stealth Entrance Path & API Client =================
  function detectAdminBasePath() {
    const attrPath = document.body && document.body.getAttribute('data-admin-path');
    if (attrPath && attrPath.startsWith('/')) {
      return attrPath.replace(/\/+$/, '');
    }
    const cleanPath = (window.location.pathname || '').replace(/\/+$/, '');
    const firstSeg = cleanPath.split('/')[1] || '';
    return firstSeg ? `/${firstSeg}` : '';
  }

  function syncAdminPathState(nextPath, pinnedByEnv) {
    if (nextPath && typeof nextPath === 'string' && nextPath.startsWith('/')) {
      state.adminPath = nextPath.replace(/\/+$/, '');
      if (document.body) {
        document.body.setAttribute('data-admin-path', state.adminPath);
      }
    } else if (!state.adminPath) {
      state.adminPath = detectAdminBasePath();
    }
    if (typeof pinnedByEnv === 'boolean') {
      state.adminPathPinnedByEnv = pinnedByEnv;
    }

    const base = state.adminPath || detectAdminBasePath();
    ['desktopAdminBrand', 'mobileAdminBrand'].forEach((id) => {
      const el = document.getElementById(id);
      if (el && base) el.setAttribute('href', base);
    });

    const urlCode = document.getElementById('currentAdminEntryUrl');
    if (urlCode && base) {
      urlCode.textContent = `${window.location.origin}${base}`;
    }
    const pathInp = document.getElementById('entryPathNewInput');
    if (pathInp && base && !pathInp.value) {
      pathInp.value = base;
    }
    const pinNotice = document.getElementById('entryPathEnvPinNotice');
    if (pinNotice) {
      pinNotice.style.display = state.adminPathPinnedByEnv ? 'block' : 'none';
    }
  }

  function resolveAdminApiUrl(url) {
    const base = state.adminPath || detectAdminBasePath();
    if (typeof url === 'string' && url.startsWith('/api/admin/')) {
      return `${base}/api/${url.slice('/api/admin/'.length)}`;
    }
    if (typeof url === 'string' && url.startsWith('/api/')) {
      return `${base}${url}`;
    }
    return url;
  }

  function generateClientRandomAdminPath() {
    const alphabet = 'abcdefghjkmnpqrstuvwxyz23456789';
    const bytes = new Uint8Array(12);
    if (window.crypto && window.crypto.getRandomValues) {
      window.crypto.getRandomValues(bytes);
    } else {
      for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
    }
    let slug = '';
    for (let i = 0; i < bytes.length; i++) {
      slug += alphabet[bytes[i] % alphabet.length];
    }
    return `/panel-${slug}`;
  }

  async function apiFetch(url, options = {}, { skipAuthRedirect = false } = {}) {
    const resolvedUrl = resolveAdminApiUrl(url);
    const headers = Object.assign({ Accept: 'application/json' }, options.headers || {});
    if (options.body && typeof options.body === 'object' && !(options.body instanceof FormData)) {
      headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(options.body);
    }
    if (state.sessionToken) {
      headers['Authorization'] = `Bearer ${state.sessionToken}`;
    }
    const res = await fetch(resolvedUrl, Object.assign({
      credentials: 'same-origin',
      cache: 'no-store'
    }, options, { headers }));

    let data = null;
    try {
      data = await res.json();
    } catch (_) {
      data = { ok: false, error: `服务器响应异常 (HTTP ${res.status})` };
    }

    if (res.status === 401 && !skipAuthRedirect) {
      handleSessionExpired();
      return { res, data };
    }
    return { res, data };
  }

  function handleSessionExpired(noticeMsg = '登录会话已失效或超时，请重新验证密码') {
    stopOverviewPolling();
    state.authenticated = false;
    state.sessionToken = '';
    showLoginGate({ infoMsg: '', errMsg: noticeMsg });
  }

  // ================= Boot & Authentication Flow =================
  async function checkSessionOnBoot() {
    try {
      const { res, data } = await apiFetch('/api/admin/session', { method: 'GET' }, { skipAuthRedirect: true });
      document.getElementById('adminBootScreen').style.display = 'none';
      if (res.ok && data && data.authenticated) {
        state.authenticated = true;
        state.defaultPasswordInUse = Boolean(data.default_password_in_use);
        syncAdminPathState(data.admin_path, data.admin_path_pinned_by_env);
        await enterWorkspace();
      } else {
        showLoginGate();
      }
    } catch (_) {
      document.getElementById('adminBootScreen').style.display = 'none';
      showLoginGate({ errMsg: '无法连接后端服务，请检查服务是否正常运行' });
    }
  }

  function showLoginGate({ infoMsg = '', errMsg = '' } = {}) {
    document.getElementById('adminBootScreen').style.display = 'none';
    document.getElementById('adminWorkspace').style.display = 'none';
    const gate = document.getElementById('adminLoginGate');
    gate.style.display = 'flex';

    const infoEl = document.getElementById('loginInfoBanner');
    const errEl = document.getElementById('loginErrorBanner');
    infoEl.style.display = infoMsg ? 'block' : 'none';
    infoEl.textContent = infoMsg;
    errEl.style.display = errMsg ? 'block' : 'none';
    errEl.textContent = errMsg;

    const pwdInput = document.getElementById('loginPasswordInput');
    pwdInput.value = '';
    setTimeout(() => pwdInput.focus(), 40);
  }

  async function submitLogin(e) {
    e.preventDefault();
    const pwdInput = document.getElementById('loginPasswordInput');
    const btn = document.getElementById('loginSubmitBtn');
    const errEl = document.getElementById('loginErrorBanner');
    const infoEl = document.getElementById('loginInfoBanner');
    const password = pwdInput.value;

    if (!password) {
      errEl.textContent = '请输入管理员密码';
      errEl.style.display = 'block';
      pwdInput.focus();
      return;
    }

    btn.disabled = true;
    errEl.style.display = 'none';
    infoEl.style.display = 'none';

    try {
      const { res, data } = await apiFetch('/api/admin/login', {
        method: 'POST',
        body: { password }
      }, { skipAuthRedirect: true });

      if (res.ok && data && data.ok) {
        state.authenticated = true;
        state.sessionToken = data.token || '';
        state.defaultPasswordInUse = Boolean(data.default_password_in_use);
        syncAdminPathState(data.admin_path, data.admin_path_pinned_by_env);
        pwdInput.value = '';
        toast('管理员身份验证通过', 'success');
        await enterWorkspace();
      } else {
        const msg = data?.error || (res.status === 429 ? '登录尝试过于频繁，请稍后再试' : '管理员密码错误');
        errEl.textContent = msg;
        errEl.style.display = 'block';
        pwdInput.select();
      }
    } catch (_) {
      errEl.textContent = '网络请求失败，请检查后端服务状态';
      errEl.style.display = 'block';
    } finally {
      btn.disabled = false;
    }
  }

  async function doLogout() {
    try {
      await apiFetch('/api/admin/logout', { method: 'POST' }, { skipAuthRedirect: true });
    } catch (_) {}
    stopOverviewPolling();
    state.authenticated = false;
    state.sessionToken = '';
    state.selectedProviderInitialized = false;
    showLoginGate({ infoMsg: '已安全退出管理控制台' });
  }

  async function enterWorkspace() {
    document.getElementById('adminLoginGate').style.display = 'none';
    document.getElementById('adminWorkspace').style.display = 'block';
    updateDefaultPasswordBanner();

    // Load overview + settings in parallel for immediate responsiveness
    await Promise.all([
      loadOverview({ silent: true }),
      loadSettings({ silent: true })
    ]);

    switchView(state.currentView || 'overview');
    startOverviewPolling();
  }

  function updateDefaultPasswordBanner() {
    const banner = document.getElementById('defaultPwdBanner');
    if (banner) {
      banner.style.display = state.defaultPasswordInUse ? 'flex' : 'none';
    }
  }

  function startOverviewPolling() {
    stopOverviewPolling();
    state.pollTimer = setInterval(() => {
      if (!state.authenticated) return;
      if (state.currentView === 'overview') {
        loadOverview({ silent: true });
      }
    }, 15000);
  }

  function stopOverviewPolling() {
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
  }

  // ================= Navigation & Active Storage Indicators =================
  function closeMobileSidebar({ restoreFocus = false } = {}) {
    const sb = document.getElementById('adminSidebar');
    const ov = document.getElementById('adminSidebarOverlay');
    const hb = document.getElementById('adminHamburgerBtn');
    if (sb) sb.classList.remove('open');
    if (ov) ov.classList.remove('show');
    if (hb) {
      hb.setAttribute('aria-expanded', 'false');
      if (restoreFocus && typeof hb.focus === 'function') {
        hb.focus();
      }
    }
  }

  function switchView(viewName) {
    const valid = ['overview', 'storage', 'database', 'mcp', 'items', 'feedback', 'audit', 'policy'];
    const target = valid.includes(viewName) ? viewName : 'overview';
    state.currentView = target;
    closeMobileSidebar();

    document.querySelectorAll('.admin-nav-btn[data-view]').forEach((btn) => {
      btn.classList.toggle('active', btn.getAttribute('data-view') === target);
    });

    document.getElementById('viewOverview').style.display = target === 'overview' ? 'block' : 'none';
    document.getElementById('viewStorage').style.display = target === 'storage' ? 'block' : 'none';
    document.getElementById('viewDatabase').style.display = target === 'database' ? 'block' : 'none';
    document.getElementById('viewMcp').style.display = target === 'mcp' ? 'block' : 'none';
    document.getElementById('viewItems').style.display = target === 'items' ? 'block' : 'none';
    const fbView = document.getElementById('viewFeedback');
    if (fbView) fbView.style.display = target === 'feedback' ? 'block' : 'none';
    document.getElementById('viewAudit').style.display = target === 'audit' ? 'block' : 'none';
    document.getElementById('viewPolicy').style.display = target === 'policy' ? 'block' : 'none';

    if (target === 'overview') {
      loadOverview({ silent: true });
    } else if (target === 'storage') {
      renderProviderCards();
      renderStorageForm();
    } else if (target === 'database') {
      loadDatabase({ silent: true });
    } else if (target === 'mcp') {
      loadMcpAdmin({ silent: true });
    } else if (target === 'items') {
      loadItems({ silent: true });
    } else if (target === 'feedback') {
      loadAdminFeedback({ silent: true });
    } else if (target === 'audit') {
      loadAuditLogs({ silent: true });
    } else if (target === 'policy') {
      if (state.policy) populatePolicyForm(state.policy);
      else loadSettings({ silent: true });
    }
  }

  function updateSidebarActiveStorage(storageType) {
    const t = PROVIDER_MAP[storageType] ? storageType : 'local';
    state.activeStorage = t;
    const meta = PROVIDER_MAP[t];

    const codeEl = document.getElementById('sidebarStorageCode');
    const nameEl = document.getElementById('sidebarStorageName');
    const iconEl = document.getElementById('sidebarStorageIcon');
    const mobilePill = document.getElementById('mobileStoragePill');

    if (codeEl) codeEl.textContent = meta.code;
    if (nameEl) nameEl.textContent = meta.name;
    if (iconEl) iconEl.innerHTML = viIcon(meta.icon, 16);
    if (mobilePill) mobilePill.textContent = meta.code;
  }

  // ================= View 1: Overview & Maintenance =================
  async function loadOverview({ silent = false } = {}) {
    try {
      const { res, data } = await apiFetch('/api/admin/overview', { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '获取总览数据失败', 'error');
        return;
      }
      state.overview = data;
      if (data.active_storage) {
        updateSidebarActiveStorage(data.active_storage);
      }
      if (data.policy) {
        state.policy = data.policy;
        syncMcpNavPillFromPolicy(data.policy);
        state.feedbackEnabled = data.policy.feedback_enabled !== false;
        state.feedbackAutoPublic = data.policy.feedback_auto_public !== false;
      }
      if (data.feedback_stats) {
        state.feedbackStats = data.feedback_stats;
        syncFeedbackNavPill(data.feedback_stats);
      }
      renderOverview(data);
    } catch (_) {
      if (!silent) toast('网络异常，无法刷新总览数据', 'error');
    }
  }

  function renderOverview(data) {
    const st = data.stats || {};
    const pol = data.policy || state.policy || {};
    const activeType = PROVIDER_MAP[data.active_storage] ? data.active_storage : 'local';
    const activeMeta = PROVIDER_MAP[activeType];

    // Update top upload mode badge
    const modeBadge = document.getElementById('ovUploadModeBadge');
    const allowUp = pol.allow_upload !== false;
    if (modeBadge) {
      modeBadge.className = allowUp ? 'vi-badge ok' : 'vi-badge warn';
      modeBadge.innerHTML = allowUp
        ? `${viIcon('checkCircle', 13)}<span>运行正常 · 允许新上传</span>`
        : `${viIcon('alert', 13)}<span>维护模式 · 已暂停新上传</span>`;
    }

    // Update sidebar items count badge
    const breakdown = data.storage_breakdown || {};
    const totalActiveItems = PROVIDERS.reduce((sum, p) => sum + Number(breakdown[p.type] || 0), 0)
      || (Number(st.pan_used || 0) + Number(st.img_batches_used || 0) + Number(st.txt_used || 0));
    const navPill = document.getElementById('navItemsCountPill');
    if (navPill) {
      navPill.textContent = String(totalActiveItems);
      navPill.style.display = 'inline-block';
    }

    // Percentages & bar classes
    const bytesUsed = Number(st.total_bytes_used || 0);
    const bytesMax = Math.max(1, Number(st.total_bytes_max || 1));
    const bytesPct = Math.min(100, Math.round((bytesUsed / bytesMax) * 100));
    const barClassFor = (pct) => (pct >= 90 ? 'cap-fill danger' : pct >= 75 ? 'cap-fill warn' : 'cap-fill');

    const panUsed = Number(st.pan_used || 0);
    const panMax = Math.max(1, Number(st.pan_max || 1));
    const panPct = Math.min(100, Math.round((panUsed / panMax) * 100));

    const imgFilesUsed = Number(st.img_files_used || 0);
    const imgFilesMax = Math.max(1, Number(st.img_files_max || 1));
    const txtUsed = Number(st.txt_used || 0);
    const txtMax = Math.max(1, Number(st.txt_max || 1));
    const imgTxtCombinedPct = Math.min(
      100,
      Math.round(((imgFilesUsed + txtUsed) / Math.max(1, imgFilesMax + txtMax)) * 100)
    );

    const grid = document.getElementById('ovMetricsGrid');
    grid.innerHTML = `
      <div class="metric-card highlight">
        <div class="mc-top">
          <span class="mc-label">当前生效存储引擎</span>
          <span class="mc-icon-box">${viIcon(activeMeta.icon, 18)}</span>
        </div>
        <div class="mc-value" style="font-family:var(--font-sans);font-size:1.22rem;">
          ${escapeHtml(activeMeta.name)}
          <span class="mc-unit" style="font-family:var(--font-mono);color:var(--success);">[${escapeHtml(activeMeta.code)}]</span>
        </div>
        <div class="mc-foot">
          <span>${escapeHtml(activeMeta.shortName)}</span>
          <button type="button" class="chip-btn" id="mcSwitchStorageBtn">切换 / 配置</button>
        </div>
      </div>

      <div class="metric-card">
        <div class="mc-top">
          <span class="mc-label">总存储空间水位</span>
          <span class="mc-icon-box">${viIcon('database', 17)}</span>
        </div>
        <div class="mc-value">
          ${escapeHtml(formatBytes(bytesUsed))}
          <span class="mc-unit">/ ${escapeHtml(formatBytes(st.total_bytes_max || 0))} (${bytesPct}%)</span>
        </div>
        <div>
          <div class="cap-track"><div class="${barClassFor(bytesPct)}" style="width:${bytesPct}%"></div></div>
        </div>
      </div>

      <div class="metric-card">
        <div class="mc-top">
          <span class="mc-label">文件中转池 (pan)</span>
          <span class="mc-icon-box">${viIcon('folder', 17)}</span>
        </div>
        <div class="mc-value">
          ${panUsed}<span class="mc-unit">/ ${Number(st.pan_max || 0)} 批</span>
        </div>
        <div>
          <div class="cap-track"><div class="${barClassFor(panPct)}" style="width:${panPct}%"></div></div>
        </div>
      </div>

      <div class="metric-card">
        <div class="mc-top">
          <span class="mc-label">图片与文本暂存池</span>
          <span class="mc-icon-box">${viIcon('images', 17)}</span>
        </div>
        <div class="mc-value" style="font-size:1.18rem;">
          ${imgFilesUsed}<span class="mc-unit">/${Number(st.img_files_max || 0)} 张</span>
          <span style="opacity:0.3;margin:0 4px;">|</span>
          ${txtUsed}<span class="mc-unit">/${Number(st.txt_max || 0)} 条</span>
        </div>
        <div>
          <div class="cap-track"><div class="${barClassFor(imgTxtCombinedPct)}" style="width:${imgTxtCombinedPct}%"></div></div>
        </div>
      </div>

      <div class="metric-card">
        <div class="mc-top">
          <span class="mc-label">局域网 P2P 在线设备</span>
          <span class="mc-icon-box">${viIcon('wifi', 17)}</span>
        </div>
        <div class="mc-value">
          ${Number(data.p2p_online || 0)}<span class="mc-unit">台实时在线</span>
        </div>
        <div class="mc-foot">
          <span>WebSocket 信令与同网发现</span>
          <a href="/p2p" target="_blank" rel="noopener" class="chip-btn" style="text-decoration:none;">打开飞传</a>
        </div>
      </div>

      <div class="metric-card">
        <div class="mc-top">
          <span class="mc-label">服务运行时长 &amp; 累计中转</span>
          <span class="mc-icon-box">${viIcon('activity', 17)}</span>
        </div>
        <div class="mc-value" style="font-size:1.16rem;">
          ${escapeHtml(formatUptime(data.uptime_seconds))}
        </div>
        <div class="mc-foot">
          <span>累计完成中转任务</span>
          <strong style="color:var(--primary);font-family:var(--font-mono);">${Number(st.total_processed_count || 0)} 次</strong>
        </div>
      </div>
    `;

    const switchBtn = document.getElementById('mcSwitchStorageBtn');
    if (switchBtn) {
      switchBtn.onclick = () => switchView('storage');
    }

    // Storage breakdown 6-backend cards
    const bdGrid = document.getElementById('ovBreakdownGrid');
    bdGrid.innerHTML = PROVIDERS.map((p) => {
      const count = Number(breakdown[p.type] || 0);
      const isActive = p.type === activeType;
      return `
        <button type="button" class="sb-item-card ${isActive ? 'is-active' : ''}" data-jump-provider="${escapeHtml(p.type)}" title="点击查看或配置 ${escapeHtml(p.name)}">
          <div class="sb-head">
            <span class="sb-code">${escapeHtml(p.code)}</span>
            ${isActive ? '<span class="sb-active-dot">当前生效</span>' : ''}
          </div>
          <div class="sb-count">${count} <span style="font-size:0.75rem;font-weight:600;color:var(--text-secondary);">项</span></div>
          <div class="sb-name">${escapeHtml(p.name)}</div>
        </button>
      `;
    }).join('');

    bdGrid.querySelectorAll('[data-jump-provider]').forEach((card) => {
      card.onclick = () => {
        const targetType = card.getAttribute('data-jump-provider');
        if (PROVIDER_MAP[targetType]) {
          state.selectedProvider = targetType;
          state.selectedProviderInitialized = true;
          switchView('storage');
        }
      };
    });
  }

  async function runMaintenanceCleanup() {
    const ok = await confirmDialog({
      title: '立即清理过期与已焚毁数据',
      message: '将立即扫描全部本地与云存储中转池，回收所有已到期或已完成阅后即焚的对象文件。确认执行吗？',
      confirmText: '立即执行清理',
      danger: false
    });
    if (!ok) return;

    const btn = document.getElementById('btnTriggerCleanup');
    const banner = document.getElementById('maintResultBanner');
    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/maintenance/cleanup', {
        method: 'POST',
        body: {}
      });
      if (res.ok && data && data.ok) {
        const msg = data.message || `过期巡检完成，共清理回收 ${Number(data.cleaned || 0)} 项数据`;
        toast(msg, 'success');
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `${msg}（本次清理数量：${Number(data.cleaned || 0)} 项）`;
        banner.style.display = 'block';
        await loadOverview({ silent: true });
      } else {
        toast(data?.error || '清理执行失败', 'error');
      }
    } catch (_) {
      toast('网络请求失败，无法执行清理', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function runMaintenancePurgeAll() {
    const confirmed = await purgeConfirmDialog();
    if (!confirmed) return;

    const btn = document.getElementById('btnTriggerPurgeAll');
    const banner = document.getElementById('maintResultBanner');
    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/maintenance/purge-all', {
        method: 'POST',
        body: { confirm: 'PURGE' }
      });
      if (res.ok && data && data.ok) {
        const msg = data.message || `已永久清空 ${Number(data.purged || 0)} 项在存中转数据`;
        toast(msg, 'success');
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `${msg}（累计销毁数量：${Number(data.purged || 0)} 项）`;
        banner.style.display = 'block';
        await loadOverview({ silent: true });
      } else {
        toast(data?.error || '清空操作失败', 'error');
      }
    } catch (_) {
      toast('网络请求失败，无法执行清空操作', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  // ================= Settings Loader (Storage Profiles & Policy) =================
  function normalizeProfile(type, raw = {}) {
    const p = raw || {};
    const isCloud = type === 's3' || type === 'r2' || type === 'oss' || type === 'cos';
    const isUnconfiguredCloud = isCloud
      && !p.bucket
      && !p.endpoint
      && !p.account_id
      && !p.access_key_id
      && !p.secret_access_key;

    return {
      type,
      local_dir: String(p.local_dir ?? ''),
      endpoint: String(p.endpoint ?? ''),
      region: String(p.region ?? (type === 'r2' && isUnconfiguredCloud ? 'auto' : '')),
      account_id: String(p.account_id ?? ''),
      bucket: String(p.bucket ?? ''),
      access_key_id: String(p.access_key_id ?? ''),
      secret_access_key: String(p.secret_access_key ?? ''),
      key_prefix: String(p.key_prefix ?? ''),
      use_ssl: isUnconfiguredCloud ? true : Boolean(p.use_ssl),
      force_path_style: Boolean(p.force_path_style),
      public_base_url: String(p.public_base_url ?? ''),
      sftp_host: String(p.sftp_host ?? ''),
      sftp_port: Number(p.sftp_port) > 0 ? Number(p.sftp_port) : 22,
      sftp_user: String(p.sftp_user ?? ''),
      sftp_password: String(p.sftp_password ?? ''),
      sftp_private_key: String(p.sftp_private_key ?? ''),
      sftp_base_dir: String(p.sftp_base_dir ?? '')
    };
  }

  function isProfileConfigured(type, p) {
    if (!p) return false;
    if (type === 'local') return true;
    if (type === 'sftp') return Boolean(p.sftp_host && p.sftp_user);
    if (type === 'r2') return Boolean(p.bucket && (p.account_id || p.endpoint) && p.access_key_id);
    if (type === 'oss' || type === 'cos') return Boolean(p.bucket && (p.region || p.endpoint) && p.access_key_id);
    return Boolean(p.bucket && p.endpoint && p.access_key_id);
  }

  async function loadSettings({ silent = false } = {}) {
    try {
      const { res, data } = await apiFetch('/api/admin/settings', { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载系统配置失败', 'error');
        return;
      }

      if (data.active_storage) {
        updateSidebarActiveStorage(data.active_storage);
      }

      const incomingProfiles = data.profiles || {};
      PROVIDERS.forEach((meta) => {
        const norm = normalizeProfile(meta.type, incomingProfiles[meta.type]);
        state.profiles[meta.type] = norm;
        state.draftProfiles[meta.type] = Object.assign({}, norm);
      });

      if (!state.selectedProviderInitialized) {
        state.selectedProvider = state.activeStorage || 'local';
        state.selectedProviderInitialized = true;
      }

      if (data.admin_path) {
        syncAdminPathState(data.admin_path, data.admin_path_pinned_by_env);
      }

      if (data.policy) {
        state.policy = data.policy;
        populatePolicyForm(data.policy);
      }

      if (state.currentView === 'storage') {
        renderProviderCards();
        renderStorageForm();
      }
    } catch (_) {
      if (!silent) toast('网络请求失败，无法加载系统配置', 'error');
    }
  }

  // ================= View 2: Multi-Backend Storage Engine Configuration =================
  function renderProviderCards() {
    const grid = document.getElementById('providerCardsGrid');
    if (!grid) return;

    grid.innerHTML = PROVIDERS.map((p) => {
      const isActive = p.type === state.activeStorage;
      const isSelected = p.type === state.selectedProvider;
      const configured = isProfileConfigured(p.type, state.profiles[p.type]);

      return `
        <button
          type="button"
          class="provider-card ${isSelected ? 'selected' : ''} ${isActive ? 'active-engine' : ''}"
          data-provider="${escapeHtml(p.type)}"
          role="tab"
          aria-selected="${isSelected ? 'true' : 'false'}"
        >
          <div class="pc-top">
            <div class="pc-icon-wrap">
              <span class="pc-icon-badge">${viIcon(p.icon, 18)}</span>
              <span class="pc-code">${escapeHtml(p.code)}</span>
            </div>
            <div class="pc-badges">
              ${isActive ? `<span class="pc-active-pill">${viIcon('checkCircle', 12)}<span>当前生效中</span></span>` : ''}
              ${!isActive && configured ? '<span class="pc-configured-pill">已配置</span>' : ''}
            </div>
          </div>
          <div class="pc-title">${escapeHtml(p.name)}</div>
          <div class="pc-sub">${escapeHtml(p.tagline)}</div>
        </button>
      `;
    }).join('');

    grid.querySelectorAll('[data-provider]').forEach((btn) => {
      btn.onclick = () => {
        const nextType = btn.getAttribute('data-provider');
        if (nextType === state.selectedProvider) return;
        // Persist unsaved form edits into draft before switching cards
        stashCurrentDraftFromDOM();
        state.selectedProvider = nextType;
        hideProbeBanner();
        renderProviderCards();
        renderStorageForm();
      };
    });
  }

  function hideProbeBanner() {
    const b = document.getElementById('storageProbeBanner');
    if (b) {
      b.style.display = 'none';
      b.textContent = '';
    }
  }

  function stashCurrentDraftFromDOM() {
    const container = document.getElementById('storageDynamicFields');
    if (!container || !container.dataset.renderedType) return;
    const t = container.dataset.renderedType;
    state.draftProfiles[t] = collectStorageProfileFromDOM(t);
  }

  function renderSecretLabelStatus(secretVal, inputId) {
    if (secretVal !== SECRET_MASK) return '';
    return `
      <span class="secret-saved-tag">已存密钥 (保持 ******** 不变则沿用)</span>
      <button type="button" class="secret-reset-btn" data-clear-secret="${escapeHtml(inputId)}">重新填写</button>
    `;
  }

  function renderStorageForm() {
    const type = state.selectedProvider || 'local';
    const meta = PROVIDER_MAP[type] || PROVIDER_MAP.local;
    const p = state.draftProfiles[type] || normalizeProfile(type, state.profiles[type]);
    const isActive = type === state.activeStorage;

    document.getElementById('stFormTitle').innerHTML = `${viIcon(meta.icon, 19)}<span>${escapeHtml(meta.name)} (${escapeHtml(meta.code)}) 参数配置</span>`;
    document.getElementById('stFormDesc').textContent = meta.desc;

    const badgesEl = document.getElementById('stFormStatusBadges');
    badgesEl.innerHTML = isActive
      ? `<span class="vi-badge ok">${viIcon('checkCircle', 13)}<span>当前正在承载所有新上传流量</span></span>`
      : `<span class="vi-badge">${viIcon('server', 13)}<span>待机候选引擎（可测试或一键切换生效）</span></span>`;

    const mount = document.getElementById('storageDynamicFields');
    mount.dataset.renderedType = type;

    if (type === 'local') {
      mount.innerHTML = `
        <div class="settings-grid">
          <div class="field-block full">
            <label class="field-label" for="fldLocalDir">
              ${viIcon('hardDrive', 15)}
              <span>本地文件存储目录 (local_dir)</span>
            </label>
            <input
              type="text"
              id="fldLocalDir"
              class="vi-input"
              value="${escapeHtml(p.local_dir)}"
              placeholder="留空默认使用 <数据目录>/items（推荐保持默认）"
            >
            <span class="field-hint">支持绝对路径或相对路径。若部署在 Docker 容器内，请确保目录位于已挂载的持久化 Volume 内。</span>
          </div>
        </div>
        <div class="admin-info-callout">
          <strong>本地零覆写安全擦除机制：</strong>文件到期、阅后即焚或手动销毁时，驱动会对 ≤4MB 文件执行全量零字节覆写（&gt;4MB 文件执行首尾各 512KB 零字节覆写）并调用 <code>fsync</code> 落盘后物理移除，防止磁盘残余恢复。
        </div>
      `;
    } else if (type === 'sftp') {
      mount.innerHTML = `
        <div class="settings-grid">
          <div class="field-block">
            <label class="field-label" for="fldSftpHost">
              ${viIcon('server', 15)}
              <span>SFTP 主机地址 (sftp_host) *</span>
            </label>
            <input type="text" id="fldSftpHost" class="vi-input" value="${escapeHtml(p.sftp_host)}" placeholder="例如：192.168.1.50 或 nas.example.com">
          </div>

          <div class="field-block">
            <label class="field-label" for="fldSftpPort">
              ${viIcon('terminal', 15)}
              <span>SSH / SFTP 端口 (sftp_port)</span>
            </label>
            <input type="number" id="fldSftpPort" class="vi-input" min="1" max="65535" value="${Number(p.sftp_port) || 22}" placeholder="22">
          </div>

          <div class="field-block">
            <label class="field-label" for="fldSftpUser">
              ${viIcon('users', 15)}
              <span>SSH 登录用户名 (sftp_user) *</span>
            </label>
            <input type="text" id="fldSftpUser" class="vi-input" value="${escapeHtml(p.sftp_user)}" placeholder="例如：root 或 relay">
          </div>

          <div class="field-block">
            <label class="field-label" for="fldSftpBaseDir">
              ${viIcon('folder', 15)}
              <span>远程存储根目录 (sftp_base_dir) *</span>
            </label>
            <input type="text" id="fldSftpBaseDir" class="vi-input" value="${escapeHtml(p.sftp_base_dir)}" placeholder="例如：/data/drop-relay/items">
            <span class="field-hint">若远程父目录不存在，驱动将在写入时自动递归创建。</span>
          </div>

          <div class="field-block full">
            <label class="field-label" for="fldSftpPassword" style="width:100%;">
              ${viIcon('key', 15)}
              <span>SSH 登录密码 (sftp_password，支持与私钥二选一或同时配置)</span>
              ${renderSecretLabelStatus(p.sftp_password, 'fldSftpPassword')}
            </label>
            <div class="input-with-action">
              <input type="password" id="fldSftpPassword" class="vi-input" value="${escapeHtml(p.sftp_password)}" placeholder="使用私钥认证时可留空" autocomplete="new-password">
              <button type="button" class="input-eye-btn" data-toggle-pwd="fldSftpPassword" aria-label="显示或隐藏密码">${viIcon('eye', 16)}</button>
            </div>
          </div>

          <div class="field-block full">
            <label class="field-label" for="fldSftpPrivateKey" style="width:100%;">
              ${viIcon('lock', 15)}
              <span>SSH PEM 私钥内容 (sftp_private_key，支持 RSA / Ed25519 / ECDSA)</span>
              ${renderSecretLabelStatus(p.sftp_private_key, 'fldSftpPrivateKey')}
            </label>
            <textarea
              id="fldSftpPrivateKey"
              class="vi-textarea admin-pem-textarea"
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;...&#10;-----END OPENSSH PRIVATE KEY-----"
            >${escapeHtml(p.sftp_private_key)}</textarea>
            <span class="field-hint">如已保存私钥会显示为 <code>********</code>；保持 <code>********</code> 不变即可继续沿用原私钥。</span>
          </div>
        </div>
      `;
    } else {
      // Cloud Object Storage: s3, r2, oss, cos
      const bucketHint = type === 'cos'
        ? '腾讯云 COS 必须包含 AppID 后缀，格式为 BucketName-AppID（例如：drop-relay-1250000000）'
        : '目标对象存储 Bucket 名称（请确保该存储桶已提前创建）';

      const regionLabel = type === 'oss'
        ? '阿里云地域 ID (region) *'
        : type === 'cos'
          ? '腾讯云所属地域 (region) *'
          : type === 'r2'
            ? 'R2 区域 (region，默认 auto)'
            : '区域 Region (region)';

      const regionPlaceholder = type === 'oss'
        ? '例如：oss-cn-hangzhou / oss-cn-shanghai'
        : type === 'cos'
          ? '例如：ap-guangzhou / ap-shanghai / ap-beijing'
          : type === 'r2'
            ? 'auto'
            : '例如：us-east-1（自建 MinIO 可填 us-east-1 或留空）';

      const endpointLabel = type === 's3'
        ? 'S3 服务端点 Endpoint (endpoint) *'
        : '自定义 Endpoint (endpoint，留空自动拼装)';

      const endpointPlaceholder = type === 's3'
        ? '例如：s3.amazonaws.com 或 http://192.168.1.20:9000'
        : type === 'r2'
          ? '留空将由 Account ID 自动拼装 <account_id>.r2.cloudflarestorage.com'
          : type === 'oss'
            ? '留空按 Region 自动拼装；同地域 ECS 可填 oss-cn-xxx-internal.aliyuncs.com'
            : '留空按 Region 自动拼装 cos.<region>.myqcloud.com';

      const akLabel = type === 'cos' ? '腾讯云 SecretId (access_key_id) *' : 'Access Key ID (access_key_id) *';
      const skLabel = type === 'cos' ? '腾讯云 SecretKey (secret_access_key) *' : 'Secret Access Key (secret_access_key) *';

      const pathStyleHint = type === 's3'
        ? '自建 MinIO 或使用 IP:Port 访问时建议开启 Path-Style；标准 AWS S3 可关闭'
        : '阿里云 OSS / 腾讯云 COS 标准要求使用 Virtual-Hosted 虚拟主机域名寻址，通常请保持关闭';

      mount.innerHTML = `
        <div class="settings-grid">
          ${type === 'r2' ? `
            <div class="field-block">
              <label class="field-label" for="fldAccountId">
                ${viIcon('microchip', 15)}
                <span>Cloudflare Account ID (account_id) *</span>
              </label>
              <input type="text" id="fldAccountId" class="vi-input" value="${escapeHtml(p.account_id)}" placeholder="例如：8f9e2a1b3c4d5e6f7a8b9c0d1e2f3a4b">
            </div>
          ` : ''}

          <div class="field-block">
            <label class="field-label" for="fldBucket">
              ${viIcon('database', 15)}
              <span>存储桶名称 Bucket (bucket) *</span>
            </label>
            <input type="text" id="fldBucket" class="vi-input" value="${escapeHtml(p.bucket)}" placeholder="${type === 'cos' ? 'drop-relay-1250000000' : 'drop-relay'}">
            <span class="field-hint">${escapeHtml(bucketHint)}</span>
          </div>

          <div class="field-block">
            <label class="field-label" for="fldRegion">
              ${viIcon('globe', 15)}
              <span>${escapeHtml(regionLabel)}</span>
            </label>
            <input type="text" id="fldRegion" class="vi-input" value="${escapeHtml(p.region)}" placeholder="${escapeHtml(regionPlaceholder)}">
          </div>

          <div class="field-block ${type === 'r2' ? '' : 'full'}">
            <label class="field-label" for="fldEndpoint">
              ${viIcon('link', 15)}
              <span>${escapeHtml(endpointLabel)}</span>
            </label>
            <input type="text" id="fldEndpoint" class="vi-input" value="${escapeHtml(p.endpoint)}" placeholder="${escapeHtml(endpointPlaceholder)}">
            <span class="field-hint live" id="liveEndpointHint"></span>
          </div>

          <div class="field-block">
            <label class="field-label" for="fldAccessKeyId">
              ${viIcon('key', 15)}
              <span>${escapeHtml(akLabel)}</span>
            </label>
            <input type="text" id="fldAccessKeyId" class="vi-input" value="${escapeHtml(p.access_key_id)}" placeholder="输入 AccessKey / SecretId" autocomplete="off">
          </div>

          <div class="field-block">
            <label class="field-label" for="fldSecretAccessKey" style="width:100%;">
              ${viIcon('lock', 15)}
              <span>${escapeHtml(skLabel)}</span>
              ${renderSecretLabelStatus(p.secret_access_key, 'fldSecretAccessKey')}
            </label>
            <div class="input-with-action">
              <input type="password" id="fldSecretAccessKey" class="vi-input" value="${escapeHtml(p.secret_access_key)}" placeholder="输入 SecretKey" autocomplete="new-password">
              <button type="button" class="input-eye-btn" data-toggle-pwd="fldSecretAccessKey" aria-label="显示或隐藏密钥">${viIcon('eye', 16)}</button>
            </div>
          </div>

          <div class="field-block">
            <label class="field-label" for="fldKeyPrefix">
              ${viIcon('folder', 15)}
              <span>对象路径前缀 Key Prefix (key_prefix)</span>
            </label>
            <input type="text" id="fldKeyPrefix" class="vi-input" value="${escapeHtml(p.key_prefix)}" placeholder="可选，例如：drop-relay/relay">
          </div>

          <div class="field-block">
            <label class="field-label" for="fldPublicBaseUrl">
              ${viIcon('externalLink', 15)}
              <span>自定义公开域名 URL (public_base_url，可选)</span>
            </label>
            <input type="text" id="fldPublicBaseUrl" class="vi-input" value="${escapeHtml(p.public_base_url)}" placeholder="可选，默认由中转站后端安全流式代理分发">
          </div>

          <div class="field-block">
            <div class="toggle-pill ${p.use_ssl ? 'active' : ''}" id="fldUseSSLToggle" role="switch" aria-checked="${p.use_ssl ? 'true' : 'false'}" tabindex="0">
              <div class="toggle-pill-label">
                ${viIcon('shield', 16)}
                <div>
                  <div>启用 HTTPS / TLS 加密连接 (use_ssl)</div>
                  <div class="toggle-sub-hint">公有云对象存储建议始终开启；仅内网明文 HTTP MinIO 需关闭</div>
                </div>
              </div>
              <span class="toggle-switch"></span>
            </div>
          </div>

          <div class="field-block">
            <div class="toggle-pill ${p.force_path_style ? 'active' : ''}" id="fldForcePathStyleToggle" role="switch" aria-checked="${p.force_path_style ? 'true' : 'false'}" tabindex="0">
              <div class="toggle-pill-label">
                ${viIcon('layers', 16)}
                <div>
                  <div>强制 Path-Style 路径寻址 (force_path_style)</div>
                  <div class="toggle-sub-hint">${escapeHtml(pathStyleHint)}</div>
                </div>
              </div>
              <span class="toggle-switch"></span>
            </div>
          </div>
        </div>
      `;

      // Bind toggles & live endpoint derivation preview
      let sslVal = Boolean(p.use_ssl);
      let pathVal = Boolean(p.force_path_style);

      const updateLiveHint = () => {
        const hintEl = document.getElementById('liveEndpointHint');
        if (!hintEl) return;
        const ep = (document.getElementById('fldEndpoint')?.value || '').trim();
        const reg = (document.getElementById('fldRegion')?.value || '').trim();
        const acc = (document.getElementById('fldAccountId')?.value || '').trim();
        const scheme = sslVal ? 'https://' : 'http://';

        if (ep) {
          const normalized = /^https?:\/\//i.test(ep) ? ep : `${scheme}${ep}`;
          hintEl.textContent = `当前使用自定义 Endpoint: ${normalized}`;
          return;
        }
        if (type === 'r2') {
          hintEl.textContent = acc
            ? `自动拼装 Endpoint: https://${acc}.r2.cloudflarestorage.com (Region: ${reg || 'auto'})`
            : '提示：填写 Cloudflare Account ID 后将自动拼装 <account_id>.r2.cloudflarestorage.com';
        } else if (type === 'oss') {
          if (reg) {
            const host = reg.startsWith('oss-') ? `${reg}.aliyuncs.com` : `oss-${reg}.aliyuncs.com`;
            hintEl.textContent = `自动拼装 Endpoint: ${scheme}${host} (${pathVal ? 'Path-Style' : 'Virtual-Hosted 域名寻址'})`;
          } else {
            hintEl.textContent = '提示：填写 Region（如 oss-cn-hangzhou）后将自动拼装 <region>.aliyuncs.com';
          }
        } else if (type === 'cos') {
          hintEl.textContent = reg
            ? `自动拼装 Endpoint: ${scheme}cos.${reg}.myqcloud.com (${pathVal ? 'Path-Style' : 'Virtual-Hosted 域名寻址'})`
            : '提示：填写 Region（如 ap-guangzhou）后将自动拼装 cos.<region>.myqcloud.com';
        } else {
          hintEl.textContent = '提示：可直接填写主机名（如 s3.amazonaws.com）或完整地址（如 http://127.0.0.1:9000）';
        }
      };

      bindSwitchElement(
        document.getElementById('fldUseSSLToggle'),
        () => sslVal,
        (v) => { sslVal = v; updateLiveHint(); }
      );
      bindSwitchElement(
        document.getElementById('fldForcePathStyleToggle'),
        () => pathVal,
        (v) => { pathVal = v; updateLiveHint(); }
      );

      ['fldEndpoint', 'fldRegion', 'fldAccountId'].forEach((id) => {
        const el = document.getElementById(id);
        if (el) el.addEventListener('input', updateLiveHint);
      });
      updateLiveHint();
    }

    // Bind password eye toggles and "重新填写" secret reset buttons inside dynamic form
    mount.querySelectorAll('[data-toggle-pwd]').forEach((btn) => {
      btn.onclick = () => {
        const targetId = btn.getAttribute('data-toggle-pwd');
        const inp = document.getElementById(targetId);
        if (!inp) return;
        const show = inp.type === 'password';
        inp.type = show ? 'text' : 'password';
        btn.innerHTML = viIcon(show ? 'eyeOff' : 'eye', 16);
      };
    });

    mount.querySelectorAll('[data-clear-secret]').forEach((btn) => {
      btn.onclick = () => {
        const targetId = btn.getAttribute('data-clear-secret');
        const inp = document.getElementById(targetId);
        if (!inp) return;
        inp.value = '';
        inp.focus();
        const tag = btn.previousElementSibling;
        if (tag && tag.classList.contains('secret-saved-tag')) tag.remove();
        btn.remove();
      };
    });
  }

  function collectStorageProfileFromDOM(type) {
    const base = normalizeProfile(type, state.draftProfiles[type] || state.profiles[type]);
    const valTrim = (id) => {
      const el = document.getElementById(id);
      return el ? el.value.trim() : '';
    };
    const valSecret = (id) => {
      const el = document.getElementById(id);
      if (!el) return '';
      return el.value === SECRET_MASK ? SECRET_MASK : el.value;
    };

    if (type === 'local') {
      base.local_dir = valTrim('fldLocalDir');
    } else if (type === 'sftp') {
      base.sftp_host = valTrim('fldSftpHost');
      base.sftp_port = Number(valTrim('fldSftpPort')) || 22;
      base.sftp_user = valTrim('fldSftpUser');
      base.sftp_base_dir = valTrim('fldSftpBaseDir');
      base.sftp_password = valSecret('fldSftpPassword');
      const pemRaw = document.getElementById('fldSftpPrivateKey')?.value ?? '';
      base.sftp_private_key = pemRaw.trim() === SECRET_MASK ? SECRET_MASK : pemRaw.trim();
    } else {
      if (type === 'r2') {
        base.account_id = valTrim('fldAccountId');
      }
      base.bucket = valTrim('fldBucket');
      base.region = valTrim('fldRegion') || (type === 'r2' ? 'auto' : '');
      base.endpoint = valTrim('fldEndpoint');
      base.access_key_id = valTrim('fldAccessKeyId');
      base.secret_access_key = valSecret('fldSecretAccessKey');
      base.key_prefix = valTrim('fldKeyPrefix');
      base.public_base_url = valTrim('fldPublicBaseUrl');
      const sslToggle = document.getElementById('fldUseSSLToggle');
      const pathToggle = document.getElementById('fldForcePathStyleToggle');
      if (sslToggle) base.use_ssl = sslToggle.classList.contains('active');
      if (pathToggle) base.force_path_style = pathToggle.classList.contains('active');
    }
    base.type = type;
    return base;
  }

  async function testSelectedStorage() {
    const type = state.selectedProvider;
    const profile = collectStorageProfileFromDOM(type);
    state.draftProfiles[type] = Object.assign({}, profile);

    const btn = document.getElementById('btnTestStorage');
    const banner = document.getElementById('storageProbeBanner');
    btn.disabled = true;
    banner.className = 'admin-inline-banner';
    banner.textContent = `正在连接 ${PROVIDER_MAP[type]?.name || type} 并执行${state.writeProbe ? '真实读写擦除探针' : '基础连通性'}测试...`;
    banner.style.display = 'block';

    try {
      const { res, data } = await apiFetch('/api/admin/settings/storage/test', {
        method: 'POST',
        body: {
          profile,
          write_probe: Boolean(state.writeProbe)
        }
      });

      if (res.ok && data && data.ok) {
        const latency = typeof data.latency_ms === 'number' ? ` · 往返耗时 ${data.latency_ms} ms` : '';
        const msg = `${data.message || '连接与权限探针测试通过'}${latency}`;
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `✓ ${msg}`;
        toast(msg, 'success');
      } else {
        const err = data?.error || '连接探针测试失败，请检查端点、存储桶及凭据配置';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ 测试未通过：${err}`;
        toast('存储连接测试未通过', 'error');
      }
    } catch (_) {
      banner.className = 'admin-inline-banner err';
      banner.textContent = '✕ 网络请求异常，无法完成存储连接测试';
      toast('网络请求异常', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function saveSelectedStorage({ setActive = false } = {}) {
    const type = state.selectedProvider;
    const profile = collectStorageProfileFromDOM(type);
    state.draftProfiles[type] = Object.assign({}, profile);

    const btnSave = document.getElementById('btnSaveStorageOnly');
    const btnActivate = document.getElementById('btnSaveAndActivateStorage');
    const banner = document.getElementById('storageProbeBanner');

    btnSave.disabled = true;
    btnActivate.disabled = true;

    try {
      const payload = {
        active_storage: setActive ? type : '',
        set_active: Boolean(setActive),
        profile
      };

      const { res, data } = await apiFetch('/api/admin/settings/storage', {
        method: 'PUT',
        body: payload
      });

      if (res.ok && data && data.ok) {
        if (data.active_storage) {
          updateSidebarActiveStorage(data.active_storage);
        }
        const savedProfile = normalizeProfile(type, data.profile || profile);
        state.profiles[type] = savedProfile;
        state.draftProfiles[type] = Object.assign({}, savedProfile);

        renderProviderCards();
        renderStorageForm();

        const okMsg = data.message || (setActive
          ? `已保存并将「${PROVIDER_MAP[type]?.name}」设为当前生效存储引擎`
          : `已保存「${PROVIDER_MAP[type]?.name}」配置`);
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `✓ ${okMsg}`;
        banner.style.display = 'block';
        toast(okMsg, 'success');
        loadOverview({ silent: true });
      } else {
        const err = data?.error || '保存存储配置失败，请检查必填项';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ 保存失败：${err}`;
        banner.style.display = 'block';
        toast(err, 'error');
      }
    } catch (_) {
      toast('网络请求失败，保存未完成', 'error');
    } finally {
      btnSave.disabled = false;
      btnActivate.disabled = false;
    }
  }

  // ================= View 2.5: Database Engine Status & Config =================
  function normalizeDBConfig(raw = {}) {
    const p = raw || {};
    const driver = String(p.driver || 'sqlite').toLowerCase() === 'mysql' ? 'mysql' : 'sqlite';
    return {
      driver,
      dsn: String(p.dsn ?? ''),
      sqlite_path: String(p.sqlite_path ?? ''),
      host: String(p.host ?? ''),
      port: Number(p.port) > 0 ? Number(p.port) : 3306,
      user: String(p.user ?? ''),
      password: String(p.password ?? ''),
      database: String(p.database ?? '')
    };
  }

  async function loadDatabase({ silent = false } = {}) {
    try {
      const { res, data } = await apiFetch('/api/admin/db', { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载数据库状态失败', 'error');
        return;
      }
      state.dbInfo = data;
      const normalized = normalizeDBConfig(data.current || {});
      state.dbDrafts = { sqlite: null, mysql: null };
      state.dbDrafts[normalized.driver] = normalized;
      state.dbDraft = normalized;
      state.dbDriver = normalized.driver;
      renderDBStatus(data.status || {}, data);
      renderDBForm();
    } catch (_) {
      if (!silent) toast('网络异常，无法加载数据库状态', 'error');
    }
  }

  function renderDBStatus(status, info) {
    const mount = document.getElementById('dbStatusMount');
    const badges = document.getElementById('dbStatusBadges');
    if (!mount || !badges) return;

    const driver = String(status.driver || info?.current?.driver || 'sqlite').toLowerCase();
    const isMySQL = driver === 'mysql';
    const healthy = Boolean(status.healthy);
    const driverLabel = isMySQL ? 'MySQL' : 'SQLite';

    badges.innerHTML = `
      <span class="vi-badge ${isMySQL ? 'db-driver-mysql' : 'ok'}">${viIcon('database', 13)}<span>${escapeHtml(driverLabel)}</span></span>
      <span class="vi-badge ${healthy ? 'ok' : 'err'}">${viIcon(healthy ? 'checkCircle' : 'alert', 13)}<span>${healthy ? '连接健康' : '连接异常'}</span></span>
    `;

    const tables = status.tables || {};
    const tableOrder = ['relay_items', 'relay_files', 'admin_kv_settings', 'audit_logs', 'mcp_tokens', 'schema_migrations'];
    const tableCards = tableOrder.map((name) => `
      <div class="db-table-card">
        <div class="db-table-name">${escapeHtml(name)}</div>
        <div class="db-table-count">${Number(tables[name] || 0).toLocaleString()}</div>
        <div class="db-table-unit">行</div>
      </div>
    `).join('');

    const locationText = isMySQL
      ? `${escapeHtml(status.host || '-')}:${Number(status.port || 0)} / ${escapeHtml(status.database || '-')}`
      : escapeHtml(status.sqlite_path || info?.current?.sqlite_path || '-');
    const pool = status.pool || {};
    const latency = typeof status.latency_ms === 'number' ? `${status.latency_ms.toFixed(2)} ms` : '-';

    mount.innerHTML = `
      <div class="db-status-grid">
        <div class="db-status-item">
          <span class="db-status-label">当前驱动引擎</span>
          <strong class="db-status-value">${escapeHtml(driverLabel)} <span class="db-code-pill">${escapeHtml(driver)}</span></strong>
        </div>
        <div class="db-status-item">
          <span class="db-status-label">连接健康度 / 延迟</span>
          <strong class="db-status-value ${healthy ? 'ok-text' : 'err-text'}">${healthy ? '健康' : '异常'} · ${escapeHtml(latency)}</strong>
        </div>
        <div class="db-status-item">
          <span class="db-status-label">引擎版本</span>
          <strong class="db-status-value">${escapeHtml(status.version || '-')}</strong>
        </div>
        <div class="db-status-item wide">
          <span class="db-status-label">${isMySQL ? '主机 / 数据库' : 'SQLite 数据库文件'}</span>
          <strong class="db-status-value mono-wrap">${locationText}</strong>
        </div>
        <div class="db-status-item">
          <span class="db-status-label">连接池 (打开 / 空闲 / 使用中)</span>
          <strong class="db-status-value">${Number(pool.open_connections || 0)} / ${Number(pool.idle || 0)} / ${Number(pool.in_use || 0)}</strong>
        </div>
        <div class="db-status-item">
          <span class="db-status-label">引导配置文件</span>
          <strong class="db-status-value mono-wrap">${escapeHtml(info?.bootstrap_path || '-')}</strong>
        </div>
      </div>
      ${info?.env_override ? `<div class="admin-info-callout" style="margin-top:0.9rem;"><strong>环境变量优先提示：</strong>当前进程通过 <code>DB_*</code> 环境变量或 CLI 参数显式指定了数据库配置；在后台保存的引导配置将在移除环境变量覆盖后于下次重启生效。</div>` : ''}
      ${status.error ? `<div class="admin-inline-banner err" style="margin-top:0.9rem;">数据库健康检查异常：${escapeHtml(status.error)}</div>` : ''}
      <div class="db-tables-title">${viIcon('layers', 15)}<span>核心数据表行数统计</span></div>
      <div class="db-tables-grid">${tableCards}</div>
    `;
  }

  function renderDBForm() {
    const pills = document.querySelectorAll('#dbDriverPills [data-db-driver]');
    pills.forEach((pill) => {
      const active = pill.getAttribute('data-db-driver') === state.dbDriver;
      pill.classList.toggle('active', active);
      pill.setAttribute('aria-pressed', String(active));
    });
    const mount = document.getElementById('dbDynamicFields');
    if (!mount) return;
    const p = state.dbDraft || normalizeDBConfig({});
    mount.dataset.renderedDriver = state.dbDriver;

    if (state.dbDriver === 'sqlite') {
      mount.innerHTML = `
        <div class="settings-grid">
          <div class="field-block full">
            <label class="field-label" for="fldDBSqlitePath">
              ${viIcon('hardDrive', 15)}
              <span>SQLite 数据库文件路径 (sqlite_path / dsn)</span>
            </label>
            <input type="text" id="fldDBSqlitePath" class="vi-input" value="${escapeHtml(p.sqlite_path || '')}" placeholder="留空默认使用 <数据目录>/drop-relay.db">
            <span class="field-hint">使用纯 Go 驱动 modernc.org/sqlite（CGO_ENABLED=0 可编译），默认启用 WAL 日志模式、busy_timeout=5000ms、外键约束与同步优化，适合单机零依赖部署。</span>
          </div>
        </div>
        <div class="admin-info-callout">
          <strong>SQLite 持久化表结构：</strong><code>relay_items</code> / <code>relay_files</code>（中转项与文件元数据）、<code>admin_kv_settings</code>（管理员密码哈希、策略与 6 套云存储配置）、<code>audit_logs</code>（操作审计日志）。首次启动会自动建表迁移，并在新库为空时无损导入旧版 <code>metadata.json</code> 与 <code>admin_settings.json</code>。
        </div>
      `;
    } else {
      mount.innerHTML = `
        <div class="settings-grid">
          <div class="field-block">
            <label class="field-label" for="fldDBHost">
              ${viIcon('server', 15)}
              <span>MySQL 主机地址 (host) *</span>
            </label>
            <input type="text" id="fldDBHost" class="vi-input" value="${escapeHtml(p.host)}" placeholder="例如：127.0.0.1 或 mysql.internal">
          </div>
          <div class="field-block">
            <label class="field-label" for="fldDBPort">
              ${viIcon('terminal', 15)}
              <span>MySQL 端口 (port)</span>
            </label>
            <input type="number" id="fldDBPort" class="vi-input" min="1" max="65535" value="${Number(p.port) || 3306}" placeholder="3306">
          </div>
          <div class="field-block">
            <label class="field-label" for="fldDBUser">
              ${viIcon('users', 15)}
              <span>用户名 (user) *</span>
            </label>
            <input type="text" id="fldDBUser" class="vi-input" value="${escapeHtml(p.user)}" placeholder="例如：droprelay" autocomplete="off">
          </div>
          <div class="field-block">
            <label class="field-label" for="fldDBPassword" style="width:100%;">
              ${viIcon('key', 15)}
              <span>密码 (password)</span>
              ${p.password === SECRET_MASK ? '<span class="secret-saved-tag">已存密码 (保持 ******** 不变则沿用)</span>' : ''}
            </label>
            <div class="input-with-action">
              <input type="password" id="fldDBPassword" class="vi-input" value="${escapeHtml(p.password)}" placeholder="输入 MySQL 密码" autocomplete="new-password">
              <button type="button" class="input-eye-btn" data-db-toggle-pwd="fldDBPassword" aria-label="显示或隐藏密码">${viIcon('eye', 16)}</button>
            </div>
          </div>
          <div class="field-block">
            <label class="field-label" for="fldDBName">
              ${viIcon('database', 15)}
              <span>数据库名 (database) *</span>
            </label>
            <input type="text" id="fldDBName" class="vi-input" value="${escapeHtml(p.database)}" placeholder="例如：drop_relay">
          </div>
          <div class="field-block full">
            <label class="field-label" for="fldDBDSN">
              ${viIcon('link', 15)}
              <span>标准 MySQL DSN (dsn，可选，优先级高于上方拆分字段)</span>
            </label>
            <textarea id="fldDBDSN" class="vi-textarea admin-short-textarea" rows="2" placeholder="例如：droprelay:pass@tcp(127.0.0.1:3306)/drop_relay?parseTime=true&amp;charset=utf8mb4&amp;loc=Local">${escapeHtml(p.dsn)}</textarea>
            <span class="field-hint">留空则按上方 host/port/user/password/database 自动拼装，并强制补齐 <code>parseTime=true&amp;charset=utf8mb4&amp;loc=Local</code> 与连接池参数（MaxOpenConns=25 / MaxIdleConns=10 / ConnMaxLifetime=30m）。</span>
          </div>
        </div>
      `;
    }

    mount.querySelectorAll('[data-db-toggle-pwd]').forEach((btn) => {
      btn.onclick = () => {
        const inp = document.getElementById(btn.getAttribute('data-db-toggle-pwd'));
        if (!inp) return;
        const show = inp.type === 'password';
        inp.type = show ? 'text' : 'password';
        btn.innerHTML = viIcon(show ? 'eyeOff' : 'eye', 16);
      };
    });
  }

  function collectDBConfigFromDOM() {
    const driver = state.dbDriver === 'mysql' ? 'mysql' : 'sqlite';
    const base = normalizeDBConfig(state.dbDraft || {});
    base.driver = driver;
    if (driver === 'sqlite') {
      const path = (document.getElementById('fldDBSqlitePath')?.value || '').trim();
      base.sqlite_path = path;
      base.dsn = path;
      base.host = '';
      base.port = 0;
      base.user = '';
      base.password = '';
      base.database = '';
    } else {
      base.host = (document.getElementById('fldDBHost')?.value || '').trim();
      base.port = Number(document.getElementById('fldDBPort')?.value || 3306) || 3306;
      base.user = (document.getElementById('fldDBUser')?.value || '').trim();
      base.password = document.getElementById('fldDBPassword')?.value ?? '';
      base.database = (document.getElementById('fldDBName')?.value || '').trim();
      base.dsn = (document.getElementById('fldDBDSN')?.value || '').trim();
      base.sqlite_path = '';
    }
    state.dbDraft = Object.assign({}, base);
    if (!state.dbDrafts) state.dbDrafts = { sqlite: null, mysql: null };
    state.dbDrafts[driver] = Object.assign({}, base);
    return base;
  }

  async function testDatabase() {
    const cfg = collectDBConfigFromDOM();
    const btn = document.getElementById('btnTestDB');
    const banner = document.getElementById('dbTestBanner');
    btn.disabled = true;
    banner.className = 'admin-inline-banner';
    banner.textContent = `正在测试 ${cfg.driver === 'mysql' ? 'MySQL' : 'SQLite'} 数据库连通性...`;
    banner.style.display = 'block';
    try {
      const { res, data } = await apiFetch('/api/admin/db/test', { method: 'POST', body: cfg });
      if (res.ok && data && data.ok) {
        const latency = typeof data.latency_ms === 'number' ? ` · 延迟 ${data.latency_ms.toFixed(2)} ms` : '';
        const ver = data.version ? ` · 版本 ${data.version}` : '';
        const msg = `${data.message || '数据库连接测试通过'}${latency}${ver}`;
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `✓ ${msg}`;
        toast(msg, 'success');
      } else {
        const err = data?.error || '数据库连接测试失败，请检查驱动与连接参数';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ 测试未通过：${err}`;
        toast('数据库连接测试未通过', 'error');
      }
    } catch (_) {
      banner.className = 'admin-inline-banner err';
      banner.textContent = '✕ 网络请求异常，无法完成数据库连接测试';
      toast('网络请求异常', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function saveDatabase(e) {
    if (e) e.preventDefault();
    const cfg = collectDBConfigFromDOM();
    const btn = document.getElementById('btnSaveDB');
    const banner = document.getElementById('dbTestBanner');
    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/db', {
        method: 'PUT',
        body: Object.assign({}, cfg, { hot_switch: Boolean(state.dbHotSwitch) })
      });
      if (res.ok && data && data.ok) {
        const msg = data.message || '数据库配置已保存';
        banner.className = data.restart_required && !data.hot_switched ? 'admin-inline-banner' : 'admin-inline-banner ok';
        banner.textContent = data.restart_required && !data.hot_switched
          ? `! ${msg}${data.warning ? `（${data.warning}）` : ''}`
          : `✓ ${msg}`;
        banner.style.display = 'block';
        toast(msg, data.restart_required && !data.hot_switched ? 'info' : 'success');
        await loadDatabase({ silent: true });
        loadOverview({ silent: true });
      } else {
        const err = data?.error || '保存数据库配置失败';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ 保存失败：${err}`;
        banner.style.display = 'block';
        toast(err, 'error');
      }
    } catch (_) {
      toast('网络请求异常，保存未完成', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  // ================= View 2.8: MCP Service & Access Tokens Management =================
  function syncMcpNavPillFromPolicy(pol) {
    if (!pol) return;
    const enabled = pol.mcp_enabled !== false;
    const reqTok = Boolean(pol.mcp_require_token);
    state.mcpEnabled = enabled;
    state.mcpRequireToken = reqTok;

    const pill = document.getElementById('navMcpStatusPill');
    if (pill) {
      pill.textContent = !enabled ? 'OFF' : reqTok ? 'AUTH' : 'ON';
      pill.className = !enabled ? 'nav-count-pill off' : reqTok ? 'nav-count-pill auth' : 'nav-count-pill';
    }
  }

  function updateMcpToggleUI() {
    const enPill = document.getElementById('mcpEnabledToggle');
    const enTitle = document.getElementById('mcpEnabledTitle');
    if (enPill && enTitle) {
      enPill.classList.toggle('active', state.mcpEnabled);
      enPill.classList.toggle('burn', !state.mcpEnabled);
      enPill.setAttribute('aria-checked', String(state.mcpEnabled));
      enTitle.textContent = state.mcpEnabled
        ? '启用 MCP 服务（当前已开启：允许 AI 客户端接入 /mcp 与 /mcp/sse）'
        : 'MCP 服务已关闭（所有 MCP 请求将返回 HTTP 503）';
    }

    const reqPill = document.getElementById('mcpRequireTokenToggle');
    const reqTitle = document.getElementById('mcpRequireTokenTitle');
    if (reqPill && reqTitle) {
      reqPill.classList.toggle('active', state.mcpRequireToken);
      reqPill.setAttribute('aria-checked', String(state.mcpRequireToken));
      reqTitle.textContent = state.mcpRequireToken
        ? '强制 Token 鉴权（当前已开启：必须携带有效 Bearer 访问令牌）'
        : '强制 Token 鉴权（当前已关闭：免密开放给本机或内网客户端）';
    }

    const hdrBadge = document.getElementById('mcpHeaderStatusBadge');
    if (hdrBadge) {
      if (!state.mcpEnabled) {
        hdrBadge.className = 'vi-badge warn';
        hdrBadge.innerHTML = `${viIcon('alert', 13)}<span>MCP 已关闭</span>`;
      } else if (state.mcpRequireToken) {
        hdrBadge.className = 'vi-badge';
        hdrBadge.innerHTML = `${viIcon('lock', 13)}<span>运行中 · 强制 Token 鉴权</span>`;
      } else {
        hdrBadge.className = 'vi-badge ok';
        hdrBadge.innerHTML = `${viIcon('checkCircle', 13)}<span>运行中 · 免密开放</span>`;
      }
    }

    const httpEl = document.getElementById('adminMcpHttpUrl');
    const sseEl = document.getElementById('adminMcpSseUrl');
    if (httpEl) httpEl.textContent = `${window.location.origin}/mcp`;
    if (sseEl) sseEl.textContent = `${window.location.origin}/mcp/sse`;
  }

  async function loadMcpAdmin({ silent = false } = {}) {
    try {
      const { res, data } = await apiFetch('/api/admin/mcp/tokens', { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载 MCP 令牌列表失败', 'error');
        return;
      }
      state.mcpTokens = Array.isArray(data.tokens) ? data.tokens : [];
      if (typeof data.mcp_enabled === 'boolean') {
        state.mcpEnabled = data.mcp_enabled;
        if (state.policy) state.policy.mcp_enabled = data.mcp_enabled;
      }
      if (typeof data.mcp_require_token === 'boolean') {
        state.mcpRequireToken = data.mcp_require_token;
        if (state.policy) state.policy.mcp_require_token = data.mcp_require_token;
      }
      syncMcpNavPillFromPolicy({ mcp_enabled: state.mcpEnabled, mcp_require_token: state.mcpRequireToken });
      updateMcpToggleUI();
      renderMcpTokensList();
    } catch (_) {
      if (!silent) toast('网络异常，无法加载 MCP 服务配置', 'error');
    }
  }

  async function submitMcpSettings(e) {
    if (e) e.preventDefault();
    const btn = document.getElementById('btnSaveMcpSettings');
    if (btn) btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/mcp/settings', {
        method: 'PUT',
        body: {
          mcp_enabled: Boolean(state.mcpEnabled),
          mcp_require_token: Boolean(state.mcpRequireToken)
        }
      });
      if (res.ok && data && data.ok) {
        if (data.policy) {
          state.policy = data.policy;
        }
        state.mcpEnabled = data.mcp_enabled !== false;
        state.mcpRequireToken = Boolean(data.mcp_require_token);
        syncMcpNavPillFromPolicy({ mcp_enabled: state.mcpEnabled, mcp_require_token: state.mcpRequireToken });
        updateMcpToggleUI();
        toast(data.message || 'MCP 服务设置已热更新生效', 'success');
      } else {
        toast(data?.error || '保存 MCP 设置失败', 'error');
      }
    } catch (_) {
      toast('网络请求失败，未能保存 MCP 设置', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function showMcpTokenReveal(name, plainToken) {
    state.lastCreatedPlainToken = plainToken;
    const box = document.getElementById('mcpNewTokenRevealBox');
    const nameEl = document.getElementById('mcpRevealTokenName');
    const codeEl = document.getElementById('mcpRevealPlaintext');
    if (!box || !nameEl || !codeEl) return;
    nameEl.textContent = `令牌「${name}」已签发（一次性明文展示）`;
    codeEl.textContent = plainToken;
    box.style.display = 'block';
  }

  function hideMcpTokenReveal() {
    state.lastCreatedPlainToken = null;
    const box = document.getElementById('mcpNewTokenRevealBox');
    const codeEl = document.getElementById('mcpRevealPlaintext');
    if (codeEl) codeEl.textContent = '';
    if (box) box.style.display = 'none';
  }

  async function submitCreateMcpToken(e) {
    e.preventDefault();
    const inp = document.getElementById('mcpTokenNameInput');
    const btn = document.getElementById('btnCreateMcpToken');
    const name = (inp?.value || '').trim();
    if (!name) {
      toast('请输入令牌备注名称', 'error');
      inp?.focus();
      return;
    }
    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/mcp/tokens', {
        method: 'POST',
        body: { name }
      });
      if (res.ok && data && data.ok && data.token) {
        inp.value = '';
        showMcpTokenReveal(data.item?.name || name, data.token);
        toast(data.message || 'MCP 访问令牌已创建，请立即复制保存', 'success');
        await loadMcpAdmin({ silent: true });
      } else {
        toast(data?.error || '创建访问令牌失败', 'error');
      }
    } catch (_) {
      toast('网络请求异常，创建访问令牌失败', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  function renderMcpTokensList() {
    const mount = document.getElementById('mcpTokensListMount');
    const badge = document.getElementById('mcpTokensCountBadge');
    const list = state.mcpTokens || [];

    if (badge) {
      const totalCalls = list.reduce((sum, t) => sum + Number(t.use_count || 0), 0);
      badge.textContent = `共 ${list.length} 个令牌 · 累计调用 ${totalCalls} 次`;
    }
    if (!mount) return;

    if (!list.length) {
      mount.innerHTML = `
        <div class="empty-state-box">
          <div class="empty-state-icon">${viIcon('key', 24)}</div>
          <div style="font-size:0.95rem;font-weight:700;color:var(--text-main);margin-bottom:4px;">暂未签发任何 MCP 访问令牌</div>
          <div style="font-size:0.82rem;color:var(--text-muted);">
            在上方输入客户端用途名称（如“Claude 桌面端”或“Cursor 开发机”）即可一键签发 <code>vtk_...</code> 令牌
          </div>
        </div>
      `;
      return;
    }

    mount.innerHTML = list.map((tok) => {
      const id = String(tok.id || '');
      const lastUsed = tok.last_used_at ? formatDateTime(tok.last_used_at) : '从未使用';
      return `
        <div class="admin-item-row mcp-token-row">
          <div class="air-main">
            <div class="air-left">
              <div class="mcp-tok-icon-badge">${viIcon('key', 18)}</div>
              <div class="air-meta">
                <div class="air-badges-line">
                  <strong class="mcp-tok-name">${escapeHtml(tok.name || '未命名令牌')}</strong>
                  <code class="mcp-tok-prefix">${escapeHtml(tok.token_prefix || 'vtk_****')}</code>
                  <span class="mcp-tok-calls-pill">${viIcon('activity', 11)}<span>调用 ${Number(tok.use_count || 0)} 次</span></span>
                </div>
                <div class="air-stats-line">
                  <span>ID: ${escapeHtml(id)}</span>
                  <span>·</span>
                  <span>创建于: ${escapeHtml(formatDateTime(tok.created_at))}</span>
                  <span>·</span>
                  <span>最近使用: ${escapeHtml(lastUsed)}</span>
                </div>
              </div>
            </div>
            <div class="air-actions">
              <button type="button" class="btn-outline danger btn-sm" data-revoke-mcp-token="${escapeHtml(id)}" data-revoke-mcp-name="${escapeHtml(tok.name || id)}">
                ${viIcon('trash', 14)}
                <span>吊销删除</span>
              </button>
            </div>
          </div>
        </div>
      `;
    }).join('');

    mount.querySelectorAll('[data-revoke-mcp-token]').forEach((btn) => {
      btn.onclick = () => revokeMcpToken(
        btn.getAttribute('data-revoke-mcp-token'),
        btn.getAttribute('data-revoke-mcp-name')
      );
    });
  }

  async function revokeMcpToken(id, name) {
    if (!id) return;
    const ok = await confirmDialog({
      title: `吊销 MCP 访问令牌「${name}」`,
      message: `确认立即吊销并永久删除令牌「${name}」(${id}) 吗？吊销后所有正在使用该令牌的 AI 客户端（包括已建立的 SSE 会话）将立即失去访问权限。`,
      confirmText: '确认吊销令牌',
      danger: true
    });
    if (!ok) return;

    try {
      const { res, data } = await apiFetch(`/api/admin/mcp/tokens/${encodeURIComponent(id)}`, {
        method: 'DELETE'
      });
      if (res.ok && data && data.ok) {
        toast(data.message || `令牌「${name}」已吊销`, 'success');
        await loadMcpAdmin({ silent: true });
      } else {
        toast(data?.error || '吊销令牌失败', 'error');
        loadMcpAdmin({ silent: true });
      }
    } catch (_) {
      toast('网络请求异常，吊销操作失败', 'error');
    }
  }

  // ================= View 3: Relay Items Audit & Force Destroy =================
  async function loadItems({ silent = false } = {}) {
    const params = new URLSearchParams();
    if (state.itemsFilterKind) params.set('kind', state.itemsFilterKind);
    if (state.itemsSearchQuery) params.set('q', state.itemsSearchQuery);
    const qs = params.toString();
    const url = `/api/admin/items${qs ? `?${qs}` : ''}`;

    try {
      const { res, data } = await apiFetch(url, { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载中转文件列表失败', 'error');
        return;
      }
      state.items = Array.isArray(data.items) ? data.items : [];
      renderItemsList();
    } catch (_) {
      if (!silent) toast('网络请求异常，无法加载中转列表', 'error');
    }
  }

  function publicExtractUrl(kind, code) {
    const path = kind === 'img' ? '/img' : kind === 'txt' ? '/txt' : '/pan';
    return `${path}?code=${encodeURIComponent(code)}`;
  }

  function renderItemsList() {
    const mount = document.getElementById('itemsTableMount');
    const summaryBadge = document.getElementById('itemsSummaryBadge');
    const batchBar = document.getElementById('itemsBatchToolbar');
    const items = state.items || [];

    const visibleCodeSet = new Set(items.map((x) => String(x.code || '')));
    Array.from(state.selectedItemCodes).forEach((c) => {
      if (!visibleCodeSet.has(c)) state.selectedItemCodes.delete(c);
    });

    const totalBytes = items.reduce((acc, it) => acc + Number(it.total_size || 0), 0);
    if (summaryBadge) {
      summaryBadge.textContent = `当前匹配 ${items.length} 项 · 共 ${formatBytes(totalBytes)}`;
    }

    if (!items.length) {
      if (batchBar) batchBar.style.display = 'none';
      mount.innerHTML = `
        <div class="empty-state-box">
          <div class="empty-state-icon">${viIcon('folder', 24)}</div>
          <div style="font-size:0.95rem;font-weight:700;color:var(--text-main);margin-bottom:4px;">暂无匹配的在存中转项</div>
          <div style="font-size:0.82rem;color:var(--text-muted);">
            ${state.itemsFilterKind || state.itemsSearchQuery ? '请尝试切换模块筛选或清空搜索关键词' : '当前所有中转池均为空闲状态'}
          </div>
        </div>
      `;
      return;
    }

    if (batchBar) batchBar.style.display = 'flex';

    const kindLabelMap = {
      pan: { label: '文件 pan', icon: 'folder' },
      img: { label: '图片 img', icon: 'images' },
      txt: { label: '文本 txt', icon: 'terminal' }
    };

    mount.innerHTML = items.map((it) => {
      const code = String(it.code || '');
      const kind = it.kind === 'img' || it.kind === 'txt' ? it.kind : 'pan';
      const kMeta = kindLabelMap[kind];
      const stType = String(it.storage_type || 'local').toLowerCase();
      const stMeta = PROVIDER_MAP[stType] || { code: stType.toUpperCase() || 'LOCAL', name: stType };
      const files = Array.isArray(it.files) ? it.files : [];
      const isExpanded = state.expandedItems.has(code);

      let headline = it.title ? String(it.title) : '';
      if (!headline) {
        if (kind === 'txt') {
          headline = '纯文本加密便签';
        } else if (files.length === 1) {
          headline = files[0].name;
        } else if (files.length > 1) {
          headline = `${files[0].name} 等 ${files.length} 个文件`;
        } else {
          headline = `${Number(it.file_count || 1)} 个中转对象`;
        }
      }

      const dlLimitTxt = Number(it.max_downloads) > 0
        ? `提取 ${Number(it.download_count || 0)} / ${Number(it.max_downloads)} 次`
        : `已提取 ${Number(it.download_count || 0)} 次 (不限次)`;

      const extractHref = publicExtractUrl(kind, code);
      const isChecked = state.selectedItemCodes.has(code);

      return `
        <div class="admin-item-row ${isChecked ? 'is-selected' : ''}" data-item-code="${escapeHtml(code)}">
          <div class="air-main">
            <div class="air-left">
              <input type="checkbox" class="admin-row-check" data-select-item="${escapeHtml(code)}" ${isChecked ? 'checked' : ''} aria-label="勾选提取码">
              <button type="button" class="air-code-btn" data-copy-code="${escapeHtml(code)}" title="点击复制 4 位提取码">
                ${escapeHtml(code)}
              </button>
              <div class="air-meta">
                <div class="air-badges-line">
                  <span class="kind-tag ${escapeHtml(kind)}">${viIcon(kMeta.icon, 12)}<span>${escapeHtml(kMeta.label)}</span></span>
                  <span class="engine-tag" title="存储后端: ${escapeHtml(stMeta.name)}">${viIcon('server', 11)}<span>${escapeHtml(stMeta.code)}</span></span>
                  ${it.burn_after_read ? `<span class="prop-tag burn">${viIcon('flame', 11)}<span>阅后即焚</span></span>` : ''}
                  ${it.has_password ? `<span class="prop-tag lock">${viIcon('lock', 11)}<span>密码保护</span></span>` : ''}
                  ${it.e2ee ? `<span class="prop-tag lock">${viIcon('shield', 11)}<span>零知识加密</span></span>` : ''}
                  ${it.burned ? `<span class="prop-tag burned">${viIcon('alert', 11)}<span>已触发焚毁</span></span>` : ''}
                </div>

                <div class="air-title-line">
                  <span>${escapeHtml(headline)}</span>
                  ${files.length > 0 ? `
                    <button type="button" class="chip-btn" data-toggle-files="${escapeHtml(code)}" style="padding:2px 8px;font-size:0.73rem;">
                      ${viIcon(isExpanded ? 'chevronUp' : 'chevronDown', 13)}
                      <span>${isExpanded ? '收起文件明细' : `展开 ${files.length} 个文件`}</span>
                    </button>
                  ` : ''}
                </div>

                <div class="air-stats-line">
                  <span>体积: ${escapeHtml(formatBytes(it.total_size))}</span>
                  <span>·</span>
                  <span>${escapeHtml(dlLimitTxt)}</span>
                  <span>·</span>
                  <span title="创建于 ${escapeHtml(formatDateTime(it.created_at))} | 到期于 ${escapeHtml(formatDateTime(it.expires_at))}">
                    剩余: ${escapeHtml(formatDuration(it.remaining_seconds))}
                  </span>
                </div>
              </div>
            </div>

            <div class="air-actions">
              <a href="${escapeHtml(extractHref)}" target="_blank" rel="noopener noreferrer" class="btn-outline btn-sm" title="在新标签页打开前台提取页">
                ${viIcon('externalLink', 14)}
                <span>打开提取页</span>
              </a>
              <button type="button" class="btn-outline danger btn-sm" data-destroy-code="${escapeHtml(code)}">
                ${viIcon('trash', 14)}
                <span>强制销毁</span>
              </button>
            </div>
          </div>

          ${files.length > 0 && isExpanded ? `
            <div class="air-files-drawer">
              ${files.map((f) => `
                <div class="air-file-entry">
                  <span class="air-file-name">${escapeHtml(f.name || f.id || '未命名文件')}</span>
                  <span class="air-file-meta">
                    ${escapeHtml(f.mime_type || 'application/octet-stream')} · ${escapeHtml(formatBytes(f.size))}
                    ${f.sha256 ? ` · SHA256:${escapeHtml(String(f.sha256).slice(0, 10))}…` : ''}
                  </span>
                </div>
              `).join('')}
            </div>
          ` : ''}
        </div>
      `;
    }).join('');

    mount.querySelectorAll('[data-copy-code]').forEach((btn) => {
      btn.onclick = () => {
        const c = btn.getAttribute('data-copy-code');
        copyText(c, `提取码 ${c} 已复制`);
      };
    });

    mount.querySelectorAll('[data-toggle-files]').forEach((btn) => {
      btn.onclick = () => {
        const c = btn.getAttribute('data-toggle-files');
        if (state.expandedItems.has(c)) state.expandedItems.delete(c);
        else state.expandedItems.add(c);
        renderItemsList();
      };
    });

    mount.querySelectorAll('[data-destroy-code]').forEach((btn) => {
      btn.onclick = () => forceDestroyItem(btn.getAttribute('data-destroy-code'));
    });

    mount.querySelectorAll('[data-select-item]').forEach((chk) => {
      chk.onchange = () => {
        const c = chk.getAttribute('data-select-item');
        if (chk.checked) state.selectedItemCodes.add(c);
        else state.selectedItemCodes.delete(c);
        chk.closest('.admin-item-row')?.classList.toggle('is-selected', chk.checked);
        syncItemsBatchBarUI();
      };
    });
    syncItemsBatchBarUI();
  }

  function syncItemsBatchBarUI() {
    const items = state.items || [];
    const selCount = state.selectedItemCodes.size;
    const allChk = document.getElementById('itemsSelectAllCheck');
    const txt = document.getElementById('itemsBatchCountText');
    const btn = document.getElementById('btnBatchDestroyItems');
    if (allChk) allChk.checked = items.length > 0 && selCount === items.length;
    if (txt) txt.textContent = `全选当前列表（已选 ${selCount} / ${items.length} 项）`;
    if (btn) btn.disabled = selCount === 0;
  }

  async function batchForceDestroyItems() {
    const codes = Array.from(state.selectedItemCodes);
    if (!codes.length) return;
    const ok = await confirmDialog({
      title: `批量强制销毁 ${codes.length} 个中转项`,
      message: `确定立即从各自关联的存储后端永久物理销毁已勾选的 ${codes.length} 个中转项吗？此操作不可撤销！`,
      confirmText: '确认批量销毁',
      danger: true
    });
    if (!ok) return;

    const btn = document.getElementById('btnBatchDestroyItems');
    if (btn) btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/items/batch-destroy', {
        method: 'POST',
        body: { codes }
      });
      if (res.ok && data && data.ok) {
        state.selectedItemCodes.clear();
        toast(data.message || `已批量销毁 ${Number(data.destroyed || 0)} 项`, 'success');
        await Promise.all([loadItems({ silent: true }), loadOverview({ silent: true })]);
      } else {
        toast(data?.error || '批量销毁失败', 'error');
        syncItemsBatchBarUI();
      }
    } catch (_) {
      toast('网络请求异常，批量销毁失败', 'error');
      syncItemsBatchBarUI();
    }
  }

  async function forceDestroyItem(code) {
    if (!code) return;
    const item = state.items.find((x) => x.code === code);
    const stCode = PROVIDER_MAP[item?.storage_type]?.code || String(item?.storage_type || 'LOCAL').toUpperCase();

    const ok = await confirmDialog({
      title: `强制销毁提取码 ${code}`,
      message: `确定立即从存储后端 [${stCode}] 永久删除提取码 ${code} 关联的所有文件与元数据吗？此操作无需用户提取密码且不可恢复。`,
      confirmText: '立即强制销毁',
      danger: true
    });
    if (!ok) return;

    try {
      const { res, data } = await apiFetch(`/api/admin/items/${encodeURIComponent(code)}`, {
        method: 'DELETE'
      });
      if (res.ok && data && data.ok) {
        state.expandedItems.delete(code);
        toast(data.message || `提取码 ${code} 已强制物理销毁`, 'success');
        await Promise.all([
          loadItems({ silent: true }),
          loadOverview({ silent: true })
        ]);
      } else {
        toast(data?.error || '销毁失败，该项可能已过期', 'error');
        loadItems({ silent: true });
      }
    } catch (_) {
      toast('网络请求异常，销毁操作失败', 'error');
    }
  }

  // ================= View 3.5: Operation Audit Logs =================
  function auditQueryString({ includePagination = true, format = '' } = {}) {
    const params = new URLSearchParams();
    if (state.auditCategory) params.set('category', state.auditCategory);
    if (state.auditStatus) params.set('status', state.auditStatus);
    if (state.auditQuery) params.set('q', state.auditQuery);
    if (includePagination) {
      params.set('page', String(state.auditPage));
      params.set('page_size', String(state.auditPageSize));
    }
    if (format) params.set('format', format);
    return params.toString();
  }

  async function loadAuditLogs({ silent = false } = {}) {
    try {
      const { res, data } = await apiFetch(`/api/admin/audit-logs?${auditQueryString()}`, { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载审计日志失败', 'error');
        return;
      }
      state.auditItems = Array.isArray(data.items) ? data.items : [];
      state.auditTotal = Number(data.total || 0);
      state.auditPage = Number(data.page || 1);
      state.auditPageSize = Number(data.page_size || state.auditPageSize);
      renderAuditLogs();
    } catch (_) {
      if (!silent) toast('网络异常，无法加载审计日志', 'error');
    }
  }

  function renderAuditLogs() {
    const mount = document.getElementById('auditListMount');
    const summaryBadge = document.getElementById('auditSummaryBadge');
    const pagination = document.getElementById('auditPagination');
    const items = state.auditItems || [];
    const totalPages = Math.max(1, Math.ceil(state.auditTotal / Math.max(1, state.auditPageSize)));

    if (summaryBadge) {
      summaryBadge.textContent = `共 ${state.auditTotal} 条 · 第 ${state.auditPage}/${totalPages} 页`;
    }

    if (!items.length) {
      mount.innerHTML = `
        <div class="empty-state-box">
          <div class="empty-state-icon">${viIcon('clipboardList', 24)}</div>
          <div style="font-size:0.95rem;font-weight:700;color:var(--text-main);margin-bottom:4px;">暂无匹配的审计日志</div>
          <div style="font-size:0.82rem;color:var(--text-muted);">
            ${state.auditCategory || state.auditStatus || state.auditQuery ? '请尝试切换分类/状态筛选或清空搜索关键词' : '后台与前台关键操作发生后将自动记录在此'}
          </div>
        </div>
      `;
    } else {
      mount.innerHTML = items.map((it) => {
        const cat = String(it.category || 'admin');
        const catMeta = AUDIT_CATEGORY_META[cat] || { label: cat, cls: 'admin' };
        const st = String(it.status || 'success');
        const stMeta = AUDIT_STATUS_META[st] || { label: st, cls: 'success' };
        return `
          <div class="audit-row">
            <div class="audit-row-main">
              <div class="audit-row-top">
                <span class="audit-cat-badge ${escapeHtml(catMeta.cls)}">${escapeHtml(catMeta.label)}</span>
                <code class="audit-action-code">${escapeHtml(it.action || '-')}</code>
                <span class="audit-status-badge ${escapeHtml(stMeta.cls)}">
                  ${viIcon(st === 'success' ? 'checkCircle' : 'alert', 12)}
                  <span>${escapeHtml(stMeta.label)} (${escapeHtml(st)})</span>
                </span>
                <span class="audit-actor-tag">${viIcon(it.actor === 'admin' ? 'shield' : 'globe', 12)}<span>${escapeHtml(it.actor || '-')}</span></span>
              </div>
              <div class="audit-row-meta">
                <span class="audit-meta-item">${viIcon('clock', 12)}<span>${escapeHtml(formatDateTime(it.created_at))}</span></span>
                <span class="audit-meta-item mono">${viIcon('wifi', 12)}<span>${escapeHtml(it.ip || '-')}</span></span>
                <span class="audit-meta-item">${viIcon('link', 12)}<span>目标: ${escapeHtml(it.target || '-')}</span></span>
              </div>
              <div class="audit-detail-line">${escapeHtml(it.detail || '-')}</div>
            </div>
            <div class="audit-row-id">#${Number(it.id || 0)}</div>
          </div>
        `;
      }).join('');
    }

    if (pagination) {
      const prevDisabled = state.auditPage <= 1 ? 'disabled' : '';
      const nextDisabled = state.auditPage >= totalPages ? 'disabled' : '';
      pagination.innerHTML = `
        <button type="button" class="btn-outline btn-sm" id="auditPrevPageBtn" ${prevDisabled}>${viIcon('chevronLeft', 14)}<span>上一页</span></button>
        <span class="audit-page-info">第 <strong>${state.auditPage}</strong> / ${totalPages} 页 · 每页 ${state.auditPageSize} 条 · 共 ${state.auditTotal} 条</span>
        <button type="button" class="btn-outline btn-sm" id="auditNextPageBtn" ${nextDisabled}><span>下一页</span>${viIcon('chevronRight', 14)}</button>
      `;
      const prevBtn = document.getElementById('auditPrevPageBtn');
      const nextBtn = document.getElementById('auditNextPageBtn');
      if (prevBtn) prevBtn.onclick = () => {
        if (state.auditPage > 1) {
          state.auditPage -= 1;
          loadAuditLogs({ silent: false });
        }
      };
      if (nextBtn) nextBtn.onclick = () => {
        if (state.auditPage < totalPages) {
          state.auditPage += 1;
          loadAuditLogs({ silent: false });
        }
      };
    }
  }

  async function exportAuditLogs(format) {
    const headers = { Accept: '*/*' };
    if (state.sessionToken) headers['Authorization'] = `Bearer ${state.sessionToken}`;
    const qs = auditQueryString({ includePagination: false, format });
    try {
      const res = await fetch(resolveAdminApiUrl(`/api/admin/audit-logs/export?${qs}`), {
        method: 'GET',
        credentials: 'same-origin',
        cache: 'no-store',
        headers
      });
      if (!res.ok) {
        let msg = '导出审计报表失败';
        try {
          const d = await res.json();
          msg = d?.error || msg;
        } catch (_) {}
        toast(msg, 'error');
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `drop-relay-audit-${Date.now()}.${format}`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1500);
      toast(`已导出 ${format.toUpperCase()} 审计报表`, 'success');
      loadAuditLogs({ silent: true });
    } catch (_) {
      toast('网络异常，导出失败', 'error');
    }
  }

  async function runAuditCleanup() {
    const result = await auditCleanupDialog();
    if (!result || !result.confirmed) return;
    const qs = result.clearAll ? 'mode=clear' : `keep_days=${encodeURIComponent(result.keepDays)}`;
    try {
      const { res, data } = await apiFetch(`/api/admin/audit-logs?${qs}`, { method: 'DELETE' });
      if (res.ok && data && data.ok) {
        toast(data.message || `已清理 ${Number(data.deleted || 0)} 条历史审计日志`, 'success');
        state.auditPage = 1;
        await loadAuditLogs({ silent: true });
      } else {
        toast(data?.error || '清理审计日志失败', 'error');
      }
    } catch (_) {
      toast('网络请求异常，清理失败', 'error');
    }
  }

  // ================= View 3.2: Guest Feedback Reply, Adoption & Moderation =================
  const FB_CATEGORY_META = {
    feature: { label: '功能建议', cls: 'feature' },
    bug: { label: '问题反馈', cls: 'bug' },
    ux: { label: '体验优化', cls: 'ux' },
    other: { label: '其他留言', cls: 'other' }
  };

  const FB_STATUS_META = {
    pending: { label: '待处理', cls: 'pending' },
    replied: { label: '已回复', cls: 'replied' },
    adopted: { label: '已采纳', cls: 'adopted' },
    closed: { label: '已归档', cls: 'closed' }
  };

  function syncFeedbackNavPill(stats) {
    const pill = document.getElementById('navFeedbackCountPill');
    if (!pill || !stats) return;
    const pending = Number(stats.pending || 0);
    const total = Number(stats.total || 0);
    if (pending > 0) {
      pill.textContent = String(pending);
      pill.className = 'nav-count-pill auth';
      pill.style.display = 'inline-block';
    } else if (total > 0) {
      pill.textContent = String(total);
      pill.className = 'nav-count-pill';
      pill.style.display = 'inline-block';
    } else {
      pill.style.display = 'none';
    }
  }

  function updateFeedbackQuickToggleUI() {
    const enPill = document.getElementById('fbAdminEnabledToggle');
    const enTitle = document.getElementById('fbAdminEnabledTitle');
    if (enPill && enTitle) {
      enPill.classList.toggle('active', state.feedbackEnabled);
      enPill.classList.toggle('burn', !state.feedbackEnabled);
      enPill.setAttribute('aria-checked', String(state.feedbackEnabled));
      enTitle.textContent = state.feedbackEnabled
        ? '开启游客反馈栏目（当前已开启：允许前台浏览与提交）'
        : '游客反馈栏目已关闭（前台已暂停接收新反馈）';
    }

    const pubPill = document.getElementById('fbAdminAutoPublicToggle');
    const pubTitle = document.getElementById('fbAdminAutoPublicTitle');
    if (pubPill && pubTitle) {
      pubPill.classList.toggle('active', state.feedbackAutoPublic);
      pubPill.setAttribute('aria-checked', String(state.feedbackAutoPublic));
      pubTitle.textContent = state.feedbackAutoPublic
        ? '新提交直接公开上墙（当前：直接公开，可随时隐藏）'
        : '先审后发模式（当前：需管理员回复、采纳或设为公开后才上墙）';
    }
  }

  async function saveFeedbackQuickSettings(e) {
    if (e) e.preventDefault();
    const btn = document.getElementById('btnSaveFbQuickSettings');
    if (btn) btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/feedback-settings', {
        method: 'PUT',
        body: {
          feedback_enabled: Boolean(state.feedbackEnabled),
          feedback_auto_public: Boolean(state.feedbackAutoPublic)
        }
      });
      if (res.ok && data && data.ok) {
        if (data.policy) state.policy = data.policy;
        state.feedbackEnabled = data.feedback_enabled !== false;
        state.feedbackAutoPublic = data.feedback_auto_public !== false;
        updateFeedbackQuickToggleUI();
        toast(data.message || '游客反馈展示模式已更新生效', 'success');
      } else {
        toast(data?.error || '保存反馈设置失败', 'error');
      }
    } catch (_) {
      toast('网络请求失败，无法保存反馈设置', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function loadAdminFeedback({ silent = false } = {}) {
    const params = new URLSearchParams({
      page: String(state.feedbackPage || 1),
      page_size: String(state.feedbackPageSize || 20)
    });
    if (state.feedbackStatus) params.set('status', state.feedbackStatus);
    if (state.feedbackVis) params.set('visibility', state.feedbackVis);
    if (state.feedbackCategory) params.set('category', state.feedbackCategory);
    if (state.feedbackQuery) params.set('q', state.feedbackQuery);

    try {
      const { res, data } = await apiFetch(`/api/admin/feedback?${params.toString()}`, { method: 'GET' });
      if (!res.ok || !data || !data.ok) {
        if (!silent) toast(data?.error || '加载游客反馈列表失败', 'error');
        return;
      }
      state.feedbackItems = Array.isArray(data.items) ? data.items : [];
      state.feedbackTotal = Number(data.total || 0);
      if (data.stats) {
        state.feedbackStats = data.stats;
        syncFeedbackNavPill(data.stats);
      }
      if (typeof data.feedback_enabled === 'boolean') state.feedbackEnabled = data.feedback_enabled;
      if (typeof data.feedback_auto_public === 'boolean') state.feedbackAutoPublic = data.feedback_auto_public;

      updateFeedbackQuickToggleUI();
      renderAdminFeedbackList();
    } catch (_) {
      if (!silent) toast('网络请求异常，无法加载游客反馈', 'error');
    }
  }

  function renderAdminFeedbackList() {
    const mount = document.getElementById('fbAdminListMount');
    const pagEl = document.getElementById('fbAdminPagination');
    const badge = document.getElementById('feedbackSummaryBadge');
    const st = state.feedbackStats || {};
    if (badge) {
      badge.textContent = `总计 ${Number(st.total || 0)} 条 · 待处理 ${Number(st.pending || 0)} · 已采纳 ${Number(st.adopted || 0)}`;
    }
    if (!mount) return;

    const list = state.feedbackItems || [];
    const batchBar = document.getElementById('fbBatchToolbar');
    const visibleIdSet = new Set(list.map((x) => String(x.id || '')));
    Array.from(state.selectedFeedbackIds).forEach((id) => {
      if (!visibleIdSet.has(id)) state.selectedFeedbackIds.delete(id);
    });

    if (!list.length) {
      if (batchBar) batchBar.style.display = 'none';
      mount.innerHTML = `
        <div class="empty-state-box">
          <div class="empty-state-icon">${viIcon('messageSquare', 24)}</div>
          <div style="font-size:0.95rem;font-weight:700;color:var(--text-main);margin-bottom:4px;">暂无匹配的游客反馈建议</div>
          <div style="font-size:0.82rem;color:var(--text-muted);">当游客在前台 /feedback 提交功能许愿或问题报告后，将在此集中展示以便回复与采纳</div>
        </div>
      `;
      if (pagEl) pagEl.innerHTML = '';
      return;
    }

    if (batchBar) batchBar.style.display = 'flex';

    mount.innerHTML = list.map((it) => {
      const cat = FB_CATEGORY_META[it.category] || FB_CATEGORY_META.other;
      const stMeta = FB_STATUS_META[it.status] || FB_STATUS_META.pending;
      const isAdopted = it.status === 'adopted';
      const isChecked = state.selectedFeedbackIds.has(it.id);

      return `
        <div class="admin-item-row admin-fb-card ${isAdopted ? 'is-adopted' : ''} ${isChecked ? 'is-selected' : ''}">
          <div class="admin-fb-head">
            <div class="admin-fb-badges">
              <input type="checkbox" class="admin-row-check" data-select-fb="${escapeHtml(it.id)}" ${isChecked ? 'checked' : ''} aria-label="勾选反馈">
              <span class="fb-status-badge ${stMeta.cls}">${escapeHtml(stMeta.label)}</span>
              <span class="fb-cat-tag ${cat.cls}">${escapeHtml(cat.label)}</span>
              <span class="admin-fb-vis-pill ${it.is_public ? 'pub' : 'hid'}">${it.is_public ? '公开上墙' : '待审 / 隐藏'}</span>
              <code class="audit-action-code" data-no-i18n="1">${escapeHtml(it.id)}</code>
            </div>
            <div class="admin-fb-actions">
              <button type="button" class="btn-outline btn-sm" data-fb-reply="${escapeHtml(it.id)}">
                ${viIcon('messageSquare', 13)}<span>${it.admin_reply ? '编辑回复' : '回复'}</span>
              </button>
              <button type="button" class="btn-outline btn-sm ${isAdopted ? '' : 'admin-adopt-btn'}" data-fb-adopt="${escapeHtml(it.id)}" data-fb-adopted="${isAdopted ? '1' : '0'}">
                ${viIcon('sparkles', 13)}<span>${isAdopted ? '取消采纳' : '采纳'}</span>
              </button>
              <button type="button" class="btn-outline btn-sm" data-fb-vis-toggle="${escapeHtml(it.id)}" data-fb-cur-pub="${it.is_public ? '1' : '0'}">
                ${viIcon(it.is_public ? 'eyeOff' : 'eye', 13)}<span>${it.is_public ? '隐藏' : '设为公开'}</span>
              </button>
              <button type="button" class="btn-outline danger btn-sm" data-fb-del="${escapeHtml(it.id)}">
                ${viIcon('trash', 13)}<span>删除</span>
              </button>
            </div>
          </div>

          <div class="admin-fb-title fb-user-text" data-no-i18n="1">${escapeHtml(it.title || '')}</div>
          <div class="admin-fb-content fb-user-text" data-no-i18n="1">${escapeHtml(it.content || '')}</div>

          <div class="admin-fb-meta-line">
            <span>游客昵称：<strong class="fb-user-text" data-no-i18n="1">${escapeHtml(it.nickname || '匿名游客')}</strong></span>
            <span>·</span>
            <span>私密联系方式：<strong class="fb-user-text" data-no-i18n="1">${it.contact ? escapeHtml(it.contact) : '未填写'}</strong></span>
            <span>·</span>
            <span>来源 IP：<code data-no-i18n="1">${escapeHtml(it.client_ip || '-')}</code></span>
            <span>·</span>
            <span>提交时间：${escapeHtml(formatDateTime(it.created_at))}</span>
          </div>

          ${it.admin_reply ? `
            <div class="fb-admin-reply-box" style="margin-top: 0.7rem;">
              <div class="fb-reply-head">
                <span class="fb-reply-author">${viIcon('shield', 13)}<span>管理员回复</span></span>
                <span class="fb-reply-time">${escapeHtml(formatDateTime(it.replied_at))}</span>
              </div>
              <div class="fb-reply-content fb-user-text" data-no-i18n="1">${escapeHtml(it.admin_reply)}</div>
            </div>
          ` : ''}
        </div>
      `;
    }).join('');

    const byId = Object.fromEntries(list.map((x) => [x.id, x]));
    mount.querySelectorAll('[data-fb-reply]').forEach((btn) => {
      btn.onclick = () => {
        const item = byId[btn.getAttribute('data-fb-reply')];
        if (item) openFeedbackReplyModal(item);
      };
    });
    mount.querySelectorAll('[data-fb-adopt]').forEach((btn) => {
      btn.onclick = () => {
        const id = btn.getAttribute('data-fb-adopt');
        const currentlyAdopted = btn.getAttribute('data-fb-adopted') === '1';
        const item = byId[id];
        const nextStatus = currentlyAdopted ? (item?.admin_reply ? 'replied' : 'pending') : 'adopted';
        mutateAdminFeedback(id, {
          status: nextStatus,
          adopt: !currentlyAdopted,
          is_public: !currentlyAdopted ? true : item?.is_public
        });
      };
    });
    mount.querySelectorAll('[data-fb-vis-toggle]').forEach((btn) => {
      btn.onclick = () => {
        const id = btn.getAttribute('data-fb-vis-toggle');
        const curPub = btn.getAttribute('data-fb-cur-pub') === '1';
        mutateAdminFeedback(id, { is_public: !curPub });
      };
    });
    mount.querySelectorAll('[data-fb-del]').forEach((btn) => {
      btn.onclick = () => deleteAdminFeedback(btn.getAttribute('data-fb-del'));
    });
    mount.querySelectorAll('[data-select-fb]').forEach((chk) => {
      chk.onchange = () => {
        const id = chk.getAttribute('data-select-fb');
        if (chk.checked) state.selectedFeedbackIds.add(id);
        else state.selectedFeedbackIds.delete(id);
        chk.closest('.admin-fb-card')?.classList.toggle('is-selected', chk.checked);
        syncFeedbackBatchBarUI();
      };
    });
    syncFeedbackBatchBarUI();

    if (pagEl) {
      const totalPages = Math.max(1, Math.ceil(state.feedbackTotal / state.feedbackPageSize));
      if (state.feedbackTotal <= state.feedbackPageSize) {
        pagEl.innerHTML = '';
      } else {
        pagEl.innerHTML = `
          <button type="button" class="btn-outline btn-sm" id="fbAdminPrevBtn" ${state.feedbackPage <= 1 ? 'disabled' : ''}>上一页</button>
          <span class="audit-page-indicator">第 ${state.feedbackPage} / ${totalPages} 页（共 ${state.feedbackTotal} 条）</span>
          <button type="button" class="btn-outline btn-sm" id="fbAdminNextBtn" ${state.feedbackPage >= totalPages ? 'disabled' : ''}>下一页</button>
        `;
        document.getElementById('fbAdminPrevBtn').onclick = () => {
          if (state.feedbackPage > 1) {
            state.feedbackPage--;
            loadAdminFeedback({ silent: true });
          }
        };
        document.getElementById('fbAdminNextBtn').onclick = () => {
          if (state.feedbackPage < totalPages) {
            state.feedbackPage++;
            loadAdminFeedback({ silent: true });
          }
        };
      }
    }
  }

  function openFeedbackReplyModal(item) {
    state.editingFeedbackItem = item;
    const modal = document.getElementById('adminFeedbackReplyModal');
    const ctxBox = document.getElementById('fbModalContextBox');
    const stSelect = document.getElementById('fbReplyStatusSelect');
    const pubCheck = document.getElementById('fbReplyPublicCheck');
    const ta = document.getElementById('fbReplyTextarea');

    ctxBox.innerHTML = `
      <div style="font-weight:700;color:var(--text-main);margin-bottom:4px;" class="fb-user-text" data-no-i18n="1">${escapeHtml(item.title || '')}</div>
      <div style="font-size:0.83rem;color:var(--text-secondary);white-space:pre-wrap;max-height:110px;overflow-y:auto;" class="fb-user-text" data-no-i18n="1">${escapeHtml(item.content || '')}</div>
      <div style="font-size:0.75rem;color:var(--text-muted);margin-top:6px;">
        <span class="fb-user-text" data-no-i18n="1">${escapeHtml(item.nickname || '匿名游客')}</span>
        ${item.contact ? ` · 联系方式：<strong class="fb-user-text" data-no-i18n="1" style="color:var(--primary);">${escapeHtml(item.contact)}</strong>` : ''}
        · IP: <code data-no-i18n="1">${escapeHtml(item.client_ip || '-')}</code>
      </div>
    `;

    stSelect.value = item.status === 'pending' ? 'replied' : (item.status || 'replied');
    pubCheck.checked = item.status === 'pending' && !state.feedbackAutoPublic ? true : Boolean(item.is_public);
    ta.value = item.admin_reply || '';

    activateModal(modal, {
      onClose: () => closeFeedbackReplyModal(),
      initialFocus: ta
    });
  }

  function closeFeedbackReplyModal() {
    state.editingFeedbackItem = null;
    const modal = document.getElementById('adminFeedbackReplyModal');
    if (modal) deactivateModal(modal);
  }

  async function submitFeedbackModal({ forceAdopt = false } = {}) {
    const item = state.editingFeedbackItem;
    if (!item) return;
    const stSelect = document.getElementById('fbReplyStatusSelect');
    const pubCheck = document.getElementById('fbReplyPublicCheck');
    const ta = document.getElementById('fbReplyTextarea');

    const payload = {
      status: forceAdopt ? 'adopted' : stSelect.value,
      adopt: forceAdopt || stSelect.value === 'adopted',
      is_public: forceAdopt ? true : Boolean(pubCheck.checked),
      admin_reply: ta.value.trim()
    };

    const ok = await mutateAdminFeedback(item.id, payload);
    if (ok) closeFeedbackReplyModal();
  }

  async function mutateAdminFeedback(id, payload) {
    try {
      const { res, data } = await apiFetch(`/api/admin/feedback/${encodeURIComponent(id)}`, {
        method: 'PUT',
        body: payload
      });
      if (res.ok && data && data.ok) {
        toast(data.message || '反馈已更新', 'success');
        await loadAdminFeedback({ silent: true });
        return true;
      }
      toast(data?.error || '更新反馈失败', 'error');
      return false;
    } catch (_) {
      toast('网络请求异常，更新失败', 'error');
      return false;
    }
  }

  function syncFeedbackBatchBarUI() {
    const list = state.feedbackItems || [];
    const selCount = state.selectedFeedbackIds.size;
    const allChk = document.getElementById('fbSelectAllCheck');
    const txt = document.getElementById('fbBatchCountText');
    if (allChk) allChk.checked = list.length > 0 && selCount === list.length;
    if (txt) txt.textContent = `全选本页（已选 ${selCount} / ${list.length} 条）`;
    ['btnFbBatchAdopt', 'btnFbBatchPublish', 'btnFbBatchHide', 'btnFbBatchClose', 'btnFbBatchDelete'].forEach((id) => {
      const b = document.getElementById(id);
      if (b) b.disabled = selCount === 0;
    });
  }

  async function batchMutateAdminFeedback(action) {
    const ids = Array.from(state.selectedFeedbackIds);
    if (!ids.length) return;
    if (action === 'delete') {
      const ok = await confirmDialog({
        title: `批量永久删除 ${ids.length} 条反馈记录`,
        message: `确认永久删除已勾选的 ${ids.length} 条反馈记录吗？此操作不可撤销。`,
        confirmText: '确认批量删除',
        danger: true
      });
      if (!ok) return;
    }

    try {
      const { res, data } = await apiFetch('/api/admin/feedback/batch', {
        method: 'POST',
        body: { ids, action }
      });
      if (res.ok && data && data.ok) {
        state.selectedFeedbackIds.clear();
        toast(data.message || '批量操作已完成', 'success');
        await loadAdminFeedback({ silent: true });
      } else {
        toast(data?.error || '批量操作失败', 'error');
      }
    } catch (_) {
      toast('网络请求异常，批量操作失败', 'error');
    }
  }

  async function deleteAdminFeedback(id) {
    const ok = await confirmDialog({
      title: '永久删除反馈记录',
      message: `确认永久删除反馈记录 [${id}] 吗？删除后前台与数据库将不再保留该条留言。`,
      confirmText: '确认删除',
      danger: true
    });
    if (!ok) return;

    try {
      const { res, data } = await apiFetch(`/api/admin/feedback/${encodeURIComponent(id)}`, {
        method: 'DELETE'
      });
      if (res.ok && data && data.ok) {
        toast(data.message || '已删除该反馈记录', 'success');
        await loadAdminFeedback({ silent: true });
      } else {
        toast(data?.error || '删除反馈失败', 'error');
      }
    } catch (_) {
      toast('网络请求异常，删除失败', 'error');
    }
  }

  // ================= View 4: Policy & Password Security =================
  function updateAllowUploadSwitchUI(allowed) {
    state.allowUpload = Boolean(allowed);
    const pill = document.getElementById('allowUploadToggle');
    const titleEl = document.getElementById('allowUploadTitle');
    if (!pill || !titleEl) return;
    pill.classList.toggle('active', state.allowUpload);
    pill.classList.toggle('burn', !state.allowUpload);
    pill.setAttribute('aria-checked', String(state.allowUpload));
    titleEl.textContent = state.allowUpload
      ? '允许新文件与文本上传（正常运行模式）'
      : '已暂停新文件与文本上传（当前处于系统维护模式）';
  }

  function updatePolicyHelperHints() {
    const fileMB = Number(document.getElementById('polMaxFileMB')?.value || 0);
    const batchMB = Number(document.getElementById('polMaxBatchMB')?.value || 0);
    const totalMB = Number(document.getElementById('polMaxTotalStorageMB')?.value || 0);
    const defTTL = Number(document.getElementById('polDefaultTTL')?.value || 0);
    const maxTTL = Number(document.getElementById('polMaxTTL')?.value || 0);
    const ipWin = Number(document.getElementById('polIpUploadWindowSeconds')?.value || 0);
    const ipActiveMB = Number(document.getElementById('polIpMaxActiveMB')?.value || 0);
    const ipUploadMB = Number(document.getElementById('polIpUploadMaxMB')?.value || 0);

    const fileHint = document.getElementById('polMaxFileMBHint');
    const batchHint = document.getElementById('polMaxBatchMBHint');
    const totalHint = document.getElementById('polTotalStorageHint');
    const defHint = document.getElementById('polDefaultTTLHint');
    const maxHint = document.getElementById('polMaxTTLHint');
    const ipWinHint = document.getElementById('polIpWindowHint');
    const ipActiveMBHint = document.getElementById('polIpMaxActiveMBHint');
    const ipUploadMBHint = document.getElementById('polIpUploadMaxMBHint');

    if (fileHint) {
      fileHint.textContent = fileMB > 0
        ? `约合 ${formatBytes(fileMB * 1024 * 1024)} · 不限文件类型`
        : '';
    }
    if (batchHint) {
      batchHint.textContent = batchMB > 0
        ? `约合 ${formatBytes(batchMB * 1024 * 1024)}`
        : '';
    }

    if (totalHint) {
      totalHint.textContent = totalMB > 0 ? `约合 ${formatBytes(totalMB * 1024 * 1024)}` : '';
    }
    if (defHint) {
      defHint.textContent = defTTL > 0 ? `当前折合：${formatDuration(defTTL)}` : '';
    }
    if (maxHint) {
      maxHint.textContent = maxTTL > 0 ? `当前折合：${formatDuration(maxTTL)}` : '';
    }
    if (ipWinHint) {
      ipWinHint.textContent = ipWin > 0 ? `当前折合：${formatDuration(ipWin)}` : '';
    }
    if (ipActiveMBHint) {
      ipActiveMBHint.textContent = ipActiveMB > 0
        ? `当前限制约 ${formatBytes(ipActiveMB * 1024 * 1024)}（旧项销毁即释放）`
        : '当前不限制单 IP 在存空间（0 = 不限制）';
    }
    if (ipUploadMBHint) {
      ipUploadMBHint.textContent = ipUploadMB > 0
        ? `每窗口最多累计上传 ${formatBytes(ipUploadMB * 1024 * 1024)}`
        : '当前不限制窗口累计流量（0 = 不限制）';
    }
  }

  function populatePolicyForm(pol) {
    if (!pol) return;
    updateAllowUploadSwitchUI(pol.allow_upload !== false);
    const setVal = (id, val) => {
      const el = document.getElementById(id);
      if (el) el.value = val ?? '';
    };
    setVal('polSiteTitle', pol.site_title ?? '');
    setVal('polAnnouncement', pol.announcement ?? '');
    setVal('polMaxFileMB', pol.max_file_mb ?? 2048);
    setVal('polMaxBatchMB', pol.max_batch_mb ?? 6144);
    setVal('polMaxImageMB', pol.max_image_mb ?? 25);
    setVal('polMaxTextKB', pol.max_text_kb ?? 512);
    setVal('polMaxFilesPerBatch', pol.max_files_per_batch ?? 50);
    setVal('polMaxImagesPerBatch', pol.max_images_per_batch ?? 20);
    setVal('polMaxPanItems', pol.max_pan_items ?? 200);
    setVal('polMaxImgItems', pol.max_img_items ?? 1000);
    setVal('polMaxTxtItems', pol.max_txt_items ?? 2000);
    setVal('polMaxTotalStorageMB', pol.max_total_storage_mb ?? 20480);
    setVal('polDefaultTTL', pol.default_ttl_seconds ?? 1800);
    setVal('polMaxTTL', pol.max_ttl_seconds ?? 604800);
    setVal('polIpUploadLimitCount', pol.ip_upload_limit_count ?? 20);
    setVal('polIpUploadWindowSeconds', pol.ip_upload_window_seconds ?? 60);
    setVal('polIpMaxActiveItems', pol.ip_max_active_items ?? 30);
    setVal('polIpMaxActiveMB', pol.ip_max_active_mb ?? 6144);
    setVal('polIpUploadMaxMB', pol.ip_upload_max_mb ?? 10240);
    setVal('polPinCodeMode', pol.pin_code_mode || '4d');
    setVal('polIpExtractFailLimit', pol.ip_extract_fail_limit ?? 15);
    setVal('polIpExtractWindowSeconds', pol.ip_extract_window_seconds ?? 60);
    setVal('polFeedbackMaxChars', pol.feedback_max_chars ?? 1000);
    setVal('polFeedbackIpLimitCount', pol.feedback_ip_limit_count ?? 5);
    setVal('polFeedbackIpWindowSeconds', pol.feedback_ip_window_seconds ?? 600);
    setVal('polAuditRetentionDays', pol.audit_retention_days ?? 30);
    setVal('polAuditMaxEntries', pol.audit_max_entries ?? 10000);
    state.feedbackEnabled = pol.feedback_enabled !== false;
    state.feedbackAutoPublic = pol.feedback_auto_public !== false;
    updateFeedbackQuickToggleUI();
    updatePolicyHelperHints();
  }

  async function submitPolicyForm(e) {
    e.preventDefault();
    const intVal = (id) => Math.floor(Number(document.getElementById(id)?.value || 0));

    const payload = {
      site_title: (document.getElementById('polSiteTitle')?.value || '').trim(),
      announcement: (document.getElementById('polAnnouncement')?.value || '').trim(),
      allow_upload: Boolean(state.allowUpload),
      max_file_mb: intVal('polMaxFileMB'),
      max_batch_mb: intVal('polMaxBatchMB'),
      max_image_mb: intVal('polMaxImageMB'),
      max_text_kb: intVal('polMaxTextKB'),
      max_files_per_batch: intVal('polMaxFilesPerBatch'),
      max_images_per_batch: intVal('polMaxImagesPerBatch'),
      max_pan_items: intVal('polMaxPanItems'),
      max_img_items: intVal('polMaxImgItems'),
      max_txt_items: intVal('polMaxTxtItems'),
      max_total_storage_mb: intVal('polMaxTotalStorageMB'),
      default_ttl_seconds: intVal('polDefaultTTL'),
      max_ttl_seconds: intVal('polMaxTTL'),
      ip_upload_limit_count: intVal('polIpUploadLimitCount'),
      ip_upload_window_seconds: intVal('polIpUploadWindowSeconds'),
      ip_max_active_items: intVal('polIpMaxActiveItems'),
      ip_max_active_mb: intVal('polIpMaxActiveMB'),
      ip_upload_max_mb: intVal('polIpUploadMaxMB'),
      pin_code_mode: (document.getElementById('polPinCodeMode')?.value || '4d').trim(),
      ip_extract_fail_limit: intVal('polIpExtractFailLimit'),
      ip_extract_window_seconds: intVal('polIpExtractWindowSeconds'),
      feedback_enabled: state.policy ? state.policy.feedback_enabled !== false : Boolean(state.feedbackEnabled),
      feedback_auto_public: state.policy ? state.policy.feedback_auto_public !== false : Boolean(state.feedbackAutoPublic),
      feedback_max_chars: intVal('polFeedbackMaxChars'),
      feedback_ip_limit_count: intVal('polFeedbackIpLimitCount'),
      feedback_ip_window_seconds: intVal('polFeedbackIpWindowSeconds'),
      audit_retention_days: intVal('polAuditRetentionDays'),
      audit_max_entries: intVal('polAuditMaxEntries'),
      mcp_enabled: state.policy ? state.policy.mcp_enabled !== false : Boolean(state.mcpEnabled),
      mcp_require_token: Boolean(state.policy ? state.policy.mcp_require_token : state.mcpRequireToken)
    };

    if (payload.max_batch_mb < payload.max_file_mb) {
      payload.max_batch_mb = payload.max_file_mb;
      const batchEl = document.getElementById('polMaxBatchMB');
      if (batchEl) batchEl.value = payload.max_batch_mb;
    }
    if (payload.max_total_storage_mb < payload.max_file_mb) {
      toast('总存储空间配额不能小于单文件体积上限，请同步调高总存储空间配额', 'error');
      document.getElementById('polMaxTotalStorageMB')?.focus();
      return;
    }
    if (payload.default_ttl_seconds > payload.max_ttl_seconds) {
      toast('默认过期时间不能大于最大允许过期时间', 'error');
      document.getElementById('polDefaultTTL')?.focus();
      return;
    }

    const btn = document.getElementById('btnSavePolicy');
    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/settings/policy', {
        method: 'PUT',
        body: payload
      });
      if (res.ok && data && data.ok) {
        state.policy = data.policy || payload;
        populatePolicyForm(state.policy);
        toast(data.message || '全局配额与安全策略已热更新生效', 'success');
        loadOverview({ silent: true });
      } else {
        toast(data?.error || '策略保存失败，请检查数值范围', 'error');
      }
    } catch (_) {
      toast('网络请求失败，策略未能保存', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function submitEntryPathForm(e) {
    e.preventDefault();
    const pathInput = document.getElementById('entryPathNewInput');
    const pwdInput = document.getElementById('entryPathPwdInput');
    const banner = document.getElementById('entryPathFormBanner');
    const btn = document.getElementById('btnUpdateEntryPath');

    let newPath = (pathInput.value || '').trim();
    const currentPassword = pwdInput.value;
    banner.style.display = 'none';

    if (!newPath) {
      toast('请输入新的安全入口路径', 'error');
      pathInput.focus();
      return;
    }
    if (!newPath.startsWith('/')) {
      newPath = `/${newPath}`;
      pathInput.value = newPath;
    }
    if (!currentPassword) {
      toast('请输入当前管理员密码', 'error');
      pwdInput.focus();
      return;
    }

    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/entry-path', {
        method: 'PUT',
        body: {
          current_password: currentPassword,
          new_path: newPath
        }
      }, { skipAuthRedirect: true });

      if (res.ok && data && data.ok && data.admin_path) {
        pwdInput.value = '';
        pathInput.value = data.admin_path;
        syncAdminPathState(data.admin_path, data.admin_path_pinned_by_env);
        try {
          window.history.replaceState(null, '', `${data.admin_path}${window.location.search || ''}`);
        } catch (_) {}

        const okMsg = data.message || '后台安全入口路径已更新并立即生效';
        banner.className = 'admin-inline-banner ok';
        banner.textContent = `✓ ${okMsg}：${window.location.origin}${data.admin_path}`;
        banner.style.display = 'block';
        toast(okMsg, 'success');
      } else {
        const err = data?.error || '安全入口路径修改失败';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ ${err}`;
        banner.style.display = 'block';
        toast(err, 'error');
      }
    } catch (_) {
      toast('网络请求异常，安全入口修改失败', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function submitPasswordForm(e) {
    e.preventDefault();
    const curInput = document.getElementById('pwdCurrentInput');
    const newInput = document.getElementById('pwdNewInput');
    const cfmInput = document.getElementById('pwdConfirmInput');
    const banner = document.getElementById('pwdFormBanner');
    const btn = document.getElementById('btnUpdatePassword');

    const currentPassword = curInput.value;
    const newPassword = newInput.value;
    const confirmPassword = cfmInput.value;

    banner.style.display = 'none';

    if (!currentPassword) {
      toast('请输入当前管理员密码', 'error');
      curInput.focus();
      return;
    }
    if (newPassword.length < 6) {
      toast('新管理员密码长度至少需要 6 位', 'error');
      newInput.focus();
      return;
    }
    if (newPassword !== confirmPassword) {
      banner.className = 'admin-inline-banner err';
      banner.textContent = '两次输入的新管理员密码不一致，请核对后重试';
      banner.style.display = 'block';
      cfmInput.focus();
      return;
    }

    btn.disabled = true;
    try {
      const { res, data } = await apiFetch('/api/admin/password', {
        method: 'POST',
        body: {
          current_password: currentPassword,
          new_password: newPassword
        }
      }, { skipAuthRedirect: true });

      if (res.ok && data && data.ok) {
        curInput.value = '';
        newInput.value = '';
        cfmInput.value = '';
        state.defaultPasswordInUse = false;
        state.sessionToken = '';
        updateDefaultPasswordBanner();

        const okMsg = data.message || '管理员密码已更新';
        toast(okMsg, 'success');

        // Re-verify session: password rotation invalidates old HMAC session token
        const sessCheck = await apiFetch('/api/admin/session', { method: 'GET' }, { skipAuthRedirect: true });
        if (!sessCheck.res.ok || !sessCheck.data?.authenticated) {
          stopOverviewPolling();
          state.authenticated = false;
          showLoginGate({ infoMsg: `${okMsg}，旧会话已安全失效，请使用新密码重新登录。` });
        } else {
          state.defaultPasswordInUse = Boolean(sessCheck.data.default_password_in_use);
          updateDefaultPasswordBanner();
          banner.className = 'admin-inline-banner ok';
          banner.textContent = `✓ ${okMsg}`;
          banner.style.display = 'block';
        }
      } else {
        const err = data?.error || '密码修改失败，请确认当前密码是否正确';
        banner.className = 'admin-inline-banner err';
        banner.textContent = `✕ ${err}`;
        banner.style.display = 'block';
        toast(err, 'error');
      }
    } catch (_) {
      toast('网络请求异常，密码更新失败', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  function getAdminTheme() {
    const attr = document.documentElement.getAttribute('data-theme');
    if (attr === 'dark' || attr === 'light') return attr;
    try {
      return localStorage.getItem('droprelay_theme') === 'dark' ? 'dark' : 'light';
    } catch (_) {
      return 'light';
    }
  }

  function applyAdminTheme(nextTheme, persist = false) {
    const theme = nextTheme === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', theme);
    if (persist) {
      try {
        localStorage.setItem('droprelay_theme', theme);
      } catch (_) {}
    }
    const isDark = theme === 'dark';
    const iconName = isDark ? 'sun' : 'moon';
    const tipRaw = isDark ? '切换为浅色模式' : '切换为深色模式';
    const tipText = window.ViI18n ? window.ViI18n.t(tipRaw) : tipRaw;
    ['adminLoginThemeBtn', 'adminDesktopThemeBtn', 'adminMobileThemeBtn'].forEach((id) => {
      const btn = document.getElementById(id);
      if (!btn) return;
      btn.innerHTML = viIcon(iconName, 16);
      btn.setAttribute('title', tipText);
      btn.setAttribute('aria-label', tipText);
      btn.setAttribute('aria-pressed', String(isDark));
    });
  }

  function toggleAdminTheme() {
    applyAdminTheme(getAdminTheme() === 'dark' ? 'light' : 'dark', true);
  }

  // ================= Event Bindings & Bootstrap =================
  function initAdminApp() {
    // Hydrate brand & static icons
    document.getElementById('bootBrandIcon').innerHTML = viIcon('shield', 24);
    document.getElementById('loginBrandIcon').innerHTML = viIcon('shield', 22);
    document.getElementById('desktopAdminBrandIcon').innerHTML = viIcon('shield', 20);
    document.getElementById('mobileAdminBrandIcon').innerHTML = viIcon('shield', 19);
    document.getElementById('loginEyeBtn').innerHTML = viIcon('eye', 16);
    hydrateIcons(document);

    applyAdminTheme(getAdminTheme(), false);
    ['adminLoginThemeBtn', 'adminDesktopThemeBtn', 'adminMobileThemeBtn'].forEach((id) => {
      document.getElementById(id)?.addEventListener('click', toggleAdminTheme);
    });
    window.addEventListener('vi-lang-changed', () => applyAdminTheme(getAdminTheme(), false));

    // Login Gate events
    document.getElementById('adminLoginForm').addEventListener('submit', submitLogin);
    document.getElementById('loginEyeBtn').addEventListener('click', () => {
      const inp = document.getElementById('loginPasswordInput');
      const show = inp.type === 'password';
      inp.type = show ? 'text' : 'password';
      document.getElementById('loginEyeBtn').innerHTML = viIcon(show ? 'eyeOff' : 'eye', 16);
    });

    // Brand clicks go to overview
    ['desktopAdminBrand', 'mobileAdminBrand'].forEach((id) => {
      const el = document.getElementById(id);
      if (el) {
        el.addEventListener('click', (e) => {
          e.preventDefault();
          switchView('overview');
        });
      }
    });

    // Mobile drawer
    const sidebar = document.getElementById('adminSidebar');
    const overlay = document.getElementById('adminSidebarOverlay');
    const adminHamburgerBtn = document.getElementById('adminHamburgerBtn');
    adminHamburgerBtn.addEventListener('click', () => {
      const open = sidebar.classList.toggle('open');
      overlay.classList.toggle('show', open);
      adminHamburgerBtn.setAttribute('aria-expanded', String(open));
    });
    document.getElementById('adminSidebarCloseBtn').addEventListener('click', () => closeMobileSidebar({ restoreFocus: true }));
    overlay.addEventListener('click', () => closeMobileSidebar({ restoreFocus: true }));

    // Priority 2 keyboard manager: active admin modal Escape close & Tab focus trap
    document.addEventListener('keydown', (e) => {
      if (e.defaultPrevented || openModalStack.length === 0) return;
      while (openModalStack.length > 0 && !openModalStack[openModalStack.length - 1].modal.classList.contains('open')) {
        openModalStack.pop();
      }
      if (openModalStack.length === 0) return;
      const top = openModalStack[openModalStack.length - 1];

      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        if (typeof top.onClose === 'function') {
          top.onClose();
        } else {
          deactivateModal(top.modal);
        }
        return;
      }

      if (e.key === 'Tab') {
        const focusables = getFocusableElements(top.modal);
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
      }
    });

    // Priority 3 Escape handler: mobile admin sidebar drawer
    window.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      if (document.querySelector('.vi-lang-switcher.open, .modal-backdrop.open')) return;
      if (sidebar.classList.contains('open')) {
        e.preventDefault();
        closeMobileSidebar({ restoreFocus: true });
      }
    });

    // Sidebar navigation
    document.querySelectorAll('.admin-nav-btn[data-view]').forEach((btn) => {
      btn.addEventListener('click', () => switchView(btn.getAttribute('data-view')));
    });
    document.getElementById('sidebarStorageQuickBtn').addEventListener('click', () => {
      state.selectedProvider = state.activeStorage || 'local';
      state.selectedProviderInitialized = true;
      switchView('storage');
    });
    document.getElementById('adminLogoutBtn').addEventListener('click', doLogout);

    // Default password 1-click jump button
    document.getElementById('jumpChangePwdBtn').addEventListener('click', () => {
      switchView('policy');
      const card = document.getElementById('passwordSecurityCard');
      if (card) {
        const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        card.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'start' });
      }
      setTimeout(() => document.getElementById('pwdCurrentInput')?.focus(), 180);
    });

    // Overview buttons
    document.getElementById('ovRefreshBtn').addEventListener('click', () => {
      loadOverview({ silent: false });
      toast('已刷新控制台状态', 'info');
    });
    document.getElementById('ovGoStorageBtn').addEventListener('click', () => switchView('storage'));
    document.getElementById('btnTriggerCleanup').addEventListener('click', runMaintenanceCleanup);
    document.getElementById('btnTriggerPurgeAll').addEventListener('click', runMaintenancePurgeAll);

    // Storage configuration buttons
    document.getElementById('stReloadBtn').addEventListener('click', async () => {
      hideProbeBanner();
      await loadSettings({ silent: false });
      toast('已从后端重新加载存储配置', 'info');
    });

    bindSwitchElement(
      document.getElementById('writeProbeToggle'),
      () => state.writeProbe,
      (v) => { state.writeProbe = v; }
    );

    document.getElementById('btnTestStorage').addEventListener('click', testSelectedStorage);
    document.getElementById('btnSaveStorageOnly').addEventListener('click', () => {
      saveSelectedStorage({ setActive: false });
    });
    document.getElementById('storageConfigForm').addEventListener('submit', (e) => {
      e.preventDefault();
      saveSelectedStorage({ setActive: true });
    });

    // Database engine view bindings
    document.getElementById('dbRefreshBtn').addEventListener('click', () => {
      loadDatabase({ silent: false });
      toast('已刷新数据库引擎状态', 'info');
    });
    bindSwitchElement(
      document.getElementById('dbHotSwitchToggle'),
      () => state.dbHotSwitch,
      (v) => { state.dbHotSwitch = v; }
    );
    document.querySelectorAll('#dbDriverPills [data-db-driver]').forEach((pill) => {
      pill.addEventListener('click', () => {
        const nextDriver = pill.getAttribute('data-db-driver') === 'mysql' ? 'mysql' : 'sqlite';
        if (nextDriver === state.dbDriver) return;
        // Stash current inputs into per-driver draft before switching driver forms
        const prevDriver = state.dbDriver;
        state.dbDrafts[prevDriver] = collectDBConfigFromDOM();
        state.dbDriver = nextDriver;
        const nextDraft = state.dbDrafts[nextDriver] || normalizeDBConfig({ driver: nextDriver });
        nextDraft.driver = nextDriver;
        state.dbDraft = nextDraft;
        renderDBForm();
      });
    });
    document.getElementById('btnTestDB').addEventListener('click', testDatabase);
    document.getElementById('dbConfigForm').addEventListener('submit', saveDatabase);

    // Items view filter, search, refresh
    document.getElementById('itemsRefreshBtn').addEventListener('click', () => {
      loadItems({ silent: false });
      toast('已刷新在存中转列表', 'info');
    });

    document.querySelectorAll('#itemsKindPills [data-kind]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.itemsFilterKind = pill.getAttribute('data-kind') || '';
        document.querySelectorAll('#itemsKindPills [data-kind]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadItems({ silent: false });
      });
    });

    const searchInput = document.getElementById('itemsSearchInput');
    const clearSearchBtn = document.getElementById('itemsSearchClearBtn');
    let searchDebounce = null;

    searchInput.addEventListener('input', () => {
      const val = searchInput.value.trim();
      clearSearchBtn.style.display = searchInput.value ? 'inline-flex' : 'none';
      clearTimeout(searchDebounce);
      searchDebounce = setTimeout(() => {
        if (state.itemsSearchQuery !== val) {
          state.itemsSearchQuery = val;
          loadItems({ silent: true });
        }
      }, 260);
    });

    clearSearchBtn.addEventListener('click', () => {
      searchInput.value = '';
      clearSearchBtn.style.display = 'none';
      state.itemsSearchQuery = '';
      loadItems({ silent: true });
      searchInput.focus();
    });

    document.getElementById('itemsSearchForm').addEventListener('submit', (e) => {
      e.preventDefault();
      clearTimeout(searchDebounce);
      state.itemsSearchQuery = searchInput.value.trim();
      loadItems({ silent: false });
    });

    const itemsAllChk = document.getElementById('itemsSelectAllCheck');
    if (itemsAllChk) {
      itemsAllChk.addEventListener('change', () => {
        if (itemsAllChk.checked) {
          (state.items || []).forEach((it) => state.selectedItemCodes.add(String(it.code)));
        } else {
          state.selectedItemCodes.clear();
        }
        renderItemsList();
      });
    }
    document.getElementById('btnBatchDestroyItems')?.addEventListener('click', batchForceDestroyItems);

    // Audit logs view bindings
    document.getElementById('auditRefreshBtn').addEventListener('click', () => {
      loadAuditLogs({ silent: false });
      toast('已刷新操作审计日志', 'info');
    });

    document.querySelectorAll('#auditCategoryPills [data-category]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.auditCategory = pill.getAttribute('data-category') || '';
        state.auditPage = 1;
        document.querySelectorAll('#auditCategoryPills [data-category]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadAuditLogs({ silent: false });
      });
    });

    document.querySelectorAll('#auditStatusPills [data-status]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.auditStatus = pill.getAttribute('data-status') || '';
        state.auditPage = 1;
        document.querySelectorAll('#auditStatusPills [data-status]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadAuditLogs({ silent: false });
      });
    });

    const auditSearchInput = document.getElementById('auditSearchInput');
    const auditClearBtn = document.getElementById('auditSearchClearBtn');
    let auditSearchDebounce = null;

    auditSearchInput.addEventListener('input', () => {
      const val = auditSearchInput.value.trim();
      auditClearBtn.style.display = auditSearchInput.value ? 'inline-flex' : 'none';
      clearTimeout(auditSearchDebounce);
      auditSearchDebounce = setTimeout(() => {
        if (state.auditQuery !== val) {
          state.auditQuery = val;
          state.auditPage = 1;
          loadAuditLogs({ silent: true });
        }
      }, 280);
    });

    auditClearBtn.addEventListener('click', () => {
      auditSearchInput.value = '';
      auditClearBtn.style.display = 'none';
      state.auditQuery = '';
      state.auditPage = 1;
      loadAuditLogs({ silent: true });
      auditSearchInput.focus();
    });

    document.getElementById('auditSearchForm').addEventListener('submit', (e) => {
      e.preventDefault();
      clearTimeout(auditSearchDebounce);
      state.auditQuery = auditSearchInput.value.trim();
      state.auditPage = 1;
      loadAuditLogs({ silent: false });
    });

    document.getElementById('auditExportCsvBtn').addEventListener('click', () => exportAuditLogs('csv'));
    document.getElementById('auditExportJsonBtn').addEventListener('click', () => exportAuditLogs('json'));
    document.getElementById('auditCleanupBtn').addEventListener('click', runAuditCleanup);

    // Policy & Password bindings
    bindSwitchElement(
      document.getElementById('allowUploadToggle'),
      () => state.allowUpload,
      (v) => updateAllowUploadSwitchUI(v)
    );

    ['polMaxFileMB', 'polMaxBatchMB', 'polMaxTotalStorageMB', 'polDefaultTTL', 'polMaxTTL', 'polIpUploadWindowSeconds', 'polIpMaxActiveMB', 'polIpUploadMaxMB'].forEach((id) => {
      const el = document.getElementById(id);
      if (el) el.addEventListener('input', updatePolicyHelperHints);
    });

    document.querySelectorAll('.mini-preset-btn[data-target]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const targetId = btn.getAttribute('data-target');
        const targetEl = document.getElementById(targetId);
        if (targetEl) {
          const nextVal = Number(btn.getAttribute('data-val'));
          targetEl.value = nextVal;
          if (targetId === 'polMaxFileMB') {
            const batchEl = document.getElementById('polMaxBatchMB');
            if (batchEl && Number(batchEl.value || 0) < nextVal) {
              batchEl.value = nextVal * 3;
            }
            const totalEl = document.getElementById('polMaxTotalStorageMB');
            if (totalEl && Number(totalEl.value || 0) < nextVal) {
              totalEl.value = nextVal * 4;
            }
          }
          updatePolicyHelperHints();
        }
      });
    });

    document.getElementById('policyConfigForm').addEventListener('submit', submitPolicyForm);
    document.getElementById('adminPasswordForm').addEventListener('submit', submitPasswordForm);
    document.getElementById('adminEntryPathForm').addEventListener('submit', submitEntryPathForm);
    document.getElementById('btnGenRandomEntryPath').addEventListener('click', () => {
      const inp = document.getElementById('entryPathNewInput');
      if (inp) {
        inp.value = generateClientRandomAdminPath();
        inp.focus();
      }
    });
    document.getElementById('btnCopyAdminEntryUrl').addEventListener('click', () => {
      const base = state.adminPath || detectAdminBasePath();
      copyText(`${window.location.origin}${base}`, '后台安全入口链接已复制到剪贴板');
    });
    syncAdminPathState(detectAdminBasePath());

    // MCP service & access tokens view bindings
    document.getElementById('mcpRefreshBtn').addEventListener('click', () => {
      loadMcpAdmin({ silent: false });
      toast('已刷新 MCP 服务状态与令牌列表', 'info');
    });
    bindSwitchElement(
      document.getElementById('mcpEnabledToggle'),
      () => state.mcpEnabled,
      (v) => {
        state.mcpEnabled = v;
        updateMcpToggleUI();
      }
    );
    bindSwitchElement(
      document.getElementById('mcpRequireTokenToggle'),
      () => state.mcpRequireToken,
      (v) => {
        state.mcpRequireToken = v;
        updateMcpToggleUI();
      }
    );
    document.getElementById('btnAdminCopyMcpHttp').addEventListener('click', () => {
      copyText(`${window.location.origin}/mcp`, 'Streamable HTTP 地址已复制');
    });
    document.getElementById('btnAdminCopyMcpSse').addEventListener('click', () => {
      copyText(`${window.location.origin}/mcp/sse`, 'SSE 兼容地址已复制');
    });
    document.getElementById('mcpSettingsForm').addEventListener('submit', submitMcpSettings);
    document.getElementById('mcpCreateTokenForm').addEventListener('submit', submitCreateMcpToken);
    document.getElementById('btnCopyRevealedToken').addEventListener('click', () => {
      if (state.lastCreatedPlainToken) {
        copyText(state.lastCreatedPlainToken, '一次性明文 MCP Token 已复制到剪贴板');
      }
    });
    document.getElementById('btnDismissTokenReveal').addEventListener('click', hideMcpTokenReveal);

    // Guest feedback management bindings
    document.getElementById('feedbackRefreshBtn').addEventListener('click', () => {
      loadAdminFeedback({ silent: false });
      toast('已刷新游客反馈列表', 'info');
    });
    bindSwitchElement(
      document.getElementById('fbAdminEnabledToggle'),
      () => state.feedbackEnabled,
      (v) => {
        state.feedbackEnabled = v;
        updateFeedbackQuickToggleUI();
      }
    );
    bindSwitchElement(
      document.getElementById('fbAdminAutoPublicToggle'),
      () => state.feedbackAutoPublic,
      (v) => {
        state.feedbackAutoPublic = v;
        updateFeedbackQuickToggleUI();
      }
    );
    document.getElementById('fbQuickSettingsForm').addEventListener('submit', saveFeedbackQuickSettings);

    document.querySelectorAll('#fbAdminStatusPills [data-fb-st]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.feedbackStatus = pill.getAttribute('data-fb-st') || '';
        state.feedbackPage = 1;
        document.querySelectorAll('#fbAdminStatusPills [data-fb-st]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadAdminFeedback({ silent: false });
      });
    });

    document.querySelectorAll('#fbAdminVisPills [data-fb-vis]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.feedbackVis = pill.getAttribute('data-fb-vis') || '';
        state.feedbackPage = 1;
        document.querySelectorAll('#fbAdminVisPills [data-fb-vis]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadAdminFeedback({ silent: false });
      });
    });

    document.querySelectorAll('#fbAdminCatPills [data-fb-cat]').forEach((pill) => {
      pill.addEventListener('click', () => {
        state.feedbackCategory = pill.getAttribute('data-fb-cat') || '';
        state.feedbackPage = 1;
        document.querySelectorAll('#fbAdminCatPills [data-fb-cat]').forEach((p) => {
          const active = p === pill;
          p.classList.toggle('active', active);
          p.setAttribute('aria-pressed', String(active));
        });
        loadAdminFeedback({ silent: false });
      });
    });

    const fbAdminSearchInput = document.getElementById('fbAdminSearchInput');
    const fbAdminClearBtn = document.getElementById('fbAdminSearchClearBtn');
    let fbAdminSearchDebounce = null;
    fbAdminSearchInput.addEventListener('input', () => {
      const val = fbAdminSearchInput.value.trim();
      fbAdminClearBtn.style.display = fbAdminSearchInput.value ? 'inline-flex' : 'none';
      clearTimeout(fbAdminSearchDebounce);
      fbAdminSearchDebounce = setTimeout(() => {
        if (state.feedbackQuery !== val) {
          state.feedbackQuery = val;
          state.feedbackPage = 1;
          loadAdminFeedback({ silent: true });
        }
      }, 280);
    });
    fbAdminClearBtn.addEventListener('click', () => {
      fbAdminSearchInput.value = '';
      fbAdminClearBtn.style.display = 'none';
      state.feedbackQuery = '';
      state.feedbackPage = 1;
      loadAdminFeedback({ silent: true });
      fbAdminSearchInput.focus();
    });
    document.getElementById('fbAdminSearchForm').addEventListener('submit', (e) => {
      e.preventDefault();
      clearTimeout(fbAdminSearchDebounce);
      state.feedbackQuery = fbAdminSearchInput.value.trim();
      state.feedbackPage = 1;
      loadAdminFeedback({ silent: false });
    });

    const fbModal = document.getElementById('adminFeedbackReplyModal');
    document.getElementById('fbModalCancelBtn').addEventListener('click', closeFeedbackReplyModal);
    fbModal.addEventListener('click', (e) => {
      if (e.target === fbModal) closeFeedbackReplyModal();
    });
    document.getElementById('fbModalSaveBtn').addEventListener('click', () => submitFeedbackModal({ forceAdopt: false }));
    document.getElementById('fbModalAdoptBtn').addEventListener('click', () => submitFeedbackModal({ forceAdopt: true }));

    const fbAllChk = document.getElementById('fbSelectAllCheck');
    if (fbAllChk) {
      fbAllChk.addEventListener('change', () => {
        if (fbAllChk.checked) {
          (state.feedbackItems || []).forEach((it) => state.selectedFeedbackIds.add(String(it.id)));
        } else {
          state.selectedFeedbackIds.clear();
        }
        renderAdminFeedbackList();
      });
    }
    document.getElementById('btnFbBatchAdopt')?.addEventListener('click', () => batchMutateAdminFeedback('adopt'));
    document.getElementById('btnFbBatchPublish')?.addEventListener('click', () => batchMutateAdminFeedback('publish'));
    document.getElementById('btnFbBatchHide')?.addEventListener('click', () => batchMutateAdminFeedback('hide'));
    document.getElementById('btnFbBatchClose')?.addEventListener('click', () => batchMutateAdminFeedback('close'));
    document.getElementById('btnFbBatchDelete')?.addEventListener('click', () => batchMutateAdminFeedback('delete'));

    // Boot session check
    checkSessionOnBoot();
  }

  document.addEventListener('DOMContentLoaded', initAdminApp);
})();
