// MCP Smart Integration Hub (/mcp-hub): Real-time status, 1-click endpoints, client JSON config generator & tools reference
(function () {
  const CLIENT_TABS = [
    {
      id: 'kettu',
      label: 'Kettu',
      badge: 'Streamable HTTP',
      hint: '在 Kettu 的 MCP Servers 配置中添加 drop-relay（推荐原生 Streamable HTTP 传输协议，零本地依赖开箱即用）：'
    },
    {
      id: 'cursor',
      label: 'Cursor / Windsurf',
      badge: 'mcp.json',
      hint: '写入 ~/.cursor/mcp.json（或项目 .cursor/mcp.json）及 Windsurf ~/.codeium/windsurf/mcp_config.json：'
    },
    {
      id: 'claude',
      label: 'Claude Desktop (HTTP 与 Stdio)',
      badge: '双模式',
      hint: '支持原生远程 HTTP 模式与本地 ./drop-relay -mcp-stdio 子进程模式（Stdio 模式额外支持读取客户端本地文件 local_path 直传中转站）：'
    },
    {
      id: 'cherry',
      label: 'Cherry Studio & Cline',
      badge: 'HTTP / SSE',
      hint: '适用于 Cherry Studio、Cline、Roo Code 等客户端的 Streamable HTTP 与传统 SSE 兼容配置：'
    }
  ];

  const BUILTIN_TOOLS = [
    {
      name: 'relay_create_text',
      icon: 'terminal',
      tag: '文本便签创建',
      desc: '创建临时文本、代码片段、配置或密钥便签，底层字节级无损存储，返回 4 位提取码、直达分享链接、二维码与 manage_token。',
      params: [
        { name: 'content', req: true, note: '文本或代码内容' },
        { name: 'title', req: false, note: '标题备注' },
        { name: 'ttl_seconds', req: false, note: '有效秒数' },
        { name: 'burn_after_read', req: false, note: '阅后即焚' },
        { name: 'max_downloads', req: false, note: '提取次数上限' },
        { name: 'password', req: false, note: '访问保护密码' }
      ]
    },
    {
      name: 'relay_extract_text',
      icon: 'fileText',
      tag: '文本提取',
      desc: '按 4 位数字提取码提取文本中转原文，返回完整内容、剩余有效期与是否已触发阅后即焚销毁。',
      params: [
        { name: 'code', req: true, note: '4 位数字提取码' },
        { name: 'password', req: false, note: '访问密码' },
        { name: 'token', req: false, note: 'manage_token 免密提取' }
      ]
    },
    {
      name: 'relay_upload_file',
      icon: 'cloudUpload',
      tag: '多文件 / 图片上传',
      desc: '批量上传文件 (kind=pan) 或图片画廊 (kind=img)，返回 4 位提取码、分享链接、ZIP 打包直链、各文件 SHA-256 与二维码。本地 -mcp-stdio 模式额外支持 local_path 直传客户端本地文件。',
      params: [
        { name: 'files', req: true, note: 'filename + text_content / content_base64（Stdio 支持 local_path）' },
        { name: 'kind', req: false, note: 'pan | img' },
        { name: 'title', req: false, note: '批次标题' },
        { name: 'ttl_seconds', req: false, note: '有效秒数' },
        { name: 'burn_after_read', req: false, note: '阅后即焚' },
        { name: 'max_downloads', req: false, note: '最大下载次数' },
        { name: 'password', req: false, note: '访问密码' }
      ]
    },
    {
      name: 'relay_inspect',
      icon: 'search',
      tag: '无损元数据检视',
      desc: '不消耗下载次数或阅后即焚配额，安全查看 4 位提取码的类型、剩余时间与文件清单（支持传入 password 解锁受保护文件列表）。',
      params: [
        { name: 'code', req: true, note: '4 位数字提取码' },
        { name: 'password', req: false, note: '解锁文件清单密码' },
        { name: 'token', req: false, note: 'manage_token 或访问令牌' }
      ]
    },
    {
      name: 'relay_download_file',
      icon: 'download',
      tag: '智能内容读取',
      desc: '读取中转文件内容：文本/代码文件（≤5MB）直接返回 UTF-8 文本块；图片（≤5MB）直接返回 MCP image 视觉块；大文件或二进制压缩包不误焚并返回直链与 ZIP 下载地址。',
      params: [
        { name: 'code', req: true, note: '4 位数字提取码' },
        { name: 'file_id', req: false, note: '文件 ID 或文件名（默认首个）' },
        { name: 'password', req: false, note: '访问密码' },
        { name: 'token', req: false, note: '访问令牌' }
      ]
    },
    {
      name: 'relay_destroy',
      icon: 'trash',
      tag: '提前物理销毁',
      desc: '按 4 位提取码立即对本地或云端存储对象执行物理擦除销毁，防止敏感临时数据继续驻留。',
      params: [
        { name: 'code', req: true, note: '4 位数字提取码' },
        { name: 'password', req: false, note: '访问密码' },
        { name: 'token', req: false, note: '创建时的 manage_token' }
      ]
    },
    {
      name: 'relay_server_status',
      icon: 'activity',
      tag: '节点配额查询',
      desc: '实时查询中转站上传开放状态、当前生效存储引擎、单文件/批次体积上限及各中转池容量水位。',
      params: []
    }
  ];

  const PROMPT_EXAMPLES = [
    {
      badge: '阅后即焚便签',
      prompt: '帮我把这段配置存到 DropRelay 中转站，设成阅后即焚、有效期 30 分钟，并给我 4 位提取码和二维码链接。'
    },
    {
      badge: '多文件打包分享',
      prompt: '把刚才生成的 docker-compose.yml 和 .env.example 上传到 DropRelay 文件中转站，设置提取密码 8899，给我 4 位提取码和 ZIP 下载直链。'
    },
    {
      badge: '提取码智能读取',
      prompt: '帮我查看 DropRelay 中转站提取码 4826 里的内容，如果是报错日志或代码文件请直接读出来帮我分析原因。'
    },
    {
      badge: '本地文件直传 (Stdio)',
      prompt: '用 DropRelay 把我本地 ./README.md 上传到中转站，限制最多下载 3 次，把 4 位提取码和分享链接发给我。'
    }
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
                  <span>MCP 智能接入中心</span>
                </h1>
                <p class="card-subtitle mcp-subtitle-left">
                  内置标准 Model Context Protocol (Streamable HTTP + SSE + CLI Stdio)，让 AI 助手一句话完成文件/代码暂存、4 位提取码分发与跨设备提取。
                </p>
              </div>
            </div>
            <div id="mcpLiveStatusMount" class="mcp-live-status-wrap" role="status" aria-live="polite"></div>
          </div>

          <!-- 双传输协议端点一键复制卡片 -->
          <div class="mcp-endpoints-grid">
            <div class="mcp-endpoint-box primary">
              <div class="mcp-ep-head">
                <span class="mcp-ep-label">
                  ${viIcon('bolt', 15)}
                  <span>Streamable HTTP 主端点（推荐）</span>
                </span>
                <span class="mcp-proto-tag">MCP 2025-03-26</span>
              </div>
              <div class="mcp-ep-url-row">
                <code class="mcp-ep-code" id="mcpStreamUrlText">${esc(streamUrl)}</code>
                <button type="button" class="chip-btn" id="btnCopyStreamUrl">
                  ${viIcon('copy', 13)}
                  <span>复制地址</span>
                </button>
              </div>
              <div class="mcp-ep-foot">支持单端点 <code>POST / GET / DELETE /mcp</code> 与 <code>Mcp-Session-Id</code> 会话管理，适配 Kettu、Cursor、Windsurf、Cline 等现代客户端。</div>
            </div>

            <div class="mcp-endpoint-box">
              <div class="mcp-ep-head">
                <span class="mcp-ep-label">
                  ${viIcon('wifi', 15)}
                  <span>HTTP + SSE 兼容端点</span>
                </span>
                <span class="mcp-proto-tag">MCP 2024-11-05</span>
              </div>
              <div class="mcp-ep-url-row">
                <code class="mcp-ep-code" id="mcpSseUrlText">${esc(sseUrl)}</code>
                <button type="button" class="chip-btn" id="btnCopySseUrl">
                  ${viIcon('copy', 13)}
                  <span>复制地址</span>
                </button>
              </div>
              <div class="mcp-ep-foot">传统双通道 SSE 兼容模式，连接后自动下发 <code>/mcp/messages?sessionId=...</code> 消息通道。</div>
            </div>
          </div>
        </div>

        <!-- 可视化客户端配置生成器 -->
        <div class="card mcp-section-card">
          <div class="mcp-sec-header">
            <div>
              <h2 class="mcp-sec-title">
                ${viIcon('code', 20)}
                <span>可视化客户端配置生成器</span>
              </h2>
              <p class="mcp-sec-desc">选择你使用的 AI 客户端，可选填入 MCP 访问令牌后自动生成对应 JSON 配置并一键复制。</p>
            </div>
          </div>

          <!-- 访问令牌动态注入栏 -->
          <div class="mcp-token-bar">
            <label class="field-label" for="mcpGenTokenInput">
              ${viIcon('key', 15)}
              <span>MCP 访问令牌（Bearer Token）</span>
              <span id="mcpTokenReqTag" class="mcp-req-pill">免密可选</span>
            </label>
            <div class="mcp-token-input-row">
              <div class="mcp-token-field-wrap">
                <input
                  type="password"
                  id="mcpGenTokenInput"
                  class="vi-input mcp-mono-input"
                  placeholder="输入管理员签发的 vtk_... 访问令牌（仅本地在浏览器内存拼装 JSON，不会上传）"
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
                <span class="mcp-tab-mini-badge">${esc(t.badge)}</span>
              </button>
            `).join('')}
          </div>

          <!-- 子模式切换与说明 -->
          <div class="mcp-config-subbar">
            <div class="mcp-client-hint" id="mcpClientHint"></div>
            <div class="mcp-submode-pills" id="mcpSubmodeMount"></div>
          </div>

          <!-- 代码预览与一键复制 -->
          <div class="mcp-code-box" role="tabpanel">
            <div class="mcp-code-toolbar">
              <span class="mcp-code-lang" id="mcpCodeFilename">mcpServers JSON</span>
              <button type="button" class="chip-btn mcp-copy-cfg-btn" id="btnCopyGeneratedJson">
                ${viIcon('copy', 14)}
                <span>一键复制 JSON 配置</span>
              </button>
            </div>
            <pre class="mcp-code-pre"><code id="mcpGeneratedCode"></code></pre>
          </div>
        </div>

        <!-- 自然语言对话示例 -->
        <div class="card mcp-section-card">
          <div class="mcp-sec-header">
            <div>
              <h2 class="mcp-sec-title">
                ${viIcon('sparkles', 20)}
                <span>自然语言对话示例（点击即可复制提问）</span>
              </h2>
              <p class="mcp-sec-desc">接入完成后，无需记忆任何命令参数，直接在对话框中用自然语言吩咐 AI 即可调用中转站。</p>
            </div>
          </div>

          <div class="mcp-prompts-grid" id="mcpPromptsGrid">
            ${PROMPT_EXAMPLES.map((ex, idx) => `
              <button type="button" class="mcp-prompt-card" data-prompt-idx="${idx}" title="点击复制此对话示例">
                <div class="mcp-prompt-top">
                  <span class="mcp-prompt-badge">${viIcon('messageSquare', 12)}<span>${esc(ex.badge)}</span></span>
                  <span class="mcp-prompt-copy">${viIcon('copy', 13)}<span>复制话术</span></span>
                </div>
                <div class="mcp-prompt-text">“${esc(ex.prompt)}”</div>
              </button>
            `).join('')}
          </div>
        </div>

        <!-- 内置 7 大 MCP 工具与资源清单 -->
        <div class="card mcp-section-card">
          <div class="mcp-sec-header">
            <div>
              <h2 class="mcp-sec-title">
                ${viIcon('layers', 20)}
                <span>内置 MCP 工具、资源与提示词清单</span>
              </h2>
              <p class="mcp-sec-desc">共内置 7 个核心中转工具、2 类实时资源 URI 与 2 套快捷提示词模板，受全局维护模式与审计日志保护。</p>
            </div>
          </div>

          <div class="mcp-tools-grid">
            ${BUILTIN_TOOLS.map((tool) => `
              <div class="mcp-tool-card">
                <div class="mcp-tool-head">
                  <div class="mcp-tool-name-wrap">
                    <span class="mcp-tool-icon">${viIcon(tool.icon, 16)}</span>
                    <code class="mcp-tool-name">${esc(tool.name)}</code>
                  </div>
                  <span class="mcp-tool-tag">${esc(tool.tag)}</span>
                </div>
                <p class="mcp-tool-desc">${esc(tool.desc)}</p>
                <div class="mcp-tool-params">
                  ${tool.params.length === 0
                    ? '<span class="mcp-param-chip">无必填参数</span>'
                    : tool.params.map((p) => `
                        <span class="mcp-param-chip ${p.req ? 'req' : ''}" title="${esc(p.note)}">
                          <code>${esc(p.name)}</code>
                          <span>${p.req ? '必填' : '可选'} · ${esc(p.note)}</span>
                        </span>
                      `).join('')}
                </div>
              </div>
            `).join('')}
          </div>

          <div class="mcp-resources-strip">
            <div class="mcp-res-block">
              <div class="mcp-res-title">${viIcon('database', 15)}<span>MCP Resources（资源读取）</span></div>
              <div class="mcp-res-items">
                <div><code>drop-relay://status</code> — 节点实时配额、存储引擎与上传状态 JSON</div>
                <div><code>drop-relay://relay/{code}</code> — 按 4 位提取码无损读取公开中转项元数据</div>
              </div>
            </div>
            <div class="mcp-res-block">
              <div class="mcp-res-title">${viIcon('terminal', 15)}<span>MCP Prompts（快捷模板）</span></div>
              <div class="mcp-res-items">
                <div><code>share-code-or-text</code> — 一键将代码或配置存入中转站并生成提取码</div>
                <div><code>extract-by-code</code> — 按 4 位提取码自动检视类型并提取内容</div>
              </div>
            </div>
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
              <span>MCP 服务已关闭（需管理员在后台控制台开启）</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill closed';
          reqTag.textContent = '服务已暂停';
        } else if (reqTok) {
          mount.innerHTML = `
            <span class="vi-badge mcp-status-pill auth">
              ${viIcon('lock', 14)}
              <span>运行中 · 需 Bearer Token 鉴权</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill required';
          reqTag.textContent = '当前站点必填';
        } else {
          mount.innerHTML = `
            <span class="vi-badge ok mcp-status-pill">
              ${viIcon('checkCircle', 14)}
              <span>运行中 · 免密开箱即用</span>
            </span>
          `;
          reqTag.className = 'mcp-req-pill';
          reqTag.textContent = '当前免密（可选填入）';
        }
      }

      function renderGenerator() {
        const tabMeta = CLIENT_TABS.find((t) => t.id === activeClient) || CLIENT_TABS[0];
        const hintEl = wrapper.querySelector('#mcpClientHint');
        const subMount = wrapper.querySelector('#mcpSubmodeMount');
        const fileEl = wrapper.querySelector('#mcpCodeFilename');
        const codeEl = wrapper.querySelector('#mcpGeneratedCode');

        wrapper.querySelectorAll('[data-client-tab]').forEach((btn) => {
          const selected = btn.getAttribute('data-client-tab') === activeClient;
          btn.classList.toggle('active', selected);
          btn.setAttribute('aria-selected', String(selected));
        });

        hintEl.textContent = tabMeta.hint;

        if (activeClient === 'claude') {
          subMount.innerHTML = `
            <button type="button" class="mcp-sub-btn ${claudeMode === 'stdio' ? 'active' : ''}" data-claude-mode="stdio">本地 CLI Stdio（支持本地文件上传）</button>
            <button type="button" class="mcp-sub-btn ${claudeMode === 'http' ? 'active' : ''}" data-claude-mode="http">远程 Streamable HTTP</button>
          `;
          subMount.querySelectorAll('[data-claude-mode]').forEach((b) => {
            b.onclick = () => {
              claudeMode = b.getAttribute('data-claude-mode');
              renderGenerator();
            };
          });
          fileEl.textContent = claudeMode === 'stdio'
            ? 'claude_desktop_config.json (CLI -mcp-stdio)'
            : 'claude_desktop_config.json (Streamable HTTP)';
        } else if (activeClient === 'cherry') {
          subMount.innerHTML = `
            <button type="button" class="mcp-sub-btn ${cherryMode === 'http' ? 'active' : ''}" data-cherry-mode="http">Streamable HTTP (/mcp)</button>
            <button type="button" class="mcp-sub-btn ${cherryMode === 'sse' ? 'active' : ''}" data-cherry-mode="sse">传统 SSE 兼容 (/mcp/sse)</button>
          `;
          subMount.querySelectorAll('[data-cherry-mode]').forEach((b) => {
            b.onclick = () => {
              cherryMode = b.getAttribute('data-cherry-mode');
              renderGenerator();
            };
          });
          fileEl.textContent = cherryMode === 'sse'
            ? 'Cherry Studio / Cline (SSE 兼容模式)'
            : 'Cherry Studio / Cline (Streamable HTTP)';
        } else {
          subMount.innerHTML = '';
          fileEl.textContent = activeClient === 'kettu' ? 'Kettu MCP 配置 (JSON)' : '~/.cursor/mcp.json';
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

      wrapper.querySelectorAll('[data-prompt-idx]').forEach((card) => {
        card.addEventListener('click', () => {
          const idx = Number(card.getAttribute('data-prompt-idx'));
          const item = PROMPT_EXAMPLES[idx];
          if (item) {
            const localizedPrompt = window.ViI18n ? window.ViI18n.t(item.prompt) : item.prompt;
            ViApp.copyText(localizedPrompt, '对话示例已复制，可直接粘贴发送给 AI 助手');
          }
        });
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
