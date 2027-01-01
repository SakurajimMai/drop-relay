// Server-side Temporary Relay Modules: /pan (Files), /img (Images), /txt (Text)
(function () {
  const META = {
    pan: {
      icon: 'folder',
      title: '文件中转',

      tabCreateIcon: 'cloudUpload',
      tabCreateText: '上传',
      tabExtractIcon: 'download',
      tabExtractText: '提取',
      defaultTTL: 1800
    },
    img: {
      icon: 'images',
      title: '图片中转',

      tabCreateIcon: 'cloudUpload',
      tabCreateText: '上传',
      tabExtractIcon: 'eye',
      tabExtractText: '提取',
      defaultTTL: 3600
    },
    txt: {
      icon: 'terminal',
      title: '文本中转',

      tabCreateIcon: 'edit',
      tabCreateText: '暂存',
      tabExtractIcon: 'key',
      tabExtractText: '提取',
      defaultTTL: 1800
    }
  };

  const CHUNK_UPLOAD_THRESHOLD = 4 * 1024 * 1024; // >= 4 MiB automatically uses chunked resumable upload
  const DEFAULT_CLIENT_CHUNK_SIZE = 8 * 1024 * 1024; // 8 MiB initial slice
  const MAX_ADAPTIVE_CHUNK_SIZE = 32 * 1024 * 1024; // 32 MiB adaptive max slice on high-bandwidth links (matches server MaxUploadChunkSize)
  const PROGRESS_UI_INTERVAL_MS = 60;
  const MAX_AUTO_CHUNK_RETRIES = 5;
  const UPLOAD_SESSIONS_STORAGE_KEY = 'droprelay_upload_sessions_v1';

  function getFileUploadName(f) {
    return f.customDisplayName || (f.webkitRelativePath ? f.webkitRelativePath.replace(/\//g, '_') : f.name);
  }

  function computeQueueFingerprint(kind, files, isE2EE = false) {
    return `${kind}:${isE2EE ? 'e2ee' : 'plain'}::` + files.map((f) => `${getFileUploadName(f)}:${f.size}:${Number(f.lastModified || 0)}`).join('||');
  }

  function loadSavedUploadSessions() {
    try {
      const raw = localStorage.getItem(UPLOAD_SESSIONS_STORAGE_KEY);
      if (!raw) return [];
      const arr = JSON.parse(raw);
      if (!Array.isArray(arr)) return [];
      const now = Date.now();
      return arr.filter((x) => x && x.uploadId && x.uploadToken && (!x.expiresAtMs || x.expiresAtMs > now));
    } catch (_) {
      return [];
    }
  }

  function persistUploadSessions(list) {
    try {
      localStorage.setItem(UPLOAD_SESSIONS_STORAGE_KEY, JSON.stringify(list.slice(0, 15)));
    } catch (_) {}
  }

  function saveUploadSessionRecord(rec) {
    const list = loadSavedUploadSessions().filter((x) => x.uploadId !== rec.uploadId && x.fingerprint !== rec.fingerprint);
    list.unshift({
      ...rec,
      updatedAtMs: Date.now()
    });
    persistUploadSessions(list);
  }

  function updateSavedUploadProgress(uploadId, receivedBytes, expiresAtIso) {
    const list = loadSavedUploadSessions();
    let changed = false;
    for (const item of list) {
      if (item.uploadId === uploadId) {
        item.receivedBytes = Number(receivedBytes || 0);
        if (expiresAtIso) {
          const ms = Date.parse(expiresAtIso);
          if (!Number.isNaN(ms)) item.expiresAtMs = ms;
        }
        item.updatedAtMs = Date.now();
        changed = true;
        break;
      }
    }
    if (changed) persistUploadSessions(list);
  }

  function removeSavedUploadSession(uploadId) {
    if (!uploadId) return;
    const list = loadSavedUploadSessions().filter((x) => x.uploadId !== uploadId);
    persistUploadSessions(list);
  }

  function findSavedSessionByFingerprint(fp) {
    if (!fp) return null;
    return loadSavedUploadSessions().find((x) => x.fingerprint === fp) || null;
  }

  function mount(container, kind) {
    const cfg = META[kind] || META.pan;
    let activeTab = 'create';
    let selectedFiles = [];
    let thumbUrls = [];
    let decryptedBlobUrls = [];
    let pwdEnabled = false;
    let burnEnabled = false;
    let e2eeEnabled = false;
    let pastedExtractE2eeKey = '';
    let countdownTimer = null;
    let currentExtracted = null; // { item, token, content, e2eeKeyObj, decryptedMeta }
    let dragDepth = 0;
    let activeUploadCtrl = null;
    let pendingResumeSession = null;

    function revokeThumbs() {
      thumbUrls.forEach((u) => URL.revokeObjectURL(u));
      thumbUrls = [];
    }

    function revokeDecryptedUrls() {
      decryptedBlobUrls.forEach((u) => URL.revokeObjectURL(u));
      decryptedBlobUrls = [];
    }

    container.innerHTML = `
      <div class="card">
        <div class="card-head">
          <div class="card-icon-badge" aria-hidden="true">${viIcon(cfg.icon, 22)}</div>
          <div class="card-head-body">
            <h1 class="card-title"><span>${cfg.title}</span></h1>
          </div>
          ${ViApp.docsLink(kind)}
        </div>

        <div class="tabs" role="tablist">
          <button type="button" class="tab-btn active" id="tabCreateBtn" role="tab" aria-selected="true">
            ${viIcon(cfg.tabCreateIcon, 17)}<span>${cfg.tabCreateText}</span>
          </button>
          <button type="button" class="tab-btn" id="tabExtractBtn" role="tab" aria-selected="false">
            ${viIcon(cfg.tabExtractIcon, 17)}<span>${cfg.tabExtractText}</span>
          </button>
        </div>

        <!-- Tab 1: Create / Upload -->
        <section id="secCreate">
          <div id="resumeHintMount"></div>
          ${renderCreateBody(kind)}
          <div id="uploadProgressMount"></div>
          <div id="createErrorMount"></div>
          <div id="createResultMount"></div>
        </section>

        <!-- Tab 2: Extract / Destroy -->
        <section id="secExtract" style="display: none;">
          <div class="extract-pin-wrap">
            <form id="extractPinForm">
              <label for="extractPinInput" style="font-size: 1rem; font-weight: 700; color: var(--text-main); display: inline-flex; align-items: center; gap: 7px;">
                ${viIcon('key', 18)}<span id="extractPinHeadingTxt">提取码或链接</span>
              </label>
              <input
                type="text"
                id="extractPinInput"
                class="extract-pin-input"
                inputmode="numeric"
                maxlength="200"
                placeholder="1234"
                autocomplete="off"
              >
              <div class="action-row" style="margin-top: 0.5rem;">
                <button type="submit" class="btn-primary-wide extract-submit-btn">
                  ${viIcon('search', 18)}<span>提取</span>
                </button>
                <button type="button" class="btn-outline danger" id="quickDestroyBtn">
                  ${viIcon('trash', 16)}<span>销毁</span>
                </button>
              </div>
            </form>
          </div>
          <div id="extractResultMount"></div>
        </section>
      </div>

      <div id="recentUploadsMount"></div>
    `;

    // Bind Status Bar updates
    function updateStatusBar() {
      const st = ViApp.stats;
      if (!st) return;
      const figEl = document.getElementById('statusFiguresTxt');
      const barEl = document.getElementById('statusCapBar');
      if (!figEl || !barEl) return;

      const limit = kind === 'pan'
        ? `单文件 ≤ ${ViApp.formatBytes(st.max_file_size)}`
        : kind === 'img'
          ? `单图 ≤ ${ViApp.formatBytes(st.max_image_size)}`
          : `单条文本 ≤ ${ViApp.formatBytes(st.max_text_bytes)}`;
      const q = ViApp.ipQuota || {};
      const actBytesUsed = Number(q.active_bytes_used || 0);
      const actBytesMax = Number(q.active_bytes_max ?? (Number(ViApp.siteConfig.ipMaxActiveMB || 0) * 1024 * 1024));
      const actItemsUsed = Number(q.active_items_used || 0);
      const actItemsMax = Number(q.active_items_max ?? Number(ViApp.siteConfig.ipMaxActiveItems || 0));
      const labelEl = document.getElementById('statusBarLabelTxt');
      document.getElementById('relayStatusBar').hidden = false;
      document.getElementById('relayLimitSummary').textContent = limit;
      if (actBytesMax > 0) {
        if (labelEl) labelEl.textContent = '当前 IP 在存空间';
        figEl.textContent = `${ViApp.formatBytes(actBytesUsed)} / ${ViApp.formatBytes(actBytesMax)}`;
        barEl.style.width = `${Math.min(100, Math.round((actBytesUsed / Math.max(1, actBytesMax)) * 100))}%`;
      } else if (actItemsMax > 0) {
        if (labelEl) labelEl.textContent = '当前 IP 在存条目';
        figEl.textContent = `${actItemsUsed} / ${actItemsMax} 项`;
        barEl.style.width = `${Math.min(100, Math.round((actItemsUsed / Math.max(1, actItemsMax)) * 100))}%`;
      } else {
        if (labelEl) labelEl.textContent = '当前 IP 在存空间';
        figEl.textContent = `${ViApp.formatBytes(actBytesUsed)} / 不限`;
        barEl.style.width = '0%';
      }
      updateQuotaSpecsBar();
      syncPinModePrompts();
      const maxTTL = Number(st.max_ttl_seconds || 604800);
      const ttlSel = document.getElementById('ttlSelect');
      if (ttlSel && maxTTL > 0) {
        Array.from(ttlSel.options).forEach((opt) => {
          const val = Number(opt.value || 0);
          opt.disabled = val > maxTTL;
        });
        if (Number(ttlSel.value || 0) > maxTTL) {
          const validOpts = Array.from(ttlSel.options).filter((o) => !o.disabled);
          if (validOpts.length) ttlSel.value = validOpts[validOpts.length - 1].value;
        }
      }
    }

    function renderInlineApiError(mountId, data, fallbackMsg) {
      const el = document.getElementById(mountId);
      if (!el) return;
      if (!data) {
        el.innerHTML = '';
        return;
      }
      const code = String(data.error_code || 'ERROR').trim();
      const msg = String(data.error || fallbackMsg || '操作未成功').trim();
      const hint = String(data.hint || '').trim();
      el.innerHTML = `
        <div class="api-error-card" role="alert">
          <div class="api-error-top">
            <span class="api-error-icon">${viIcon('alert', 16)}</span>
            <strong class="api-error-msg">${ViApp.escapeHtml(msg)}</strong>
            <code class="error-code-pill" data-no-i18n="1">${ViApp.escapeHtml(code)}</code>
          </div>
          ${hint ? `<div class="api-error-hint">${ViApp.escapeHtml(hint)}</div>` : ''}
        </div>
      `;
    }

    function syncPinModePrompts() {
      const spec = ViApp.pinModeSpec();
      const pinEl = document.getElementById('extractPinInput');
      if (pinEl) {
        pinEl.setAttribute('placeholder', spec.sample);
        pinEl.setAttribute('inputmode', spec.inputMode);
      }
    }

    function updateQuotaSpecsBar() {
      const specEl = document.getElementById('relayQuotaSpecsBar');
      const st = ViApp.stats;
      if (!specEl || !st) return;
      const ipActiveItems = Number(ViApp.siteConfig.ipMaxActiveItems || 0);
      const ipActiveMB = Number(ViApp.siteConfig.ipMaxActiveMB || 0);
      const ipTrafficMB = Number(ViApp.siteConfig.ipUploadMaxMB || 0);
      const pills = [];
      if (kind === 'pan') {
        pills.push(`单批总计 ≤ ${ViApp.formatBytes(st.max_batch_size)}`);
        pills.push(`单批最多 ${st.max_files_per_batch || 50} 个`);
      } else if (kind === 'img') {
        pills.push(`单批总计 ≤ ${ViApp.formatBytes(st.max_batch_size)}`);
        pills.push(`单批最多 ${st.max_images_per_batch || 20} 张`);
      }
      if (ipActiveItems > 0) {
        pills.push(`单 IP 在存 ≤ ${ipActiveItems} 项`);
      }
      if (ipActiveMB > 0) {
        pills.push(`单 IP 在存 ≤ ${ViApp.formatBytes(ipActiveMB * 1024 * 1024)}`);
      }
      if (ipTrafficMB > 0) {
        pills.push(`单 IP 窗口流量 ≤ ${ViApp.formatBytes(ipTrafficMB * 1024 * 1024)}`);
      }
      specEl.innerHTML = pills.map((t) => `<span class="quota-spec-chip">${ViApp.escapeHtml(t)}</span>`).join('');
    }

    const onStatsEvent = () => updateStatusBar();
    window.addEventListener('vi-stats-updated', onStatsEvent);
    updateStatusBar();

    // Tab switching
    function switchTab(tab) {
      activeTab = tab;
      const isCreate = tab === 'create';
      const btnC = document.getElementById('tabCreateBtn');
      const btnE = document.getElementById('tabExtractBtn');
      btnC.classList.toggle('active', isCreate);
      btnE.classList.toggle('active', !isCreate);
      btnC.setAttribute('aria-selected', String(isCreate));
      btnE.setAttribute('aria-selected', String(!isCreate));
      document.getElementById('secCreate').style.display = isCreate ? 'block' : 'none';
      document.getElementById('secExtract').style.display = isCreate ? 'none' : 'block';
      if (!isCreate) {
        const pin = document.getElementById('extractPinInput');
        if (pin && !pin.value) setTimeout(() => pin.focus(), 30);
      }
    }

    document.getElementById('tabCreateBtn').addEventListener('click', () => switchTab('create'));
    document.getElementById('tabExtractBtn').addEventListener('click', () => switchTab('extract'));

    // Password & Burn toggles
    const pwdToggle = document.getElementById('pwdTogglePill');
    const pwdRow = document.getElementById('pwdInputBlock');
    const pwdInput = document.getElementById('relayPwdInput');
    const syncPwdToggle = () => {
      pwdToggle.classList.toggle('active', pwdEnabled);
      pwdToggle.setAttribute('aria-checked', String(pwdEnabled));
      pwdRow.style.display = pwdEnabled ? 'flex' : 'none';
    };
    const togglePwd = () => {
      pwdEnabled = !pwdEnabled;
      syncPwdToggle();
      if (pwdEnabled) setTimeout(() => pwdInput.focus(), 20);
      else pwdInput.value = '';
    };
    syncPwdToggle();
    pwdToggle.addEventListener('click', togglePwd);
    pwdToggle.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        togglePwd();
      }
    });

    const burnToggle = document.getElementById('burnTogglePill');
    if (burnToggle) {
      const syncBurnToggle = () => {
        burnToggle.classList.toggle('active', burnEnabled);
        burnToggle.setAttribute('aria-checked', String(burnEnabled));
      };
      const toggleBurn = () => {
        burnEnabled = !burnEnabled;
        syncBurnToggle();
        const maxDlSel = document.getElementById('maxDlSelect');
        if (maxDlSel && burnEnabled) {
          maxDlSel.value = '1';
        } else if (maxDlSel && !burnEnabled && maxDlSel.value === '1') {
          maxDlSel.value = '0';
        }
      };
      syncBurnToggle();
      burnToggle.addEventListener('click', toggleBurn);
      burnToggle.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          toggleBurn();
        }
      });
    }

    const maxDlSel = document.getElementById('maxDlSelect');
    if (maxDlSel) {
      maxDlSel.addEventListener('change', () => {
        burnEnabled = maxDlSel.value === '1';
        if (burnToggle) {
          burnToggle.classList.toggle('active', burnEnabled);
          burnToggle.setAttribute('aria-checked', String(burnEnabled));
        }
      });
    }

    function canEncryptUpload() {
      if (!e2eeEnabled || window.ViE2EE) return true;
      ViApp.toast('加密模块不可用，已停止上传', 'error');
      return false;
    }

    const e2eeToggle = document.getElementById('e2eeTogglePill');
    if (e2eeToggle) {
      const syncE2eeToggle = () => {
        e2eeToggle.classList.toggle('active', e2eeEnabled);
        e2eeToggle.setAttribute('aria-checked', String(e2eeEnabled));
        document.getElementById('e2eeKeyWarning').hidden = !e2eeEnabled;
      };
      const toggleE2ee = () => {
        if (activeUploadCtrl) {
          ViApp.toast('上传进行中，请先取消当前上传再切换加密模式', 'info');
          return;
        }
        e2eeEnabled = !e2eeEnabled;
        syncE2eeToggle();
        if (kind === 'pan' || kind === 'img') {
          renderSelectedFiles();
        }
      };
      syncE2eeToggle();
      e2eeToggle.addEventListener('click', toggleE2ee);
      e2eeToggle.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          toggleE2ee();
        }
      });
    }

    // Bind File / Image selection, folder batch picker, drag & drop, and Ctrl+V paste
    if (kind === 'pan' || kind === 'img') {
      const fileInput = document.getElementById('relayFileInput');
      const folderInput = document.getElementById('relayFolderInput');
      const dropZone = document.getElementById('relayDropZone');

      // Recursively reads files when user drags & drops folders alongside files
      async function extractDroppedFiles(dataTransfer) {
        const items = Array.from(dataTransfer?.items || []);
        const entries = items
          .filter((it) => it.kind === 'file' && typeof it.webkitGetAsEntry === 'function')
          .map((it) => it.webkitGetAsEntry())
          .filter(Boolean);

        if (!entries.length || !entries.some((en) => en.isDirectory)) {
          return Array.from(dataTransfer?.files || []);
        }

        const collected = [];
        async function walkEntry(entry, prefix = '') {
          if (entry.isFile) {
            const file = await new Promise((res) => entry.file(res, () => res(null)));
            if (file) {
              if (prefix) {
                try {
                  Object.defineProperty(file, 'customDisplayName', { value: `${prefix}${file.name}` });
                } catch (_) {}
              }
              collected.push(file);
            }
          } else if (entry.isDirectory) {
            const reader = entry.createReader();
            let batch = [];
            do {
              batch = await new Promise((res) => reader.readEntries(res, () => res([])));
              for (const child of batch) {
                await walkEntry(child, `${prefix}${entry.name}_`);
              }
            } while (batch.length > 0);
          }
        }

        for (const en of entries) {
          await walkEntry(en, '');
        }
        return collected.length ? collected : Array.from(dataTransfer?.files || []);
      }

      const addIncomingFiles = (fileList) => {
        if (activeUploadCtrl) {
          ViApp.toast('上传进行中，请先暂停或取消当前任务后再修改队列', 'info');
          return;
        }
        const arr = Array.from(fileList || []);
        if (!arr.length) return;
        const maxSingle = kind === 'img'
          ? (ViApp.stats?.max_image_size || 25 * 1024 * 1024)
          : (ViApp.stats?.max_file_size || 2 * 1024 * 1024 * 1024);
        const maxBatch = ViApp.stats?.max_batch_size || 6 * 1024 * 1024 * 1024;
        const ipMaxActiveBytes = Number(ViApp.siteConfig.ipMaxActiveMB || 0) * 1024 * 1024;
        const maxCount = kind === 'img'
          ? (ViApp.stats?.max_images_per_batch || 20)
          : (ViApp.stats?.max_files_per_batch || 50);

        let runningBytes = selectedFiles.reduce((sum, x) => sum + x.size, 0);
        let added = 0;
        for (const f of arr) {
          if (kind === 'img' && !f.type.startsWith('image/')) {
            const errObj = {
              error_code: 'UNSUPPORTED_MEDIA_TYPE',
              error: `已跳过非图片文件: ${f.name}`,
              hint: '非图片格式请切换至「小文件中转站 (/pan)」上传'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            continue;
          }
          if (f.size === 0) {
            const errObj = {
              error_code: 'EMPTY_FILE',
              error: `不支持 0 字节空文件: ${f.name}`,
              hint: '请移除空文件后重新选择'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            continue;
          }
          if (f.size > maxSingle) {
            const errObj = {
              error_code: kind === 'img' ? 'IMAGE_TOO_LARGE' : 'FILE_TOO_LARGE',
              error: `${f.name} (${ViApp.formatBytes(f.size)}) 超过单文件上限 (${ViApp.formatBytes(maxSingle)})`,
              hint: '请压缩分卷或使用「局域网飞传 (/p2p)」无限制直连传输'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            continue;
          }
          if (runningBytes + f.size > maxBatch) {
            const errObj = {
              error_code: 'BATCH_TOO_LARGE',
              error: `加入 ${f.name} 后总大小将超过单批上限 (${ViApp.formatBytes(maxBatch)})`,
              hint: '请分批上传，或移除队列中体积较大的文件'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            break;
          }
          if (ipMaxActiveBytes > 0 && runningBytes + f.size > ipMaxActiveBytes) {
            const errObj = {
              error_code: 'IP_ACTIVE_STORAGE_EXCEEDED',
              error: `单批体积超过当前单 IP 在存空间上限 (${ViApp.formatBytes(ipMaxActiveBytes)})`,
              hint: '请精简文件大小或分时中转'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            break;
          }
          if (selectedFiles.length >= maxCount) {
            const errObj = {
              error_code: 'TOO_MANY_FILES',
              error: `单批最多支持添加 ${maxCount} 个文件`,
              hint: '更多零散小文件建议先打包为单个压缩包再上传'
            };
            renderInlineApiError('createErrorMount', errObj);
            ViApp.toastApiError(errObj);
            break;
          }
          selectedFiles.push(f);
          runningBytes += f.size;
          added++;
        }
        if (added > 0) {
          renderInlineApiError('createErrorMount', null);
          switchTab('create');
          renderSelectedFiles();
        }
      };

      function renderResumeHintBanner() {
        const hintEl = document.getElementById('resumeHintMount');
        if (!hintEl) return;
        if (!pendingResumeSession || activeUploadCtrl) {
          hintEl.innerHTML = '';
          return;
        }
        const curFp = selectedFiles.length ? computeQueueFingerprint(kind, selectedFiles, e2eeEnabled) : '';
        if (curFp && curFp === pendingResumeSession.fingerprint) {
          hintEl.innerHTML = '';
          return;
        }
        const pct = Math.min(99, Math.max(1, Math.round((pendingResumeSession.receivedBytes / Math.max(1, pendingResumeSession.totalSize)) * 100)));
        hintEl.innerHTML = `
          <div class="resume-hint-banner">
            <div class="resume-hint-main">
              <div class="resume-hint-title">${viIcon('bolt', 15)}<span>未完成的上传</span></div>
              <div class="resume-hint-sub">
                <strong data-no-i18n="1" style="color:var(--text-main);">${ViApp.escapeHtml(pendingResumeSession.label)}</strong>
                <span> · </span>
                <span>已保存进度 ${ViApp.formatBytes(pendingResumeSession.receivedBytes)} / ${ViApp.formatBytes(pendingResumeSession.totalSize)} (${pct}%)</span>
              </div>
              <div class="resume-hint-sub" style="margin-top:2px;">重新选择原文件即可续传。</div>
            </div>
            <div class="resume-hint-actions">
              <button type="button" class="chip-btn" id="btnPickResumeFiles">
                ${viIcon('cloudUpload', 13)}<span>选择原文件续传</span>
              </button>
              <button type="button" class="chip-btn danger-chip" id="btnDiscardResumeSession">
                ${viIcon('x', 12)}<span>放弃断点</span>
              </button>
            </div>
          </div>
        `;
        document.getElementById('btnPickResumeFiles').onclick = () => fileInput.click();
        document.getElementById('btnDiscardResumeSession').onclick = async () => {
          const target = pendingResumeSession;
          pendingResumeSession = null;
          removeSavedUploadSession(target.uploadId);
          renderResumeHintBanner();
          try {
            await fetch(`/api/upload/${encodeURIComponent(target.uploadId)}`, {
              method: 'DELETE',
              headers: { 'X-Upload-Token': target.uploadToken }
            });
            ViApp.refreshStats();
          } catch (_) {}
          ViApp.toast('已放弃并清理未完成的分片上传记录', 'info');
        };
      }

      async function probePendingResumeSessions() {
        const candidates = loadSavedUploadSessions().filter((x) => x.kind === kind && x.receivedBytes > 0);
        for (const rec of candidates) {
          try {
            const res = await fetch(`/api/upload/${encodeURIComponent(rec.uploadId)}`, {
              headers: { 'X-Upload-Token': rec.uploadToken }
            });
            if (res.status === 404 || res.status === 403) {
              removeSavedUploadSession(rec.uploadId);
              continue;
            }
            const data = await res.json();
            if (!res.ok || !data.ok || data.committed) {
              removeSavedUploadSession(rec.uploadId);
              continue;
            }
            if (Number(data.received_bytes || 0) > 0 && Number(data.received_bytes || 0) < Number(data.total_size || 0)) {
              rec.receivedBytes = Number(data.received_bytes);
              updateSavedUploadProgress(rec.uploadId, rec.receivedBytes, data.expires_at);
              pendingResumeSession = rec;
              renderResumeHintBanner();
              renderSelectedFiles();
              return;
            }
          } catch (_) {
            // Keep record on transient offline probe failure
          }
        }
      }

      function renderSelectedFiles() {
        const mountEl = document.getElementById('selectedQueueMount');
        revokeThumbs();
        renderResumeHintBanner();
        if (!selectedFiles.length) {
          mountEl.innerHTML = '';
          return;
        }
        const totalBytes = selectedFiles.reduce((acc, f) => acc + f.size, 0);
        const curFp = computeQueueFingerprint(kind, selectedFiles, e2eeEnabled);
        const matchedResume = findSavedSessionByFingerprint(curFp);
        let resumeMatchHtml = '';
        if (matchedResume && matchedResume.receivedBytes > 0 && matchedResume.receivedBytes < totalBytes) {
          const pct = Math.min(99, Math.max(1, Math.round((matchedResume.receivedBytes / totalBytes) * 100)));
          const remBytes = Math.max(0, totalBytes - matchedResume.receivedBytes);
          resumeMatchHtml = `
            <div class="queue-resume-match">
              ${viIcon('bolt', 15)}
              <span>已匹配云端断点：已上传 ${ViApp.formatBytes(matchedResume.receivedBytes)} / ${ViApp.formatBytes(totalBytes)} (${pct}%)，点击上传将直接续传剩余 ${ViApp.formatBytes(remBytes)}</span>
            </div>
          `;
        }

        if (kind === 'img') {
          const cards = selectedFiles.map((f, idx) => {
            const url = URL.createObjectURL(f);
            thumbUrls.push(url);
            return `
              <div class="thumb-item">
                <img src="${url}" alt="${ViApp.escapeHtml(f.name)}">
                <button type="button" class="thumb-del" data-rm="${idx}" aria-label="移除图片">✕</button>
                <div class="thumb-size">${ViApp.formatBytes(f.size)}</div>
              </div>
            `;
          }).join('');

          mountEl.innerHTML = `
            <div class="queue-panel">
              <div class="queue-header">
                <span>已选 <strong>${selectedFiles.length}</strong> 张图片 · 共 ${ViApp.formatBytes(totalBytes)}</span>
                <button type="button" class="link-danger" id="clearQueueBtn">清空全部</button>
              </div>
              ${resumeMatchHtml}
              <div class="thumb-grid">${cards}</div>
            </div>
          `;
        } else {
          const rows = selectedFiles.map((f, idx) => `
            <div class="file-queue-item">
              <div class="fq-left">
                ${viIcon(f.type.startsWith('image/') ? 'image' : 'file', 17)}
                <span class="fq-name" title="${ViApp.escapeHtml(f.name)}">${ViApp.escapeHtml(f.name)}</span>
              </div>
              <div style="display:flex;align-items:center;gap:8px;flex-shrink:0;">
                <span class="fq-size">${ViApp.formatBytes(f.size)}</span>
                <button type="button" class="fq-remove" data-rm="${idx}" aria-label="移除文件">✕</button>
              </div>
            </div>
          `).join('');

          mountEl.innerHTML = `
            <div class="queue-panel">
              <div class="queue-header">
                <span>待上传队列：<strong>${selectedFiles.length}</strong> 个文件 · 总计 ${ViApp.formatBytes(totalBytes)}</span>
                <div class="queue-header-actions">
                  <button type="button" class="chip-btn" id="addMoreFilesBtn">${viIcon('plus', 12)}<span>继续添加文件</span></button>
                  <button type="button" class="chip-btn" id="addMoreFolderBtn">${viIcon('folder', 12)}<span>添加文件夹</span></button>
                  <button type="button" class="link-danger" id="clearQueueBtn">清空队列</button>
                </div>
              </div>
              ${resumeMatchHtml}
              <div class="file-queue-list">${rows}</div>
            </div>
          `;
        }

        document.getElementById('clearQueueBtn').onclick = () => {
          if (activeUploadCtrl) {
            ViApp.toast('上传进行中，请先暂停或取消当前任务后再修改队列', 'info');
            return;
          }
          selectedFiles = [];
          fileInput.value = '';
          if (folderInput) folderInput.value = '';
          renderSelectedFiles();
        };
        const addMoreBtn = document.getElementById('addMoreFilesBtn');
        if (addMoreBtn) {
          addMoreBtn.onclick = () => {
            if (activeUploadCtrl) {
              ViApp.toast('上传进行中，请先暂停或取消当前任务后再修改队列', 'info');
              return;
            }
            fileInput.click();
          };
        }
        const addFolderBtn = document.getElementById('addMoreFolderBtn');
        if (addFolderBtn && folderInput) {
          addFolderBtn.onclick = () => {
            if (activeUploadCtrl) {
              ViApp.toast('上传进行中，请先暂停或取消当前任务后再修改队列', 'info');
              return;
            }
            folderInput.click();
          };
        }
        mountEl.querySelectorAll('[data-rm]').forEach((btn) => {
          btn.onclick = () => {
            if (activeUploadCtrl) {
              ViApp.toast('上传进行中，请先暂停或取消当前任务后再修改队列', 'info');
              return;
            }
            const idx = Number(btn.getAttribute('data-rm'));
            selectedFiles.splice(idx, 1);
            renderSelectedFiles();
          };
        });
      }

      dropZone.addEventListener('click', (e) => {
        if (!e.target.closest('button, input')) fileInput.click();
      });
      const pickFilesBtn = document.getElementById('btnPickFiles');
      if (pickFilesBtn) {
        pickFilesBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          fileInput.click();
        });
      }
      const pickFolderBtn = document.getElementById('btnPickFolder');
      if (pickFolderBtn && folderInput) {
        pickFolderBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          folderInput.click();
        });
      }
      fileInput.addEventListener('change', () => {
        addIncomingFiles(fileInput.files);
        fileInput.value = '';
      });
      if (folderInput) {
        folderInput.addEventListener('change', () => {
          addIncomingFiles(folderInput.files);
          folderInput.value = '';
        });
      }

      dropZone.addEventListener('dragover', (e) => {
        e.preventDefault();
        dropZone.classList.add('dragover');
      });
      dropZone.addEventListener('dragleave', () => dropZone.classList.remove('dragover'));
      dropZone.addEventListener('drop', (e) => {
        e.preventDefault();
        dropZone.classList.remove('dragover');
      });

      // Global window drag & drop + Ctrl+V screenshot paste
      var onWinDragEnter = (e) => {
        if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
          e.preventDefault();
          dragDepth++;
          document.getElementById('dragOverlayText').textContent =
            kind === 'img' ? '松开鼠标即可添加中转图片' : '松开鼠标即可添加中转文件';
          document.body.classList.add('global-dragging');
        }
      };
      var onWinDragOver = (e) => {
        if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
          e.preventDefault();
        }
      };
      var onWinDragLeave = (e) => {
        if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
          dragDepth = Math.max(0, dragDepth - 1);
          if (dragDepth === 0) document.body.classList.remove('global-dragging');
        }
      };
      var onWinDrop = async (e) => {
        if (e.dataTransfer && (e.dataTransfer.files?.length || e.dataTransfer.items?.length)) {
          e.preventDefault();
          dragDepth = 0;
          document.body.classList.remove('global-dragging');
          const droppedFiles = await extractDroppedFiles(e.dataTransfer);
          addIncomingFiles(droppedFiles);
        }
      };
      var onWinPaste = (e) => {
        const tag = document.activeElement?.tagName;
        if (tag === 'INPUT' || tag === 'TEXTAREA') return;
        const items = e.clipboardData?.items || [];
        const pasted = [];
        for (const it of items) {
          if (it.kind === 'file') {
            const blob = it.getAsFile();
            if (blob) {
              const ext = (blob.type.split('/')[1] || 'png').replace(/[^a-z0-9]/gi, '');
              const ts = new Date().toTimeString().slice(0, 8).replace(/:/g, '');
              pasted.push(new File([blob], `剪贴板截图_${ts}.${ext}`, { type: blob.type || 'image/png' }));
            }
          }
        }
        if (pasted.length) {
          e.preventDefault();
          addIncomingFiles(pasted);
          ViApp.toast(`已从剪贴板粘贴 ${pasted.length} 个文件`, 'success');
        }
      };

      window.addEventListener('dragenter', onWinDragEnter);
      window.addEventListener('dragover', onWinDragOver);
      window.addEventListener('dragleave', onWinDragLeave);
      window.addEventListener('drop', onWinDrop);
      window.addEventListener('paste', onWinPaste);

      probePendingResumeSessions();

      document.getElementById('submitUploadBtn').addEventListener('click', () => {
        if (!canEncryptUpload()) return;
        if (activeUploadCtrl) {
          if (activeUploadCtrl.paused && typeof activeUploadCtrl.resumeFn === 'function') {
            activeUploadCtrl.resumeFn();
          }
          return;
        }
        if (!selectedFiles.length) {
          ViApp.toast(kind === 'img' ? '请先选择或粘贴至少一张图片' : '请先选择或拖入需要中转的文件', 'error');
          return;
        }
        if (pwdEnabled && pwdInput.value.trim().length < 4) {
          ViApp.toast('访问密码长度至少需要 4 位', 'error');
          pwdInput.focus();
          return;
        }
        const totalBytes = selectedFiles.reduce((a, b) => a + b.size, 0);
        const fp = computeQueueFingerprint(kind, selectedFiles, e2eeEnabled);
        const hasSavedResume = Boolean(findSavedSessionByFingerprint(fp));
        if (totalBytes >= CHUNK_UPLOAD_THRESHOLD || hasSavedResume) {
          doChunkedResumableUpload();
        } else {
          doMultipartUpload();
        }
      });

      function finalizeUploadSuccessUI(item, manageToken, e2eeKey = '') {
        const titleEl = document.getElementById('batchTitleInput');
        const label = selectedFiles.length === 1
          ? selectedFiles[0].name
          : `${selectedFiles[0].name} 等 ${selectedFiles.length} 个文件`;
        selectedFiles = [];
        renderSelectedFiles();
        if (titleEl) titleEl.value = '';
        ViApp.saveRecentUpload(item, manageToken, label, e2eeKey);
        renderUploadSuccess(item, e2eeKey);
        renderRecentSection();
        ViApp.refreshStats();
      }

      async function doChunkedResumableUpload() {
        const btn = document.getElementById('submitUploadBtn');
        const progMount = document.getElementById('uploadProgressMount');
        const resMount = document.getElementById('createResultMount');
        resMount.innerHTML = '';
        renderInlineApiError('createErrorMount', null);

        const filesSnapshot = selectedFiles.slice();
        const isE2eeSession = e2eeEnabled;
        const wireFileSizes = filesSnapshot.map((f) => (isE2eeSession ? window.ViE2EE.encryptedFileSize(f.size) : f.size));
        const totalBytes = wireFileSizes.reduce((a, b) => a + b, 0);
        const fp = computeQueueFingerprint(kind, filesSnapshot, isE2eeSession);
        const batchLabel = filesSnapshot.length === 1
          ? filesSnapshot[0].name
          : `${filesSnapshot[0].name} 等 ${filesSnapshot.length} 个文件`;
        let sessionE2eeKeyObj = null;
        let sessionFileNonces = null;

        const ctrl = {
          paused: false,
          cancelled: false,
          disposed: false,
          activeXhr: null,
          uploadId: '',
          uploadToken: '',
          wakeWaiter: null,
          onOnline: null,
          pauseFn: null,
          resumeFn: null,
          cancelFn: null
        };
        activeUploadCtrl = ctrl;
        btn.disabled = true;
        renderResumeHintBanner();

        progMount.innerHTML = `
          <div class="progress-box chunked" id="chunkProgressCard">
            <div class="progress-meta">
              <span id="upPctTxt">正在初始化分片续传会话...</span>
              <span id="upBytesTxt">0 B / ${ViApp.formatBytes(totalBytes)}</span>
            </div>
            <div class="cap-track" style="height: 8px;"><div class="cap-fill" id="upFillBar" style="width: 0%"></div></div>
            <div class="chunk-progress-foot">
              <div class="chunk-status-left">
                <span class="chunk-mode-pill">${viIcon('bolt', 12)}<span>分片断点续传已启用</span></span>
                <span class="chunk-sub-hint" id="upSubHintTxt">弱网断线将自动从已落盘字节断点重连</span>
              </div>
              <div class="chunk-ctrl-btns">
                <button type="button" class="chunk-ctrl-btn" id="btnPauseResumeUpload" disabled>
                  ${viIcon('pause', 13)}<span>暂停上传</span>
                </button>
                <button type="button" class="chunk-ctrl-btn danger" id="btnCancelUpload">
                  ${viIcon('x', 13)}<span>取消上传</span>
                </button>
              </div>
            </div>
          </div>
        `;

        const cardEl = () => document.getElementById('chunkProgressCard');
        const pctEl = () => document.getElementById('upPctTxt');
        const bytesEl = () => document.getElementById('upBytesTxt');
        const barEl = () => document.getElementById('upFillBar');
        const subHintEl = () => document.getElementById('upSubHintTxt');
        const pauseBtnEl = () => document.getElementById('btnPauseResumeUpload');
        const cancelBtnEl = () => document.getElementById('btnCancelUpload');

        const cleanupController = (clearProgressDOM) => {
          if (ctrl.onOnline) {
            window.removeEventListener('online', ctrl.onOnline);
            ctrl.onOnline = null;
          }
          if (activeUploadCtrl === ctrl) {
            activeUploadCtrl = null;
          }
          btn.disabled = false;
          if (clearProgressDOM && !ctrl.disposed && progMount) {
            progMount.innerHTML = '';
          }
          if (!ctrl.disposed) {
            renderResumeHintBanner();
            renderSelectedFiles();
          }
        };

        const setPauseButtonVisual = (isPaused, disabled = false) => {
          const pBtn = pauseBtnEl();
          if (!pBtn) return;
          pBtn.disabled = disabled;
          pBtn.classList.toggle('resume', isPaused);
          pBtn.innerHTML = isPaused
            ? `${viIcon('play', 13)}<span>继续续传</span>`
            : `${viIcon('pause', 13)}<span>暂停上传</span>`;
        };

        let speedBaselineBytes = 0;
        let speedStartedAt = Date.now();
        const resetSpeedWindow = (currentBytes) => {
          speedBaselineBytes = currentBytes;
          speedStartedAt = Date.now();
        };

        let session = null;

        const computeConfirmedBytes = (exceptIdx = -1, overrideFileBytes = 0) => {
          if (!session || !Array.isArray(session.files)) return 0;
          return session.files.reduce((sum, st, idx) => {
            if (idx === exceptIdx) return sum + overrideFileBytes;
            return sum + Number(st.received_bytes || 0);
          }, 0);
        };

        const computeChunkCounters = (chunkSize, currentUploaded) => {
          const totalChunks = wireFileSizes.reduce((sum, sz) => sum + Math.max(1, Math.ceil(sz / chunkSize)), 0);
          const doneChunks = Math.min(totalChunks, Math.max(1, Math.ceil(Math.max(1, currentUploaded) / chunkSize)));
          return { doneChunks, totalChunks };
        };

        const renderProgressState = (uploadedBytes, chunkSize, mode = 'uploading', extraInfo = '') => {
          const clamped = Math.min(totalBytes, Math.max(0, uploadedBytes));
          const pct = Math.min(100, Math.floor((clamped / Math.max(1, totalBytes)) * 100));
          const { doneChunks, totalChunks } = computeChunkCounters(chunkSize, clamped);

          const cEl = cardEl();
          const bEl = barEl();
          if (cEl) cEl.classList.toggle('paused', mode === 'paused');
          if (bEl) {
            bEl.style.width = `${pct}%`;
            bEl.classList.toggle('paused', mode === 'paused');
            bEl.classList.toggle('retrying', mode === 'retrying');
            bEl.classList.toggle('finalizing', mode === 'finalizing');
          }
          if (bytesEl()) {
            bytesEl().textContent = `分片 ${doneChunks} / ${totalChunks} · ${ViApp.formatBytes(clamped)} / ${ViApp.formatBytes(totalBytes)}`;
          }

          if (!pctEl()) return;
          if (mode === 'paused') {
            pctEl().textContent = extraInfo || `已暂停断点续传 · 已保存 ${ViApp.formatBytes(clamped)} (${pct}%)`;
          } else if (mode === 'retrying') {
            pctEl().textContent = extraInfo;
          } else if (mode === 'finalizing') {
            pctEl().textContent = '分片传输完成，正在校验 SHA-256 并生成提取码...';
            if (bEl) bEl.style.width = '100%';
          } else {
            const elapsedSec = Math.max(0.15, (Date.now() - speedStartedAt) / 1000);
            const deltaBytes = Math.max(0, clamped - speedBaselineBytes);
            const bps = deltaBytes / elapsedSec;
            const speedStr = ViApp.formatBytes(bps);
            const remBytes = Math.max(0, totalBytes - clamped);
            if (bps > 16 * 1024 && remBytes > 0 && elapsedSec >= 0.6) {
              const etaSec = Math.max(1, Math.ceil(remBytes / bps));
              pctEl().textContent = `正在分片上传... ${pct}% (${speedStr}/s · 剩余约 ${ViApp.formatDuration(etaSec)})`;
            } else {
              pctEl().textContent = `正在分片上传... ${pct}% (${speedStr}/s)`;
            }
          }
        };

        ctrl.pauseFn = (autoPausedMsg = '') => {
          if (ctrl.paused || ctrl.cancelled || ctrl.disposed) return;
          ctrl.paused = true;
          if (ctrl.activeXhr) {
            try { ctrl.activeXhr.abort(); } catch (_) {}
            ctrl.activeXhr = null;
          }
          setPauseButtonVisual(true, false);
          if (session) {
            renderProgressState(computeConfirmedBytes(), session.chunkSize, 'paused', autoPausedMsg);
          }
        };

        ctrl.resumeFn = () => {
          if (!ctrl.paused || ctrl.cancelled || ctrl.disposed) return;
          ctrl.paused = false;
          setPauseButtonVisual(false, false);
          if (session) {
            resetSpeedWindow(computeConfirmedBytes());
            if (subHintEl()) {
              subHintEl().textContent = `每片 ${ViApp.formatBytes(session.chunkSize)} · 弱网断线自动从断点重连`;
            }
          }
          if (typeof ctrl.wakeWaiter === 'function') {
            const wake = ctrl.wakeWaiter;
            ctrl.wakeWaiter = null;
            wake();
          }
        };

        ctrl.cancelFn = async () => {
          if (ctrl.cancelled) return;
          ctrl.cancelled = true;
          ctrl.paused = false;
          if (ctrl.activeXhr) {
            try { ctrl.activeXhr.abort(); } catch (_) {}
            ctrl.activeXhr = null;
          }
          if (typeof ctrl.wakeWaiter === 'function') {
            const wake = ctrl.wakeWaiter;
            ctrl.wakeWaiter = null;
            wake();
          }
          const uid = ctrl.uploadId;
          const utok = ctrl.uploadToken;
          if (uid) {
            removeSavedUploadSession(uid);
            if (pendingResumeSession && pendingResumeSession.uploadId === uid) {
              pendingResumeSession = null;
            }
            try {
              await fetch(`/api/upload/${encodeURIComponent(uid)}`, {
                method: 'DELETE',
                headers: { 'X-Upload-Token': utok }
              });
              ViApp.refreshStats();
            } catch (_) {}
          }
          cleanupController(true);
          ViApp.toast('已取消上传并清理云端分片暂存', 'info');
        };

        ctrl.onOnline = () => {
          if (ctrl.disposed || ctrl.cancelled) return;
          if (ctrl.paused) {
            if (subHintEl()) {
              subHintEl().textContent = '网络已恢复，点击「继续续传」即可从断点继续';
            }
          } else if (typeof ctrl.wakeWaiter === 'function') {
            const wake = ctrl.wakeWaiter;
            ctrl.wakeWaiter = null;
            wake();
          }
        };
        window.addEventListener('online', ctrl.onOnline);

        if (pauseBtnEl()) {
          pauseBtnEl().onclick = () => {
            if (ctrl.paused) ctrl.resumeFn();
            else ctrl.pauseFn();
          };
        }
        if (cancelBtnEl()) {
          cancelBtnEl().onclick = () => ctrl.cancelFn();
        }

        const waitUntilUnpausedOrDelay = (ms = 0) => new Promise((resolve) => {
          if (ctrl.cancelled || ctrl.disposed) {
            resolve();
            return;
          }
          if (ms > 0) {
            let timer = null;
            const finish = () => {
              if (timer) clearTimeout(timer);
              if (ctrl.wakeWaiter === finish) ctrl.wakeWaiter = null;
              resolve();
            };
            ctrl.wakeWaiter = finish;
            timer = setTimeout(finish, ms);
            return;
          }
          if (!ctrl.paused) {
            resolve();
            return;
          }
          ctrl.wakeWaiter = resolve;
        });

        const syncSessionStatusFromServer = async () => {
          if (!session) return false;
          try {
            const res = await fetch(`/api/upload/${encodeURIComponent(session.uploadId)}`, {
              headers: { 'X-Upload-Token': session.uploadToken }
            });
            const data = await res.json().catch(() => null);
            if (res.ok && data && data.ok && Array.isArray(data.files)) {
              session.files = data.files;
              session.receivedBytes = Number(data.received_bytes || 0);
              updateSavedUploadProgress(session.uploadId, session.receivedBytes, data.expires_at);
              return true;
            }
            if (res.status === 404 || res.status === 403) {
              removeSavedUploadSession(session.uploadId);
            }
          } catch (_) {}
          return false;
        };

        try {
          // 1. Check if we already have an active resumable session for this exact file queue
          const saved = findSavedSessionByFingerprint(fp);
          if (saved && (!isE2eeSession || (saved.e2eeKey && Array.isArray(saved.fileNonces) && saved.fileNonces.length === filesSnapshot.length))) {
            try {
              const sRes = await fetch(`/api/upload/${encodeURIComponent(saved.uploadId)}`, {
                headers: { 'X-Upload-Token': saved.uploadToken }
              });
              const sData = await sRes.json().catch(() => null);
              if (sRes.ok && sData && sData.ok && !sData.committed && Array.isArray(sData.files) && sData.files.length === filesSnapshot.length) {
                if (isE2eeSession) {
                  sessionE2eeKeyObj = window.ViE2EE.parseKey(saved.e2eeKey);
                  sessionFileNonces = saved.fileNonces;
                }
                if (!isE2eeSession || sessionE2eeKeyObj) {
                  session = {
                    uploadId: saved.uploadId,
                    uploadToken: saved.uploadToken,
                    chunkSize: Number(sData.chunk_size || DEFAULT_CLIENT_CHUNK_SIZE),
                    totalSize: Number(sData.total_size || totalBytes),
                    receivedBytes: Number(sData.received_bytes || 0),
                    expiresAt: sData.expires_at,
                    files: sData.files
                  };
                }
              } else {
                removeSavedUploadSession(saved.uploadId);
              }
            } catch (_) {
              // Fall through; if offline, init will report network state cleanly
            }
          }

          // 2. Initialize a new resumable session if none matched
          if (!session) {
            const titleEl = document.getElementById('batchTitleInput');
            const rawTitle = titleEl ? titleEl.value.trim() : '';
            const maxDl = document.getElementById('maxDlSelect')
              ? Number(document.getElementById('maxDlSelect').value || 0)
              : (burnEnabled ? 1 : 0);

            let e2eeMetaStr = '';
            if (isE2eeSession) {
              sessionE2eeKeyObj = window.ViE2EE.generateKey();
              sessionFileNonces = filesSnapshot.map(() => window.ViE2EE.generateFileNonceHex());
              e2eeMetaStr = await window.ViE2EE.encryptMeta(sessionE2eeKeyObj.keyBytes, {
                v: 1,
                kind,
                title: rawTitle,
                files: filesSnapshot.map((f, idx) => ({
                  id: String(idx),
                  name: getFileUploadName(f),
                  mime: f.type || 'application/octet-stream',
                  size: f.size
                }))
              });
            }

            const initRes = await fetch('/api/upload/init', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                kind,
                title: isE2eeSession ? '' : rawTitle,
                ttl: Number(document.getElementById('ttlSelect').value || cfg.defaultTTL),
                max_downloads: maxDl,
                burn: burnEnabled,
                password: pwdEnabled ? pwdInput.value.trim() : '',
                e2ee: isE2eeSession,
                e2ee_meta: e2eeMetaStr,
                files: filesSnapshot.map((f, idx) => ({
                  name: isE2eeSession ? `encrypted_${idx + 1}.drvault` : getFileUploadName(f),
                  size: wireFileSizes[idx],
                  mime_type: isE2eeSession ? 'application/octet-stream' : (f.type || 'application/octet-stream'),
                  last_modified: isE2eeSession ? 0 : Number(f.lastModified || 0)
                }))
              })
            });
            const initData = await initRes.json().catch(() => null);
            if (!initRes.ok || !initData || !initData.ok) {
              const errPayload = initData || { error_code: 'UPLOAD_FAILED', error: `初始化分片上传失败 (HTTP ${initRes.status})` };
              cleanupController(true);
              renderInlineApiError('createErrorMount', errPayload, '上传初始化失败');
              ViApp.toastApiError(errPayload, '上传初始化失败');
              return;
            }
            session = {
              uploadId: initData.upload_id,
              uploadToken: initData.upload_token,
              chunkSize: Number(initData.chunk_size || DEFAULT_CLIENT_CHUNK_SIZE),
              totalSize: Number(initData.total_size || totalBytes),
              receivedBytes: Number(initData.received_bytes || 0),
              expiresAt: initData.expires_at,
              files: initData.files || []
            };
          }

          if (ctrl.cancelled || ctrl.disposed) return;

          ctrl.uploadId = session.uploadId;
          ctrl.uploadToken = session.uploadToken;
          saveUploadSessionRecord({
            uploadId: session.uploadId,
            uploadToken: session.uploadToken,
            kind,
            fingerprint: fp,
            label: batchLabel,
            totalSize: session.totalSize || totalBytes,
            receivedBytes: computeConfirmedBytes(),
            fileCount: filesSnapshot.length,
            e2ee: isE2eeSession,
            e2eeKey: sessionE2eeKeyObj ? sessionE2eeKeyObj.keyString : '',
            fileNonces: sessionFileNonces || null,
            expiresAtMs: Date.parse(session.expiresAt) || (Date.now() + 2 * 3600 * 1000)
          });

          setPauseButtonVisual(false, false);
          if (subHintEl()) {
            subHintEl().textContent = `每片 ${ViApp.formatBytes(session.chunkSize)} · 弱网断线自动从断点重连`;
          }
          resetSpeedWindow(computeConfirmedBytes());
          renderProgressState(computeConfirmedBytes(), session.chunkSize, 'uploading');

          // 3. High-throughput chunked upload with double-buffered read/E2EE prefetch, adaptive 8->32 MiB sizing & instant mid-chunk resume
          const prepareChunkPayload = async (fileIdx, fileObj, offset, end) => {
            if (isE2eeSession) {
              const encBytes = await window.ViE2EE.readEncryptedRange(
                sessionE2eeKeyObj.keyBytes,
                fileObj,
                sessionFileNonces[fileIdx],
                offset,
                end
              );
              return new Blob([encBytes], { type: 'application/octet-stream' });
            }
            // Materializing the next slice into memory while the current XHR flies overlaps disk I/O with network upload
            const slice = fileObj.slice(offset, end);
            if (typeof slice.arrayBuffer === 'function') {
              const ab = await slice.arrayBuffer();
              return new Blob([ab], { type: 'application/octet-stream' });
            }
            return slice;
          };

          const sendPreparedChunk = (fileIdx, offset, payloadSlice, activeChunkSize) => {
            if (ctrl.cancelled || ctrl.disposed) {
              return Promise.resolve({ status: 0, body: null, networkErr: false, aborted: true, elapsedMs: 0 });
            }
            const startedMs = typeof performance !== 'undefined' ? performance.now() : Date.now();
            let lastProgUiMs = 0;
            return new Promise((resolve) => {
              const xhr = new XMLHttpRequest();
              ctrl.activeXhr = xhr;
              xhr.open('POST', `/api/upload/${encodeURIComponent(session.uploadId)}/chunk?file=${fileIdx}&offset=${offset}`, true);
              xhr.setRequestHeader('X-Upload-Token', session.uploadToken);
              xhr.setRequestHeader('Content-Type', 'application/octet-stream');

              xhr.upload.onprogress = (e) => {
                if (!e.lengthComputable || ctrl.paused || ctrl.cancelled || ctrl.disposed) return;
                const nowMs = typeof performance !== 'undefined' ? performance.now() : Date.now();
                if (e.loaded < e.total && nowMs - lastProgUiMs < PROGRESS_UI_INTERVAL_MS) return;
                lastProgUiMs = nowMs;
                const liveTotal = computeConfirmedBytes(fileIdx, offset + e.loaded);
                renderProgressState(liveTotal, activeChunkSize, 'uploading');
              };

              xhr.onload = () => {
                if (ctrl.activeXhr === xhr) ctrl.activeXhr = null;
                let body = null;
                try { body = JSON.parse(xhr.responseText); } catch (_) {}
                const elapsedMs = Math.max(1, (typeof performance !== 'undefined' ? performance.now() : Date.now()) - startedMs);
                resolve({ status: xhr.status, body, networkErr: false, aborted: false, elapsedMs });
              };
              xhr.onerror = () => {
                if (ctrl.activeXhr === xhr) ctrl.activeXhr = null;
                resolve({ status: 0, body: null, networkErr: true, aborted: false, elapsedMs: 0 });
              };
              xhr.onabort = () => {
                if (ctrl.activeXhr === xhr) ctrl.activeXhr = null;
                resolve({ status: 0, body: null, networkErr: false, aborted: true, elapsedMs: 0 });
              };
              xhr.send(payloadSlice);
            });
          };

          const uploadAllMissingChunks = async () => {
            let retryAttempt = 0;
            const baseChunkSize = Math.max(1024 * 1024, Math.min(MAX_ADAPTIVE_CHUNK_SIZE, Number(session.chunkSize || DEFAULT_CLIENT_CHUNK_SIZE)));
            let adaptiveChunkSize = baseChunkSize;
            let prefetched = null; // { fileIdx, offset, end, promise }

            for (let fileIdx = 0; fileIdx < filesSnapshot.length; fileIdx++) {
              const fileObj = filesSnapshot[fileIdx];
              const targetSize = wireFileSizes[fileIdx];
              if (!session.files[fileIdx]) {
                session.files[fileIdx] = { index: fileIdx, size: targetSize, received_bytes: 0 };
              }

              while (Number(session.files[fileIdx].received_bytes || 0) < targetSize) {
                if (ctrl.cancelled || ctrl.disposed) return false;
                if (ctrl.paused) {
                  prefetched = null;
                  await waitUntilUnpausedOrDelay(0);
                  if (ctrl.cancelled || ctrl.disposed) return false;
                  await syncSessionStatusFromServer();
                  adaptiveChunkSize = baseChunkSize;
                  resetSpeedWindow(computeConfirmedBytes());
                  continue;
                }

                const offset = Number(session.files[fileIdx].received_bytes || 0);
                if (offset >= targetSize) break;

                let end;
                let payloadPromise;
                if (prefetched && prefetched.fileIdx === fileIdx && prefetched.offset === offset) {
                  end = prefetched.end;
                  payloadPromise = prefetched.promise;
                  prefetched = null;
                } else {
                  prefetched = null;
                  end = Math.min(targetSize, offset + adaptiveChunkSize);
                  payloadPromise = prepareChunkPayload(fileIdx, fileObj, offset, end);
                }

                let payloadSlice;
                try {
                  payloadSlice = await payloadPromise;
                } catch (readErr) {
                  cleanupController(true);
                  ViApp.toast(readErr?.message || '读取本地文件分片失败', 'error');
                  return false;
                }
                if (ctrl.cancelled || ctrl.disposed) return false;

                // Double-buffer prefetch: prepare the NEXT chunk on disk / WebCrypto while the current XHR uploads over the network!
                if (!ctrl.paused && end < targetSize) {
                  const nextEnd = Math.min(targetSize, end + adaptiveChunkSize);
                  const nextProm = prepareChunkPayload(fileIdx, fileObj, end, nextEnd);
                  nextProm.catch(() => {});
                  prefetched = { fileIdx, offset: end, end: nextEnd, promise: nextProm };
                } else if (!ctrl.paused && fileIdx + 1 < filesSnapshot.length) {
                  const nfIdx = fileIdx + 1;
                  const nfTarget = wireFileSizes[nfIdx];
                  const nfOffset = Number(session.files[nfIdx]?.received_bytes || 0);
                  if (nfOffset < nfTarget) {
                    const nfEnd = Math.min(nfTarget, nfOffset + adaptiveChunkSize);
                    const nextProm = prepareChunkPayload(nfIdx, filesSnapshot[nfIdx], nfOffset, nfEnd);
                    nextProm.catch(() => {});
                    prefetched = { fileIdx: nfIdx, offset: nfOffset, end: nfEnd, promise: nextProm };
                  }
                }

                const res = await sendPreparedChunk(fileIdx, offset, payloadSlice, adaptiveChunkSize);
                if (ctrl.cancelled || ctrl.disposed) return false;

                if (res.aborted) {
                  // Triggered by user Pause; loop top will wait on pause gate
                  prefetched = null;
                  continue;
                }

                if (res.status >= 200 && res.status < 300 && res.body && res.body.ok) {
                  retryAttempt = 0;
                  const sentLen = end - offset;
                  if (sentLen >= adaptiveChunkSize * 0.9 && res.elapsedMs > 0 && res.elapsedMs < 1300 && adaptiveChunkSize < MAX_ADAPTIVE_CHUNK_SIZE) {
                    adaptiveChunkSize = Math.min(MAX_ADAPTIVE_CHUNK_SIZE, adaptiveChunkSize * 2);
                  } else if (res.elapsedMs > 3800 && adaptiveChunkSize > baseChunkSize) {
                    adaptiveChunkSize = Math.max(baseChunkSize, Math.floor(adaptiveChunkSize / 2));
                  }
                  const newFileOffset = Number(res.body.file_received_bytes ?? end);
                  session.files[fileIdx].received_bytes = newFileOffset;
                  session.receivedBytes = computeConfirmedBytes();
                  updateSavedUploadProgress(session.uploadId, session.receivedBytes, res.body.expires_at);
                  renderProgressState(session.receivedBytes, adaptiveChunkSize, 'uploading');
                  continue;
                }

                prefetched = null;
                adaptiveChunkSize = baseChunkSize;

                // Server already has a different offset (e.g. previous chunk succeeded before response dropped)
                if (res.status === 409 && res.body && res.body.error_code === 'UPLOAD_OFFSET_MISMATCH') {
                  const expected = Number(res.body.details?.expected_offset ?? res.body.details?.received_bytes ?? -1);
                  if (expected >= 0 && expected <= targetSize) {
                    retryAttempt = 0;
                    session.files[fileIdx].received_bytes = expected;
                    session.receivedBytes = computeConfirmedBytes();
                    updateSavedUploadProgress(session.uploadId, session.receivedBytes);
                    continue;
                  }
                }

                // Partial bytes saved by server before mid-chunk TCP reset
                if (res.body && res.body.error_code === 'UPLOAD_INTERRUPTED') {
                  const savedOffset = Number(res.body.details?.received_bytes ?? -1);
                  if (savedOffset > offset && savedOffset <= targetSize) {
                    session.files[fileIdx].received_bytes = savedOffset;
                    session.receivedBytes = computeConfirmedBytes();
                    updateSavedUploadProgress(session.uploadId, session.receivedBytes);
                  }
                }

                const isTransient = res.networkErr ||
                  res.status === 0 ||
                  res.status === 408 ||
                  res.status === 502 ||
                  res.status === 503 ||
                  res.status === 504 ||
                  (res.body && (res.body.error_code === 'UPLOAD_INTERRUPTED' || res.body.error_code === 'UPLOAD_CHECKSUM_MISMATCH'));

                if (!isTransient) {
                  if (res.status === 404 || res.status === 403) {
                    removeSavedUploadSession(session.uploadId);
                  }
                  const errPayload = res.body || {
                    error_code: res.status === 413 ? 'UPLOAD_CHUNK_TOO_LARGE' : res.status === 429 ? 'RATE_LIMITED' : 'UPLOAD_FAILED',
                    error: `分片上传失败 (HTTP ${res.status})`
                  };
                  cleanupController(true);
                  renderInlineApiError('createErrorMount', errPayload, '上传失败，请稍后重试');
                  ViApp.toastApiError(errPayload, '上传失败，请稍后重试');
                  return false;
                }

                retryAttempt++;
                if (retryAttempt <= MAX_AUTO_CHUNK_RETRIES) {
                  const backoffMs = [1000, 2000, 4000, 8000, 12000][retryAttempt - 1] || 10000;
                  renderProgressState(
                    computeConfirmedBytes(),
                    session.chunkSize,
                    'retrying',
                    `网络波动，正在自动重连续传 (第 ${retryAttempt}/${MAX_AUTO_CHUNK_RETRIES} 次)...`
                  );
                  await waitUntilUnpausedOrDelay(backoffMs);
                  if (ctrl.cancelled || ctrl.disposed) return false;
                  await syncSessionStatusFromServer();
                  resetSpeedWindow(computeConfirmedBytes());
                } else {
                  retryAttempt = 0;
                  await syncSessionStatusFromServer();
                  const confirmed = computeConfirmedBytes();
                  const pct = Math.min(99, Math.floor((confirmed / Math.max(1, totalBytes)) * 100));
                  ctrl.pauseFn(`网络持续中断，已自动暂停并保存进度 ${ViApp.formatBytes(confirmed)} (${pct}%)`);
                }
              }
            }
            return true;
          };

          let chunksDone = await uploadAllMissingChunks();
          if (!chunksDone || ctrl.cancelled || ctrl.disposed) return;

          // 4. Finalize & commit to active storage (idempotent across weak-network retries)
          setPauseButtonVisual(false, true);
          if (cancelBtnEl()) cancelBtnEl().disabled = true;
          renderProgressState(totalBytes, session.chunkSize, 'finalizing');

          let completeAttempt = 0;
          while (!ctrl.cancelled && !ctrl.disposed) {
            try {
              const compRes = await fetch(`/api/upload/${encodeURIComponent(session.uploadId)}/complete`, {
                method: 'POST',
                headers: { 'X-Upload-Token': session.uploadToken }
              });
              const compData = await compRes.json().catch(() => null);
              if (compRes.ok && compData && compData.ok) {
                removeSavedUploadSession(session.uploadId);
                if (pendingResumeSession && pendingResumeSession.uploadId === session.uploadId) {
                  pendingResumeSession = null;
                }
                cleanupController(true);
                finalizeUploadSuccessUI(
                  compData.item,
                  compData.manage_token,
                  sessionE2eeKeyObj ? sessionE2eeKeyObj.keyString : ''
                );
                return;
              }

              // If server reports missing tail bytes, sync and upload them automatically
              if (compRes.status === 400 && compData && compData.error_code === 'UPLOAD_INCOMPLETE' && Array.isArray(compData.details?.files)) {
                session.files = compData.details.files;
                setPauseButtonVisual(false, false);
                if (cancelBtnEl()) cancelBtnEl().disabled = false;
                chunksDone = await uploadAllMissingChunks();
                if (!chunksDone) return;
                setPauseButtonVisual(false, true);
                if (cancelBtnEl()) cancelBtnEl().disabled = true;
                renderProgressState(totalBytes, session.chunkSize, 'finalizing');
                continue;
              }

              if (compRes.status >= 500 && completeAttempt < 3) {
                completeAttempt++;
                await waitUntilUnpausedOrDelay(1500 * completeAttempt);
                continue;
              }

              const errPayload = compData || { error_code: 'UPLOAD_FAILED', error: `合并提交失败 (HTTP ${compRes.status})` };
              cleanupController(true);
              renderInlineApiError('createErrorMount', errPayload, '合并提交失败');
              ViApp.toastApiError(errPayload, '合并提交失败');
              return;
            } catch (_) {
              if (completeAttempt < 3) {
                completeAttempt++;
                await waitUntilUnpausedOrDelay(1500 * completeAttempt);
                continue;
              }
              setPauseButtonVisual(true, false);
              if (cancelBtnEl()) cancelBtnEl().disabled = false;
              ctrl.paused = true;
              renderProgressState(
                totalBytes,
                session.chunkSize,
                'paused',
                `网络持续中断，已自动暂停并保存进度 ${ViApp.formatBytes(totalBytes)} (99%)`
              );
              await waitUntilUnpausedOrDelay(0);
              completeAttempt = 0;
              setPauseButtonVisual(false, true);
              if (cancelBtnEl()) cancelBtnEl().disabled = true;
              renderProgressState(totalBytes, session.chunkSize, 'finalizing');
            }
          }
        } catch (_) {
          cleanupController(true);
          ViApp.toast('网络连接中断，分片断点已保留，重新点击上传即可继续续传', 'error');
        }
      }

      async function doMultipartUpload() {
        const btn = document.getElementById('submitUploadBtn');
        const progMount = document.getElementById('uploadProgressMount');
        const resMount = document.getElementById('createResultMount');
        resMount.innerHTML = '';
        renderInlineApiError('createErrorMount', null);

        const isE2ee = e2eeEnabled;
        const titleEl = document.getElementById('batchTitleInput');
        const rawTitle = titleEl ? titleEl.value.trim() : '';

        btn.disabled = true;
        progMount.innerHTML = `
          <div class="progress-box">
            <div class="progress-meta">
              <span id="upPctTxt">${isE2ee ? '正在本地执行 AES-256-GCM 端到端加密...' : '正在流式上传... 0%'}</span>
              <span id="upBytesTxt">...</span>
            </div>
            <div class="cap-track" style="height: 8px;"><div class="cap-fill" id="upFillBar" style="width: 0%"></div></div>
          </div>
        `;

        let e2eeKeyObj = null;
        const fd = new FormData();
        try {
          fd.append('kind', kind);
          fd.append('ttl', document.getElementById('ttlSelect').value);
          const maxDl = document.getElementById('maxDlSelect') ? document.getElementById('maxDlSelect').value : (burnEnabled ? '1' : '0');
          fd.append('max_downloads', maxDl);
          fd.append('burn', burnEnabled ? '1' : '0');
          if (pwdEnabled) fd.append('password', pwdInput.value.trim());

          if (isE2ee) {
            e2eeKeyObj = window.ViE2EE.generateKey();
            const encMeta = await window.ViE2EE.encryptMeta(e2eeKeyObj.keyBytes, {
              v: 1,
              kind,
              title: rawTitle,
              files: selectedFiles.map((f, idx) => ({
                id: String(idx),
                name: getFileUploadName(f),
                mime: f.type || 'application/octet-stream',
                size: f.size
              }))
            });
            fd.append('e2ee', '1');
            fd.append('e2ee_meta', encMeta);
            for (let idx = 0; idx < selectedFiles.length; idx++) {
              const f = selectedFiles[idx];
              const encBlob = await window.ViE2EE.encryptSmallFileToBlob(e2eeKeyObj.keyBytes, f);
              fd.append('files', encBlob, `encrypted_${idx + 1}.drvault`);
            }
          } else {
            if (rawTitle) fd.append('title', rawTitle);
            selectedFiles.forEach((f) => {
              const uploadName = getFileUploadName(f);
              fd.append('files', f, uploadName);
            });
          }
        } catch (encErr) {
          btn.disabled = false;
          progMount.innerHTML = '';
          ViApp.toast(encErr?.message || '浏览器本地加密失败', 'error');
          return;
        }

        const totalBytes = selectedFiles.reduce((a, b) => a + (isE2ee ? window.ViE2EE.encryptedFileSize(b.size) : b.size), 0);
        const bytesInitEl = document.getElementById('upBytesTxt');
        if (bytesInitEl) bytesInitEl.textContent = `0 B / ${ViApp.formatBytes(totalBytes)}`;
        const startedAt = Date.now();

        const xhr = new XMLHttpRequest();
        xhr.open('POST', `/api/relay/upload?kind=${kind}${isE2ee ? '&e2ee=1' : ''}`, true);

        let lastMpProgMs = 0;
        xhr.upload.onprogress = (e) => {
          if (!e.lengthComputable) return;
          const nowMs = typeof performance !== 'undefined' ? performance.now() : Date.now();
          if (e.loaded < e.total && nowMs - lastMpProgMs < PROGRESS_UI_INTERVAL_MS) return;
          lastMpProgMs = nowMs;
          const pct = Math.min(100, Math.round((e.loaded / e.total) * 100));
          const elapsedSec = Math.max(0.1, (Date.now() - startedAt) / 1000);
          const speed = ViApp.formatBytes(e.loaded / elapsedSec) + '/s';
          const pctEl = document.getElementById('upPctTxt');
          const bytesEl = document.getElementById('upBytesTxt');
          const barEl = document.getElementById('upFillBar');
          if (pctEl) pctEl.textContent = `正在上传... ${pct}% (${speed})`;
          if (bytesEl) bytesEl.textContent = `${ViApp.formatBytes(e.loaded)} / ${ViApp.formatBytes(e.total)}`;
          if (barEl) barEl.style.width = `${pct}%`;
        };

        xhr.onload = () => {
          btn.disabled = false;
          progMount.innerHTML = '';
          let resp = null;
          try { resp = JSON.parse(xhr.responseText); } catch (_) {}
          if (xhr.status >= 200 && xhr.status < 300 && resp && resp.ok) {
            finalizeUploadSuccessUI(resp.item, resp.manage_token, e2eeKeyObj ? e2eeKeyObj.keyString : '');
          } else {
            const errPayload = resp || {
              error_code: xhr.status === 413 ? 'BATCH_TOO_LARGE' : xhr.status === 429 ? 'RATE_LIMITED' : 'UPLOAD_FAILED',
              error: `上传失败 (HTTP ${xhr.status})`
            };
            renderInlineApiError('createErrorMount', errPayload, '上传失败，请稍后重试');
            ViApp.toastApiError(errPayload, '上传失败，请稍后重试');
          }
        };

        xhr.onerror = () => {
          btn.disabled = false;
          progMount.innerHTML = '';
          ViApp.toast('网络连接中断，上传失败', 'error');
        };

        xhr.send(fd);
      }
    } else {
      // Text Relay (/txt) bindings
      const ta = document.getElementById('txtContentInput');
      const counter = document.getElementById('txtByteCounter');
      const getMaxTxtBytes = () => ViApp.stats?.max_text_bytes || 512 * 1024;
      const updateCounter = () => {
        const val = ta.value;
        const bytes = new TextEncoder().encode(val).length;
        const maxBytes = getMaxTxtBytes();
        counter.textContent = `${val.length} 字符 · ${ViApp.formatBytes(bytes)} / ${ViApp.formatBytes(maxBytes)}`;
        counter.style.color = bytes > maxBytes ? '#f87171' : '';
      };
      ta.addEventListener('input', updateCounter);
      updateCounter();

      document.getElementById('btnPasteClipboard').addEventListener('click', async () => {
        try {
          const clip = await navigator.clipboard.readText();
          if (clip) {
            ta.value = clip;
            updateCounter();
            ViApp.toast('已从剪贴板填入文本', 'success');
          } else {
            ViApp.toast('剪贴板中没有文本内容', 'error');
          }
        } catch (_) {
          ta.focus();
          ViApp.toast('请按 Ctrl+V 粘贴内容', 'info');
        }
      });

      document.getElementById('btnClearTxt').addEventListener('click', () => {
        ta.value = '';
        updateCounter();
        ta.focus();
      });

      document.getElementById('submitTxtBtn').addEventListener('click', async () => {
        if (!canEncryptUpload()) return;
        const content = ta.value;
        if (!content) {
          const errObj = { error_code: 'EMPTY_CONTENT', error: '文本内容不能为空', hint: '请输入或粘贴需要暂存的文本、代码或凭据' };
          renderInlineApiError('createErrorMount', errObj);
          ViApp.toastApiError(errObj);
          ta.focus();
          return;
        }
        const byteLen = new TextEncoder().encode(content).length;
        const maxTxtBytes = getMaxTxtBytes();
        if (byteLen > maxTxtBytes) {
          const errObj = {
            error_code: 'TEXT_TOO_LARGE',
            error: `文本体积 (${ViApp.formatBytes(byteLen)}) 超过上限 (${ViApp.formatBytes(maxTxtBytes)})`,
            hint: '超长日志或大文本请保存为文件后通过「小文件中转站 (/pan)」上传'
          };
          renderInlineApiError('createErrorMount', errObj);
          ViApp.toastApiError(errObj);
          ta.focus();
          return;
        }
        if (pwdEnabled && pwdInput.value.trim().length < 4) {
          ViApp.toast('访问密码长度至少需要 4 位', 'error');
          pwdInput.focus();
          return;
        }
        renderInlineApiError('createErrorMount', null);

        const btn = document.getElementById('submitTxtBtn');
        btn.disabled = true;
        try {
          const isE2ee = e2eeEnabled;
          let payloadContent = content;
          let e2eeMetaStr = '';
          let e2eeKeyStr = '';
          if (isE2ee) {
            const keyObj = window.ViE2EE.generateKey();
            e2eeKeyStr = keyObj.keyString;
            payloadContent = await window.ViE2EE.encryptText(keyObj.keyBytes, content);
            e2eeMetaStr = await window.ViE2EE.encryptMeta(keyObj.keyBytes, {
              v: 1,
              kind: 'txt',
              plainSize: byteLen
            });
          }
          const res = await fetch('/api/relay/text', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              content: payloadContent,
              ttl: Number(document.getElementById('ttlSelect').value),
              burn: burnEnabled,
              max_downloads: burnEnabled ? 1 : Number(document.getElementById('maxDlSelect')?.value || 0),
              password: pwdEnabled ? pwdInput.value.trim() : '',
              e2ee: isE2ee,
              e2ee_meta: e2eeMetaStr
            })
          });
          const data = await res.json();
          if (res.ok && data.ok) {
            const snippet = isE2ee
              ? '端到端加密便签'
              : (content.trim().slice(0, 22).replace(/\s+/g, ' ') || '纯文本便签');
            ta.value = '';
            updateCounter();
            ViApp.saveRecentUpload(data.item, data.manage_token, snippet, e2eeKeyStr);
            renderUploadSuccess(data.item, e2eeKeyStr);
            renderRecentSection();
            ViApp.refreshStats();
          } else {
            renderInlineApiError('createErrorMount', data, '暂存失败');
            ViApp.toastApiError(data, '暂存失败');
          }
        } catch (_) {
          ViApp.toast('网络异常，暂存失败', 'error');
        } finally {
          btn.disabled = false;
        }
      });
    }

    function renderUploadSuccess(item, e2eeKey = '') {
      const shareUrl = ViApp.shareUrlFor(item.kind, item.code, e2eeKey);
      const mountEl = document.getElementById('createResultMount');
      const policyTags = [];
      policyTags.push(`${ViApp.formatDuration(item.ttl_seconds)}后自动物理销毁`);
      if (item.burn_after_read) policyTags.push('阅后即焚 (1次)');
      else if (item.max_downloads > 0) policyTags.push(`限提取 ${item.max_downloads} 次`);
      if (item.has_password) policyTags.push('已设密码保护');
      if (item.e2ee) policyTags.push('AES-256-GCM 零知识加密');

      const e2eeBoxHtml = (item.e2ee && e2eeKey) ? `
        <div class="e2ee-key-box">
          <div class="e2ee-key-head">
            ${viIcon('shield', 15)}<span>已启用端到端加密</span>
          </div>
          <div class="e2ee-key-note">
            链接和二维码含密钥。只分享提取码时，请另发密钥。
          </div>
          <div class="e2ee-key-row">
            <code class="e2ee-key-code" data-no-i18n="1">${ViApp.escapeHtml(e2eeKey)}</code>
            <button type="button" class="chip-btn" id="resCopyE2eeKeyBtn">
              ${viIcon('key', 13)}<span>复制解密密钥</span>
            </button>
          </div>
        </div>
      ` : '';

      mountEl.innerHTML = `
        <div class="result-card" id="latestResultCard">
          <div style="color:var(--text-main);font-weight:700;display:inline-flex;align-items:center;gap:6px;">
            ${viIcon('checkCircle', 18)}<span>已生成提取码</span>
          </div>
          <div class="result-layout">
            <div class="result-code-block">
              <div class="code-hero" data-no-i18n="1">${ViApp.escapeHtml(item.code)}</div>
              <div style="font-size:0.8rem;color:var(--text-secondary);">${ViApp.escapeHtml(policyTags.join(' · '))}</div>
            </div>
            <div class="qr-thumb-box" id="resQrThumb" role="button" tabindex="0" title="点击放大二维码" aria-label="点击放大二维码">
              <img alt="扫码提取二维码">
            </div>
          </div>
          ${e2eeBoxHtml}
          <div class="action-row">
            <button type="button" class="btn-outline" id="resCopyCodeBtn">
              ${viIcon('copy', 16)}<span>复制提取码</span>
            </button>
            <button type="button" class="btn-outline" id="resCopyLinkBtn">
              ${viIcon('link', 16)}<span>${item.e2ee ? '复制含密钥链接' : '复制链接'}</span>
            </button>
            <button type="button" class="btn-outline" id="resZoomQrBtn">
              ${viIcon('qr', 16)}<span>放大扫码</span>
            </button>
          </div>
        </div>
      `;

      document.getElementById('resCopyCodeBtn').onclick = () => ViApp.copyText(item.code, `提取码 ${item.code} 已复制`);
      document.getElementById('resCopyLinkBtn').onclick = () => ViApp.copyText(
        shareUrl,
        item.e2ee ? '含端到端密钥的一键解密链接已复制' : '专属一键提取链接已复制'
      );
      const copyKeyBtn = document.getElementById('resCopyE2eeKeyBtn');
      if (copyKeyBtn) {
        copyKeyBtn.onclick = () => ViApp.copyText(e2eeKey, '端到端解密密钥已复制');
      }
      const openQr = () => ViApp.showQRModal({
        title: '手机扫码一键提取',
        subtitle: policyTags.join(' · '),
        code: item.code,
        url: shareUrl
      });
      const qrThumb = document.getElementById('resQrThumb');
      qrThumb.onclick = openQr;
      qrThumb.onkeydown = (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          openQr();
        }
      };
      const zoomBtn = document.getElementById('resZoomQrBtn');
      if (ViApp.renderQR(qrThumb.querySelector('img'), shareUrl, 150)) {
        zoomBtn.onclick = openQr;
      } else {
        zoomBtn.remove();
        ViApp.toast('二维码不可用，请复制链接');
      }
      const reducedMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      document.getElementById('latestResultCard').scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth', block: 'nearest' });
    }

    // ================= Extract & Destroy Logic =================
    const pinInput = document.getElementById('extractPinInput');
    pinInput.addEventListener('input', () => {
      const parsed = ViApp.parseRelayPinAndKey(pinInput.value);
      if (parsed.e2eeKey) pastedExtractE2eeKey = parsed.e2eeKey;
      else if (!parsed.code) pastedExtractE2eeKey = '';
      pinInput.value = parsed.code;
    });

    function resolveCandidateE2eeKey(code, explicitKey = '') {
      if (explicitKey) return explicitKey;
      if (window.ViE2EE) {
        const fromHash = window.ViE2EE.extractKeyStringFromHash(window.location.hash || '');
        if (fromHash) return fromHash;
      }
      if (pastedExtractE2eeKey) return pastedExtractE2eeKey;
      const localRec = ViApp.getRecentUploads().find((x) => x.code === code);
      return localRec?.e2eeKey || '';
    }

    document.getElementById('extractPinForm').addEventListener('submit', (e) => {
      e.preventDefault();
      const parsed = ViApp.parseRelayPinAndKey(pinInput.value);
      const code = parsed.code;
      if (parsed.e2eeKey) pastedExtractE2eeKey = parsed.e2eeKey;
      if (!ViApp.isValidRelayCode(code)) {
        ViApp.toast('请输入完整的 4 位或 6 位提取码', 'error');
        pinInput.focus();
        return;
      }
      inspectAndExtract(code, { autoClicked: true, e2eeKey: resolveCandidateE2eeKey(code, parsed.e2eeKey) });
    });

    document.getElementById('quickDestroyBtn').addEventListener('click', async () => {
      const parsed = ViApp.parseRelayPinAndKey(pinInput.value);
      const code = parsed.code;
      if (!ViApp.isValidRelayCode(code)) {
        ViApp.toast('请先输入需要销毁的提取码', 'error');
        pinInput.focus();
        return;
      }
      await triggerDestroy(code, currentExtracted?.token || '');
    });

    async function inspectAndExtract(code, { autoClicked = false, password = '', token = '', e2eeKey = '', cachedExtData = null } = {}) {
      const resMount = document.getElementById('extractResultMount');
      revokeDecryptedUrls();
      const candidateKeyStr = resolveCandidateE2eeKey(code, e2eeKey);

      try {
        let extData = cachedExtData;
        let peekItem = cachedExtData?.item || null;

        if (!extData) {
          // Step 1: Peek metadata without consuming burn quota
          const peekRes = await fetch(`/api/relay/${encodeURIComponent(code)}${token ? `?token=${encodeURIComponent(token)}` : ''}`);
          const peekData = await peekRes.json();
          if (!peekRes.ok || !peekData.ok) {
            resMount.innerHTML = '';
            renderInlineApiError('extractResultMount', peekData, '提取码不存在或已过期销毁');
            ViApp.toastApiError(peekData, '提取码不存在或已过期销毁');
            return;
          }

          peekItem = peekData.item;
          // Cross-module smart routing (preserves #key=... zero-knowledge fragment!)
          if (peekItem.kind !== kind) {
            const targetRoute = peekItem.kind === 'img' ? '/img' : peekItem.kind === 'txt' ? '/txt' : '/pan';
            const keyHash = candidateKeyStr
              ? `#key=${encodeURIComponent(candidateKeyStr)}`
              : (window.location.hash || '');
            ViApp.navigate(`${targetRoute}?code=${encodeURIComponent(code)}${keyHash}`, true);
            return;
          }

          // Password prompt if locked and no password/token supplied yet
          if (peekItem.has_password && !password && !token) {
            renderPasswordPrompt(code, peekItem, '', candidateKeyStr);
            return;
          }

          // Zero-knowledge E2EE key pre-gate: ask for key BEFORE consuming burn-after-read quota!
          if (peekItem.e2ee && (!window.ViE2EE || !window.ViE2EE.parseKey(candidateKeyStr))) {
            renderE2eeKeyPrompt(code, peekItem, { password, token, errMsg: '' });
            return;
          }

          // Protect burn-after-read links opened via URL query (?code=xxxx) from chat link-preview bots!
          if (peekItem.burn_after_read && !autoClicked && !token) {
            renderBurnConfirmGate(code, peekItem, candidateKeyStr);
            return;
          }

          // Step 2: Execute actual extraction
          const extRes = await fetch(`/api/relay/${encodeURIComponent(code)}/extract`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ password, token })
          });
          extData = await extRes.json();
          if (!extRes.ok || !extData.ok) {
            if (extData.error_code === 'PASSWORD_REQUIRED' || extData.error_code === 'INVALID_PASSWORD') {
              renderPasswordPrompt(code, peekItem, ViApp.formatApiError(extData, '访问密码错误'), candidateKeyStr);
            } else {
              renderInlineApiError('extractResultMount', extData, '提取失败');
            }
            ViApp.toastApiError(extData, '提取失败');
            return;
          }
        }

        let e2eeKeyObj = null;
        let decryptedMeta = null;
        let finalContent = extData.content ?? '';

        if (extData.item.e2ee) {
          e2eeKeyObj = window.ViE2EE ? window.ViE2EE.parseKey(candidateKeyStr) : null;
          if (!e2eeKeyObj) {
            renderE2eeKeyPrompt(code, extData.item, { password, token, cachedExtData: extData });
            return;
          }
          try {
            if (extData.item.e2ee_meta) {
              decryptedMeta = await window.ViE2EE.decryptMeta(e2eeKeyObj.keyBytes, extData.item.e2ee_meta);
            }
            if (extData.item.kind === 'txt') {
              finalContent = await window.ViE2EE.decryptText(e2eeKeyObj.keyBytes, extData.content ?? '');
            }
          } catch (_) {
            // Keep extData cached in memory so even a 1-time burn-after-read note can still be decrypted after fixing a key typo!
            renderE2eeKeyPrompt(code, extData.item, {
              password,
              token: extData.token || token || '',
              cachedExtData: extData,
              errMsg: '端到端解密密钥不正确，无法通过 AES-256-GCM 完整性校验，请核对后重新输入'
            });
            ViApp.toast('端到端解密密钥不正确', 'error');
            return;
          }
        }

        currentExtracted = {
          item: extData.item,
          token: extData.token || token || '',
          content: finalContent,
          e2eeKeyObj,
          decryptedMeta
        };
        if (extData.item.burned_now && extData.item.kind === 'txt') {
          ViApp.removeRecentUpload(code);
          renderRecentSection();
        }
        renderExtractedContent(currentExtracted);
        ViApp.refreshStats();
      } catch (_) {
        ViApp.toast('网络通信异常，提取失败', 'error');
      }
    }

    function renderPasswordPrompt(code, item, errMsg = '', e2eeKey = '') {
      const resMount = document.getElementById('extractResultMount');
      resMount.innerHTML = `
        <div class="extracted-panel" style="text-align: center;">
          <div style="color: var(--primary); margin-bottom: 8px;">${viIcon('lock', 28)}</div>
          <div style="font-weight: 700; font-size: 1rem; margin-bottom: 6px;">提取码 ${ViApp.escapeHtml(code)} 受访问密码保护</div>
          <p style="font-size: 0.84rem; color: var(--text-secondary); margin: 0 0 14px;">
            请输入发送方设置的访问密码完成解锁${item.burn_after_read ? '（注意：该内容开启了阅后即焚）' : ''}
          </p>
          ${errMsg ? `<div role="alert" style="color:var(--danger);font-size:0.84rem;margin-bottom:10px;">${ViApp.escapeHtml(errMsg)}</div>` : ''}
          <form id="unlockPwdForm" class="unlock-pwd-form">
            <input type="password" id="unlockPwdInput" class="vi-input" placeholder="输入访问密码..." aria-label="输入访问密码..." required autocomplete="off">
            <button type="submit" class="btn-outline unlock-pwd-btn">
              解锁提取
            </button>
          </form>
        </div>
      `;
      const inp = document.getElementById('unlockPwdInput');
      setTimeout(() => inp.focus(), 30);
      document.getElementById('unlockPwdForm').onsubmit = (e) => {
        e.preventDefault();
        inspectAndExtract(code, { autoClicked: true, password: inp.value.trim(), e2eeKey });
      };
    }

    function renderE2eeKeyPrompt(code, item, { password = '', token = '', cachedExtData = null, errMsg = '' } = {}) {
      const resMount = document.getElementById('extractResultMount');
      resMount.innerHTML = `
        <div class="extracted-panel" style="text-align: center; border-color: rgba(16, 185, 129, 0.42);">
          <div style="color: #10b981; margin-bottom: 8px;">${viIcon('shield', 28)}</div>
          <div style="font-weight: 700; font-size: 1rem; margin-bottom: 6px;">提取码 ${ViApp.escapeHtml(code)} 启用了零知识端到端加密</div>
          <p style="font-size: 0.84rem; color: var(--text-secondary); margin: 0 0 14px;">
            粘贴密钥或完整分享链接，在本机解密。
          </p>
          ${errMsg ? `<div role="alert" style="color:var(--danger);font-size:0.84rem;margin-bottom:10px;">${ViApp.escapeHtml(errMsg)}</div>` : ''}
          <form id="unlockE2eeForm" class="unlock-pwd-form">
            <input type="text" id="unlockE2eeInput" class="vi-input" placeholder="解密密钥或链接" aria-label="输入端到端解密密钥" required autocomplete="off">
            <button type="submit" class="btn-outline unlock-pwd-btn">
              本地解密
            </button>
          </form>
        </div>
      `;
      const inp = document.getElementById('unlockE2eeInput');
      setTimeout(() => inp.focus(), 30);
      document.getElementById('unlockE2eeForm').onsubmit = (e) => {
        e.preventDefault();
        const parsed = window.ViE2EE ? window.ViE2EE.parseKey(inp.value.trim()) : null;
        if (!parsed) {
          ViApp.toast('解密密钥格式不正确，请核对后重新粘贴', 'error');
          inp.focus();
          return;
        }
        pastedExtractE2eeKey = parsed.keyString;
        inspectAndExtract(code, {
          autoClicked: true,
          password,
          token,
          e2eeKey: parsed.keyString,
          cachedExtData
        });
      };
    }

    function renderBurnConfirmGate(code, item, e2eeKey = '') {
      const resMount = document.getElementById('extractResultMount');
      resMount.innerHTML = `
        <div class="extracted-panel" style="text-align: center; border-color: rgba(249, 115, 22, 0.45);">
          <div style="color: var(--orange); margin-bottom: 8px;">${viIcon('flame', 30)}</div>
          <div style="font-weight: 700; font-size: 1.02rem; color: var(--orange); margin-bottom: 6px;">阅后即焚</div>
          <p style="font-size: 0.85rem; color: var(--text-secondary); margin: 0 0 14px;">
            仅可提取一次，提取后将自动销毁。
          </p>
          <button type="button" class="btn-primary-wide" id="confirmBurnExtractBtn" style="max-width: 260px; margin: 0 auto;">
            ${viIcon('flame', 18)}<span>确认提取</span>
          </button>
        </div>
      `;
      document.getElementById('confirmBurnExtractBtn').onclick = () => {
        inspectAndExtract(code, { autoClicked: true, e2eeKey });
      };
    }

    function triggerBlobDownload(blob, filename) {
      const u = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = u;
      a.download = filename || 'download';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(u), 5000);
    }

    function renderExtractedContent({ item, token, content, e2eeKeyObj = null, decryptedMeta = null }) {
      revokeDecryptedUrls();
      const resMount = document.getElementById('extractResultMount');
      const tokParam = token ? `token=${encodeURIComponent(token)}` : '';
      const qJoin = (base) => (tokParam ? `${base}${base.includes('?') ? '&' : '?'}${tokParam}` : base);

      const isE2ee = Boolean(item.e2ee && e2eeKeyObj && window.ViE2EE);
      const e2eeBadge = isE2ee
        ? `<span class="vi-badge e2ee">${viIcon('shield', 13)} 零知识端到端解密</span>`
        : '';

      const metaFilesById = new Map();
      if (decryptedMeta && Array.isArray(decryptedMeta.files)) {
        decryptedMeta.files.forEach((mf, idx) => {
          metaFilesById.set(String(mf.id ?? idx), mf);
        });
      }
      const displayTitle = (decryptedMeta && typeof decryptedMeta.title === 'string' && decryptedMeta.title)
        ? decryptedMeta.title
        : item.title;

      const dlBadge = item.burned_now
        ? `<span class="vi-badge warn">${viIcon('flame', 13)} 已触发阅后即焚 · 云端已锁定销毁</span>`
        : item.remaining_downloads >= 0
          ? `<span class="vi-badge warn">${viIcon('flame', 13)} 剩余可提取 ${item.remaining_downloads} 次</span>`
          : `<span class="vi-badge ok">${viIcon('clock', 13)} 剩余有效期 ${ViApp.formatDuration(item.remaining_seconds)}</span>`;

      if (item.kind === 'txt') {
        const byteLen = new TextEncoder().encode(content).length;
        resMount.innerHTML = `
          <div class="extracted-panel">
            <div class="extracted-badges">
              <span class="vi-badge">${viIcon('terminal', 13)} 提取码 ${ViApp.escapeHtml(item.code)} · ${ViApp.formatBytes(byteLen)}</span>
              ${e2eeBadge}
              ${dlBadge}
            </div>
            <div class="text-viewer-box" id="extractedTextBox" data-no-i18n="1">${ViApp.escapeHtml(content)}</div>
            <div class="action-row">
              <button type="button" class="btn-primary-wide extract-primary-action" id="copyFullTxtBtn">
                ${viIcon('copy', 17)}<span>一键复制全文</span>
              </button>
              <button type="button" class="btn-outline" id="dlTxtFileBtn">
                ${viIcon('download', 16)}<span>下载 .txt</span>
              </button>
              ${!item.burned_now ? `
                <button type="button" class="btn-outline danger" id="destroyExtractedBtn">
                  ${viIcon('trash', 16)}<span>立即物理销毁</span>
                </button>
              ` : ''}
            </div>
          </div>
        `;
        document.getElementById('copyFullTxtBtn').onclick = () => ViApp.copyText(content, '文本内容已完整复制');
        document.getElementById('dlTxtFileBtn').onclick = () => {
          const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
          triggerBlobDownload(blob, `DropRelay_${item.code}.txt`);
        };
        const dBtn = document.getElementById('destroyExtractedBtn');
        if (dBtn) dBtn.onclick = () => triggerDestroy(item.code, token);
        return;
      }

      if (item.kind === 'img') {
        const rawFiles = item.files || [];
        const files = rawFiles.map((f, idx) => {
          const mf = metaFilesById.get(String(f.id ?? idx));
          return {
            ...f,
            displayName: mf?.name || f.name,
            displayMime: mf?.mime || f.mime_type || 'image/png',
            displaySize: Number(mf?.size || f.size || 0)
          };
        });
        const totalDisplayBytes = files.reduce((s, f) => s + f.displaySize, 0) || item.total_size;

        const lbItems = files.map((f) => ({
          name: f.displayName,
          inlineUrl: isE2ee ? '' : qJoin(`/api/relay/${item.code}/file/${f.id}?inline=1`),
          downloadUrl: isE2ee ? '#' : qJoin(`/api/relay/${item.code}/file/${f.id}`),
          blob: null
        }));

        const cardsHtml = files.map((f, idx) => `
          <div class="gallery-card">
            <div class="gallery-img-wrap" data-lb="${idx}" role="button" tabindex="0" title="点击放大查看原图">
              <img id="galImg_${idx}" ${isE2ee ? '' : `src="${lbItems[idx].inlineUrl}"`} alt="${ViApp.escapeHtml(f.displayName)}" loading="lazy">
            </div>
            <div class="gallery-foot">
              <span class="gallery-foot-name" data-no-i18n="1" title="${ViApp.escapeHtml(f.displayName)}">${ViApp.escapeHtml(f.displayName)}</span>
              <a id="galDl_${idx}" href="${lbItems[idx].downloadUrl}" download="${ViApp.escapeHtml(f.displayName)}" class="gallery-foot-dl">原图</a>
            </div>
          </div>
        `).join('');

        resMount.innerHTML = `
          <div class="extracted-panel">
            <div class="extracted-badges">
              <span class="vi-badge">${viIcon('images', 13)} 共 ${files.length} 张原图 · ${ViApp.formatBytes(totalDisplayBytes)}</span>
              ${e2eeBadge}
              ${dlBadge}
            </div>
            <div class="gallery-grid">${cardsHtml}</div>
            <div class="action-row">
              ${isE2ee ? `
                <button type="button" id="btnE2eeImgZip" class="btn-primary-wide emerald extract-primary-action">
                  ${viIcon('zip', 18)}<span>本地解密并打包全部原图 (ZIP)</span>
                </button>
              ` : `
                <a href="${qJoin(`/api/relay/${item.code}/zip`)}" class="btn-primary-wide emerald extract-primary-action">
                  ${viIcon('zip', 18)}<span>打包下载全部原图 (ZIP)</span>
                </a>
              `}
              <button type="button" class="btn-outline danger" id="destroyExtractedBtn">
                ${viIcon('trash', 16)}<span>立即物理销毁</span>
              </button>
            </div>
          </div>
        `;

        if (isE2ee) {
          files.forEach(async (f, idx) => {
            try {
              const encUrl = qJoin(`/api/relay/${item.code}/file/${f.id}?inline=1`);
              const blob = await window.ViE2EE.fetchAndDecryptToBlob(encUrl, e2eeKeyObj.keyBytes, f.displayMime);
              const objUrl = URL.createObjectURL(blob);
              decryptedBlobUrls.push(objUrl);
              lbItems[idx].inlineUrl = objUrl;
              lbItems[idx].downloadUrl = objUrl;
              lbItems[idx].blob = blob;
              const imgEl = document.getElementById(`galImg_${idx}`);
              const dlEl = document.getElementById(`galDl_${idx}`);
              if (imgEl) imgEl.src = objUrl;
              if (dlEl) dlEl.href = objUrl;
            } catch (_) {
              ViApp.toast(`图片 ${f.displayName} 本地解密失败`, 'error');
            }
          });

          const zipBtn = document.getElementById('btnE2eeImgZip');
          if (zipBtn) {
            zipBtn.onclick = async () => {
              zipBtn.disabled = true;
              try {
                const entries = [];
                for (let idx = 0; idx < files.length; idx++) {
                  const f = files[idx];
                  let blob = lbItems[idx].blob;
                  if (!blob) {
                    const encUrl = qJoin(`/api/relay/${item.code}/file/${f.id}?inline=1`);
                    blob = await window.ViE2EE.fetchAndDecryptToBlob(encUrl, e2eeKeyObj.keyBytes, f.displayMime);
                  }
                  entries.push({ name: f.displayName, blob });
                }
                const zipBlob = await window.ViE2EE.buildZipBlobFromBlobs(entries);
                triggerBlobDownload(zipBlob, `DropRelay_${item.code}.zip`);
              } catch (_) {
                ViApp.toast('图片解密打包失败', 'error');
              } finally {
                zipBtn.disabled = false;
              }
            };
          }
        }

        resMount.querySelectorAll('[data-lb]').forEach((el) => {
          const openSlide = () => {
            const slideIdx = Number(el.getAttribute('data-lb'));
            if (isE2ee && !lbItems[slideIdx]?.inlineUrl) {
              ViApp.toast('正在本地解密原图，请稍候...', 'info');
              return;
            }
            ViApp.openLightbox(lbItems, slideIdx);
          };
          el.onclick = openSlide;
          el.onkeydown = (e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              openSlide();
            }
          };
        });
        document.getElementById('destroyExtractedBtn').onclick = () => triggerDestroy(item.code, token);
        return;
      }

      // Pan (File Relay) — supports single-file download, selective batch checkbox ZIP, and 1-click full ZIP
      const rawFiles = item.files || [];
      const files = rawFiles.map((f, idx) => {
        const mf = metaFilesById.get(String(f.id ?? idx));
        return {
          ...f,
          displayName: mf?.name || f.name,
          displayMime: mf?.mime || f.mime_type || 'application/octet-stream',
          displaySize: Number(mf?.size || f.size || 0)
        };
      });
      const totalDisplayBytes = files.reduce((s, f) => s + f.displaySize, 0) || item.total_size;
      const multiMode = files.length > 1;
      const rowsHtml = files.map((f, idx) => {
        const dlUrl = qJoin(`/api/relay/${item.code}/file/${f.id}`);
        const shortHash = (!isE2ee && f.sha256) ? f.sha256.slice(0, 12) : '';
        return `
          <div class="dl-file-row">
            ${multiMode ? `<input type="checkbox" class="pan-file-check" data-file-id="${ViApp.escapeHtml(f.id)}" data-file-idx="${idx}" data-file-size="${Number(f.displaySize || 0)}" checked aria-label="勾选文件">` : ''}
            <div class="dl-file-meta">
              <div class="dl-file-name" data-no-i18n="1">${ViApp.escapeHtml(f.displayName)}</div>
              <div class="dl-file-sub">${ViApp.formatBytes(f.displaySize)}${isE2ee ? ' · AES-256-GCM 端到端加密' : (shortHash ? ` · SHA256: ${shortHash}...` : '')}</div>
            </div>
            ${isE2ee ? `
              <button type="button" class="btn-outline pan-e2ee-single-btn" data-e2ee-idx="${idx}" style="padding: 0.5rem 0.95rem; font-size: 0.84rem; flex-shrink: 0;">
                ${viIcon('download', 15)}<span>解密下载</span>
              </button>
            ` : `
              <a href="${dlUrl}" class="btn-outline pan-dl-trigger" style="padding: 0.5rem 0.95rem; font-size: 0.84rem; flex-shrink: 0;">
                ${viIcon('download', 15)}<span>下载</span>
              </a>
            `}
          </div>
        `;
      }).join('');

      const zipUrl = qJoin(`/api/relay/${item.code}/zip`);
      const singlePrimaryUrl = files.length === 1 ? qJoin(`/api/relay/${item.code}/file/${files[0].id}`) : zipUrl;
      const primaryLabel = files.length === 1
        ? `${isE2ee ? '解密并下载' : '立即下载'} (${files[0].displayName})`
        : `${isE2ee ? '一键本地解密打包全部' : '一键打包下载全部'} (${files.length} 个文件 · ZIP)`;

      resMount.innerHTML = `
        <div class="extracted-panel">
          <div class="extracted-badges">
            <span class="vi-badge">${viIcon('folder', 13)} ${files.length} 个文件 · 共 ${ViApp.formatBytes(totalDisplayBytes)}</span>
            ${e2eeBadge}
            ${dlBadge}
          </div>
          ${displayTitle ? `<div style="font-size:0.86rem;color:var(--text-main);margin-bottom:10px;padding:7px 10px;background:rgba(56,189,248,0.09);border-radius:7px;">备注：<span data-no-i18n="1">${ViApp.escapeHtml(displayTitle)}</span></div>` : ''}
          ${multiMode ? `
            <div class="batch-select-bar">
              <label class="batch-select-label">
                <input type="checkbox" id="panSelectAllCheck" checked>
                <span id="panSelectedSummary">已全选 ${files.length} 个文件</span>
              </label>
              ${isE2ee ? `
                <button type="button" id="btnDownloadSelectedZip" class="chip-btn">
                  ${viIcon('zip', 13)}<span>解密打包所选 (ZIP)</span>
                </button>
              ` : `
                <a href="${zipUrl}" id="btnDownloadSelectedZip" class="chip-btn pan-dl-trigger" style="text-decoration:none;">
                  ${viIcon('zip', 13)}<span>批量打包下载所选 (ZIP)</span>
                </a>
              `}
            </div>
          ` : ''}
          <div>${rowsHtml}</div>
          <div class="action-row">
            ${isE2ee ? `
              <button type="button" id="btnE2eePrimaryDl" class="btn-primary-wide ${files.length > 1 ? 'emerald' : ''} extract-primary-action">
                ${viIcon(files.length > 1 ? 'zip' : 'download', 18)}<span>${ViApp.escapeHtml(primaryLabel)}</span>
              </button>
            ` : `
              <a href="${singlePrimaryUrl}" class="btn-primary-wide ${files.length > 1 ? 'emerald' : ''} pan-dl-trigger extract-primary-action">
                ${viIcon(files.length > 1 ? 'zip' : 'download', 18)}<span>${ViApp.escapeHtml(primaryLabel)}</span>
              </a>
              ${files.length === 1 ? `
                <a href="${zipUrl}" class="btn-outline pan-dl-trigger">
                  ${viIcon('zip', 16)}<span>ZIP 打包</span>
                </a>
              ` : ''}
            `}
            <button type="button" class="btn-outline danger" id="destroyExtractedBtn">
              ${viIcon('trash', 16)}<span>彻底销毁云端文件</span>
            </button>
          </div>
        </div>
      `;

      const notifyPostDownloadCleanup = () => {
        setTimeout(() => {
          ViApp.refreshStats();
          if (item.remaining_downloads === 1) {
            ViApp.removeRecentUpload(item.code);
            renderRecentSection();
            ViApp.toast('已触发最后一次提取，下载完成后云端文件自动物理擦除', 'info');
          }
        }, 900);
      };

      const runE2eeSingleDownload = async (idx, triggerBtn) => {
        const f = files[idx];
        if (!f || !triggerBtn) return;
        const origHtml = triggerBtn.innerHTML;
        triggerBtn.disabled = true;
        try {
          const dlUrl = qJoin(`/api/relay/${item.code}/file/${f.id}`);
          const blob = await window.ViE2EE.fetchAndDecryptToBlob(
            dlUrl,
            e2eeKeyObj.keyBytes,
            f.displayMime,
            (loaded, total) => {
              const pct = Math.min(99, Math.round((loaded / Math.max(1, total)) * 100));
              const sp = triggerBtn.querySelector('span');
              if (sp) sp.textContent = `解密中 ${pct}%`;
            }
          );
          triggerBlobDownload(blob, f.displayName);
          notifyPostDownloadCleanup();
        } catch (err) {
          if (err?.apiError) ViApp.toastApiError(err.apiError, '下载解密失败');
          else ViApp.toast('文件下载或 AES-256-GCM 校验失败', 'error');
        } finally {
          triggerBtn.disabled = false;
          triggerBtn.innerHTML = origHtml;
        }
      };

      const runE2eeBatchZipDownload = async (indices, triggerBtn) => {
        if (!indices.length || !triggerBtn) return;
        const origHtml = triggerBtn.innerHTML;
        triggerBtn.disabled = true;
        try {
          const entries = [];
          for (let k = 0; k < indices.length; k++) {
            const f = files[indices[k]];
            const sp = triggerBtn.querySelector('span');
            if (sp) sp.textContent = `正在解密 (${k + 1}/${indices.length})...`;
            const dlUrl = qJoin(`/api/relay/${item.code}/file/${f.id}`);
            const blob = await window.ViE2EE.fetchAndDecryptToBlob(dlUrl, e2eeKeyObj.keyBytes, f.displayMime);
            entries.push({ name: f.displayName, blob });
          }
          const zipBlob = await window.ViE2EE.buildZipBlobFromBlobs(entries);
          triggerBlobDownload(zipBlob, `DropRelay_${item.code}.zip`);
          notifyPostDownloadCleanup();
        } catch (err) {
          if (err?.apiError) ViApp.toastApiError(err.apiError, '打包解密失败');
          else ViApp.toast('批量下载或本地解密失败', 'error');
        } finally {
          triggerBtn.disabled = false;
          triggerBtn.innerHTML = origHtml;
        }
      };

      if (isE2ee) {
        resMount.querySelectorAll('.pan-e2ee-single-btn').forEach((btn) => {
          btn.onclick = () => runE2eeSingleDownload(Number(btn.getAttribute('data-e2ee-idx')), btn);
        });
        const primBtn = document.getElementById('btnE2eePrimaryDl');
        if (primBtn) {
          primBtn.onclick = () => {
            if (files.length === 1) {
              runE2eeSingleDownload(0, primBtn);
            } else {
              runE2eeBatchZipDownload(files.map((_, idx) => idx), primBtn);
            }
          };
        }
      }

      if (multiMode) {
        const allCheck = document.getElementById('panSelectAllCheck');
        const summaryEl = document.getElementById('panSelectedSummary');
        const selZipBtn = document.getElementById('btnDownloadSelectedZip');
        const itemChecks = Array.from(resMount.querySelectorAll('.pan-file-check'));

        const syncBatchZipState = () => {
          const picked = itemChecks.filter((c) => c.checked);
          const pickedIds = picked.map((c) => c.getAttribute('data-file-id'));
          const pickedBytes = picked.reduce((acc, c) => acc + Number(c.getAttribute('data-file-size') || 0), 0);
          allCheck.checked = picked.length === itemChecks.length;
          summaryEl.textContent = picked.length === itemChecks.length
            ? `已全选 ${files.length} 个文件 (${ViApp.formatBytes(pickedBytes)})`
            : `已勾选 ${picked.length} / ${files.length} 个文件 (${ViApp.formatBytes(pickedBytes)})`;

          if (picked.length === 0) {
            selZipBtn.style.pointerEvents = 'none';
            selZipBtn.style.opacity = '0.45';
            if (!isE2ee) selZipBtn.removeAttribute('href');
            else selZipBtn.disabled = true;
          } else {
            selZipBtn.style.pointerEvents = '';
            selZipBtn.style.opacity = '1';
            if (!isE2ee) {
              selZipBtn.href = picked.length === itemChecks.length
                ? zipUrl
                : qJoin(`/api/relay/${item.code}/zip?files=${encodeURIComponent(pickedIds.join(','))}`);
            } else {
              selZipBtn.disabled = false;
            }
          }
        };

        if (isE2ee && selZipBtn) {
          selZipBtn.onclick = () => {
            const pickedIndices = itemChecks
              .filter((c) => c.checked)
              .map((c) => Number(c.getAttribute('data-file-idx')));
            runE2eeBatchZipDownload(pickedIndices, selZipBtn);
          };
        }

        allCheck.addEventListener('change', () => {
          itemChecks.forEach((c) => { c.checked = allCheck.checked; });
          syncBatchZipState();
        });
        itemChecks.forEach((c) => c.addEventListener('change', syncBatchZipState));
        syncBatchZipState();
      }

      resMount.querySelectorAll('.pan-dl-trigger').forEach((a) => {
        a.addEventListener('click', notifyPostDownloadCleanup);
      });
      document.getElementById('destroyExtractedBtn').onclick = () => triggerDestroy(item.code, token);
    }

    async function triggerDestroy(code, token = '') {
      let password = '';
      // Check if we have uploader's manageToken stored locally for this code
      const localRec = ViApp.getRecentUploads().find((x) => x.code === code);
      const effectiveToken = token || localRec?.manageToken || '';

      // Peek first to check if password is required when no token is held
      if (!effectiveToken) {
        try {
          const pRes = await fetch(`/api/relay/${code}`);
          const pData = await pRes.json();
          if (!pRes.ok || !pData.ok) {
            ViApp.toast(pData.error || '提取码不存在或已被销毁', 'error');
            return;
          }
          if (pData.item.has_password) {
            const entered = await ViApp.promptDialog({
              title: `输入密码以销毁提取码 ${code}`,
              placeholder: '请输入该内容的访问密码',
              maxLength: 64
            });
            if (!entered) return;
            password = entered;
          }
        } catch (_) {}
      }

      const ok = await ViApp.confirmDialog({
        title: '彻底物理销毁确认',
        message: `确定要立即从服务器零覆写并物理擦除提取码 [${code}] 对应的全部数据吗？此操作不可恢复！`,
        confirmText: '立即物理销毁',
        danger: true
      });
      if (!ok) return;

      try {
        const res = await fetch(`/api/relay/${code}/destroy`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ password, token: effectiveToken })
        });
        const data = await res.json();
        if (res.ok && data.ok) {
          ViApp.removeRecentUpload(code);
          currentExtracted = null;
          document.getElementById('extractResultMount').innerHTML = '';
          pinInput.value = '';
          renderRecentSection();
          ViApp.refreshStats();
          ViApp.toast('云端文件已完成零覆写并彻底物理擦除', 'success');
        } else {
          ViApp.toastApiError(data, '销毁失败');
        }
      } catch (_) {
        ViApp.toast('网络请求异常，销毁失败', 'error');
      }
    }

    // Recent Local Uploads Panel
    function renderRecentSection() {
      const mountEl = document.getElementById('recentUploadsMount');
      if (!mountEl) return;
      const list = ViApp.getRecentUploads();
      if (!list.length) {
        mountEl.innerHTML = '';
        return;
      }
      const now = Date.now();
      const rows = list.map((r) => {
        const remSec = Math.max(0, Math.floor((r.expiresAtMs - now) / 1000));
        const kindTag = r.kind === 'img' ? '图片' : r.kind === 'txt' ? '文本' : '文件';
        return `
          <div class="recent-row">
            <div class="recent-row-main">
              <span class="recent-code" data-no-i18n="1">${ViApp.escapeHtml(r.code)}</span>
              <span class="recent-kind-tag">${kindTag}</span>
              ${r.e2ee ? '<span class="recent-kind-tag" style="color:#10b981;">E2EE</span>' : ''}
              <span class="recent-label" data-no-i18n="1">${ViApp.escapeHtml(r.label)}</span>
            </div>
            <div class="recent-row-actions">
              <span class="recent-exp" data-exp="${r.expiresAtMs}">${ViApp.formatDuration(remSec)}</span>
              <button type="button" class="chip-btn" data-rec-qr="${r.code}" data-rec-kind="${r.kind}">扫码/链接</button>
              <button type="button" class="chip-btn" data-rec-open="${r.code}" data-rec-kind="${r.kind}">提取页</button>
              <button type="button" class="chip-btn danger-chip" data-rec-del="${r.code}">销毁</button>
            </div>
          </div>
        `;
      }).join('');

      mountEl.innerHTML = `
        <div class="recent-card">
          <div class="recent-header">
            <span>${viIcon('clock', 14)} 本机记录</span>
            <button type="button" class="link-danger" id="clearLocalHistoryBtn">清除本机列表</button>
          </div>
          <div class="recent-list">${rows}</div>
        </div>
      `;

      document.getElementById('clearLocalHistoryBtn').onclick = () => {
        ViApp.clearRecentUploads();
        renderRecentSection();
      };
      mountEl.querySelectorAll('[data-rec-qr]').forEach((b) => {
        b.onclick = () => {
          const c = b.getAttribute('data-rec-qr');
          const k = b.getAttribute('data-rec-kind');
          const rec = list.find((x) => x.code === c);
          ViApp.showQRModal({
            title: '手机扫码提取',
            code: c,
            url: ViApp.shareUrlFor(k, c, rec?.e2eeKey || '')
          });
        };
      });
      mountEl.querySelectorAll('[data-rec-open]').forEach((b) => {
        b.onclick = () => {
          const c = b.getAttribute('data-rec-open');
          const k = b.getAttribute('data-rec-kind');
          const rec = list.find((x) => x.code === c);
          const path = k === 'img' ? '/img' : k === 'txt' ? '/txt' : '/pan';
          const hash = rec?.e2eeKey ? `#key=${encodeURIComponent(rec.e2eeKey)}` : '';
          ViApp.navigate(`${path}?code=${encodeURIComponent(c)}${hash}`);
        };
      });
      mountEl.querySelectorAll('[data-rec-del]').forEach((b) => {
        b.onclick = () => triggerDestroy(b.getAttribute('data-rec-del'));
      });
    }

    renderRecentSection();
    countdownTimer = setInterval(() => {
      const now = Date.now();
      let expiredAny = false;
      container.querySelectorAll('[data-exp]').forEach((el) => {
        const exp = Number(el.getAttribute('data-exp'));
        const rem = Math.max(0, Math.floor((exp - now) / 1000));
        if (rem <= 0) expiredAny = true;
        el.textContent = ViApp.formatDuration(rem);
      });
      if (expiredAny) renderRecentSection();
    }, 1000);

    // Auto-handle ?code=XXXX in URL query (supports 4d, 6d, 6a & #key=... E2EE fragment)
    const urlParsed = ViApp.parseRelayPinAndKey(new URLSearchParams(window.location.search).get('code') || '');
    if (ViApp.isValidRelayCode(urlParsed.code)) {
      switchTab('extract');
      pinInput.value = urlParsed.code;
      inspectAndExtract(urlParsed.code, {
        autoClicked: false,
        e2eeKey: resolveCandidateE2eeKey(urlParsed.code, urlParsed.e2eeKey)
      });
    }

    return function cleanup() {
      if (activeUploadCtrl) {
        activeUploadCtrl.disposed = true;
        if (activeUploadCtrl.onOnline) {
          window.removeEventListener('online', activeUploadCtrl.onOnline);
        }
        if (activeUploadCtrl.activeXhr) {
          try { activeUploadCtrl.activeXhr.abort(); } catch (_) {}
        }
        if (typeof activeUploadCtrl.wakeWaiter === 'function') {
          activeUploadCtrl.wakeWaiter();
        }
        activeUploadCtrl = null;
      }
      revokeThumbs();
      revokeDecryptedUrls();
      window.removeEventListener('vi-stats-updated', onStatsEvent);
      if (countdownTimer) clearInterval(countdownTimer);
      if (kind === 'pan' || kind === 'img') {
        window.removeEventListener('dragenter', onWinDragEnter);
        window.removeEventListener('dragover', onWinDragOver);
        window.removeEventListener('dragleave', onWinDragLeave);
        window.removeEventListener('drop', onWinDrop);
        window.removeEventListener('paste', onWinPaste);
      }
      document.body.classList.remove('global-dragging');
    };
  }

  function renderCreateBody(kind) {
    const isImg = kind === 'img';
    const isText = kind === 'txt';
    const ttlLabels = {
      300: '5 分钟', 1800: '30 分钟', 3600: '1 小时', 7200: '2 小时',
      21600: '6 小时', 86400: '24 小时', 259200: '3 天', 604800: '7 天'
    };
    const ttlOptions = Object.keys(ttlLabels).map(Number)
      .filter(value => !isText || (value !== 3600 && value !== 21600));

    return `
      ${isText ? `
        <div class="editor-toolbar">
          <span id="txtByteCounter">0 字符 · 0 B</span>
          <div class="editor-toolbar-btns">
            <button type="button" class="chip-btn" id="btnPasteClipboard">${viIcon('copy', 13)}<span>粘贴</span></button>
            <button type="button" class="chip-btn" id="btnClearTxt">${viIcon('x', 13)}<span>清空</span></button>
          </div>
        </div>
        <textarea id="txtContentInput" class="vi-textarea" placeholder="输入或粘贴文本" aria-label="输入或粘贴文本"></textarea>
      ` : `
        <div class="drop-zone" id="relayDropZone">
          <input type="file" id="relayFileInput" hidden multiple
            ${isImg ? 'accept="image/jpeg,image/png,image/gif,image/webp,image/bmp,image/svg+xml,image/avif"' : ''}>
          ${isImg ? '' : '<input type="file" id="relayFolderInput" hidden webkitdirectory directory multiple>'}
          <div class="drop-icon-circle">${viIcon(isImg ? 'images' : 'cloudUpload', 28)}</div>
          <div class="drop-main-text">${isImg ? '拖放或粘贴图片' : '拖放文件或文件夹'}</div>
          <div class="drop-batch-actions">
            <button type="button" class="chip-btn" id="btnPickFiles">${viIcon(isImg ? 'images' : 'file', 14)}<span>${isImg ? '选择图片' : '选择文件'}</span></button>
            ${isImg ? '' : `<button type="button" class="chip-btn" id="btnPickFolder">${viIcon('folder', 14)}<span>选择文件夹</span></button>`}
          </div>
        </div>
        <div id="selectedQueueMount"></div>
      `}

      <details class="relay-limits" id="relayStatusBar" hidden>
        <summary>
          <span id="relayLimitSummary"></span>
          <span class="relay-limits-action">上传限制 ${viIcon('chevronDown', 14)}</span>
        </summary>
        <div class="quota-specs-bar" id="relayQuotaSpecsBar"></div>
        <div class="status-bar-top">
          <span class="status-label" id="statusBarLabelTxt">当前 IP 在存空间</span>
          <span id="statusFiguresTxt"></span>
        </div>
        <div class="cap-track"><div class="cap-fill" id="statusCapBar"></div></div>
      </details>

      <div class="settings-grid relay-settings ${kind === 'pan' ? 'relay-settings--pan' : 'relay-settings--compact'}">
        <div class="field-block">
          <label class="field-label" for="ttlSelect">${viIcon('clock', 15)}<span>有效期</span></label>
          <select id="ttlSelect" class="vi-select">
            ${ttlOptions.map(value => `<option value="${value}" ${value === META[kind].defaultTTL ? 'selected' : ''}>${ttlLabels[value]}</option>`).join('')}
          </select>
        </div>
        ${kind === 'pan' ? `
          <div class="field-block">
            <label class="field-label" for="maxDlSelect">${viIcon('flame', 15)}<span>提取次数</span></label>
            <select id="maxDlSelect" class="vi-select">
              <option value="0" selected>不限次数</option>
              <option value="1">1 次 (阅后即焚)</option>
              <option value="3">3 次</option>
              <option value="5">5 次</option>
              <option value="10">10 次</option>
            </select>
          </div>
        ` : `
          <div class="toggle-pill burn" id="burnTogglePill" role="switch" aria-checked="false" tabindex="0">
            <span class="toggle-pill-label">${viIcon('flame', 15)}<span>阅后即焚</span></span>
            <span class="toggle-switch"></span>
          </div>
        `}
        <div class="toggle-pill" id="pwdTogglePill" role="switch" aria-checked="false" tabindex="0">
          <span class="toggle-pill-label">${viIcon('lock', 15)}<span>访问密码</span></span>
          <span class="toggle-switch"></span>
        </div>
        <div class="toggle-pill e2ee" id="e2eeTogglePill" role="switch" aria-checked="false" tabindex="0">
          <span class="toggle-pill-label">${viIcon('shield', 15)}<span>端到端加密</span></span>
          <span class="toggle-switch"></span>
        </div>
        <div class="field-block full" id="pwdInputBlock" style="display: none;">
          <input type="password" id="relayPwdInput" class="vi-input" minlength="4" maxlength="64" placeholder="访问密码（至少 4 位）" aria-label="访问密码（至少 4 位）">
        </div>
        <div id="e2eeKeyWarning" class="relay-key-warning" hidden>请保存含密钥的链接，密钥丢失后无法解密。</div>
        ${kind === 'pan' ? `
          <div class="field-block full">
            <input type="text" id="batchTitleInput" class="vi-input" maxlength="80" placeholder="文件备注 (可选)" aria-label="文件备注 (可选)">
          </div>
        ` : ''}
      </div>

      <button type="button" class="btn-primary-wide" id="${isText ? 'submitTxtBtn' : 'submitUploadBtn'}">
        ${viIcon('send', 18)}<span>${isText ? '生成提取码' : '上传并生成提取码'}</span>
      </button>
    `;
  }

  window.ViRelay = { mount };
})();
