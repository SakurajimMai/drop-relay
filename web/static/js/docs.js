// /docs uses the same live translations and theme as the other public routes.
(function () {
  const sections = [
    {
      id: 'pan', icon: 'folder', title: '文件中转',
      paragraphs: [
        '拖入任意格式的文件，或选择整个文件夹。展开「上传限制」可查看当前的大小、数量和 IP 配额。',
        '大文件会自动分片上传。中断后，在同一浏览器重新选择原文件，匹配到进度后即可续传。',
        '接收方可下载单个文件，或勾选多个文件打包为 ZIP。仅可提取一次时，建议一次下载全部。'
      ]
    },
    {
      id: 'img', icon: 'images', title: '图片中转',
      paragraphs: [
        '拖入多张图片，或用 Ctrl+V 粘贴截图。提取后可逐张预览、保存原图，或打包下载。'
      ]
    },
    {
      id: 'txt', icon: 'terminal', title: '文本中转',
      paragraphs: [
        '粘贴文本或代码，换行和缩进会保留。接收方可复制全文或下载 .txt 文件。'
      ]
    },
    {
      id: 'security', icon: 'shield', title: '提取与安全',
      paragraphs: [
        '选好有效期并上传，分享提取码、链接或二维码。接收方可在侧栏输入 4 位或 6 位提取码，也可直接粘贴完整链接。',
        '到期或用完提取次数后，内容会自动清理。开启阅后即焚后只能提取一次。清空本机记录不会删除服务器上的内容。',
        '设置访问密码后，请单独告知接收方。开启端到端加密时，浏览器会在上传前加密内容。请保存含 #key 的完整链接或密钥，丢失后无法恢复。'
      ]
    },
    {
      id: 'p2p', icon: 'bolt', title: '设备互传',
      paragraphs: [
        '两台设备都打开设备互传，扫码或输入对方的 6 位 ID。双方都开启同网自动发现时，可在同一网络下自动配对。',
        '选择设备可单独发送，群发会发给所有已连接设备。可拖入文件或粘贴截图。若对方开启了接收确认，需等待对方接受。',
        '优先使用 WebRTC 直连，无法直连时可经服务器转发。手机锁屏可能导致传输暂停，亮屏后请返回原页面等待重连。'
      ]
    },
    {
      id: 'mcp-hub', icon: 'plug', title: 'MCP 接入',
      paragraphs: [
        '选择客户端和传输方式，按站点要求填写令牌，再复制生成的 JSON 到客户端。配置可能包含令牌，请勿公开。',
        '通常选择 Streamable HTTP（/mcp）。旧客户端可用 SSE（/mcp/sse）。只有本地 Stdio 模式支持通过 local_path 上传本机文件。'
      ]
    },
    {
      id: 'feedback', icon: 'messageSquare', title: '意见反馈',
      paragraphs: [
        '选择类型并描述问题。标题、称呼和正文可能公开，联系方式和 IP 仅管理员可见。请用提交时的浏览器在「我的提交」查看进度。'
      ]
    }
  ];

  const BUILTIN_TOOLS = [
    {
      name: 'relay_create_text',
      icon: 'terminal',
      tag: '文本便签创建',
      desc: '创建临时文本、代码片段、配置或密钥便签，底层字节级无损存储，返回提取码、直达分享链接、二维码与 manage_token。',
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
      desc: '按提取码提取文本中转原文，返回完整内容、剩余有效期与是否已触发阅后即焚销毁。',
      params: [
        { name: 'code', req: true, note: '提取码' },
        { name: 'password', req: false, note: '访问密码' },
        { name: 'token', req: false, note: 'manage_token 免密提取' }
      ]
    },
    {
      name: 'relay_upload_file',
      icon: 'cloudUpload',
      tag: '多文件 / 图片上传',
      desc: '批量上传文件 (kind=pan) 或图片画廊 (kind=img)，返回提取码、分享链接、ZIP 打包直链、各文件 SHA-256 与二维码。本地 -mcp-stdio 模式额外支持 local_path 直传客户端本地文件。',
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
      desc: '不消耗下载次数或阅后即焚配额，安全查看提取码的类型、剩余时间与文件清单（支持传入 password 解锁受保护文件列表）。',
      params: [
        { name: 'code', req: true, note: '提取码' },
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
        { name: 'code', req: true, note: '提取码' },
        { name: 'file_id', req: false, note: '文件 ID 或文件名（默认首个）' },
        { name: 'password', req: false, note: '访问密码' },
        { name: 'token', req: false, note: '访问令牌' }
      ]
    },
    {
      name: 'relay_destroy',
      icon: 'trash',
      tag: '提前物理销毁',
      desc: '按提取码立即对本地或云端存储对象执行物理擦除销毁，防止敏感临时数据继续驻留。',
      params: [
        { name: 'code', req: true, note: '提取码' },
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
      prompt: '帮我把这段配置存到 DropRelay 中转站，设成阅后即焚、有效期 30 分钟，并给我提取码和二维码链接。'
    },
    {
      badge: '多文件打包分享',
      prompt: '把刚才生成的 docker-compose.yml 和 .env.example 上传到 DropRelay 文件中转站，设置提取密码 8899，给我提取码和 ZIP 下载直链。'
    },
    {
      badge: '提取码智能读取',
      prompt: '帮我查看 DropRelay 中转站提取码 4826 里的内容，如果是报错日志或代码文件请直接读出来帮我分析原因。'
    },
    {
      badge: '本地文件直传 (Stdio)',
      prompt: '用 DropRelay 把我本地 ./README.md 上传到中转站，限制最多下载 3 次，把提取码和分享链接发给我。'
    }
  ];

  function mcpReference() {
    const esc = ViApp.escapeHtml;
    return `
        <div class="docs-disclosures-stack">
          <details class="docs-disclosure">
            <summary>
              <span class="docs-disc-title">${viIcon('sparkles', 15)}<span>对话示例</span></span>
              <span class="docs-disc-chev">${viIcon('chevronDown', 16)}</span>
            </summary>
            <div class="docs-disclosure-body">
              <div class="mcp-prompts-grid" id="mcpPromptsGrid">
                ${PROMPT_EXAMPLES.map((ex, idx) => `
                  <button type="button" class="mcp-prompt-card" data-prompt-idx="${idx}" title="点击复制此对话示例">
                    <div class="mcp-prompt-top">
                      <span class="mcp-prompt-badge">${viIcon('messageSquare', 12)}<span>${esc(ex.badge)}</span></span>
                      <span class="mcp-prompt-copy">${viIcon('copy', 13)}<span>复制话术</span></span>
                    </div>
                    <div class="mcp-prompt-text">${esc(ex.prompt)}</div>
                  </button>
                `).join('')}
              </div>
            </div>
          </details>
          <details class="docs-disclosure">
            <summary>
              <span class="docs-disc-title">${viIcon('layers', 15)}<span>工具与资源</span></span>
              <span class="docs-disc-chev">${viIcon('chevronDown', 16)}</span>
            </summary>
            <div class="docs-disclosure-body">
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
                              <span>${p.req ? '必填' : '可选'}</span> · <span>${esc(p.note)}</span>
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
                    <div><code>drop-relay://relay/{code}</code> — 按提取码无损读取公开中转项元数据</div>
                  </div>
                </div>
                <div class="mcp-res-block">
                  <div class="mcp-res-title">${viIcon('terminal', 15)}<span>MCP Prompts（快捷模板）</span></div>
                  <div class="mcp-res-items">
                    <div><code>share-code-or-text</code> — 一键将代码或配置存入中转站并生成提取码</div>
                    <div><code>extract-by-code</code> — 按提取码自动检视类型并提取内容</div>
                  </div>
                </div>
              </div>
            </div>
          </details>
        </div>
    `;
  }

  function mount(stage) {
    stage.innerHTML = `
      <article class="card docs-page">
        <header class="docs-hero">
          <div class="card-head docs-hero-head">
            <div class="card-icon-badge" aria-hidden="true">${viIcon('bookOpen', 22)}</div>
            <div class="card-head-body">
              <h1 class="card-title"><span>使用文档</span></h1>
              <p class="card-subtitle">文件、图片与文本中转、加密提取、设备互传和 MCP 接入指南。</p>
            </div>
          </div>
        </header>
        <nav class="docs-toc" aria-label="文档目录">
          ${sections.map(({ id, icon, title }) => `
            <a href="#${id}">${viIcon(icon, 16)}<span>${title}</span></a>`).join('')}
        </nav>
        <div class="docs-body">
          ${sections.map(({ id, icon, title, paragraphs }) => `
            <section id="${id}" class="docs-section" tabindex="-1">
              <div class="docs-sec-head">
                <span class="docs-sec-icon" aria-hidden="true">${viIcon(icon, 18)}</span>
                <h2>${id === 'security'
                  ? `<span class="docs-sec-heading-static">${title}</span>`
                  : `<a href="/${id}"><span>${title}</span>${viIcon('chevronRight', 16)}</a>`}</h2>
              </div>
              <div class="docs-sec-prose">
                ${paragraphs.map(text => `<p>${text}</p>`).join('')}
              </div>
              ${id === 'mcp-hub' ? mcpReference() : ''}
            </section>`).join('')}
        </div>
      </article>`;

    stage.querySelectorAll('[data-prompt-idx]').forEach(card => {
      card.addEventListener('click', () => {
        ViApp.copyText(card.querySelector('.mcp-prompt-text').textContent);
      });
    });

    const selectTopic = () => {
      const topic = location.hash.slice(1);
      stage.querySelectorAll('.docs-toc a').forEach(link => {
        if (link.hash === '#' + topic) link.setAttribute('aria-current', 'location');
        else link.removeAttribute('aria-current');
      });
    };
    selectTopic();
    window.addEventListener('hashchange', selectTopic);
    // The SPA creates the anchors after the browser's initial fragment lookup.
    const frame = requestAnimationFrame(() => {
      const target = document.getElementById(location.hash.slice(1));
      if (target?.classList.contains('docs-section')) target.scrollIntoView();
      else window.scrollTo(0, 0);
    });
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('hashchange', selectTopic);
    };
  }

  window.ViDocs = { mount };
})();
