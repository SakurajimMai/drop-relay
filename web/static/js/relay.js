// Server-side Temporary Relay Modules: /pan (Files), /img (Images), /txt (Text)
(function () {
  const META = {
    pan: {
      icon: 'folder',
      title: '文件临时中转站',
      subtitle: '不限制文件格式类型 · 默认单文件上限 2 GB · 支持多文件与文件夹批量中转及勾选 ZIP 打包',
      tabCreateIcon: 'cloudUpload',
      tabCreateText: '上传分享',
      tabExtractIcon: 'download',
      tabExtractText: '提取 / 销毁',
      defaultTTL: 1800
    },
    img: {
      icon: 'images',
      title: '临时图片中转站',
      subtitle: '支持 Ctrl+V 直接粘贴截图 · 多图在线画廊 · 阅后自毁',
      tabCreateIcon: 'cloudUpload',
      tabCreateText: '上传图片',
      tabExtractIcon: 'eye',
      tabExtractText: '提取看图',
      defaultTTL: 3600
    },
    txt: {
      icon: 'terminal',
      title: '文本临时中转站',
      subtitle: '纯文本与密码凭据暂存 · 字节级高保真 · 阅后即焚',
      tabCreateIcon: 'edit',
      tabCreateText: '存入分享',
      tabExtractIcon: 'key',
      tabExtractText: '提取 / 销毁',
      defaultTTL: 1800
    }
  };

  function mount(container, kind) {
    const cfg = META[kind] || META.pan;
    let activeTab = 'create';
    let selectedFiles = [];
    let thumbUrls = [];
    let pwdEnabled = false;
    let burnEnabled = false;
    let countdownTimer = null;
    let currentExtracted = null; // { item, token, content }
    let dragDepth = 0;

    function revokeThumbs() {
      thumbUrls.forEach((u) => URL.revokeObjectURL(u));
      thumbUrls = [];
    }

    container.innerHTML = `
      <div class="card">
        <h2 class="card-title">${viIcon(cfg.icon, 26)}<span>${cfg.title}</span></h2>
        <p class="card-subtitle">${cfg.subtitle}</p>

        <div class="status-bar" id="relayStatusBar">
          <div class="status-bar-top">
            <span class="status-label">${viIcon('microchip', 16)}<span id="statusLabelTxt">节点存储负载：</span></span>
            <div id="statusFiguresTxt">加载中...</div>
          </div>
          <div class="cap-track"><div class="cap-fill" id="statusCapBar" style="width: 0%"></div></div>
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
          <div id="relayQuotaSpecsBar" class="quota-specs-bar"></div>
          ${renderCreateBody(kind, cfg)}
          <div id="uploadProgressMount"></div>
          <div id="createErrorMount"></div>
          <div id="createResultMount"></div>
          ${renderNoticeBox(kind)}
        </section>

        <!-- Tab 2: Extract / Destroy -->
        <section id="secExtract" style="display: none;">
          <div class="extract-pin-wrap">
            <form id="extractPinForm">
              <label for="extractPinInput" style="font-size: 1rem; font-weight: 700; color: #cbd5e1; display: inline-flex; align-items: center; gap: 7px;">
                ${viIcon('key', 18)}<span>请输入 4 位数字提取码</span>
              </label>
              <p style="font-size: 0.84rem; color: var(--text-secondary); margin: 6px 0 0;">
                支持直接粘贴提取链接 · 全局自动识别文件 / 图片 / 文本提取码
              </p>
              <input
                type="text"
                id="extractPinInput"
                class="extract-pin-input"
                inputmode="numeric"
                maxlength="80"
                placeholder="1234"
                autocomplete="off"
              >
              <div class="action-row" style="margin-top: 0.5rem;">
                <button type="submit" class="btn-primary-wide" style="margin-top: 0; max-width: 240px;">
                  ${viIcon('search', 18)}<span>立即提取</span>
                </button>
                <button type="button" class="btn-outline danger" id="quickDestroyBtn">
                  ${viIcon('trash', 16)}<span>提前物理销毁</span>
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

      let used = 0;
      let max = 100;
      if (kind === 'pan') {
        used = st.pan_used;
        max = st.pan_max;
        document.getElementById('statusLabelTxt').textContent = `文件中转负荷 (单文件上限 ${ViApp.formatBytes(st.max_file_size)})：`;
        figEl.innerHTML = `已用 <span class="status-num">${used}</span> / ${max} 批 <span style="opacity:0.25;margin:0 5px;">|</span> 可传 <span class="status-num ok">${Math.max(0, max - used)}</span> 批`;
      } else if (kind === 'img') {
        used = st.img_files_used;
        max = st.img_files_max;
        const maxImgMB = Math.round(st.max_image_size / (1024 * 1024));
        document.getElementById('statusLabelTxt').textContent = `云端图床节点 (单图上限 ${maxImgMB}MB)：`;
        figEl.innerHTML = `已存 <span class="status-num">${used}</span> / ${max} 张 <span style="opacity:0.25;margin:0 5px;">|</span> 剩余 <span class="status-num ok">${Math.max(0, max - used)}</span> 张`;
      } else {
        used = st.txt_used;
        max = st.txt_max;
        document.getElementById('statusLabelTxt').textContent = '活跃便签池状态：';
        figEl.innerHTML = `已存 <span class="status-num">${used}</span> / ${max} 条 <span style="opacity:0.25;margin:0 5px;">|</span> 剩余 <span class="status-num ok">${Math.max(0, max - used)}</span> 条`;
      }
      const pct = Math.min(100, Math.round((used / Math.max(1, max)) * 100));
      barEl.style.width = `${pct}%`;
      updateQuotaSpecsBar();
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

    function updateQuotaSpecsBar() {
      const specEl = document.getElementById('relayQuotaSpecsBar');
      const st = ViApp.stats;
      if (!specEl || !st) return;
      const ipActiveMB = Number(ViApp.siteConfig.ipMaxActiveMB || 0);
      const ipTrafficMB = Number(ViApp.siteConfig.ipUploadMaxMB || 0);
      const pills = [];
      if (kind === 'pan') {
        pills.push('不限文件格式类型');
        pills.push(`单文件 ≤ ${ViApp.formatBytes(st.max_file_size)}`);
        pills.push(`单批总计 ≤ ${ViApp.formatBytes(st.max_batch_size)}`);
        pills.push(`单批最多 ${st.max_files_per_batch || 50} 个`);
      } else if (kind === 'img') {
        pills.push(`单图 ≤ ${ViApp.formatBytes(st.max_image_size)}`);
        pills.push(`单批总计 ≤ ${ViApp.formatBytes(st.max_batch_size)}`);
        pills.push(`单批最多 ${st.max_images_per_batch || 20} 张`);
      } else {
        pills.push(`单条文本 ≤ ${ViApp.formatBytes(st.max_text_bytes)}`);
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
    pwdToggle.addEventListener('click', () => {
      pwdEnabled = !pwdEnabled;
      pwdToggle.classList.toggle('active', pwdEnabled);
      document.getElementById('pwdToggleText').textContent = pwdEnabled ? '已启用访问密码' : '无需密码 (仅凭提取码)';
      pwdRow.style.display = pwdEnabled ? 'flex' : 'none';
      if (pwdEnabled) setTimeout(() => pwdInput.focus(), 20);
      else pwdInput.value = '';
    });

    const burnToggle = document.getElementById('burnTogglePill');
    if (burnToggle) {
      burnToggle.addEventListener('click', () => {
        burnEnabled = !burnEnabled;
        burnToggle.classList.toggle('active', burnEnabled);
        const maxDlSel = document.getElementById('maxDlSelect');
        if (maxDlSel && burnEnabled) {
          maxDlSel.value = '1';
        } else if (maxDlSel && !burnEnabled && maxDlSel.value === '1') {
          maxDlSel.value = '0';
        }
      });
    }

    const maxDlSel = document.getElementById('maxDlSelect');
    if (maxDlSel) {
      maxDlSel.addEventListener('change', () => {
        burnEnabled = maxDlSel.value === '1';
        if (burnToggle) burnToggle.classList.toggle('active', burnEnabled);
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

      function renderSelectedFiles() {
        const mountEl = document.getElementById('selectedQueueMount');
        revokeThumbs();
        if (!selectedFiles.length) {
          mountEl.innerHTML = '';
          return;
        }
        const totalBytes = selectedFiles.reduce((acc, f) => acc + f.size, 0);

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
              <div class="file-queue-list">${rows}</div>
            </div>
          `;
        }

        document.getElementById('clearQueueBtn').onclick = () => {
          selectedFiles = [];
          fileInput.value = '';
          if (folderInput) folderInput.value = '';
          renderSelectedFiles();
        };
        const addMoreBtn = document.getElementById('addMoreFilesBtn');
        if (addMoreBtn) {
          addMoreBtn.onclick = () => fileInput.click();
        }
        const addFolderBtn = document.getElementById('addMoreFolderBtn');
        if (addFolderBtn && folderInput) {
          addFolderBtn.onclick = () => folderInput.click();
        }
        mountEl.querySelectorAll('[data-rm]').forEach((btn) => {
          btn.onclick = () => {
            const idx = Number(btn.getAttribute('data-rm'));
            selectedFiles.splice(idx, 1);
            renderSelectedFiles();
          };
        });
      }

      dropZone.addEventListener('click', (e) => {
        if (e.target && e.target.closest('#btnPickFolder')) return;
        fileInput.click();
      });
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

      document.getElementById('submitUploadBtn').addEventListener('click', () => {
        if (!selectedFiles.length) {
          ViApp.toast(kind === 'img' ? '请先选择或粘贴至少一张图片' : '请先选择或拖入需要中转的文件', 'error');
          return;
        }
        if (pwdEnabled && pwdInput.value.trim().length < 4) {
          ViApp.toast('访问密码长度至少需要 4 位', 'error');
          pwdInput.focus();
          return;
        }
        doMultipartUpload();
      });

      function doMultipartUpload() {
        const btn = document.getElementById('submitUploadBtn');
        const progMount = document.getElementById('uploadProgressMount');
        const resMount = document.getElementById('createResultMount');
        resMount.innerHTML = '';
        renderInlineApiError('createErrorMount', null);

        const fd = new FormData();
        fd.append('kind', kind);
        fd.append('ttl', document.getElementById('ttlSelect').value);
        const maxDl = document.getElementById('maxDlSelect') ? document.getElementById('maxDlSelect').value : (burnEnabled ? '1' : '0');
        fd.append('max_downloads', maxDl);
        fd.append('burn', burnEnabled ? '1' : '0');
        if (pwdEnabled) fd.append('password', pwdInput.value.trim());
        const titleEl = document.getElementById('batchTitleInput');
        if (titleEl && titleEl.value.trim()) fd.append('title', titleEl.value.trim());

        selectedFiles.forEach((f) => {
          const uploadName = f.customDisplayName || (f.webkitRelativePath ? f.webkitRelativePath.replace(/\//g, '_') : f.name);
          fd.append('files', f, uploadName);
        });

        const totalBytes = selectedFiles.reduce((a, b) => a + b.size, 0);
        const startedAt = Date.now();
        btn.disabled = true;

        progMount.innerHTML = `
          <div class="progress-box">
            <div class="progress-meta">
              <span id="upPctTxt">正在流式上传... 0%</span>
              <span id="upBytesTxt">0 B / ${ViApp.formatBytes(totalBytes)}</span>
            </div>
            <div class="cap-track" style="height: 8px;"><div class="cap-fill" id="upFillBar" style="width: 0%"></div></div>
          </div>
        `;

        const xhr = new XMLHttpRequest();
        xhr.open('POST', `/api/relay/upload?kind=${kind}`, true);

        xhr.upload.onprogress = (e) => {
          if (!e.lengthComputable) return;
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
            const label = selectedFiles.length === 1
              ? selectedFiles[0].name
              : `${selectedFiles[0].name} 等 ${selectedFiles.length} 个文件`;
            selectedFiles = [];
            renderSelectedFiles();
            if (titleEl) titleEl.value = '';
            ViApp.saveRecentUpload(resp.item, resp.manage_token, label);
            renderUploadSuccess(resp.item);
            renderRecentSection();
            ViApp.refreshStats();
            ViApp.toast('上传成功，已生成 4 位提取码与二维码！', 'success');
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
          const res = await fetch('/api/relay/text', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              content,
              ttl: Number(document.getElementById('ttlSelect').value),
              burn: burnEnabled,
              max_downloads: burnEnabled ? 1 : Number(document.getElementById('maxDlSelect')?.value || 0),
              password: pwdEnabled ? pwdInput.value.trim() : ''
            })
          });
          const data = await res.json();
          if (res.ok && data.ok) {
            const snippet = content.trim().slice(0, 22).replace(/\s+/g, ' ') || '纯文本便签';
            ta.value = '';
            updateCounter();
            ViApp.saveRecentUpload(data.item, data.manage_token, snippet);
            renderUploadSuccess(data.item);
            renderRecentSection();
            ViApp.refreshStats();
            ViApp.toast('文本暂存成功，已生成 4 位提取码！', 'success');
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

    function renderUploadSuccess(item) {
      const shareUrl = ViApp.shareUrlFor(item.kind, item.code);
      const qrSrc = ViApp.qrImageUrl(shareUrl, 220);
      const mountEl = document.getElementById('createResultMount');
      const policyTags = [];
      policyTags.push(`${ViApp.formatDuration(item.ttl_seconds)}后自动物理销毁`);
      if (item.burn_after_read) policyTags.push('阅后即焚 (1次)');
      else if (item.max_downloads > 0) policyTags.push(`限提取 ${item.max_downloads} 次`);
      if (item.has_password) policyTags.push('已设密码保护');

      mountEl.innerHTML = `
        <div class="result-card" id="latestResultCard">
          <div style="color:#cbd5e1;font-weight:700;display:inline-flex;align-items:center;gap:6px;">
            ${viIcon('checkCircle', 18)}<span>暂存就绪！接收方凭此 4 位提取码或扫码即可提取：</span>
          </div>
          <div class="result-layout">
            <div class="result-code-block">
              <div class="code-hero">${ViApp.escapeHtml(item.code)}</div>
              <div style="font-size:0.8rem;color:var(--text-secondary);">${ViApp.escapeHtml(policyTags.join(' · '))}</div>
            </div>
            <div class="qr-thumb-box" id="resQrThumb" title="点击放大二维码">
              <img src="${qrSrc}" alt="扫码提取二维码">
            </div>
          </div>
          <div class="action-row">
            <button type="button" class="btn-outline" id="resCopyCodeBtn">
              ${viIcon('copy', 16)}<span>复制提取码</span>
            </button>
            <button type="button" class="btn-outline" id="resCopyLinkBtn">
              ${viIcon('link', 16)}<span>复制一键提取链接</span>
            </button>
            <button type="button" class="btn-outline" id="resZoomQrBtn">
              ${viIcon('qr', 16)}<span>放大扫码</span>
            </button>
          </div>
        </div>
      `;

      document.getElementById('resCopyCodeBtn').onclick = () => ViApp.copyText(item.code, `提取码 ${item.code} 已复制`);
      document.getElementById('resCopyLinkBtn').onclick = () => ViApp.copyText(shareUrl, '专属一键提取链接已复制');
      const openQr = () => ViApp.showQRModal({
        title: '手机扫码一键提取',
        subtitle: policyTags.join(' · '),
        code: item.code,
        url: shareUrl
      });
      document.getElementById('resQrThumb').onclick = openQr;
      document.getElementById('resZoomQrBtn').onclick = openQr;
      document.getElementById('latestResultCard').scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }

    // ================= Extract & Destroy Logic =================
    const pinInput = document.getElementById('extractPinInput');
    pinInput.addEventListener('input', () => {
      pinInput.value = ViApp.parsePinInput(pinInput.value, 4);
    });

    document.getElementById('extractPinForm').addEventListener('submit', (e) => {
      e.preventDefault();
      const code = ViApp.parsePinInput(pinInput.value, 4);
      if (code.length !== 4) {
        ViApp.toast('请输入完整的 4 位数字提取码', 'error');
        pinInput.focus();
        return;
      }
      inspectAndExtract(code, { autoClicked: true });
    });

    document.getElementById('quickDestroyBtn').addEventListener('click', async () => {
      const code = ViApp.parsePinInput(pinInput.value, 4);
      if (code.length !== 4) {
        ViApp.toast('请先输入需要销毁的 4 位提取码', 'error');
        pinInput.focus();
        return;
      }
      await triggerDestroy(code, currentExtracted?.token || '');
    });

    async function inspectAndExtract(code, { autoClicked = false, password = '', token = '' } = {}) {
      const resMount = document.getElementById('extractResultMount');
      try {
        // Step 1: Peek metadata without consuming burn quota
        const peekRes = await fetch(`/api/relay/${code}${token ? `?token=${encodeURIComponent(token)}` : ''}`);
        const peekData = await peekRes.json();
        if (!peekRes.ok || !peekData.ok) {
          resMount.innerHTML = '';
          renderInlineApiError('extractResultMount', peekData, '提取码不存在或已过期销毁');
          ViApp.toastApiError(peekData, '提取码不存在或已过期销毁');
          return;
        }

        const peekItem = peekData.item;
        // Cross-module smart routing!
        if (peekItem.kind !== kind) {
          const targetRoute = peekItem.kind === 'img' ? '/img' : peekItem.kind === 'txt' ? '/txt' : '/pan';
          ViApp.navigate(`${targetRoute}?code=${code}`, true);
          return;
        }

        // Password prompt if locked and no password/token supplied yet
        if (peekItem.has_password && !password && !token) {
          renderPasswordPrompt(code, peekItem);
          return;
        }

        // Protect burn-after-read links opened via URL query (?code=xxxx) from chat link-preview bots!
        if (peekItem.burn_after_read && !autoClicked && !token) {
          renderBurnConfirmGate(code, peekItem);
          return;
        }

        // Step 2: Execute actual extraction
        const extRes = await fetch(`/api/relay/${code}/extract`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ password, token })
        });
        const extData = await extRes.json();
        if (!extRes.ok || !extData.ok) {
          if (extData.error_code === 'PASSWORD_REQUIRED' || extData.error_code === 'INVALID_PASSWORD') {
            renderPasswordPrompt(code, peekItem, ViApp.formatApiError(extData, '访问密码错误'));
          } else {
            renderInlineApiError('extractResultMount', extData, '提取失败');
          }
          ViApp.toastApiError(extData, '提取失败');
          return;
        }

        currentExtracted = {
          item: extData.item,
          token: extData.token || token || '',
          content: extData.content ?? ''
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

    function renderPasswordPrompt(code, item, errMsg = '') {
      const resMount = document.getElementById('extractResultMount');
      resMount.innerHTML = `
        <div class="extracted-panel" style="text-align: center;">
          <div style="color: var(--primary); margin-bottom: 8px;">${viIcon('lock', 28)}</div>
          <div style="font-weight: 700; font-size: 1rem; margin-bottom: 6px;">提取码 ${ViApp.escapeHtml(code)} 受访问密码保护</div>
          <p style="font-size: 0.84rem; color: var(--text-secondary); margin: 0 0 14px;">
            请输入发送方设置的访问密码完成解锁${item.burn_after_read ? '（注意：该内容开启了阅后即焚）' : ''}
          </p>
          ${errMsg ? `<div style="color:#f87171;font-size:0.84rem;margin-bottom:10px;">${ViApp.escapeHtml(errMsg)}</div>` : ''}
          <form id="unlockPwdForm" style="max-width: 320px; margin: 0 auto; display: flex; gap: 8px;">
            <input type="password" id="unlockPwdInput" class="vi-input" placeholder="输入访问密码..." required autocomplete="off">
            <button type="submit" class="btn-outline" style="white-space:nowrap;background:linear-gradient(135deg,var(--accent-blue),var(--accent-cyan));color:#fff;border:none;">
              解锁提取
            </button>
          </form>
        </div>
      `;
      const inp = document.getElementById('unlockPwdInput');
      setTimeout(() => inp.focus(), 30);
      document.getElementById('unlockPwdForm').onsubmit = (e) => {
        e.preventDefault();
        inspectAndExtract(code, { autoClicked: true, password: inp.value.trim() });
      };
    }

    function renderBurnConfirmGate(code, item) {
      const resMount = document.getElementById('extractResultMount');
      resMount.innerHTML = `
        <div class="extracted-panel" style="text-align: center; border-color: rgba(249, 115, 22, 0.45);">
          <div style="color: #f97316; margin-bottom: 8px;">${viIcon('flame', 30)}</div>
          <div style="font-weight: 700; font-size: 1.02rem; color: #fdba74; margin-bottom: 6px;">检测到「阅后即焚」保护内容</div>
          <p style="font-size: 0.85rem; color: var(--text-secondary); margin: 0 0 14px;">
            为防止聊天软件链接预览自动消耗次数，请手动点击下方按钮提取（提取后云端将自动物理销毁）。
          </p>
          <button type="button" class="btn-primary-wide" id="confirmBurnExtractBtn" style="max-width: 260px; margin: 0 auto;">
            ${viIcon('flame', 18)}<span>确认并立即提取</span>
          </button>
        </div>
      `;
      document.getElementById('confirmBurnExtractBtn').onclick = () => {
        inspectAndExtract(code, { autoClicked: true });
      };
    }

    function renderExtractedContent({ item, token, content }) {
      const resMount = document.getElementById('extractResultMount');
      const tokParam = token ? `token=${encodeURIComponent(token)}` : '';
      const qJoin = (base) => (tokParam ? `${base}${base.includes('?') ? '&' : '?'}${tokParam}` : base);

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
              ${dlBadge}
            </div>
            <div class="text-viewer-box" id="extractedTextBox">${ViApp.escapeHtml(content)}</div>
            <div class="action-row">
              <button type="button" class="btn-primary-wide" id="copyFullTxtBtn" style="margin-top:0;flex:1;min-width:160px;">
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
          const u = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = u;
          a.download = `DropRelay_${item.code}.txt`;
          a.click();
          setTimeout(() => URL.revokeObjectURL(u), 2000);
        };
        const dBtn = document.getElementById('destroyExtractedBtn');
        if (dBtn) dBtn.onclick = () => triggerDestroy(item.code, token);
        return;
      }

      if (item.kind === 'img') {
        const files = item.files || [];
        const lbItems = files.map((f) => ({
          name: f.name,
          inlineUrl: qJoin(`/api/relay/${item.code}/file/${f.id}?inline=1`),
          downloadUrl: qJoin(`/api/relay/${item.code}/file/${f.id}`)
        }));

        const cardsHtml = files.map((f, idx) => `
          <div class="gallery-card">
            <div class="gallery-img-wrap" data-lb="${idx}" title="点击放大查看原图">
              <img src="${lbItems[idx].inlineUrl}" alt="${ViApp.escapeHtml(f.name)}" loading="lazy">
            </div>
            <div class="gallery-foot">
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:95px;" title="${ViApp.escapeHtml(f.name)}">${ViApp.escapeHtml(f.name)}</span>
              <a href="${lbItems[idx].downloadUrl}" download="${ViApp.escapeHtml(f.name)}" style="color:var(--primary);text-decoration:none;font-weight:700;">原图</a>
            </div>
          </div>
        `).join('');

        resMount.innerHTML = `
          <div class="extracted-panel">
            <div class="extracted-badges">
              <span class="vi-badge">${viIcon('images', 13)} 共 ${files.length} 张原图 · ${ViApp.formatBytes(item.total_size)}</span>
              ${dlBadge}
            </div>
            <div class="gallery-grid">${cardsHtml}</div>
            <div class="action-row">
              <a href="${qJoin(`/api/relay/${item.code}/zip`)}" class="btn-primary-wide emerald" style="margin-top:0;flex:1;min-width:190px;">
                ${viIcon('zip', 18)}<span>打包下载全部原图 (ZIP)</span>
              </a>
              <button type="button" class="btn-outline danger" id="destroyExtractedBtn">
                ${viIcon('trash', 16)}<span>立即物理销毁</span>
              </button>
            </div>
          </div>
        `;
        resMount.querySelectorAll('[data-lb]').forEach((el) => {
          el.onclick = () => ViApp.openLightbox(lbItems, Number(el.getAttribute('data-lb')));
        });
        document.getElementById('destroyExtractedBtn').onclick = () => triggerDestroy(item.code, token);
        return;
      }

      // Pan (File Relay) — supports single-file download, selective batch checkbox ZIP, and 1-click full ZIP
      const files = item.files || [];
      const multiMode = files.length > 1;
      const rowsHtml = files.map((f) => {
        const dlUrl = qJoin(`/api/relay/${item.code}/file/${f.id}`);
        const shortHash = f.sha256 ? f.sha256.slice(0, 12) : '';
        return `
          <div class="dl-file-row">
            ${multiMode ? `<input type="checkbox" class="pan-file-check" data-file-id="${ViApp.escapeHtml(f.id)}" data-file-size="${Number(f.size || 0)}" checked aria-label="勾选文件">` : ''}
            <div class="dl-file-meta">
              <div class="dl-file-name">${ViApp.escapeHtml(f.name)}</div>
              <div class="dl-file-sub">${ViApp.formatBytes(f.size)}${shortHash ? ` · SHA256: ${shortHash}...` : ''}</div>
            </div>
            <a href="${dlUrl}" class="btn-outline pan-dl-trigger" style="padding: 0.5rem 0.95rem; font-size: 0.84rem; flex-shrink: 0;">
              ${viIcon('download', 15)}<span>下载</span>
            </a>
          </div>
        `;
      }).join('');

      const zipUrl = qJoin(`/api/relay/${item.code}/zip`);
      const singlePrimaryUrl = files.length === 1 ? qJoin(`/api/relay/${item.code}/file/${files[0].id}`) : zipUrl;
      const primaryLabel = files.length === 1
        ? `立即下载 (${files[0].name})`
        : `一键打包下载全部 (${files.length} 个文件 · ZIP)`;

      resMount.innerHTML = `
        <div class="extracted-panel">
          <div class="extracted-badges">
            <span class="vi-badge">${viIcon('folder', 13)} ${files.length} 个文件 · 共 ${ViApp.formatBytes(item.total_size)}</span>
            ${dlBadge}
          </div>
          ${item.title ? `<div style="font-size:0.86rem;color:#cbd5e1;margin-bottom:10px;padding:7px 10px;background:rgba(56,189,248,0.07);border-radius:7px;">备注：${ViApp.escapeHtml(item.title)}</div>` : ''}
          ${multiMode ? `
            <div class="batch-select-bar">
              <label class="batch-select-label">
                <input type="checkbox" id="panSelectAllCheck" checked>
                <span id="panSelectedSummary">已全选 ${files.length} 个文件</span>
              </label>
              <a href="${zipUrl}" id="btnDownloadSelectedZip" class="chip-btn pan-dl-trigger" style="text-decoration:none;color:#38bdf8;border-color:rgba(56,189,248,0.45);">
                ${viIcon('zip', 13)}<span>批量打包下载所选 (ZIP)</span>
              </a>
            </div>
          ` : ''}
          <div>${rowsHtml}</div>
          <div class="action-row">
            <a href="${singlePrimaryUrl}" class="btn-primary-wide ${files.length > 1 ? 'emerald' : ''} pan-dl-trigger" style="margin-top:0;flex:1;min-width:210px;">
              ${viIcon(files.length > 1 ? 'zip' : 'download', 18)}<span>${ViApp.escapeHtml(primaryLabel)}</span>
            </a>
            ${files.length === 1 ? `
              <a href="${zipUrl}" class="btn-outline pan-dl-trigger">
                ${viIcon('zip', 16)}<span>ZIP 打包</span>
              </a>
            ` : ''}
            <button type="button" class="btn-outline danger" id="destroyExtractedBtn">
              ${viIcon('trash', 16)}<span>彻底销毁云端文件</span>
            </button>
          </div>
        </div>
      `;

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
            selZipBtn.removeAttribute('href');
          } else {
            selZipBtn.style.pointerEvents = '';
            selZipBtn.style.opacity = '1';
            selZipBtn.href = picked.length === itemChecks.length
              ? zipUrl
              : qJoin(`/api/relay/${item.code}/zip?files=${encodeURIComponent(pickedIds.join(','))}`);
          }
        };

        allCheck.addEventListener('change', () => {
          itemChecks.forEach((c) => { c.checked = allCheck.checked; });
          syncBatchZipState();
        });
        itemChecks.forEach((c) => c.addEventListener('change', syncBatchZipState));
        syncBatchZipState();
      }

      resMount.querySelectorAll('.pan-dl-trigger').forEach((a) => {
        a.addEventListener('click', () => {
          setTimeout(() => {
            ViApp.refreshStats();
            if (item.remaining_downloads === 1) {
              ViApp.removeRecentUpload(item.code);
              renderRecentSection();
              ViApp.toast('已触发最后一次提取，下载完成后云端文件自动物理擦除', 'info');
            }
          }, 1200);
        });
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
            <div style="display:flex;align-items:center;gap:9px;min-width:0;">
              <span class="recent-code">${ViApp.escapeHtml(r.code)}</span>
              <span style="font-size:0.74rem;color:var(--primary);border:1px solid rgba(56,189,248,0.28);padding:1px 6px;border-radius:4px;flex-shrink:0;">${kindTag}</span>
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:#cbd5e1;">${ViApp.escapeHtml(r.label)}</span>
            </div>
            <div style="display:flex;align-items:center;gap:6px;flex-shrink:0;">
              <span style="font-size:0.75rem;color:var(--text-muted);font-family:var(--font-mono);" data-exp="${r.expiresAtMs}">${ViApp.formatDuration(remSec)}</span>
              <button type="button" class="chip-btn" data-rec-qr="${r.code}" data-rec-kind="${r.kind}">扫码/链接</button>
              <button type="button" class="chip-btn" data-rec-open="${r.code}" data-rec-kind="${r.kind}">提取页</button>
              <button type="button" class="chip-btn" data-rec-del="${r.code}" style="color:#f87171;border-color:rgba(239,68,68,0.3);">销毁</button>
            </div>
          </div>
        `;
      }).join('');

      mountEl.innerHTML = `
        <div class="recent-card">
          <div class="recent-header">
            <span>${viIcon('clock', 14)} 本机最近创建的中转记录 (仅保存在您的浏览器本地)</span>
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
          ViApp.showQRModal({
            title: '手机扫码提取',
            code: c,
            url: ViApp.shareUrlFor(k, c)
          });
        };
      });
      mountEl.querySelectorAll('[data-rec-open]').forEach((b) => {
        b.onclick = () => {
          const c = b.getAttribute('data-rec-open');
          const k = b.getAttribute('data-rec-kind');
          const path = k === 'img' ? '/img' : k === 'txt' ? '/txt' : '/pan';
          ViApp.navigate(`${path}?code=${c}`);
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

    // Auto-handle ?code=XXXX in URL query
    const urlCode = ViApp.parsePinInput(new URLSearchParams(window.location.search).get('code') || '', 4);
    if (urlCode.length === 4) {
      switchTab('extract');
      pinInput.value = urlCode;
      inspectAndExtract(urlCode, { autoClicked: false });
    }

    return function cleanup() {
      revokeThumbs();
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
    if (kind === 'txt') {
      return `
        <div class="editor-toolbar">
          <span id="txtByteCounter">0 字符 · 0 B</span>
          <div class="editor-toolbar-btns">
            <button type="button" class="chip-btn" id="btnPasteClipboard">${viIcon('copy', 13)}<span>粘贴剪贴板</span></button>
            <button type="button" class="chip-btn" id="btnClearTxt">${viIcon('x', 13)}<span>清空</span></button>
          </div>
        </div>
        <textarea
          id="txtContentInput"
          class="vi-textarea"
          placeholder="在此输入或粘贴纯文本、密码凭据、API Token、代码片段或配置内容（底层字节级原样保存）..."
        ></textarea>

        <div class="settings-grid">
          <div class="field-block">
            <label class="field-label" for="ttlSelect">${viIcon('clock', 15)}<span>自动物理销毁时间</span></label>
            <select id="ttlSelect" class="vi-select">
              <option value="300">5 分钟后销毁</option>
              <option value="1800" selected>30 分钟后销毁</option>
              <option value="7200">2 小时后销毁</option>
              <option value="86400">24 小时后销毁</option>
            </select>
          </div>

          <div class="field-block">
            <span class="field-label">${viIcon('flame', 15)}<span>阅后即焚模式</span></span>
            <div class="toggle-pill burn" id="burnTogglePill" role="switch" tabindex="0">
              <span class="toggle-pill-label">${viIcon('flame', 15)}<span>首次提取后立即销毁</span></span>
              <span class="toggle-switch"></span>
            </div>
          </div>

          <div class="field-block full">
            <span class="field-label">${viIcon('shield', 15)}<span>访问密码保护 (可选)</span></span>
            <div class="toggle-pill" id="pwdTogglePill" role="switch" tabindex="0">
              <span class="toggle-pill-label" id="pwdToggleText">无需密码 (仅凭提取码)</span>
              <span class="toggle-switch"></span>
            </div>
          </div>

          <div class="field-block full" id="pwdInputBlock" style="display: none;">
            <input type="password" id="relayPwdInput" class="vi-input" minlength="4" maxlength="64" placeholder="设置访问密码 (至少 4 位，提取时需验证)">
          </div>
        </div>

        <button type="button" class="btn-primary-wide" id="submitTxtBtn">
          ${viIcon('send', 18)}<span>暂存文本并生成 4 位提取码</span>
        </button>
      `;
    }

    const isImg = kind === 'img';
    return `
      <div class="drop-zone" id="relayDropZone">
        <input
          type="file"
          id="relayFileInput"
          style="display: none;"
          multiple
          ${isImg ? 'accept="image/jpeg,image/png,image/gif,image/webp,image/bmp,image/svg+xml,image/avif"' : ''}
        >
        ${!isImg ? '<input type="file" id="relayFolderInput" style="display: none;" webkitdirectory directory multiple>' : ''}
        <div class="drop-icon-circle">${viIcon(isImg ? 'images' : 'cloudUpload', 28)}</div>
        <div class="drop-main-text">${isImg ? '点击选择或将图片拖拽至此处' : '点击选择或将文件 / 文件夹全屏拖拽至此处'}</div>
        <div class="drop-sub-text">
          ${isImg
            ? '支持多图批量上传 · 支持直接按 Ctrl + V 粘贴剪贴板截图 · 原画无损存储'
            : '不限制任何文件格式类型（安装包、镜像、压缩包、音视频、工程文件均可）· 支持多文件与整个文件夹批量上传打包'}
        </div>
        ${!isImg ? `
          <div class="drop-batch-actions">
            <span class="chip-btn">${viIcon('file', 13)}<span>批量选择文件</span></span>
            <button type="button" class="chip-btn" id="btnPickFolder">${viIcon('folder', 13)}<span>选择整个文件夹批量添加</span></button>
          </div>
        ` : ''}
      </div>

      <div id="selectedQueueMount"></div>

      <div class="settings-grid">
        <div class="field-block">
          <label class="field-label" for="ttlSelect">${viIcon('clock', 15)}<span>自动物理销毁时间</span></label>
          <select id="ttlSelect" class="vi-select">
            <option value="300">5 分钟</option>
            <option value="1800" ${!isImg ? 'selected' : ''}>30 分钟</option>
            <option value="3600" ${isImg ? 'selected' : ''}>1 小时</option>
            <option value="7200">2 小时</option>
            <option value="21600">6 小时</option>
            <option value="86400">24 小时</option>
          </select>
        </div>

        ${isImg ? `
          <div class="field-block">
            <span class="field-label">${viIcon('flame', 15)}<span>阅后自毁保护</span></span>
            <div class="toggle-pill burn" id="burnTogglePill" role="switch" tabindex="0">
              <span class="toggle-pill-label">${viIcon('flame', 15)}<span>查看一次即锁定自毁</span></span>
              <span class="toggle-switch"></span>
            </div>
          </div>
        ` : `
          <div class="field-block">
            <label class="field-label" for="maxDlSelect">${viIcon('flame', 15)}<span>提取次数限制 / 阅后即焚</span></label>
            <select id="maxDlSelect" class="vi-select">
              <option value="0" selected>不限次数 (到期自动销毁)</option>
              <option value="1">1 次 (阅后即焚)</option>
              <option value="3">限下载 3 次</option>
              <option value="5">限下载 5 次</option>
              <option value="10">限下载 10 次</option>
            </select>
          </div>
        `}

        <div class="field-block ${isImg ? 'full' : ''}">
          <span class="field-label">${viIcon('shield', 15)}<span>访问密码保护</span></span>
          <div class="toggle-pill" id="pwdTogglePill" role="switch" tabindex="0">
            <span class="toggle-pill-label" id="pwdToggleText">无需密码 (仅凭提取码)</span>
            <span class="toggle-switch"></span>
          </div>
        </div>

        ${!isImg ? `
          <div class="field-block">
            <label class="field-label" for="batchTitleInput">${viIcon('fileText', 15)}<span>文件备注 (可选)</span></label>
            <input type="text" id="batchTitleInput" class="vi-input" maxlength="80" placeholder="例如：项目构建包 v1.2">
          </div>
        ` : ''}

        <div class="field-block full" id="pwdInputBlock" style="display: none;">
          <input type="password" id="relayPwdInput" class="vi-input" minlength="4" maxlength="64" placeholder="设置访问密码 (至少 4 位，提取者需输入密码解锁)">
        </div>
      </div>

      <button type="button" class="btn-primary-wide" id="submitUploadBtn">
        ${viIcon('send', 18)}<span>上传并生成 4 位提取码与二维码</span>
      </button>
    `;
  }

  function renderNoticeBox(kind) {
    if (kind === 'txt') {
      return `
        <div class="alert-box">
          <strong>${viIcon('shield', 15)} 安全与保真说明：</strong><br>
          1. 底层采用原始字节存储，长密码、特殊转义字符、代码缩进与多语言字符均 100% 原样还原。<br>
          2. 开启「阅后即焚」或到达销毁时间后，服务端执行<strong>零字节覆写并彻底物理擦除</strong>，绝不留存历史。
        </div>
      `;
    }
    if (kind === 'img') {
      return `
        <div class="alert-box">
          <strong>${viIcon('shield', 15)} 图片中转与隐私规范：</strong><br>
          1. 电脑端截图后可直接在本页按 <strong>Ctrl + V</strong> 快速粘贴图片，支持多图一键打包 ZIP 原图下载。<br>
          2. 到期或触发阅后自毁后，服务端自动对图像文件执行<strong>零覆写物理销毁</strong>。
        </div>
      `;
    }
    return `
      <div class="alert-box">
        <strong>${viIcon('alert', 15)} 资源与清理机制声明：</strong><br>
        1. 支持任意页面位置拖拽单个或多个文件上传，多文件支持提取端<strong>单文件下载或一键 ZIP 打包下载</strong>。<br>
        2. 上传自动生成 <strong>4 位数字提取码 + 手机扫码二维码</strong>；到期或达到提取次数上限后立即自动物理清理。
      </div>
    `;
  }

  window.ViRelay = { mount };
})();
