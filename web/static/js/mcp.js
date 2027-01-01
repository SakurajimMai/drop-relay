// MCP Smart Integration Hub (/mcp-hub): Real-time status, 1-click endpoints, client JSON config generator
(function () {
  const CLIENT_TABS = [
    { id: 'kettu', label: 'Kettu' },
    { id: 'cursor', label: 'Cursor / Windsurf' },
    { id: 'claude', label: 'Claude Desktop' },
    { id: 'cherry', label: 'Cherry Studio / Cline' }
  ];

  function buildClientConfig(clientId, subMode, origin, rawToken, requireToken) {
    const streamUrl = `${origin}/mcp`;
    const sseUrl = `${origin}/mcp/sse`;
    const tok = String(rawToken || '').trim();
    const placeholderTok = window.ViI18n
      ? window.ViI18n.t('vtk_在此替换为你的访问令牌')
      : 'vtk_在此替换为你的访问令牌';
    const effectiveToken = tok || (requireToken ? placeholderTok : '');

    if (clientId === 'kettu') {
      const serverCfg = {
        type: 'streamableHttp',
        url: streamUrl
      };
      if (effectiveToken) {
        serverCfg.headers = {
          Authorization: `Bearer ${effectiveToken}`
        };
      }
      return JSON.stringify({ mcpServers: { 'drop-relay': serverCfg } }, null, 2);
    }

    if (clientId === 'cursor') {
      const serverCfg = {
        url: streamUrl
      };
      if (effectiveToken) {
        serverCfg.headers = {
          Authorization: `Bearer ${effectiveToken}`
        };
      }
      return JSON.stringify({ mcpServers: { 'drop-relay': serverCfg } }, null, 2);
    }

    if (clientId === 'claude') {
      if (subMode === 'stdio') {
        const args = ['-mcp-stdio', '-mcp-url', origin];
        const serverCfg = {
          command: '/usr/local/bin/drop-relay',
          args
        };
        if (effectiveToken) {
          serverCfg.env = {
            MCP_TOKEN: effectiveToken
          };
        }
        return JSON.stringify({ mcpServers: { 'drop-relay': serverCfg } }, null, 2);
      }
      // Claude Desktop HTTP / mcp-remote compatible config
      const remoteArgs = ['-y', 'mcp-remote', streamUrl];
      if (effectiveToken) {
        remoteArgs.push('--header', `Authorization: Bearer ${effectiveToken}`);
      }
      return JSON.stringify({
        mcpServers: {
          'drop-relay': {
            command: 'npx',
            args: remoteArgs
          }
        }
      }, null, 2);
    }

    // Cherry Studio & Cline
    if (subMode === 'sse') {
      const serverCfg = {
        type: 'sse',
        url: sseUrl
      };
      if (effectiveToken) {
        serverCfg.headers = {
          Authorization: `Bearer ${effectiveToken}`
        };
      }
      return JSON.stringify({ mcpServers: { 'drop-relay': serverCfg } }, null, 2);
    }
    const serverCfg = {
      type: 'streamableHttp',
      url: streamUrl
    };
    if (effectiveToken) {
      serverCfg.headers = {
        Authorization: `Bearer ${effectiveToken}`
      };
    }
    return JSON.stringify({ mcpServers: { 'drop-relay': serverCfg } }, null, 2);
  }

  const ViMCP = {
    mount(stage) {
      const esc = ViApp.escapeHtml;
      const origin = window.location.origin;
      const streamUrl = `${origin}/mcp`;
      const sseUrl = `${origin}/mcp/sse`;

      let activeClient = 'kettu';
      let claudeMode = 'stdio';
      let cherryMode = 'http';
      let tokenValue = '';
      let showToken = false;

      const wrapper = document.createElement('div');
      wrapper.className = 'mcp-hub-wrap';
      wrapper.innerHTML = `
        <div class="card mcp-hero-card">
          <div class="mcp-hero-top">
            <div class="card-head">
              <div class="card-icon-badge" aria-hidden="true">${viIcon('plug', 22)}</div>
              <div class="card-head-body">
                <h1 class="card-title mcp-title-left">
                  <span>MCP 接入</span>
                </h1>
              </div>
              ${ViApp.docsLink('mcp-hub', true)}
            </div>
            <div id="mcpLiveStatusMount" class="mcp-live-status-wrap" role="status" aria-live="polite"></div>
          </div>

          <!-- 双传输协议端点一键复制卡片 -->
          <div class="mcp-endpoints-grid">
            <div class="mcp-endpoint-box primary">
              <div class="mcp-ep-head">
                <span class="mcp-ep-label">
                  ${viIcon('bolt', 15)}
                  <span>Streamable HTTP</span>
                </span>
              </div>
              <div class="mcp-ep-url-row">
                <code class="mcp-ep-code" id="mcpStreamUrlText">${esc(streamUrl)}</code>
                <button type="button" class="chip-btn" id="btnCopyStreamUrl">
                  ${viIcon('copy', 13)}
                  <span>复制地址</span>
                </button>
              </div>
            </div>

            <div class="mcp-endpoint-box">
              <div class="mcp-ep-head">
                <span class="mcp-ep-label">
                  ${viIcon('wifi', 15)}
                  <span>HTTP + SSE</span>
                </span>
              </div>
              <div class="mcp-ep-url-row">
                <code class="mcp-ep-code" id="mcpSseUrlText">${esc(sseUrl)}</code>
                <button type="button" class="chip-btn" id="btnCopySseUrl">
                  ${viIcon('copy', 13)}
                  <span>复制地址</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- 可视化客户端配置生成器 -->
        <div class="card mcp-section-card">
          <div class="mcp-sec-header">
            <div>
              <h2 class="mcp-sec-title">
                ${viIcon('code', 20)}
                <span>客户端配置</span>
              </h2>
            </div>
          </div>

          <!-- 访问令牌动态注入栏 -->
          <div class="mcp-token-bar">
            <label class="field-label" for="mcpGenTokenInput">
              ${viIcon('key', 15)}
              <span>Bearer Token</span>
              <span id="mcpTokenReqTag" class="mcp-req-pill">可选</span>
            </label>
            <div class="mcp-token-input-row">
              <div class="mcp-token-field-wrap">
                <input
                  type="password"
                  id="mcpGenTokenInput"
                  class="vi-input mcp-mono-input"
                  placeholder="vtk_…"
                  autocomplete="off"
                >
                <button type="button" class="mcp-eye-btn" id="btnToggleMcpTokEye" aria-label="显示或隐藏令牌">
                  ${viIcon('eye', 16)}
                </button>
              </div>
              <button type="button" class="btn-outline mcp-clear-tok-btn" id="btnClearMcpTok" style="display: none;">清空</button>
            </div>
          </div>

          <!-- 客户端切换页签 -->
          <div class="mcp-client-tabs" id="mcpClientTabs" role="tablist" aria-label="AI 客户端选择">
            ${CLIENT_TABS.map((t) => `
              <button type="button" class="mcp-client-tab ${t.id === activeClient ? 'active' : ''}" data-client-tab="${esc(t.id)}" role="tab" aria-selected="${t.id === activeClient ? 'true' : 'false'}">
                <span>${esc(t.label)}</span>
              </button>
            `).join('')}
          </div>

          <div class="mcp-submode-pills" id="mcpSubmodeMount"></div>

          <!-- 代码预览与一键复制 -->
          <div class="mcp-code-box" role="tabpanel">
            <div class="mcp-code-toolbar">
              <span class="mcp-code-lang" id="mcpCodeFilename">mcpServers JSON</span>
              <button type="button" class="chip-btn mcp-copy-cfg-btn" id="btnCopyGeneratedJson">
                ${viIcon('copy', 14)}
                <span>复制 JSON</span>
              </button>
            </div>
            <pre class="mcp-code-pre"><code id="mcpGeneratedCode"></code></pre>
          </div>
        </div>
      `;

      stage.innerHTML = '';
      stage.appendChild(wrapper);

      function renderStatus() {
        const enabled = ViApp.siteConfig.mcpEnabled !== false;
        const reqTok = Boolean(ViApp.siteConfig.mcpRequireToken);
        const mount = wrapper.querySelector('#mcpLiveStatusMount');
        const reqTag = wrapper.querySelector('#mcpTokenReqTag');
        if (!mount || !reqTag) return;

        if (!enabled) {
          mount.innerHTML = `
            <span class="vi-badge warn mcp-status-pill">
              ${viIcon('alert', 14)}
              <span>服务已暂停</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill closed';
          reqTag.textContent = '服务已暂停';
        } else if (reqTok) {
          mount.innerHTML = `
            <span class="vi-badge mcp-status-pill auth">
              ${viIcon('lock', 14)}
              <span>需令牌</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill required';
          reqTag.textContent = '必填';
        } else {
          mount.innerHTML = `
            <span class="vi-badge ok mcp-status-pill">
              ${viIcon('checkCircle', 14)}
              <span>免密</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill';
          reqTag.textContent = '可选';
        }
      }

      function renderGenerator() {
        const subMount = wrapper.querySelector('#mcpSubmodeMount');
        const fileEl = wrapper.querySelector('#mcpCodeFilename');
        const codeEl = wrapper.querySelector('#mcpGeneratedCode');

        wrapper.querySelectorAll('[data-client-tab]').forEach((btn) => {
          const selected = btn.getAttribute('data-client-tab') === activeClient;
          btn.classList.toggle('active', selected);
          btn.setAttribute('aria-selected', String(selected));
        });

        if (activeClient === 'claude') {
          subMount.innerHTML = `
            <button type="button" class="mcp-sub-btn ${claudeMode === 'stdio' ? 'active' : ''}" data-claude-mode="stdio">Stdio</button>
            <button type="button" class="mcp-sub-btn ${claudeMode === 'http' ? 'active' : ''}" data-claude-mode="http">Streamable HTTP</button>
          `;
          subMount.querySelectorAll('[data-claude-mode]').forEach((b) => {
            b.onclick = () => {
              claudeMode = b.getAttribute('data-claude-mode');
              renderGenerator();
            };
          });
          fileEl.textContent = 'claude_desktop_config.json';
        } else if (activeClient === 'cherry') {
          subMount.innerHTML = `
            <button type="button" class="mcp-sub-btn ${cherryMode === 'http' ? 'active' : ''}" data-cherry-mode="http">Streamable HTTP</button>
            <button type="button" class="mcp-sub-btn ${cherryMode === 'sse' ? 'active' : ''}" data-cherry-mode="sse">SSE</button>
          `;
          subMount.querySelectorAll('[data-cherry-mode]').forEach((b) => {
            b.onclick = () => {
              cherryMode = b.getAttribute('data-cherry-mode');
              renderGenerator();
            };
          });
          fileEl.textContent = 'Cherry Studio / Cline';
        } else {
          subMount.innerHTML = '';
          fileEl.textContent = activeClient === 'kettu' ? 'Kettu MCP' : '~/.cursor/mcp.json';
        }

        const subMode = activeClient === 'claude' ? claudeMode : cherryMode;
        const jsonText = buildClientConfig(
          activeClient,
          subMode,
          origin,
          tokenValue,
          Boolean(ViApp.siteConfig.mcpRequireToken)
        );
        codeEl.textContent = jsonText;
      }

      // Bind events
      wrapper.querySelector('#btnCopyStreamUrl').addEventListener('click', () => {
        ViApp.copyText(streamUrl, 'Streamable HTTP 接入地址已复制');
      });
      wrapper.querySelector('#btnCopySseUrl').addEventListener('click', () => {
        ViApp.copyText(sseUrl, 'SSE 兼容接入地址已复制');
      });

      const tokInput = wrapper.querySelector('#mcpGenTokenInput');
      const clearBtn = wrapper.querySelector('#btnClearMcpTok');
      const eyeBtn = wrapper.querySelector('#btnToggleMcpTokEye');

      tokInput.addEventListener('input', () => {
        tokenValue = tokInput.value.trim();
        clearBtn.style.display = tokInput.value ? 'inline-flex' : 'none';
        renderGenerator();
      });

      clearBtn.addEventListener('click', () => {
        tokInput.value = '';
        tokenValue = '';
        clearBtn.style.display = 'none';
        renderGenerator();
        tokInput.focus();
      });

      eyeBtn.addEventListener('click', () => {
        showToken = !showToken;
        tokInput.type = showToken ? 'text' : 'password';
        eyeBtn.innerHTML = viIcon(showToken ? 'eyeOff' : 'eye', 16);
      });

      wrapper.querySelectorAll('[data-client-tab]').forEach((btn) => {
        btn.addEventListener('click', () => {
          activeClient = btn.getAttribute('data-client-tab');
          renderGenerator();
        });
      });

      wrapper.querySelector('#btnCopyGeneratedJson').addEventListener('click', () => {
        const text = wrapper.querySelector('#mcpGeneratedCode').textContent;
        ViApp.copyText(text, 'MCP 客户端 JSON 配置已复制到剪贴板');
      });

      const onStatsUpdated = () => {
        renderStatus();
        renderGenerator();
      };
      const onLangChanged = () => {
        renderGenerator();
      };
      window.addEventListener('vi-stats-updated', onStatsUpdated);
      window.addEventListener('vi-lang-changed', onLangChanged);

      renderStatus();
      renderGenerator();

      return () => {
        window.removeEventListener('vi-stats-updated', onStatsUpdated);
        window.removeEventListener('vi-lang-changed', onLangChanged);
      };
    }
  };

  window.ViMCP = ViMCP;
})();
