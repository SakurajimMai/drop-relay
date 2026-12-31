// Public Guest Feedback & Feature Suggestions Wall (/feedback)
(function () {
  const RECEIPT_STORAGE_KEY = 'droprelay_feedback_receipts_v1';

  const CATEGORY_META = {
    feature: { label: '功能建议', cls: 'feature', icon: 'sparkles' },
    bug: { label: '问题反馈', cls: 'bug', icon: 'alert' },
    ux: { label: '体验优化', cls: 'ux', icon: 'sliders' },
    other: { label: '其他留言', cls: 'other', icon: 'messageSquare' }
  };

  const STATUS_META = {
    pending: { label: '待处理', cls: 'pending', icon: 'clock' },
    replied: { label: '管理员已回复', cls: 'replied', icon: 'messageSquare' },
    adopted: { label: '已采纳', cls: 'adopted', icon: 'checkCircle' },
    closed: { label: '已归档', cls: 'closed', icon: 'folder' }
  };

  function getSavedReceipts() {
    try {
      const raw = JSON.parse(localStorage.getItem(RECEIPT_STORAGE_KEY) || '[]');
      if (!Array.isArray(raw)) return [];
      return raw.filter((x) => x && typeof x.id === 'string' && typeof x.token === 'string').slice(0, 30);
    } catch (_) {
      return [];
    }
  }

  function saveReceipt(id, token) {
    if (!id || !token) return;
    const list = getSavedReceipts().filter((x) => x.id !== id);
    list.unshift({ id, token, savedAt: Date.now() });
    try {
      localStorage.setItem(RECEIPT_STORAGE_KEY, JSON.stringify(list.slice(0, 30)));
    } catch (_) {}
  }

  function buildReceiptHeader() {
    return getSavedReceipts()
      .map((x) => `${x.id}:${x.token}`)
      .join(',');
  }

  function formatTime(iso) {
    if (!iso) return '-';
    const dt = new Date(iso);
    if (Number.isNaN(dt.getTime())) return String(iso);
    const pad = (n) => String(n).padStart(2, '0');
    return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`;
  }

  function mount(container) {
    let selectedCategory = 'feature';
    let filterStatus = ''; // '', 'adopted', 'replied', 'pending', 'mine'
    let filterCategory = '';
    let searchQuery = '';
    let currentPage = 1;
    const pageSize = 12;

    let maxChars = Number(ViApp.siteConfig.feedbackMaxChars || 1000);
    let feedbackEnabled = ViApp.siteConfig.feedbackEnabled !== false;
    let autoPublic = ViApp.siteConfig.feedbackAutoPublic !== false;
    let publicItems = [];
    let mineItems = [];
    let totalItems = 0;
    let stats = { total: 0, public: 0, pending: 0, replied: 0, adopted: 0, closed: 0 };
    let searchTimer = null;
    let unmounted = false;

    container.innerHTML = `
      <div class="fb-layout">
        <div class="card fb-hero-card">
          <div class="fb-hero-head">
            <div class="card-head">
              <div class="card-icon-badge" aria-hidden="true">${viIcon('messageSquare', 22)}</div>
              <div class="card-head-body">
                <h1 class="card-title"><span>游客反馈与功能建议</span></h1>
                <p class="card-subtitle">欢迎提出新功能许愿、使用问题或公益站点改进建议 · 优秀建议将被管理员标记为「已采纳」并公开回复</p>
              </div>
            </div>
            <div class="fb-stats-strip" id="fbHeroStats">
              <span class="fb-stat-pill"><span>公开建议</span> <strong id="fbStatTotal">0</strong></span>
              <span class="fb-stat-pill adopted">${viIcon('sparkles', 13)}<span>已采纳</span> <strong id="fbStatAdopted">0</strong></span>
              <span class="fb-stat-pill replied">${viIcon('messageSquare', 13)}<span>已回复</span> <strong id="fbStatReplied">0</strong></span>
            </div>
          </div>

          <div id="fbDisabledBanner" class="site-callout-banner maintenance" style="display: none; margin-top: 1rem;" role="status">
            <span class="site-callout-icon">${viIcon('alert', 17)}</span>
            <div class="site-callout-body">管理员当前已暂停接收新的游客反馈建议。</div>
          </div>

          <form id="fbSubmitForm" class="fb-submit-form" autocomplete="off">
            <div class="fb-cat-row">
              <span class="field-label">${viIcon('layers', 15)}<span>反馈类型</span></span>
              <div class="fb-cat-pills" id="fbCreateCatPills" role="group" aria-label="反馈类型">
                <button type="button" class="fb-cat-btn active" data-cat="feature" aria-pressed="true">${viIcon('sparkles', 14)}<span>功能建议</span></button>
                <button type="button" class="fb-cat-btn" data-cat="bug" aria-pressed="false">${viIcon('alert', 14)}<span>问题反馈</span></button>
                <button type="button" class="fb-cat-btn" data-cat="ux" aria-pressed="false">${viIcon('sliders', 14)}<span>体验优化</span></button>
                <button type="button" class="fb-cat-btn" data-cat="other" aria-pressed="false">${viIcon('messageSquare', 14)}<span>其他留言</span></button>
              </div>
            </div>

            <div class="settings-grid" style="margin-top: 0.75rem;">
              <div class="field-block">
                <label class="field-label" for="fbNicknameInput">${viIcon('users', 14)}<span>您的称呼（选填）</span></label>
                <input type="text" id="fbNicknameInput" class="vi-input" maxlength="32" placeholder="留空默认显示为「匿名游客」">
              </div>
              <div class="field-block">
                <label class="field-label" for="fbContactInput">
                  ${viIcon('lock', 14)}
                  <span>联系方式（选填 · 仅管理员可见）</span>
                </label>
                <input type="text" id="fbContactInput" class="vi-input" maxlength="120" placeholder="邮箱 / GitHub / 微信，绝不在前台公开展示">
              </div>
              <div class="field-block full">
                <label class="field-label" for="fbTitleInput">${viIcon('edit', 14)}<span>简要标题（选填）</span></label>
                <input type="text" id="fbTitleInput" class="vi-input" maxlength="80" placeholder="一句话概括建议主题，留空将自动提取正文首句">
              </div>
            </div>

            <div class="field-block full" style="margin-top: 0.75rem;">
              <div class="fb-textarea-head">
                <label class="field-label" for="fbContentInput">${viIcon('fileText', 14)}<span>详细建议或问题描述 *</span></label>
                <span class="fb-char-counter" id="fbCharCounter">0 / ${maxChars} 字符</span>
              </div>
              <textarea
                id="fbContentInput"
                class="vi-textarea fb-textarea"
                rows="4"
                placeholder="请描述您希望增加的功能场景、遇到的错误提示码（如 [FILE_TOO_LARGE]）或改进想法..."
                required
              ></textarea>
            </div>

            <div id="fbModerationHint" class="fb-moderation-note" style="display: none;" role="status">
              ${viIcon('shield', 14)}
              <span>当前站点已开启「先审后发」防垃圾保护：提交后您可立即在本机「我的提交」查看管理员回复与采纳进度，审核通过后将展示到公开墙。</span>
            </div>

            <div id="fbSubmitErrorMount"></div>

            <div class="fb-submit-foot">
              <span class="fb-privacy-tip">${viIcon('shield', 14)}<span>严格隐私保护：您的 IP 与选填联系方式仅后台管理员可见</span></span>
              <button type="submit" class="btn-primary-wide fb-submit-btn" id="fbSubmitBtn">
                ${viIcon('send', 17)}<span>提交反馈建议</span>
              </button>
            </div>
          </form>
        </div>

        <div class="card fb-wall-card">
          <div class="fb-wall-toolbar">
            <div class="fb-filter-tabs" id="fbStatusTabs" role="group" aria-label="按反馈处理状态筛选">
              <button type="button" class="fb-tab-pill active" data-fb-status="" aria-pressed="true">全部公开</button>
              <button type="button" class="fb-tab-pill adopted" data-fb-status="adopted" aria-pressed="false">${viIcon('sparkles', 13)}<span>已采纳</span></button>
              <button type="button" class="fb-tab-pill" data-fb-status="replied" aria-pressed="false">已回复</button>
              <button type="button" class="fb-tab-pill" data-fb-status="pending" aria-pressed="false">待处理</button>
              <button type="button" class="fb-tab-pill mine" data-fb-status="mine" id="fbMineTabBtn" aria-pressed="false" style="display: none;">我的提交 (<span id="fbMineCount">0</span>)</button>
            </div>

            <div class="fb-search-row">
              <select id="fbFilterCatSelect" class="vi-select fb-cat-select" aria-label="按反馈分类筛选">
                <option value="">全部分类</option>
                <option value="feature">功能建议</option>
                <option value="bug">问题反馈</option>
                <option value="ux">体验优化</option>
                <option value="other">其他留言</option>
              </select>
              <div class="fb-search-box">
                <input type="text" id="fbSearchInput" class="vi-input" maxlength="60" placeholder="搜索建议标题、内容或管理员回复..." aria-label="搜索建议标题、内容或管理员回复...">
              </div>
              <button type="button" class="chip-btn" id="fbRefreshBtn">${viIcon('refresh', 14)}<span>刷新</span></button>
            </div>
          </div>

          <div id="fbListMount" class="fb-list-stack">
            <div class="fb-empty-box">正在加载反馈建议列表...</div>
          </div>

          <div id="fbPaginationMount" class="fb-pagination"></div>
        </div>
      </div>
    `;

    function renderSubmitError(data) {
      const el = document.getElementById('fbSubmitErrorMount');
      if (!el) return;
      if (!data) {
        el.innerHTML = '';
        return;
      }
      const code = String(data.error_code || 'ERROR').trim();
      const msg = String(data.error || '提交失败').trim();
      const hint = String(data.hint || '').trim();
      el.innerHTML = `
        <div class="api-error-card" role="alert" style="margin-top: 0.75rem;">
          <div class="api-error-top">
            <span class="api-error-icon">${viIcon('alert', 16)}</span>
            <strong class="api-error-msg">${ViApp.escapeHtml(msg)}</strong>
            <code class="error-code-pill" data-no-i18n="1">${ViApp.escapeHtml(code)}</code>
          </div>
          ${hint ? `<div class="api-error-hint">${ViApp.escapeHtml(hint)}</div>` : ''}
        </div>
      `;
    }

    function updateCharCounter() {
      const ta = document.getElementById('fbContentInput');
      const counter = document.getElementById('fbCharCounter');
      if (!ta || !counter) return;
      const count = Array.from(ta.value).length;
      counter.textContent = `${count} / ${maxChars} 字符`;
      counter.classList.toggle('over', count > maxChars);
    }

    function syncHeaderAndModeUI() {
      const formEl = document.getElementById('fbSubmitForm');
      const disEl = document.getElementById('fbDisabledBanner');
      const modHint = document.getElementById('fbModerationHint');
      if (formEl) formEl.style.display = feedbackEnabled ? 'block' : 'none';
      if (disEl) disEl.style.display = feedbackEnabled ? 'none' : 'flex';
      if (modHint) modHint.style.display = !autoPublic && feedbackEnabled ? 'flex' : 'none';

      const stTotal = document.getElementById('fbStatTotal');
      const stAdopted = document.getElementById('fbStatAdopted');
      const stReplied = document.getElementById('fbStatReplied');
      if (stTotal) stTotal.textContent = String(stats.public || stats.total || 0);
      if (stAdopted) stAdopted.textContent = String(stats.adopted || 0);
      if (stReplied) stReplied.textContent = String((stats.replied || 0) + (stats.adopted || 0));

      const mineBtn = document.getElementById('fbMineTabBtn');
      const mineCnt = document.getElementById('fbMineCount');
      if (mineBtn && mineCnt) {
        mineCnt.textContent = String(mineItems.length);
        mineBtn.style.display = mineItems.length > 0 ? 'inline-flex' : 'none';
      }
      updateCharCounter();
    }

    function renderFeedbackCard(it) {
      const cat = CATEGORY_META[it.category] || CATEGORY_META.other;
      const st = STATUS_META[it.status] || STATUS_META.pending;
      const isAdopted = it.status === 'adopted';

      return `
        <article class="fb-item-card ${isAdopted ? 'is-adopted' : ''}">
          <div class="fb-item-top">
            <div class="fb-item-badges">
              <span class="fb-status-badge ${st.cls}">${viIcon(st.icon, 13)}<span>${st.label}</span></span>
              <span class="fb-cat-tag ${cat.cls}">${viIcon(cat.icon, 12)}<span>${cat.label}</span></span>
              ${it.is_mine ? '<span class="fb-mine-tag">我的提交</span>' : ''}
              ${!it.is_public ? '<span class="fb-hidden-tag">待审核 · 仅本人可见</span>' : ''}
            </div>
            <span class="fb-item-meta-right">
              <span class="fb-user-text" data-no-i18n="1">${ViApp.escapeHtml(it.nickname || '匿名游客')}</span>
              <span>·</span>
              <span>${ViApp.escapeHtml(formatTime(it.created_at))}</span>
            </span>
          </div>

          <h3 class="fb-item-title fb-user-text" data-no-i18n="1">${ViApp.escapeHtml(it.title || '')}</h3>
          <div class="fb-item-body fb-user-text" data-no-i18n="1">${ViApp.escapeHtml(it.content || '')}</div>

          ${it.admin_reply ? `
            <div class="fb-admin-reply-box">
              <div class="fb-reply-head">
                <span class="fb-reply-author">${viIcon('shield', 14)}<span>管理员官方回复</span></span>
                ${it.replied_at ? `<span class="fb-reply-time">${ViApp.escapeHtml(formatTime(it.replied_at))}</span>` : ''}
              </div>
              <div class="fb-reply-content fb-user-text" data-no-i18n="1">${ViApp.escapeHtml(it.admin_reply)}</div>
            </div>
          ` : ''}
        </article>
      `;
    }

    function renderList() {
      const listMount = document.getElementById('fbListMount');
      const pageMount = document.getElementById('fbPaginationMount');
      if (!listMount || !pageMount) return;

      const showingMine = filterStatus === 'mine';
      let displayList = showingMine ? mineItems : publicItems;
      if (showingMine && filterCategory) {
        displayList = displayList.filter((x) => x.category === filterCategory);
      }
      if (showingMine && searchQuery) {
        const q = searchQuery.toLowerCase();
        displayList = displayList.filter((x) =>
          String(x.title || '').toLowerCase().includes(q) ||
          String(x.content || '').toLowerCase().includes(q) ||
          String(x.admin_reply || '').toLowerCase().includes(q)
        );
      }

      if (!displayList.length) {
        listMount.innerHTML = `
          <div class="fb-empty-box">
            <div class="fb-empty-icon">${viIcon('messageSquare', 28)}</div>
            <div class="fb-empty-title">${showingMine ? '本机暂无提交记录' : '暂无匹配的反馈建议'}</div>
            <div class="fb-empty-sub">${filterStatus || filterCategory || searchQuery ? '可尝试切换筛选标签或清空搜索词' : '欢迎在上方留下第一条改进建议，优秀点子将被采纳实现！'}</div>
          </div>
        `;
        pageMount.innerHTML = '';
        return;
      }

      listMount.innerHTML = displayList.map(renderFeedbackCard).join('');

      if (showingMine || totalItems <= pageSize) {
        pageMount.innerHTML = '';
        return;
      }

      const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
      pageMount.innerHTML = `
        <button type="button" class="chip-btn" id="fbPrevPageBtn" ${currentPage <= 1 ? 'disabled' : ''}>上一页</button>
        <span class="fb-page-info">第 ${currentPage} / ${totalPages} 页（共 ${totalItems} 条）</span>
        <button type="button" class="chip-btn" id="fbNextPageBtn" ${currentPage >= totalPages ? 'disabled' : ''}>下一页</button>
      `;
      const prev = document.getElementById('fbPrevPageBtn');
      const next = document.getElementById('fbNextPageBtn');
      if (prev) {
        prev.onclick = () => {
          if (currentPage > 1) {
            currentPage--;
            loadFeedback();
          }
        };
      }
      if (next) {
        next.onclick = () => {
          if (currentPage < totalPages) {
            currentPage++;
            loadFeedback();
          }
        };
      }
    }

    async function loadFeedback({ silent = true } = {}) {
      const params = new URLSearchParams({
        page: String(currentPage),
        page_size: String(pageSize)
      });
      if (filterStatus && filterStatus !== 'mine') params.set('status', filterStatus);
      if (filterCategory) params.set('category', filterCategory);
      if (searchQuery) params.set('q', searchQuery);

      try {
        const headers = {};
        const receiptHdr = buildReceiptHeader();
        if (receiptHdr) headers['X-Feedback-Receipts'] = receiptHdr;

        const res = await fetch(`/api/feedback?${params.toString()}`, {
          cache: 'no-store',
          headers
        });
        const data = await res.json();
        if (unmounted) return;
        if (!res.ok || !data.ok) {
          if (!silent) ViApp.toastApiError(data, '加载反馈列表失败');
          return;
        }

        feedbackEnabled = data.enabled !== false;
        autoPublic = data.auto_public !== false;
        if (typeof data.max_chars === 'number' && data.max_chars >= 50) {
          maxChars = data.max_chars;
        }
        publicItems = Array.isArray(data.items) ? data.items : [];
        mineItems = Array.isArray(data.mine) ? data.mine : [];
        totalItems = Number(data.total || 0);
        if (data.stats) stats = data.stats;

        syncHeaderAndModeUI();
        renderList();
      } catch (_) {
        if (!silent) ViApp.toast('网络请求异常，无法加载反馈列表', 'error');
      }
    }

    // Category selection for submission form
    container.querySelectorAll('#fbCreateCatPills [data-cat]').forEach((btn) => {
      btn.addEventListener('click', () => {
        selectedCategory = btn.getAttribute('data-cat') || 'feature';
        container.querySelectorAll('#fbCreateCatPills [data-cat]').forEach((b) => {
          const active = b === btn;
          b.classList.toggle('active', active);
          b.setAttribute('aria-pressed', String(active));
        });
      });
    });

    document.getElementById('fbContentInput').addEventListener('input', updateCharCounter);

    // Submit form handler
    document.getElementById('fbSubmitForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      renderSubmitError(null);

      const nickEl = document.getElementById('fbNicknameInput');
      const contactEl = document.getElementById('fbContactInput');
      const titleEl = document.getElementById('fbTitleInput');
      const contentEl = document.getElementById('fbContentInput');
      const btn = document.getElementById('fbSubmitBtn');

      const content = contentEl.value.trim();
      if (!content) {
        const errObj = { error_code: 'EMPTY_CONTENT', error: '反馈建议内容不能为空', hint: '请填写您的功能建议或问题详情' };
        renderSubmitError(errObj);
        ViApp.toastApiError(errObj);
        contentEl.focus();
        return;
      }
      const runeLen = Array.from(content).length;
      if (runeLen > maxChars) {
        const errObj = {
          error_code: 'FEEDBACK_TOO_LONG',
          error: `反馈内容超过上限（当前 ${runeLen} 字符，上限 ${maxChars} 字符）`,
          hint: '请精简反馈文字至允许字数范围内'
        };
        renderSubmitError(errObj);
        ViApp.toastApiError(errObj);
        contentEl.focus();
        return;
      }

      btn.disabled = true;
      try {
        const res = await fetch('/api/feedback', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            category: selectedCategory,
            nickname: nickEl.value.trim(),
            contact: contactEl.value.trim(),
            title: titleEl.value.trim(),
            content
          })
        });
        const data = await res.json();
        if (res.ok && data && data.ok) {
          if (data.item?.id && data.receipt_token) {
            saveReceipt(data.item.id, data.receipt_token);
          }
          titleEl.value = '';
          contentEl.value = '';
          updateCharCounter();
          ViApp.toast(data.message || '感谢您的反馈建议！', 'success');

          if (data.auto_public === false) {
            filterStatus = 'mine';
            container.querySelectorAll('#fbStatusTabs [data-fb-status]').forEach((t) => {
              const active = t.getAttribute('data-fb-status') === 'mine';
              t.classList.toggle('active', active);
              t.setAttribute('aria-pressed', String(active));
            });
          } else {
            currentPage = 1;
          }
          await loadFeedback({ silent: true });
        } else {
          renderSubmitError(data);
          ViApp.toastApiError(data, '提交反馈失败');
        }
      } catch (_) {
        ViApp.toast('网络通信异常，提交反馈失败', 'error');
      } finally {
        btn.disabled = false;
      }
    });

    // Status filter tabs
    container.querySelectorAll('#fbStatusTabs [data-fb-status]').forEach((tab) => {
      tab.addEventListener('click', () => {
        filterStatus = tab.getAttribute('data-fb-status') || '';
        currentPage = 1;
        container.querySelectorAll('#fbStatusTabs [data-fb-status]').forEach((t) => {
          const active = t === tab;
          t.classList.toggle('active', active);
          t.setAttribute('aria-pressed', String(active));
        });
        if (filterStatus === 'mine') {
          renderList();
        } else {
          loadFeedback({ silent: false });
        }
      });
    });

    document.getElementById('fbFilterCatSelect').addEventListener('change', (e) => {
      filterCategory = e.target.value || '';
      currentPage = 1;
      if (filterStatus === 'mine') renderList();
      else loadFeedback({ silent: false });
    });

    const searchInp = document.getElementById('fbSearchInput');
    searchInp.addEventListener('input', () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        searchQuery = searchInp.value.trim();
        currentPage = 1;
        if (filterStatus === 'mine') renderList();
        else loadFeedback({ silent: true });
      }, 280);
    });

    document.getElementById('fbRefreshBtn').addEventListener('click', () => {
      loadFeedback({ silent: false });
      ViApp.toast('已刷新反馈建议墙', 'info');
    });

    loadFeedback({ silent: true });

    return function cleanup() {
      unmounted = true;
      if (searchTimer) clearTimeout(searchTimer);
    };
  }

  window.ViFeedback = { mount };
})();
