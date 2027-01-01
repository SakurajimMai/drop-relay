// DropRelay Core Multilingual Engine (ViI18n) — Zero-dependency live DOM & dynamic template localization
// Supports 8 languages: zh-CN, zh-TW, en, ja, ko, es, fr, de
(function () {
  const STORAGE_KEY = 'droprelay_lang_manual';
  const LEGACY_STORAGE_KEY = 'droprelay_lang';

  // Index mapping into dictionary tuple [en, ja, ko, zh-TW, es, fr, de]
  const TUPLE_IDX = {
    en: 0,
    ja: 1,
    ko: 2,
    'zh-TW': 3,
    es: 4,
    fr: 5,
    de: 6
  };

  const LOCALES = [
    { code: 'zh-CN', label: '简体中文', short: '简体中文' },
    { code: 'en', label: 'English', short: 'English' },
    { code: 'ja', label: '日本語', short: '日本語' },
    { code: 'ko', label: '한국어', short: '한국어' },
    { code: 'zh-TW', label: '繁體中文', short: '繁體中文' },
    { code: 'es', label: 'Español', short: 'Español' },
    { code: 'fr', label: 'Français', short: 'Français' },
    { code: 'de', label: 'Deutsch', short: 'Deutsch' }
  ];

  const LOCALE_SET = new Set(LOCALES.map((l) => l.code));

  const PHRASES = Object.assign(
    {},
    window.ViI18nDictUI || {},
    window.ViI18nDictAdmin || {}
  );

  // Elements whose inner text represents user-entered content, filenames, raw tokens, or code
  const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'SVG', 'PATH', 'CODE', 'PRE', 'TEXTAREA', 'NOSCRIPT']);
  const SKIP_CLASSES = [
    'text-viewer-box',
    'fq-name',
    'dl-file-name',
    'air-file-name',
    'p2p-file-name',
    'msg-bubble',
    'code-hero',
    'recent-code',
    'air-code-btn',
    'mcp-tok-name',
    'mcp-tok-prefix',
    'mcp-reveal-code',
    'mcp-ep-code',
    'audit-detail-line',
    'audit-action-code',
    'fb-user-text',
    'error-code-pill',
    'vi-lang-menu'
  ];
  const SKIP_IDS = new Set(['p2pMyNick', 'p2pMyAvatar', 'p2pMyId', 'p2pMobileMyId', 'extractedTextBox', 'mcpGeneratedCode']);

  function normalizeLangCode(raw) {
    const s = String(raw || '').trim().replace(/_/g, '-');
    if (!s) return '';
    if (LOCALE_SET.has(s)) return s;
    const low = s.toLowerCase();
    if (low === 'zh-tw' || low === 'zh-hk' || low === 'zh-mo' || low.includes('hant')) return 'zh-TW';
    if (low.startsWith('zh')) return 'zh-CN';
    if (low.startsWith('en')) return 'en';
    if (low.startsWith('ja') || low === 'jp') return 'ja';
    if (low.startsWith('ko') || low === 'kr') return 'ko';
    if (low.startsWith('es')) return 'es';
    if (low.startsWith('fr')) return 'fr';
    if (low.startsWith('de')) return 'de';
    return '';
  }

  function detectBrowserLang() {
    const candidates = [];
    if (typeof navigator !== 'undefined') {
      if (Array.isArray(navigator.languages) && navigator.languages.length) {
        candidates.push(...navigator.languages);
      }
      if (navigator.language) candidates.push(navigator.language);
      if (navigator.userLanguage) candidates.push(navigator.userLanguage);
    }
    try {
      const intlLoc = Intl?.DateTimeFormat?.().resolvedOptions?.().locale;
      if (intlLoc) candidates.push(intlLoc);
    } catch (_) {}

    let hasAnyHint = false;
    for (const cand of candidates) {
      const trimmed = String(cand || '').trim();
      if (!trimmed) continue;
      hasAnyHint = true;
      const matched = normalizeLangCode(trimmed);
      if (matched) return matched;
    }
    // Fall back to English for non-Chinese international browser locales (e.g. pt, ru, it, nl)
    return hasAnyHint ? 'en' : 'zh-CN';
  }

  let langMode = 'auto'; // 'auto' follows browser language; 'manual' uses user-pinned locale

  function detectInitialLang() {
    // Clean up legacy auto-persisted key so unpinned browsers follow browser language cleanly
    try {
      localStorage.removeItem(LEGACY_STORAGE_KEY);
    } catch (_) {}

    try {
      const rawQuery = String(new URLSearchParams(window.location.search).get('lang') || '').trim();
      if (rawQuery.toLowerCase() === 'auto') {
        localStorage.removeItem(STORAGE_KEY);
        langMode = 'auto';
        return detectBrowserLang();
      }
      const urlLang = normalizeLangCode(rawQuery);
      if (urlLang) {
        langMode = 'url';
        return urlLang;
      }
    } catch (_) {}

    try {
      const saved = normalizeLangCode(localStorage.getItem(STORAGE_KEY));
      if (saved) {
        langMode = 'manual';
        return saved;
      }
    } catch (_) {}

    langMode = 'auto';
    return detectBrowserLang();
  }

  // Helper to pick per-locale string from an object { en, ja, ko, 'zh-TW', es, fr, de }
  function pick(lang, map) {
    return map[lang] || map.en || '';
  }

  // Parameterized dynamic pattern rules (matches live counters, durations, speeds, pagination, and dynamic notices)
  const PATTERNS = [
    // Duration formats: "7天", "1天 2小时 3分", "2小时", "2小时 05分", "1小时 2分 3秒", "29分 58秒", "45秒"
    {
      re: /^(\d+)天$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}d`,
        ja: `${m[1]}日間`,
        ko: `${m[1]}일`,
        'zh-TW': `${m[1]}天`,
        es: `${m[1]}d`,
        fr: `${m[1]}j`,
        de: `${m[1]}T`
      })
    },
    {
      re: /^(\d+)小时$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}h`,
        ja: `${m[1]}時間`,
        ko: `${m[1]}시간`,
        'zh-TW': `${m[1]}小時`,
        es: `${m[1]}h`,
        fr: `${m[1]}h`,
        de: `${m[1]}Std`
      })
    },
    {
      re: /^(\d+)天\s*(\d+)小时\s*(\d+)分$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}d ${m[2]}h ${m[3]}m`,
        ja: `${m[1]}日 ${m[2]}時間 ${m[3]}分`,
        ko: `${m[1]}일 ${m[2]}시간 ${m[3]}분`,
        'zh-TW': `${m[1]}天 ${m[2]}小時 ${m[3]}分`,
        es: `${m[1]}d ${m[2]}h ${m[3]}m`,
        fr: `${m[1]}j ${m[2]}h ${m[3]}m`,
        de: `${m[1]}T ${m[2]}Std ${m[3]}Min`
      })
    },
    {
      re: /^(\d+)小时\s*(\d+)分\s*(\d+)秒$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}h ${m[2]}m ${m[3]}s`,
        ja: `${m[1]}時間 ${m[2]}分 ${m[3]}秒`,
        ko: `${m[1]}시간 ${m[2]}분 ${m[3]}초`,
        'zh-TW': `${m[1]}小時 ${m[2]}分 ${m[3]}秒`,
        es: `${m[1]}h ${m[2]}m ${m[3]}s`,
        fr: `${m[1]}h ${m[2]}m ${m[3]}s`,
        de: `${m[1]}Std ${m[2]}Min ${m[3]}s`
      })
    },
    {
      re: /^(\d+)小时\s*(\d+)分$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}h ${m[2]}m`,
        ja: `${m[1]}時間 ${m[2]}分`,
        ko: `${m[1]}시간 ${m[2]}분`,
        'zh-TW': `${m[1]}小時 ${m[2]}分`,
        es: `${m[1]}h ${m[2]}m`,
        fr: `${m[1]}h ${m[2]}m`,
        de: `${m[1]}Std ${m[2]}Min`
      })
    },
    {
      re: /^(\d+)分\s*(\d+)秒$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}m ${m[2]}s`,
        ja: `${m[1]}分 ${m[2]}秒`,
        ko: `${m[1]}분 ${m[2]}초`,
        'zh-TW': `${m[1]}分 ${m[2]}秒`,
        es: `${m[1]}m ${m[2]}s`,
        fr: `${m[1]}m ${m[2]}s`,
        de: `${m[1]}Min ${m[2]}s`
      })
    },
    {
      re: /^(\d+)秒$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}s`,
        ja: `${m[1]}秒`,
        ko: `${m[1]}초`,
        'zh-TW': `${m[1]}秒`,
        es: `${m[1]}s`,
        fr: `${m[1]}s`,
        de: `${m[1]}s`
      })
    },
    // Auto-destroy after duration: "30分 00秒后自动物理销毁"
    {
      re: /^(.+)后自动物理销毁$/,
      fn: (m, l) => {
        const dur = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Auto-wipe in ${dur}`,
          ja: `${dur}後に自動物理消去`,
          ko: `${dur} 후 자동 물리적 파기`,
          'zh-TW': `${dur}後自動物理銷毀`,
          es: `Autoborrado en ${dur}`,
          fr: `Auto-effacement dans ${dur}`,
          de: `Auto-Löschung in ${dur}`
        });
      }
    },
    // Remaining TTL / Downloads
    {
      re: /^剩余有效期\s+(.+)$/,
      fn: (m, l) => {
        const dur = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Expires in ${dur}`,
          ja: `残り有効時間 ${dur}`,
          ko: `남은 유효시간 ${dur}`,
          'zh-TW': `剩餘有效期 ${dur}`,
          es: `Caduca en ${dur}`,
          fr: `Expire dans ${dur}`,
          de: `Gültig noch ${dur}`
        });
      }
    },
    {
      re: /^剩余:\s*(.+)$/,
      fn: (m, l) => {
        const dur = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Left: ${dur}`,
          ja: `残り: ${dur}`,
          ko: `남음: ${dur}`,
          'zh-TW': `剩餘: ${dur}`,
          es: `Restante: ${dur}`,
          fr: `Restant : ${dur}`,
          de: `Rest: ${dur}`
        });
      }
    },
    {
      re: /^剩余可提取\s+(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} downloads remaining`,
        ja: `残り受取可能 ${m[1]} 回`,
        ko: `남은 추출 횟수 ${m[1]}회`,
        'zh-TW': `剩餘可提取 ${m[1]} 次`,
        es: `Quedan ${m[1]} descargas`,
        fr: `${m[1]} téléchargements restants`,
        de: `Noch ${m[1]} Abrufe übrig`
      })
    },
    {
      re: /^限提取\s+(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `Max ${m[1]} downloads`,
        ja: `最大 ${m[1]} 回まで`,
        ko: `최대 ${m[1]}회 추출`,
        'zh-TW': `限提取 ${m[1]} 次`,
        es: `Máx. ${m[1]} descargas`,
        fr: `Max ${m[1]} téléchargements`,
        de: `Max. ${m[1]} Abrufe`
      })
    },
    // Sidebar per-IP quota & telemetry counters
    {
      re: /^窗口频次\s*\((\d+)s\)$/,
      fn: (m, l) => pick(l, {
        en: `Window rate (${m[1]}s)`,
        ja: `時間枠回数 (${m[1]}s)`,
        ko: `시간 창 횟수 (${m[1]}s)`,
        'zh-TW': `視窗頻次 (${m[1]}s)`,
        es: `Frecuencia (${m[1]}s)`,
        fr: `Fréquence (${m[1]}s)`,
        de: `Fensterrate (${m[1]}s)`
      })
    },
    {
      re: /^(\d+)\s*\/\s*(\d+)\s*项$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / ${m[2]} items`,
        ja: `${m[1]} / ${m[2]} 件`,
        ko: `${m[1]} / ${m[2]}건`,
        'zh-TW': `${m[1]} / ${m[2]} 項`,
        es: `${m[1]} / ${m[2]} elem.`,
        fr: `${m[1]} / ${m[2]} élém.`,
        de: `${m[1]} / ${m[2]}`
      })
    },
    {
      re: /^(\d+)\s*项\s*\/\s*不限$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / ∞`,
        ja: `${m[1]} 件 / 無制限`,
        ko: `${m[1]}건 / 무제한`,
        'zh-TW': `${m[1]} 項 / 不限`,
        es: `${m[1]} / sin lím.`,
        fr: `${m[1]} / illimité`,
        de: `${m[1]} / unbegrenzt`
      })
    },
    {
      re: /^(\d+)\s*\/\s*(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / ${m[2]}`,
        ja: `${m[1]} / ${m[2]} 回`,
        ko: `${m[1]} / ${m[2]}회`,
        'zh-TW': `${m[1]} / ${m[2]} 次`,
        es: `${m[1]} / ${m[2]}`,
        fr: `${m[1]} / ${m[2]}`,
        de: `${m[1]} / ${m[2]}`
      })
    },
    {
      re: /^(\d+)\s*次\s*\/\s*不限$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / ∞`,
        ja: `${m[1]} 回 / 無制限`,
        ko: `${m[1]}회 / 무제한`,
        'zh-TW': `${m[1]} 次 / 不限`,
        es: `${m[1]} / sin lím.`,
        fr: `${m[1]} / illimité`,
        de: `${m[1]} / unbegrenzt`
      })
    },
    {
      re: /^([0-9.]+\s*[KMGT]?B)\s*\/\s*不限$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / ∞`,
        ja: `${m[1]} / 無制限`,
        ko: `${m[1]} / 무제한`,
        'zh-TW': `${m[1]} / 不限`,
        es: `${m[1]} / sin lím.`,
        fr: `${m[1]} / illimité`,
        de: `${m[1]} / unbegrenzt`
      })
    },
    {
      re: /^(-|\d+)\s*张\s*\/\s*(-|\d+)\s*条$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} img / ${m[2]} txt`,
        ja: `${m[1]} 枚 / ${m[2]} 件`,
        ko: `${m[1]}장 / ${m[2]}건`,
        'zh-TW': `${m[1]} 張 / ${m[2]} 條`,
        es: `${m[1]} img / ${m[2]} txt`,
        fr: `${m[1]} img / ${m[2]} txt`,
        de: `${m[1]} Bild / ${m[2]} Txt`
      })
    },
    {
      re: /^(\d+)\s*台$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} online`,
        ja: `${m[1]} 台`,
        ko: `${m[1]}대`,
        'zh-TW': `${m[1]} 台`,
        es: `${m[1]} disp.`,
        fr: `${m[1]} app.`,
        de: `${m[1]} Geräte`
      })
    },
    {
      re: /^(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} runs`,
        ja: `${m[1]} 回`,
        ko: `${m[1]}회`,
        'zh-TW': `${m[1]} 次`,
        es: `${m[1]} envíos`,
        fr: `${m[1]} envois`,
        de: `${m[1]}×`
      })
    },
    // Status bars & metric units
    {
      re: /^文件中转负荷\s*\(单文件上限\s*(\d+)MB\)：$/,
      fn: (m, l) => pick(l, {
        en: `File Pool Load (Max ${m[1]} MB/file):`,
        ja: `ファイル中継負荷（単一上限 ${m[1]}MB）：`,
        ko: `파일 릴레이 부하 (단일 파일 최대 ${m[1]}MB):`,
        'zh-TW': `檔案中轉負荷 (單檔案上限 ${m[1]}MB)：`,
        es: `Carga de archivos (máx. ${m[1]} MB/archivo):`,
        fr: `Charge fichiers (max ${m[1]} Mo/fichier) :`,
        de: `Datei-Pool-Last (max. ${m[1]} MB/Datei):`
      })
    },
    {
      re: /^云端图床节点\s*\(单图上限\s*(\d+)MB\)：$/,
      fn: (m, l) => pick(l, {
        en: `Image Gallery Pool (Max ${m[1]} MB/image):`,
        ja: `画像中継プール（単一上限 ${m[1]}MB）：`,
        ko: `이미지 갤러리 풀 (단일 이미지 최대 ${m[1]}MB):`,
        'zh-TW': `雲端圖床節點 (單圖上限 ${m[1]}MB)：`,
        es: `Pool de imágenes (máx. ${m[1]} MB/imagen):`,
        fr: `Pool d’images (max ${m[1]} Mo/image) :`,
        de: `Bild-Pool-Last (max. ${m[1]} MB/Bild):`
      })
    },
    {
      re: /^(已用|已存)$/,
      fn: (_, l) => pick(l, { en: 'Used', ja: '使用中', ko: '사용 중', 'zh-TW': '已用', es: 'Usado', fr: 'Utilisé', de: 'Belegt' })
    },
    {
      re: /^(可传|剩余)$/,
      fn: (_, l) => pick(l, { en: 'Free', ja: '残り', ko: '여유', 'zh-TW': '剩餘', es: 'Libre', fr: 'Libre', de: 'Frei' })
    },
    {
      re: /^\/\s*(\d+)\s*(批|张|条)$/,
      fn: (m, l) => {
        const u = m[2] === '批'
          ? pick(l, { en: 'batches', ja: 'バッチ', ko: '배치', 'zh-TW': '批', es: 'lotes', fr: 'lots', de: 'Batches' })
          : m[2] === '张'
            ? pick(l, { en: 'imgs', ja: '枚', ko: '장', 'zh-TW': '張', es: 'imgs', fr: 'imgs', de: 'Bilder' })
            : pick(l, { en: 'notes', ja: '件', ko: '건', 'zh-TW': '條', es: 'notas', fr: 'notes', de: 'Notizen' });
        return `/ ${m[1]} ${u}`;
      }
    },
    {
      re: /^(批|张|条)$/,
      fn: (m, l) => m[1] === '批'
        ? pick(l, { en: 'batches', ja: 'バッチ', ko: '배치', 'zh-TW': '批', es: 'lotes', fr: 'lots', de: 'Batches' })
        : m[1] === '张'
          ? pick(l, { en: 'imgs', ja: '枚', ko: '장', 'zh-TW': '張', es: 'imgs', fr: 'imgs', de: 'Bilder' })
          : pick(l, { en: 'notes', ja: '件', ko: '건', 'zh-TW': '條', es: 'notas', fr: 'notes', de: 'Notizen' })
    },
    // Queue & file counts
    {
      re: /^已选$/,
      fn: (_, l) => pick(l, { en: 'Selected', ja: '選択中', ko: '선택됨', 'zh-TW': '已選', es: 'Seleccionadas', fr: 'Sélection', de: 'Ausgewählt' })
    },
    {
      re: /^待上传队列：$/,
      fn: (_, l) => pick(l, { en: 'Upload Queue: ', ja: '送信キュー：', ko: '업로드 대기열: ', 'zh-TW': '待上傳佇列：', es: 'Cola de subida: ', fr: 'File d’envoi : ', de: 'Upload-Warteschlange: ' })
    },
    {
      re: /^张图片\s*·\s*共\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: ` images · ${m[1]} total`,
        ja: ` 枚の画像 · 合計 ${m[1]}`,
        ko: `장 이미지 · 총 ${m[1]}`,
        'zh-TW': ` 張圖片 · 共 ${m[1]}`,
        es: ` imágenes · ${m[1]} total`,
        fr: ` images · ${m[1]} au total`,
        de: ` Bilder · gesamt ${m[1]}`
      })
    },
    {
      re: /^个文件\s*·\s*总计\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: ` files · ${m[1]} total`,
        ja: ` ファイル · 合計 ${m[1]}`,
        ko: `개 파일 · 총 ${m[1]}`,
        'zh-TW': ` 個檔案 · 總計 ${m[1]}`,
        es: ` archivos · ${m[1]} total`,
        fr: ` fichiers · ${m[1]} au total`,
        de: ` Dateien · gesamt ${m[1]}`
      })
    },
    {
      re: /^(\d+)\s*字符\s*·\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} chars · ${m[2]}`,
        ja: `${m[1]} 文字 · ${m[2]}`,
        ko: `${m[1]}자 · ${m[2]}`,
        'zh-TW': `${m[1]} 字元 · ${m[2]}`,
        es: `${m[1]} caract. · ${m[2]}`,
        fr: `${m[1]} caract. · ${m[2]}`,
        de: `${m[1]} Zeichen · ${m[2]}`
      })
    },
    {
      re: /^正在上传\.\.\.\s*(\d+)%\s*\((.+)\)$/,
      fn: (m, l) => pick(l, {
        en: `Uploading... ${m[1]}% (${m[2]})`,
        ja: `アップロード中... ${m[1]}% (${m[2]})`,
        ko: `업로드 중... ${m[1]}% (${m[2]})`,
        'zh-TW': `正在上傳... ${m[1]}% (${m[2]})`,
        es: `Subiendo... ${m[1]}% (${m[2]})`,
        fr: `Envoi... ${m[1]}% (${m[2]})`,
        de: `Lade hoch... ${m[1]}% (${m[2]})`
      })
    },
    // Extraction result headers & buttons
    {
      re: /^提取码[:：]?\s*(\d{4})$/,
      fn: (m, l) => pick(l, {
        en: `PIN: ${m[1]}`,
        ja: `受取コード: ${m[1]}`,
        ko: `추출 코드: ${m[1]}`,
        'zh-TW': `提取碼: ${m[1]}`,
        es: `PIN: ${m[1]}`,
        fr: `PIN : ${m[1]}`,
        de: `PIN: ${m[1]}`
      })
    },
    {
      re: /^提取码\s+(\d{4})\s+已复制$/,
      fn: (m, l) => pick(l, {
        en: `PIN ${m[1]} copied`,
        ja: `コード ${m[1]} をコピーしました`,
        ko: `추출 코드 ${m[1]} 복사됨`,
        'zh-TW': `提取碼 ${m[1]} 已複製`,
        es: `PIN ${m[1]} copiado`,
        fr: `Code PIN ${m[1]} copié`,
        de: `PIN ${m[1]} kopiert`
      })
    },
    {
      re: /^提取码\s+(\d{4})\s+受访问密码保护$/,
      fn: (m, l) => pick(l, {
        en: `PIN ${m[1]} is Protected by a Password`,
        ja: `コード ${m[1]} はパスワードで保護されています`,
        ko: `추출 코드 ${m[1]} 항목은 비밀번호로 보호되어 있습니다`,
        'zh-TW': `提取碼 ${m[1]} 受存取密碼保護`,
        es: `El PIN ${m[1]} está protegido con contraseña`,
        fr: `Le code PIN ${m[1]} est protégé par mot de passe`,
        de: `PIN ${m[1]} ist passwortgeschützt`
      })
    },
    {
      re: /^请输入发送方设置的访问密码完成解锁(.*)$/,
      fn: (m, l) => {
        const tail = m[1] ? translateCore(m[1].trim(), l) : '';
        return pick(l, {
          en: `Enter the sender's password to unlock${tail}`,
          ja: `送信者が設定したパスワードを入力してロックを解除してください${tail}`,
          ko: `발신자가 설정한 비밀번호를 입력해 잠금을 해제하세요${tail}`,
          'zh-TW': `請輸入傳送方設定的存取密碼完成解鎖${tail}`,
          es: `Introduce la contraseña del remitente para desbloquear${tail}`,
          fr: `Saisissez le mot de passe défini par l’expéditeur${tail}`,
          de: `Passwort des Absenders zum Entsperren eingeben${tail}`
        });
      }
    },
    {
      re: /^共\s+(\d+)\s*张原图\s*·\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} original images · ${m[2]}`,
        ja: `元画像 ${m[1]} 枚 · ${m[2]}`,
        ko: `원본 이미지 ${m[1]}장 · ${m[2]}`,
        'zh-TW': `共 ${m[1]} 張原圖 · ${m[2]}`,
        es: `${m[1]} imágenes originales · ${m[2]}`,
        fr: `${m[1]} images originales · ${m[2]}`,
        de: `${m[1]} Originalbilder · ${m[2]}`
      })
    },
    {
      re: /^(\d+)\s*个文件\s*·\s*共\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} files · ${m[2]} total`,
        ja: `${m[1]} ファイル · 合計 ${m[2]}`,
        ko: `${m[1]}개 파일 · 총 ${m[2]}`,
        'zh-TW': `${m[1]} 個檔案 · 共 ${m[2]}`,
        es: `${m[1]} archivos · ${m[2]} total`,
        fr: `${m[1]} fichiers · ${m[2]} au total`,
        de: `${m[1]} Dateien · gesamt ${m[2]}`
      })
    },
    {
      re: /^立即下载\s*\((.+)\)$/,
      fn: (m, l) => pick(l, {
        en: `Download Now (${m[1]})`,
        ja: `今すぐダウンロード (${m[1]})`,
        ko: `즉시 다운로드 (${m[1]})`,
        'zh-TW': `立即下載 (${m[1]})`,
        es: `Descargar ahora (${m[1]})`,
        fr: `Télécharger (${m[1]})`,
        de: `Jetzt herunterladen (${m[1]})`
      })
    },
    {
      re: /^一键打包下载全部\s*\((\d+)\s*个文件\s*·\s*ZIP\)$/,
      fn: (m, l) => pick(l, {
        en: `Download All (${m[1]} files · ZIP)`,
        ja: `すべて一括保存 (${m[1]} ファイル · ZIP)`,
        ko: `전체 일괄 다운로드 (${m[1]}개 파일 · ZIP)`,
        'zh-TW': `一鍵打包下載全部 (${m[1]} 個檔案 · ZIP)`,
        es: `Descargar todo (${m[1]} archivos · ZIP)`,
        fr: `Tout télécharger (${m[1]} fichiers · ZIP)`,
        de: `Alle herunterladen (${m[1]} Dateien · ZIP)`
      })
    },
    {
      re: /^备注：(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Note: ${m[1]}`,
        ja: `備考：${m[1]}`,
        ko: `메모: ${m[1]}`,
        'zh-TW': `備註：${m[1]}`,
        es: `Nota: ${m[1]}`,
        fr: `Note : ${m[1]}`,
        de: `Notiz: ${m[1]}`
      })
    },
    {
      re: /^输入密码以销毁提取码\s+(\d{4})$/,
      fn: (m, l) => pick(l, {
        en: `Enter Password to Destroy PIN ${m[1]}`,
        ja: `コード ${m[1]} を消去するためのパスワード入力`,
        ko: `추출 코드 ${m[1]} 파기를 위한 비밀번호 입력`,
        'zh-TW': `輸入密碼以銷毀提取碼 ${m[1]}`,
        es: `Contraseña para destruir PIN ${m[1]}`,
        fr: `Mot de passe pour détruire le PIN ${m[1]}`,
        de: `Passwort zum Löschen von PIN ${m[1]}`
      })
    },
    {
      re: /^确定要立即从服务器零覆写并物理擦除提取码\s*\[(\d{4})\]\s*对应的全部数据吗？此操作不可恢复！$/,
      fn: (m, l) => pick(l, {
        en: `Permanently zero-overwrite and physically erase all server data for PIN [${m[1]}]? This cannot be undone!`,
        ja: `コード [${m[1]}] の全データをゼロ上書きしてサーバーから完全物理消去しますか？この操作は元に戻せません！`,
        ko: `추출 코드 [${m[1]}]의 모든 데이터를 제로 덮어쓰기 후 서버에서 완전히 물리적으로 삭제하시겠습니까? 되돌릴 수 없습니다!`,
        'zh-TW': `確定要立即從伺服器零覆寫並物理擦除提取碼 [${m[1]}] 對應的全部資料嗎？此操作不可復原！`,
        es: `¿Sobrescribir con ceros y borrar físicamente todos los datos del PIN [${m[1]}]? ¡No se puede deshacer!`,
        fr: `Écraser par zéros et effacer définitivement toutes les données du PIN [${m[1]}] ? Action irréversible !`,
        de: `Alle Serverdaten für PIN [${m[1]}] per Null-Überschreibung endgültig physisch löschen? Nicht widerrufbar!`
      })
    },
    {
      re: /^(.+)\s+等\s+(\d+)\s*个文件$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} + ${Number(m[2]) - 1} more (${m[2]} files)`,
        ja: `${m[1]} ほか計 ${m[2]} ファイル`,
        ko: `${m[1]} 외 총 ${m[2]}개 파일`,
        'zh-TW': `${m[1]} 等 ${m[2]} 個檔案`,
        es: `${m[1]} y otros (${m[2]} archivos)`,
        fr: `${m[1]} et autres (${m[2]} fichiers)`,
        de: `${m[1]} u. a. (${m[2]} Dateien)`
      })
    },
    {
      re: /^(\d+)\s*个文件$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} files`,
        ja: `${m[1]} ファイル`,
        ko: `${m[1]}개 파일`,
        'zh-TW': `${m[1]} 個檔案`,
        es: `${m[1]} archivos`,
        fr: `${m[1]} fichiers`,
        de: `${m[1]} Dateien`
      })
    },
    {
      re: /^已从剪贴板粘贴\s+(\d+)\s*个文件$/,
      fn: (m, l) => pick(l, {
        en: `Pasted ${m[1]} file(s) from clipboard`,
        ja: `クリップボードから ${m[1]} 件貼り付けました`,
        ko: `클립보드에서 파일 ${m[1]}개를 붙여넣었습니다`,
        'zh-TW': `已從剪貼簿貼上 ${m[1]} 個檔案`,
        es: `${m[1]} archivo(s) pegados del portapapeles`,
        fr: `${m[1]} fichier(s) collés du presse-papiers`,
        de: `${m[1]} Datei(en) aus Zwischenablage eingefügt`
      })
    },
    {
      re: /^已跳过非图片文件:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Skipped non-image file: ${m[1]}`,
        ja: `画像以外のファイルをスキップしました: ${m[1]}`,
        ko: `이미지가 아닌 파일 건너뜀: ${m[1]}`,
        'zh-TW': `已跳過非圖片檔案: ${m[1]}`,
        es: `Archivo no imagen omitido: ${m[1]}`,
        fr: `Fichier non-image ignoré : ${m[1]}`,
        de: `Nicht-Bilddatei übersprungen: ${m[1]}`
      })
    },
    {
      re: /^不支持 0 字节空文件:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `0-byte empty file is not supported: ${m[1]}`,
        ja: `0バイトの空ファイルは非対応です: ${m[1]}`,
        ko: `0바이트 빈 파일은 지원하지 않습니다: ${m[1]}`,
        'zh-TW': `不支援 0 位元組空檔案: ${m[1]}`,
        es: `No se admiten archivos vacíos (0 B): ${m[1]}`,
        fr: `Fichier vide (0 octet) non pris en charge : ${m[1]}`,
        de: `Leere 0-Byte-Datei nicht unterstützt: ${m[1]}`
      })
    },
    {
      re: /^(.+)\s+超过单文件限制\s*\((.+)\)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} exceeds single-file limit (${m[2]})`,
        ja: `${m[1]} が単一ファイル上限 (${m[2]}) を超えています`,
        ko: `${m[1]} 파일이 단일 크기 한도(${m[2]})를 초과했습니다`,
        'zh-TW': `${m[1]} 超過單檔案限制 (${m[2]})`,
        es: `${m[1]} supera el límite por archivo (${m[2]})`,
        fr: `${m[1]} dépasse la limite par fichier (${m[2]})`,
        de: `${m[1]} überschreitet das Dateilimit (${m[2]})`
      })
    },
    {
      re: /^单批最多支持添加\s+(\d+)\s*个文件$/,
      fn: (m, l) => pick(l, {
        en: `Maximum ${m[1]} files allowed per batch`,
        ja: `1バッチあたり最大 ${m[1]} ファイルまで追加可能です`,
        ko: `배치당 최대 ${m[1]}개까지 추가할 수 있습니다`,
        'zh-TW': `單批最多支援新增 ${m[1]} 個檔案`,
        es: `Máximo ${m[1]} archivos por lote`,
        fr: `Maximum ${m[1]} fichiers par lot`,
        de: `Maximal ${m[1]} Dateien pro Batch erlaubt`
      })
    },
    // LAN P2P dynamic strings
    {
      re: /^已连接会话\s*\($/,
      fn: (_, l) => pick(l, {
        en: 'Paired Peers (',
        ja: '接続中セッション (',
        ko: '연결된 세션 (',
        'zh-TW': '已連線工作階段 (',
        es: 'Sesiones conectadas (',
        fr: 'Sessions connectées (',
        de: 'Verbundene Sitzungen ('
      })
    },
    {
      re: /^附近发现\s+(\d+)\s*台$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} on LAN`,
        ja: `LAN内 ${m[1]} 台検出`,
        ko: `주변 ${m[1]}대 발견`,
        'zh-TW': `附近發現 ${m[1]} 台`,
        es: `${m[1]} en LAN`,
        fr: `${m[1]} sur le LAN`,
        de: `${m[1]} im LAN`
      })
    },
    {
      re: /^当前频道：群发\s*\((\d+)\s*台已连设备\)$/,
      fn: (m, l) => pick(l, {
        en: `Channel: Broadcast (${m[1]} connected peers)`,
        ja: `現在のチャンネル：一斉送信（接続端末 ${m[1]} 台）`,
        ko: `현재 채널: 전체 전송 (연결된 기기 ${m[1]}대)`,
        'zh-TW': `目前頻道：群發 (${m[1]} 台已連裝置)`,
        es: `Canal: Difusión (${m[1]} dispositivos conectados)`,
        fr: `Canal : Diffusion (${m[1]} appareils connectés)`,
        de: `Kanal: Broadcast (${m[1]} verbundene Geräte)`
      })
    },
    {
      re: /^私密会话：(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Direct Chat: ${m[1]}`,
        ja: `個別チャット：${m[1]}`,
        ko: `1:1 대화: ${m[1]}`,
        'zh-TW': `私密工作階段：${m[1]}`,
        es: `Chat directo: ${m[1]}`,
        fr: `Session privée : ${m[1]}`,
        de: `Direktchat: ${m[1]}`
      })
    },
    {
      re: /^发送给\s+(.+)\s+\(支持拖拽文件与 Ctrl\+V 贴图\)\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Message ${m[1]} (drag files or Ctrl+V screenshot)...`,
        ja: `${m[1]} へ送信（ファイルドロップ・Ctrl+Vスクショ対応）...`,
        ko: `${m[1]}에게 보내기 (파일 드래그 및 Ctrl+V 스크린샷 지원)...`,
        'zh-TW': `傳送給 ${m[1]} (支援拖曳檔案與 Ctrl+V 貼圖)...`,
        es: `Enviar a ${m[1]} (arrastra archivos o pega con Ctrl+V)...`,
        fr: `Envoyer à ${m[1]} (glisser fichier ou Ctrl+V)...`,
        de: `An ${m[1]} senden (Dateien ziehen oder Strg+V)...`
      })
    },
    {
      re: /^本机 ID\s+(\d{6})\s+已复制$/,
      fn: (m, l) => pick(l, {
        en: `Device ID ${m[1]} copied`,
        ja: `端末ID ${m[1]} をコピーしました`,
        ko: `내 기기 ID ${m[1]} 복사됨`,
        'zh-TW': `本機 ID ${m[1]} 已複製`,
        es: `ID ${m[1]} copiado`,
        fr: `ID ${m[1]} copié`,
        de: `Geräte-ID ${m[1]} kopiert`
      })
    },
    {
      re: /^扫描后自动与\s+(.+)\s+建立点对点飞传$/,
      fn: (m, l) => pick(l, {
        en: `Scan to pair P2P directly with ${m[1]}`,
        ja: `スキャンすると ${m[1]} と自動でP2P接続します`,
        ko: `스캔 시 ${m[1]} 기기와 즉시 P2P 연결됩니다`,
        'zh-TW': `掃描後自動與 ${m[1]} 建立點對點飛傳`,
        es: `Escanea para conectar en P2P con ${m[1]}`,
        fr: `Scannez pour vous connecter en P2P à ${m[1]}`,
        de: `Scannen für direkte P2P-Verbindung mit ${m[1]}`
      })
    },
    {
      re: /^(发送中|接收中)\s+(\d+)%$/,
      fn: (m, l) => m[1] === '发送中'
        ? pick(l, { en: `Sending ${m[2]}%`, ja: `送信中 ${m[2]}%`, ko: `전송 중 ${m[2]}%`, 'zh-TW': `傳送中 ${m[2]}%`, es: `Enviando ${m[2]}%`, fr: `Envoi ${m[2]}%`, de: `Sende ${m[2]}%` })
        : pick(l, { en: `Receiving ${m[2]}%`, ja: `受信中 ${m[2]}%`, ko: `수신 중 ${m[2]}%`, 'zh-TW': `接收中 ${m[2]}%`, es: `Recibiendo ${m[2]}%`, fr: `Réception ${m[2]}%`, de: `Empfange ${m[2]}%` })
    },
    {
      re: /^平均\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `avg ${m[1]}`,
        ja: `平均 ${m[1]}`,
        ko: `평균 ${m[1]}`,
        'zh-TW': `平均 ${m[1]}`,
        es: `prom. ${m[1]}`,
        fr: `moy. ${m[1]}`,
        de: `Ø ${m[1]}`
      })
    },
    {
      re: /^(发送完成|接收完成)\s*·\s*(.+)$/,
      fn: (m, l) => {
        const sp = translateCore(m[2].trim(), l);
        return m[1] === '发送完成'
          ? pick(l, { en: `Sent · ${sp}`, ja: `送信完了 · ${sp}`, ko: `전송 완료 · ${sp}`, 'zh-TW': `傳送完成 · ${sp}`, es: `Enviado · ${sp}`, fr: `Envoyé · ${sp}`, de: `Gesendet · ${sp}` })
          : pick(l, { en: `Received · ${sp}`, ja: `受信完了 · ${sp}`, ko: `수신 완료 · ${sp}`, 'zh-TW': `接收完成 · ${sp}`, es: `Recibido · ${sp}`, fr: `Reçu · ${sp}`, de: `Empfangen · ${sp}` });
      }
    },
    {
      re: /^已接收文件:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Received file: ${m[1]}`,
        ja: `ファイルを受信しました: ${m[1]}`,
        ko: `파일 수신 완료: ${m[1]}`,
        'zh-TW': `已接收檔案: ${m[1]}`,
        es: `Archivo recibido: ${m[1]}`,
        fr: `Fichier reçu : ${m[1]}`,
        de: `Datei empfangen: ${m[1]}`
      })
    },
    {
      re: /^(.+)\s+已与您建立连接$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} paired with you`,
        ja: `${m[1]} と接続しました`,
        ko: `${m[1]} 기기와 연결되었습니다`,
        'zh-TW': `${m[1]} 已與您建立連線`,
        es: `${m[1]} se ha conectado`,
        fr: `${m[1]} s’est connecté`,
        de: `${m[1]} ist verbunden`
      })
    },
    {
      re: /^已与\s+(.+)\s+建立会话$/,
      fn: (m, l) => pick(l, {
        en: `Session established with ${m[1]}`,
        ja: `${m[1]} とのセッションを開始しました`,
        ko: `${m[1]} 기기와 세션을 시작했습니다`,
        'zh-TW': `已與 ${m[1]} 建立工作階段`,
        es: `Sesión iniciada con ${m[1]}`,
        fr: `Session établie avec ${m[1]}`,
        de: `Sitzung mit ${m[1]} hergestellt`
      })
    },
    {
      re: /^已连接\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Connected to ${m[1]}`,
        ja: `${m[1]} に接続しました`,
        ko: `${m[1]} 연결됨`,
        'zh-TW': `已連線 ${m[1]}`,
        es: `Conectado a ${m[1]}`,
        fr: `Connecté à ${m[1]}`,
        de: `Verbunden mit ${m[1]}`
      })
    },
    {
      re: /^(.+)\s+已断开连接$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} disconnected`,
        ja: `${m[1]} が切断されました`,
        ko: `${m[1]} 연결이 끊어졌습니다`,
        'zh-TW': `${m[1]} 已中斷連線`,
        es: `${m[1]} se desconectó`,
        fr: `${m[1]} s’est déconnecté`,
        de: `${m[1]} hat die Verbindung getrennt`
      })
    },
    // Admin dynamic strings
    {
      re: /^(.+)\s*\(([A-Z0-9]+)\)\s*参数配置$/,
      fn: (m, l) => {
        const name = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `${name} (${m[2]}) Settings`,
          ja: `${name} (${m[2]}) パラメータ設定`,
          ko: `${name} (${m[2]}) 매개변수 설정`,
          'zh-TW': `${name} (${m[2]}) 參數設定`,
          es: `Configuración de ${name} (${m[2]})`,
          fr: `Paramètres ${name} (${m[2]})`,
          de: `${name} (${m[2]}) Konfiguration`
        });
      }
    },
    {
      re: /^点击查看或配置\s+(.+)$/,
      fn: (m, l) => {
        const name = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `View or configure ${name}`,
          ja: `${name} を確認・設定`,
          ko: `${name} 확인 또는 설정`,
          'zh-TW': `點擊查看或設定 ${name}`,
          es: `Ver o configurar ${name}`,
          fr: `Voir ou configurer ${name}`,
          de: `${name} anzeigen oder konfigurieren`
        });
      }
    },
    {
      re: /^共\s*(\d+)\s*个令牌(?:\s*·\s*累计调用\s*(\d+)\s*次)?$/,
      fn: (m, l) => m[2] !== undefined
        ? pick(l, {
            en: `${m[1]} tokens · ${m[2]} total calls`,
            ja: `計 ${m[1]} トークン · 累計 ${m[2]} 回呼出`,
            ko: `총 ${m[1]}개 토큰 · 누적 호출 ${m[2]}회`,
            'zh-TW': `共 ${m[1]} 個權杖 · 累計呼叫 ${m[2]} 次`,
            es: `${m[1]} tokens · ${m[2]} llamadas`,
            fr: `${m[1]} jetons · ${m[2]} appels`,
            de: `${m[1]} Tokens · ${m[2]} Aufrufe`
          })
        : pick(l, {
            en: `${m[1]} tokens`,
            ja: `計 ${m[1]} トークン`,
            ko: `총 ${m[1]}개 토큰`,
            'zh-TW': `共 ${m[1]} 個權杖`,
            es: `${m[1]} tokens`,
            fr: `${m[1]} jetons`,
            de: `${m[1]} Tokens`
          })
    },
    {
      re: /^调用\s*(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} calls`,
        ja: `${m[1]} 回呼出`,
        ko: `호출 ${m[1]}회`,
        'zh-TW': `呼叫 ${m[1]} 次`,
        es: `${m[1]} llamadas`,
        fr: `${m[1]} appels`,
        de: `${m[1]} Aufrufe`
      })
    },
    {
      re: /^创建于:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Created: ${m[1]}`,
        ja: `作成日時: ${m[1]}`,
        ko: `생성일: ${m[1]}`,
        'zh-TW': `建立於: ${m[1]}`,
        es: `Creado: ${m[1]}`,
        fr: `Créé le : ${m[1]}`,
        de: `Erstellt: ${m[1]}`
      })
    },
    {
      re: /^最近使用:\s*(.+)$/,
      fn: (m, l) => {
        const v = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Last used: ${v}`,
          ja: `最終使用: ${v}`,
          ko: `최근 사용: ${v}`,
          'zh-TW': `最近使用: ${v}`,
          es: `Último uso: ${v}`,
          fr: `Dernier usage : ${v}`,
          de: `Zuletzt genutzt: ${v}`
        });
      }
    },
    {
      re: /^当前匹配\s*(\d+)\s*项\s*·\s*共\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} items · ${m[2]}`,
        ja: `該当 ${m[1]} 件 · 計 ${m[2]}`,
        ko: `${m[1]}개 항목 · 총 ${m[2]}`,
        'zh-TW': `目前符合 ${m[1]} 項 · 共 ${m[2]}`,
        es: `${m[1]} elementos · ${m[2]}`,
        fr: `${m[1]} éléments · ${m[2]}`,
        de: `${m[1]} Einträge · ${m[2]}`
      })
    },
    {
      re: /^共\s*(\d+)\s*项\s*·\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} items · ${m[2]}`,
        ja: `計 ${m[1]} 件 · ${m[2]}`,
        ko: `총 ${m[1]}개 · ${m[2]}`,
        'zh-TW': `共 ${m[1]} 項 · ${m[2]}`,
        es: `${m[1]} elementos · ${m[2]}`,
        fr: `${m[1]} éléments · ${m[2]}`,
        de: `${m[1]} Einträge · ${m[2]}`
      })
    },
    {
      re: /^展开\s*(\d+)\s*个文件$/,
      fn: (m, l) => pick(l, {
        en: `Show ${m[1]} files`,
        ja: `${m[1]} ファイルを展開`,
        ko: `파일 ${m[1]}개 펼치기`,
        'zh-TW': `展開 ${m[1]} 個檔案`,
        es: `Ver ${m[1]} archivos`,
        fr: `Afficher ${m[1]} fichiers`,
        de: `${m[1]} Dateien zeigen`
      })
    },
    {
      re: /^体积:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Size: ${m[1]}`,
        ja: `サイズ: ${m[1]}`,
        ko: `크기: ${m[1]}`,
        'zh-TW': `體積: ${m[1]}`,
        es: `Tamaño: ${m[1]}`,
        fr: `Taille : ${m[1]}`,
        de: `Größe: ${m[1]}`
      })
    },
    {
      re: /^已提取\s*(\d+)\s*次\s*\(不限次\)$/,
      fn: (m, l) => pick(l, {
        en: `Downloads: ${m[1]} (unlimited)`,
        ja: `受取 ${m[1]} 回（無制限）`,
        ko: `추출 ${m[1]}회 (무제한)`,
        'zh-TW': `已提取 ${m[1]} 次 (不限次)`,
        es: `Descargas: ${m[1]} (sin límite)`,
        fr: `Téléchargé ${m[1]}× (illimité)`,
        de: `Abrufe: ${m[1]} (unbegrenzt)`
      })
    },
    {
      re: /^提取\s*(\d+)\s*\/\s*(\d+)\s*次$/,
      fn: (m, l) => pick(l, {
        en: `Downloads: ${m[1]} / ${m[2]}`,
        ja: `受取 ${m[1]} / ${m[2]} 回`,
        ko: `추출 ${m[1]} / ${m[2]}회`,
        'zh-TW': `提取 ${m[1]} / ${m[2]} 次`,
        es: `Descargas: ${m[1]} / ${m[2]}`,
        fr: `Téléchargements : ${m[1]} / ${m[2]}`,
        de: `Abrufe: ${m[1]} / ${m[2]}`
      })
    },
    {
      re: /^共\s*(\d+)\s*条(?:\s*·\s*第\s*(\d+)\/(\d+)\s*页)?$/,
      fn: (m, l) => m[2] !== undefined
        ? pick(l, {
            en: `${m[1]} logs · Page ${m[2]}/${m[3]}`,
            ja: `全 ${m[1]} 件 · ${m[2]}/${m[3]} ページ`,
            ko: `총 ${m[1]}건 · ${m[2]}/${m[3]} 페이지`,
            'zh-TW': `共 ${m[1]} 條 · 第 ${m[2]}/${m[3]} 頁`,
            es: `${m[1]} registros · Pág. ${m[2]}/${m[3]}`,
            fr: `${m[1]} entrées · Page ${m[2]}/${m[3]}`,
            de: `${m[1]} Einträge · Seite ${m[2]}/${m[3]}`
          })
        : pick(l, {
            en: `${m[1]} logs`,
            ja: `全 ${m[1]} 件`,
            ko: `총 ${m[1]}건`,
            'zh-TW': `共 ${m[1]} 條`,
            es: `${m[1]} registros`,
            fr: `${m[1]} entrées`,
            de: `${m[1]} Einträge`
          })
    },
    {
      re: /^第$/,
      fn: (_, l) => pick(l, { en: 'Page ', ja: 'ページ ', ko: '페이지 ', 'zh-TW': '第 ', es: 'Pág. ', fr: 'Page ', de: 'Seite ' })
    },
    {
      re: /^\/\s*(\d+)\s*页\s*·\s*每页\s*(\d+)\s*条\s*·\s*共\s*(\d+)\s*条$/,
      fn: (m, l) => pick(l, {
        en: ` / ${m[1]} · ${m[2]}/page · ${m[3]} total`,
        ja: ` / ${m[1]} · ${m[2]}件/頁 · 全 ${m[3]} 件`,
        ko: ` / ${m[1]} · 페이지당 ${m[2]}건 · 총 ${m[3]}건`,
        'zh-TW': ` / ${m[1]} 頁 · 每頁 ${m[2]} 條 · 共 ${m[3]} 條`,
        es: ` / ${m[1]} · ${m[2]}/pág. · ${m[3]} total`,
        fr: ` / ${m[1]} · ${m[2]}/page · ${m[3]} au total`,
        de: ` / ${m[1]} · ${m[2]}/Seite · ${m[3]} gesamt`
      })
    },
    {
      re: /^目标:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Target: ${m[1]}`,
        ja: `対象: ${m[1]}`,
        ko: `대상: ${m[1]}`,
        'zh-TW': `目標: ${m[1]}`,
        es: `Objetivo: ${m[1]}`,
        fr: `Cible : ${m[1]}`,
        de: `Ziel: ${m[1]}`
      })
    },
    {
      re: /^约合\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `≈ ${m[1]}`,
        ja: `約 ${m[1]}`,
        ko: `약 ${m[1]}`,
        'zh-TW': `約合 ${m[1]}`,
        es: `≈ ${m[1]}`,
        fr: `≈ ${m[1]}`,
        de: `≈ ${m[1]}`
      })
    },
    {
      re: /^当前折合：(.+)$/,
      fn: (m, l) => {
        const dur = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Equals: ${dur}`,
          ja: `換算：${dur}`,
          ko: `환산: ${dur}`,
          'zh-TW': `目前折合：${dur}`,
          es: `Equivale a: ${dur}`,
          fr: `Équivaut à : ${dur}`,
          de: `Entspricht: ${dur}`
        });
      }
    },
    // Dynamic frontend document titles
    {
      re: /^可选，例如：(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Optional, e.g. ${m[1]}`,
        ja: `任意、例：${m[1]}`,
        ko: `선택, 예: ${m[1]}`,
        'zh-TW': `可選，例如：${m[1]}`,
        es: `Opcional, ej.: ${m[1]}`,
        fr: `Optionnel, ex. : ${m[1]}`,
        de: `Optional, z. B. ${m[1]}`
      })
    },
    {
      re: /^例如：(.+)$/,
      fn: (m, l) => {
        const inner = m[1]
          .replace('（自建 MinIO 可填 us-east-1 或留空）', pick(l, {
            en: ' (use us-east-1 or leave blank for MinIO)',
            ja: '（自社MinIOは us-east-1 または空欄）',
            ko: ' (MinIO는 us-east-1 또는 비워둠)',
            'zh-TW': '（自建 MinIO 可填 us-east-1 或留空）',
            es: ' (usa us-east-1 o déjalo vacío en MinIO)',
            fr: ' (us-east-1 ou vide pour MinIO)',
            de: ' (für MinIO us-east-1 oder leer lassen)'
          }))
          .replace(/ 或 /g, pick(l, { en: ' or ', ja: ' または ', ko: ' 또는 ', 'zh-TW': ' 或 ', es: ' o ', fr: ' ou ', de: ' oder ' }));
        return pick(l, {
          en: `e.g. ${inner}`,
          ja: `例：${inner}`,
          ko: `예: ${inner}`,
          'zh-TW': `例如：${inner}`,
          es: `Ej.: ${inner}`,
          fr: `Ex. : ${inner}`,
          de: `z. B. ${inner}`
        });
      }
    },
    {
      re: /^✕ (保存失败|测试未通过)：(.+)$/,
      fn: (m, l) => {
        const detail = translateCore(m[2].trim(), l);
        return m[1] === '保存失败'
          ? pick(l, { en: `✕ Save failed: ${detail}`, ja: `✕ 保存失敗：${detail}`, ko: `✕ 저장 실패: ${detail}`, 'zh-TW': `✕ 儲存失敗：${detail}`, es: `✕ Error al guardar: ${detail}`, fr: `✕ Échec de sauvegarde : ${detail}`, de: `✕ Speichern fehlgeschlagen: ${detail}` })
          : pick(l, { en: `✕ Probe failed: ${detail}`, ja: `✕ テスト失敗：${detail}`, ko: `✕ 테스트 실패: ${detail}`, 'zh-TW': `✕ 測試未通過：${detail}`, es: `✕ Prueba fallida: ${detail}`, fr: `✕ Test échoué : ${detail}`, de: `✕ Test fehlgeschlagen: ${detail}` });
      }
    },
    {
      re: /^正在测试\s+(MySQL|SQLite)\s+数据库连通性\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Testing ${m[1]} database connectivity...`,
        ja: `${m[1]} データベース接続をテスト中...`,
        ko: `${m[1]} 데이터베이스 연결 테스트 중...`,
        'zh-TW': `正在測試 ${m[1]} 資料庫連通性...`,
        es: `Probando conexión a ${m[1]}...`,
        fr: `Test de connexion ${m[1]}...`,
        de: `Teste ${m[1]}-Datenbankverbindung...`
      })
    },
    {
      re: /^正在连接\s+(.+)\s+并执行(真实读写擦除探针|基础连通性)测试\.\.\.$/,
      fn: (m, l) => {
        const prov = translateCore(m[1].trim(), l);
        const mode = translateCore(m[2].trim(), l);
        return pick(l, {
          en: `Connecting to ${prov} and running ${mode} test...`,
          ja: `${prov} に接続して${mode}テストを実行中...`,
          ko: `${prov}에 연결하여 ${mode} 테스트 실행 중...`,
          'zh-TW': `正在連線 ${prov} 並執行${mode}測試...`,
          es: `Conectando a ${prov} para prueba de ${mode}...`,
          fr: `Connexion à ${prov} pour test de ${mode}...`,
          de: `Verbinde mit ${prov} für ${mode}...`
        });
      }
    },
    {
      re: /^已保存「(.+)」配置$/,
      fn: (m, l) => {
        const p = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Saved "${p}" profile`,
          ja: `「${p}」設定を保存しました`,
          ko: `"${p}" 설정이 저장되었습니다`,
          'zh-TW': `已儲存「${p}」設定`,
          es: `Perfil «${p}» guardado`,
          fr: `Profil « ${p} » enregistré`,
          de: `Profil „${p}“ gespeichert`
        });
      }
    },
    {
      re: /^已保存并将「(.+)」设为当前生效存储引擎$/,
      fn: (m, l) => {
        const p = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Saved & activated "${p}" as current storage engine`,
          ja: `「${p}」を保存し、有効なストレージに切り替えました`,
          ko: `"${p}" 설정을 저장하고 활성 스토리지로 전환했습니다`,
          'zh-TW': `已儲存並將「${p}」設為目前生效儲存引擎`,
          es: `Perfil «${p}» guardado y activado`,
          fr: `Profil « ${p} » enregistré et activé`,
          de: `„${p}“ gespeichert und als aktiven Speicher gesetzt`
        });
      }
    },
    {
      re: /^强制销毁提取码\s+(\d{4})$/,
      fn: (m, l) => pick(l, {
        en: `Force-Destroy PIN ${m[1]}`,
        ja: `コード ${m[1]} の強制物理消去`,
        ko: `추출 코드 ${m[1]} 강제 파기`,
        'zh-TW': `強制銷毀提取碼 ${m[1]}`,
        es: `Destrucción forzada del PIN ${m[1]}`,
        fr: `Destruction forcée du PIN ${m[1]}`,
        de: `PIN ${m[1]} zwangslöschen`
      })
    },
    {
      re: /^确定立即从存储后端\s*\[([A-Z0-9]+)\]\s*永久删除提取码\s+(\d{4})\s+关联的所有文件与元数据吗？此操作无需用户提取密码且不可恢复。$/,
      fn: (m, l) => pick(l, {
        en: `Permanently delete all files and metadata for PIN ${m[2]} from backend [${m[1]}]? Bypasses user password and cannot be undone.`,
        ja: `バックエンド [${m[1]}] からコード ${m[2]} の全ファイルとメタデータを永久削除しますか？元に戻せません。`,
        ko: `백엔드 [${m[1]}]에서 추출 코드 ${m[2]}의 모든 파일과 메타데이터를 영구 삭제하시겠습니까? 복구할 수 없습니다.`,
        'zh-TW': `確定立即從儲存後端 [${m[1]}] 永久刪除提取碼 ${m[2]} 關聯的所有檔案與元資料嗎？此操作無需使用者提取密碼且不可復原。`,
        es: `¿Eliminar permanentemente archivos y metadatos del PIN ${m[2]} en [${m[1]}]? Acción irreversible.`,
        fr: `Supprimer définitivement fichiers et métadonnées du PIN ${m[2]} sur [${m[1]}] ? Irréversible.`,
        de: `Alle Dateien und Metadaten für PIN ${m[2]} auf [${m[1]}] endgültig löschen? Nicht widerrufbar.`
      })
    },
    {
      re: /^提取码\s+(\d{4})\s+已强制物理销毁$/,
      fn: (m, l) => pick(l, {
        en: `PIN ${m[1]} force-destroyed`,
        ja: `コード ${m[1]} を強制物理消去しました`,
        ko: `추출 코드 ${m[1]} 강제 파기 완료`,
        'zh-TW': `提取碼 ${m[1]} 已強制物理銷毀`,
        es: `PIN ${m[1]} destruido físicamente`,
        fr: `PIN ${m[1]} détruit physiquement`,
        de: `PIN ${m[1]} physisch gelöscht`
      })
    },
    {
      re: /^吊销 MCP 访问令牌「(.+)」$/,
      fn: (m, l) => pick(l, {
        en: `Revoke MCP Token "${m[1]}"`,
        ja: `MCPトークン「${m[1]}」の失効`,
        ko: `MCP 액세스 토큰 "${m[1]}" 폐기`,
        'zh-TW': `吊銷 MCP 存取權杖「${m[1]}」`,
        es: `Revocar token MCP «${m[1]}»`,
        fr: `Révoquer le jeton MCP « ${m[1]} »`,
        de: `MCP-Token „${m[1]}“ widerrufen`
      })
    },
    {
      re: /^确认立即吊销并永久删除令牌「(.+)」\((.+)\)\s*吗？吊销后所有正在使用该令牌的 AI 客户端（包括已建立的 SSE 会话）将立即失去访问权限。$/,
      fn: (m, l) => pick(l, {
        en: `Permanently revoke and delete token "${m[1]}" (${m[2]})? All AI clients using this token will lose access immediately.`,
        ja: `トークン「${m[1]}」(${m[2]}) を即座に失効・削除しますか？使用中の全AIクライアントは直ちにアクセス権を失います。`,
        ko: `토큰 "${m[1]}" (${m[2]})을 즉시 폐기하고 영구 삭제하시겠습니까? 사용 중인 모든 AI 클라이언트의 접근 권한이 즉시 차단됩니다.`,
        'zh-TW': `確認立即吊銷並永久刪除權杖「${m[1]}」(${m[2]}) 嗎？吊銷後所有正在使用該權杖的 AI 用戶端將立即失去存取權限。`,
        es: `¿Revocar y eliminar permanentemente el token «${m[1]}» (${m[2]})? Los clientes IA perderán acceso de inmediato.`,
        fr: `Révoquer définitivement le jeton « ${m[1]} » (${m[2]}) ? Les clients IA perdront immédiatement leur accès.`,
        de: `Token „${m[1]}“ (${m[2]}) sofort widerrufen und löschen? Alle verbundenen KI-Clients verlieren sofort den Zugriff.`
      })
    },
    {
      re: /^令牌「(.+)」已吊销$/,
      fn: (m, l) => pick(l, {
        en: `Token "${m[1]}" revoked`,
        ja: `トークン「${m[1]}」を失効しました`,
        ko: `토큰 "${m[1]}" 폐기 완료`,
        'zh-TW': `權杖「${m[1]}」已吊銷`,
        es: `Token «${m[1]}» revocado`,
        fr: `Jeton « ${m[1]} » révoqué`,
        de: `Token „${m[1]}“ widerrufen`
      })
    },
    {
      re: /^令牌「(.+)」已签发（一次性明文展示）$/,
      fn: (m, l) => pick(l, {
        en: `Token "${m[1]}" Issued (One-Time Plaintext Display)`,
        ja: `トークン「${m[1]}」を発行しました（今回限り平文表示）`,
        ko: `토큰 "${m[1]}" 발급됨 (일회성 평문 표시)`,
        'zh-TW': `權杖「${m[1]}」已簽發（一次性明文展示）`,
        es: `Token «${m[1]}» emitido (mostrado una sola vez)`,
        fr: `Jeton « ${m[1]} » émis (affiché une seule fois)`,
        de: `Token „${m[1]}“ ausgestellt (einmalige Klartextanzeige)`
      })
    },
    {
      re: /^已导出\s+([A-Z]+)\s+审计报表$/,
      fn: (m, l) => pick(l, {
        en: `Exported ${m[1]} audit report`,
        ja: `${m[1]} 監査レポートを出力しました`,
        ko: `${m[1]} 감사 보고서를 내보냈습니다`,
        'zh-TW': `已匯出 ${m[1]} 稽核報表`,
        es: `Informe ${m[1]} exportado`,
        fr: `Rapport ${m[1]} exporté`,
        de: `${m[1]}-Auditbericht exportiert`
      })
    },
    {
      re: /^已清理\s+(\d+)\s*条历史审计日志$/,
      fn: (m, l) => pick(l, {
        en: `Pruned ${m[1]} historical audit log(s)`,
        ja: `${m[1]} 件の古い監査ログを整理しました`,
        ko: `과거 감사 로그 ${m[1]}건을 정리했습니다`,
        'zh-TW': `已清理 ${m[1]} 條歷史稽核日誌`,
        es: `Se limpiaron ${m[1]} registros de auditoría`,
        fr: `${m[1]} entrées d’audit nettoyées`,
        de: `${m[1]} historische Audit-Einträge bereinigt`
      })
    },
    {
      re: /^过期巡检完成，共清理回收\s+(\d+)\s*项数据(.*)$/,
      fn: (m, l) => pick(l, {
        en: `Expired sweep finished — reclaimed ${m[1]} item(s)`,
        ja: `期限切れスキャン完了：${m[1]} 件を回収しました`,
        ko: `만료 스캔 완료: 총 ${m[1]}개 항목 정리됨`,
        'zh-TW': `過期巡檢完成，共清理回收 ${m[1]} 項資料`,
        es: `Limpieza completada: ${m[1]} elemento(s) recuperados`,
        fr: `Nettoyage terminé : ${m[1]} élément(s) purgés`,
        de: `Bereinigung abgeschlossen – ${m[1]} Einträge entfernt`
      })
    },
    {
      re: /^已永久清空\s+(\d+)\s*项在存中转数据(.*)$/,
      fn: (m, l) => pick(l, {
        en: `Permanently purged ${m[1]} active relay item(s)`,
        ja: `保管中の ${m[1]} 件を完全消去しました`,
        ko: `보관 중인 ${m[1]}개 항목을 영구 비웠습니다`,
        'zh-TW': `已永久清空 ${m[1]} 項在存中轉資料`,
        es: `Se purgaron permanentemente ${m[1]} elemento(s)`,
        fr: `${m[1]} élément(s) actifs purgés définitivement`,
        de: `${m[1]} aktive Einträge endgültig gelöscht`
      })
    },
    {
      re: /^小文件临时中转站 - 多文件打包与4位提取码 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `File Relay — Multi-File ZIP & 4-Digit PIN — ${m[1]}`,
        ja: `ファイル一時中継 - 複数ファイルZIP＆4桁コード - ${m[1]}`,
        ko: `파일 임시 릴레이 - 다중 파일 ZIP 및 4자리 코드 - ${m[1]}`,
        'zh-TW': `小檔案臨時中轉站 - 多檔案打包與4位提取碼 - ${m[1]}`,
        es: `Relé de Archivos — ZIP y PIN de 4 dígitos — ${m[1]}`,
        fr: `Relais de Fichiers — ZIP & PIN à 4 chiffres — ${m[1]}`,
        de: `Datei-Relay — Multi-Datei-ZIP & 4-stelliger PIN — ${m[1]}`
      })
    },
    {
      re: /^临时图片中转站 - 剪贴板贴图与阅后自毁 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `Image Gallery — Clipboard Paste & Auto-Burn — ${m[1]}`,
        ja: `画像一時中継 - クリップボード貼付＆閲覧後消去 - ${m[1]}`,
        ko: `임시 이미지 갤러리 - 클립보드 붙여넣기 및 자동 파기 - ${m[1]}`,
        'zh-TW': `臨時圖片中轉站 - 剪貼簿貼圖與閱後自毀 - ${m[1]}`,
        es: `Galería Temporal — Portapapeles y Autodestrucción — ${m[1]}`,
        fr: `Galerie d’Images — Presse-papiers & Auto-destruction — ${m[1]}`,
        de: `Bildergalerie — Zwischenablage & Selbstlöschung — ${m[1]}`
      })
    },
    {
      re: /^文本临时中转站 - 纯文本与密码安全暂存 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `Burn-After-Read Text — Byte-Exact Secret Relay — ${m[1]}`,
        ja: `テキスト一時中継 - 機密メモ・読後焼却 - ${m[1]}`,
        ko: `임시 텍스트 릴레이 - 보안 메모 및 열람 후 파기 - ${m[1]}`,
        'zh-TW': `文字臨時中轉站 - 純文字與密碼安全暫存 - ${m[1]}`,
        es: `Texto Efímero — Notas y Secretos — ${m[1]}`,
        fr: `Texte Éphémère — Notes & Secrets — ${m[1]}`,
        de: `Text-Relay — Bytegenaue Einmal-Notizen — ${m[1]}`
      })
    },
    {
      re: /^局域网飞传 - P2P极速互传与同网设备发现 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `LAN P2P Drop — Direct WebRTC & Auto-Discovery — ${m[1]}`,
        ja: `LAN P2P高速転送 - WebRTC直結＆同一LAN検出 - ${m[1]}`,
        ko: `LAN P2P 빠른 전송 - WebRTC 직결 및 자동 탐색 - ${m[1]}`,
        'zh-TW': `區域網路飛傳 - P2P極速互傳與同網裝置發現 - ${m[1]}`,
        es: `P2P en LAN — Transferencia Directa WebRTC — ${m[1]}`,
        fr: `Transfert P2P LAN — WebRTC Direct & Découverte — ${m[1]}`,
        de: `LAN-P2P-Drop — WebRTC-Direkttransfer — ${m[1]}`
      })
    },
    {
      re: /^MCP 智能接入中心 - AI 客户端一键接入文件中转站 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `MCP Integration Hub — Connect AI Agents in 1 Click — ${m[1]}`,
        ja: `MCP スマート連携センター - AIクライアント設定生成 - ${m[1]}`,
        ko: `MCP 스마트 연동 허브 - AI 클라이언트 원클릭 연동 - ${m[1]}`,
        'zh-TW': `MCP 智慧接入中心 - AI 用戶端一鍵接入檔案中轉站 - ${m[1]}`,
        es: `Centro MCP — Conecta Agentes IA en 1 Clic — ${m[1]}`,
        fr: `Centre MCP — Connectez vos Agents IA en 1 Clic — ${m[1]}`,
        de: `MCP-Integrationszentrum — KI-Clients per Klick verbinden — ${m[1]}`
      })
    },
    // Additional dynamic template patterns across P2P & Admin Console
    {
      re: /^(\d+)\s*个中转对象$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} object(s)`,
        ja: `${m[1]} オブジェクト`,
        ko: `${m[1]}개 객체`,
        'zh-TW': `${m[1]} 個中轉物件`,
        es: `${m[1]} objeto(s)`,
        fr: `${m[1]} objet(s)`,
        de: `${m[1]} Objekt(e)`
      })
    },
    {
      re: /^(?:·\s*)?延迟\s*([\d.]+)\s*ms$/,
      fn: (m, l) => pick(l, {
        en: `Latency ${m[1]} ms`,
        ja: `遅延 ${m[1]} ms`,
        ko: `지연 ${m[1]} ms`,
        'zh-TW': `延遲 ${m[1]} ms`,
        es: `Latencia ${m[1]} ms`,
        fr: `Latence ${m[1]} ms`,
        de: `Latenz ${m[1]} ms`
      })
    },
    {
      re: /^(?:·\s*)?往返耗时\s*([\d.]+)\s*ms$/,
      fn: (m, l) => pick(l, {
        en: `RTT ${m[1]} ms`,
        ja: `往復 ${m[1]} ms`,
        ko: `왕복 ${m[1]} ms`,
        'zh-TW': `往返耗時 ${m[1]} ms`,
        es: `RTT ${m[1]} ms`,
        fr: `RTT ${m[1]} ms`,
        de: `RTT ${m[1]} ms`
      })
    },
    {
      re: /^(?:·\s*)?版本\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Version ${m[1]}`,
        ja: `バージョン ${m[1]}`,
        ko: `버전 ${m[1]}`,
        'zh-TW': `版本 ${m[1]}`,
        es: `Versión ${m[1]}`,
        fr: `Version ${m[1]}`,
        de: `Version ${m[1]}`
      })
    },
    {
      re: /^创建于\s+([^|]+)$/,
      fn: (m, l) => {
        const dt = m[1].trim();
        return pick(l, {
          en: `Created ${dt}`,
          ja: `作成 ${dt}`,
          ko: `생성 ${dt}`,
          'zh-TW': `建立於 ${dt}`,
          es: `Creado ${dt}`,
          fr: `Créé le ${dt}`,
          de: `Erstellt ${dt}`
        });
      }
    },
    {
      re: /^到期于\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Expires ${m[1]}`,
        ja: `期限 ${m[1]}`,
        ko: `만료 ${m[1]}`,
        'zh-TW': `到期於 ${m[1]}`,
        es: `Caduca ${m[1]}`,
        fr: `Expire le ${m[1]}`,
        de: `Ablauf ${m[1]}`
      })
    },
    {
      re: /^存储后端:\s*(.+)$/,
      fn: (m, l) => {
        const name = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Storage: ${name}`,
          ja: `保存先: ${name}`,
          ko: `스토리지: ${name}`,
          'zh-TW': `儲存後端: ${name}`,
          es: `Almacenamiento: ${name}`,
          fr: `Stockage : ${name}`,
          de: `Speicher: ${name}`
        });
      }
    },
    {
      re: /^(.+)（本次清理数量：(\d+)\s*项）$/,
      fn: (m, l) => {
        const head = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `${head} (Cleaned this run: ${m[2]} item(s))`,
          ja: `${head}（今回の清掃件数：${m[2]} 件）`,
          ko: `${head} (이번 정리 수량: ${m[2]}개)`,
          'zh-TW': `${head}（本次清理數量：${m[2]} 項）`,
          es: `${head} (Limpiados: ${m[2]} elemento(s))`,
          fr: `${head} (Éléments nettoyés : ${m[2]})`,
          de: `${head} (Bereinigt: ${m[2]} Einträge)`
        });
      }
    },
    {
      re: /^(.+)（累计销毁数量：(\d+)\s*项）$/,
      fn: (m, l) => {
        const head = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `${head} (Total purged: ${m[2]} item(s))`,
          ja: `${head}（消去合計：${m[2]} 件）`,
          ko: `${head} (총 파기 수량: ${m[2]}개)`,
          'zh-TW': `${head}（累計銷毀數量：${m[2]} 項）`,
          es: `${head} (Total purgado: ${m[2]} elemento(s))`,
          fr: `${head} (Total purgé : ${m[2]})`,
          de: `${head} (Gesamt gelöscht: ${m[2]} Einträge)`
        });
      }
    },
    {
      re: /^(.+)，旧会话已安全失效，请使用新密码重新登录。$/,
      fn: (m, l) => {
        const head = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `${head}. Previous sessions were invalidated; please sign in with your new password.`,
          ja: `${head}。旧セッションは無効化されました。新しいパスワードで再ログインしてください。`,
          ko: `${head}. 기존 세션이 만료되었습니다. 새 비밀번호로 다시 로그인하세요.`,
          'zh-TW': `${head}，舊工作階段已安全失效，請使用新密碼重新登入。`,
          es: `${head}. Las sesiones anteriores se cerraron; inicia sesión con la nueva contraseña.`,
          fr: `${head}. Les anciennes sessions ont été révoquées ; reconnectez-vous avec le nouveau mot de passe.`,
          de: `${head}. Alte Sitzungen wurden beendet; bitte mit dem neuen Passwort anmelden.`
        });
      }
    },
    {
      re: /^已导出\s+(.+)\s+审计报表$/,
      fn: (m, l) => pick(l, {
        en: `Exported ${m[1]} audit report`,
        ja: `${m[1]} 監査レポートをエクスポートしました`,
        ko: `${m[1]} 감사 보고서를 내보냈습니다`,
        'zh-TW': `已匯出 ${m[1]} 稽核報表`,
        es: `Informe de auditoría ${m[1]} exportado`,
        fr: `Rapport d’audit ${m[1]} exporté`,
        de: `${m[1]}-Auditbericht exportiert`
      })
    },
    {
      re: /^正在测试\s+(.+)\s+数据库连通性\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Testing ${m[1]} database connectivity...`,
        ja: `${m[1]} データベース接続をテスト中...`,
        ko: `${m[1]} 데이터베이스 연결 테스트 중...`,
        'zh-TW': `正在測試 ${m[1]} 資料庫連通性...`,
        es: `Probando conectividad con ${m[1]}...`,
        fr: `Test de connexion à la base ${m[1]}...`,
        de: `Teste ${m[1]}-Datenbankverbindung...`
      })
    },
    {
      re: /^服务器响应异常\s*\(HTTP\s*(\d+)\)$/,
      fn: (m, l) => pick(l, {
        en: `Unexpected server response (HTTP ${m[1]})`,
        ja: `サーバー応答エラー (HTTP ${m[1]})`,
        ko: `서버 응답 오류 (HTTP ${m[1]})`,
        'zh-TW': `伺服器回應異常 (HTTP ${m[1]})`,
        es: `Respuesta inesperada del servidor (HTTP ${m[1]})`,
        fr: `Réponse serveur inattendue (HTTP ${m[1]})`,
        de: `Unerwartete Serverantwort (HTTP ${m[1]})`
      })
    },
    {
      re: /^当前使用自定义 Endpoint:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Using custom Endpoint: ${m[1]}`,
        ja: `カスタム Endpoint 使用中: ${m[1]}`,
        ko: `사용자 지정 Endpoint 사용 중: ${m[1]}`,
        'zh-TW': `目前使用自訂 Endpoint: ${m[1]}`,
        es: `Endpoint personalizado activo: ${m[1]}`,
        fr: `Endpoint personnalisé actif : ${m[1]}`,
        de: `Aktiver benutzerdefinierter Endpoint: ${m[1]}`
      })
    },
    {
      re: /^自动拼装 Endpoint:\s*([^\s(]+)\s*\((.+)\)$/,
      fn: (m, l) => {
        const mode = translateCore(m[2].trim(), l);
        return pick(l, {
          en: `Auto-derived Endpoint: ${m[1]} (${mode})`,
          ja: `自動生成 Endpoint: ${m[1]} (${mode})`,
          ko: `자동 완성 Endpoint: ${m[1]} (${mode})`,
          'zh-TW': `自動拼裝 Endpoint: ${m[1]} (${mode})`,
          es: `Endpoint autoderivado: ${m[1]} (${mode})`,
          fr: `Endpoint dérivé automatiquement : ${m[1]} (${mode})`,
          de: `Automatisch abgeleiteter Endpoint: ${m[1]} (${mode})`
        });
      }
    },
    {
      re: /^设备\s+(\d+)$/,
      fn: (m, l) => pick(l, {
        en: `Device ${m[1]}`,
        ja: `デバイス ${m[1]}`,
        ko: `기기 ${m[1]}`,
        'zh-TW': `裝置 ${m[1]}`,
        es: `Dispositivo ${m[1]}`,
        fr: `Appareil ${m[1]}`,
        de: `Gerät ${m[1]}`
      })
    },
    {
      re: /^(.+)\s+已连接$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} connected`,
        ja: `${m[1]} と接続しました`,
        ko: `${m[1]} 연결됨`,
        'zh-TW': `${m[1]} 已連線`,
        es: `${m[1]} conectado`,
        fr: `${m[1]} connecté`,
        de: `${m[1]} verbunden`
      })
    },
    {
      re: /^(.+)\s+请求发送文件:\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} wants to send file: ${m[2]}`,
        ja: `${m[1]} からファイル送信リクエスト: ${m[2]}`,
        ko: `${m[1]} 기기의 파일 전송 요청: ${m[2]}`,
        'zh-TW': `${m[1]} 請求傳送檔案: ${m[2]}`,
        es: `${m[1]} quiere enviar archivo: ${m[2]}`,
        fr: `${m[1]} souhaite envoyer le fichier : ${m[2]}`,
        de: `${m[1]} möchte Datei senden: ${m[2]}`
      })
    },
    {
      re: /^(\d+)\/(\d+)\s*台接收$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]}/${m[2]} peers`,
        ja: `${m[1]}/${m[2]} 台受信`,
        ko: `${m[1]}/${m[2]}대 수신`,
        'zh-TW': `${m[1]}/${m[2]} 台接收`,
        es: `${m[1]}/${m[2]} disp.`,
        fr: `${m[1]}/${m[2]} app.`,
        de: `${m[1]}/${m[2]} Geräte`
      })
    },
    {
      re: /^发送中\s+(\d+)%\s*\((\d+)\/(\d+)\s*台完成\)$/,
      fn: (m, l) => pick(l, {
        en: `Sending ${m[1]}% (${m[2]}/${m[3]} done)`,
        ja: `送信中 ${m[1]}% (${m[2]}/${m[3]} 台完了)`,
        ko: `전송 중 ${m[1]}% (${m[2]}/${m[3]}대 완료)`,
        'zh-TW': `傳送中 ${m[1]}% (${m[2]}/${m[3]} 台完成)`,
        es: `Enviando ${m[1]}% (${m[2]}/${m[3]} listos)`,
        fr: `Envoi ${m[1]}% (${m[2]}/${m[3]} terminés)`,
        de: `Sende ${m[1]}% (${m[2]}/${m[3]} fertig)`
      })
    },
    {
      re: /^发送完成\s*\((.+)\)$/,
      fn: (m, l) => {
        const tag = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Sent (${tag})`,
          ja: `送信完了 (${tag})`,
          ko: `전송 완료 (${tag})`,
          'zh-TW': `傳送完成 (${tag})`,
          es: `Enviado (${tag})`,
          fr: `Envoyé (${tag})`,
          de: `Gesendet (${tag})`
        });
      }
    },
    {
      re: /^已发送\s+(\d+)\s*台，等待其余\s+(\d+)\s*台确认\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Sent to ${m[1]} peer(s), waiting for ${m[2]} more...`,
        ja: `${m[1]} 台へ送信完了、残り ${m[2]} 台の承認待ち...`,
        ko: `${m[1]}대 전송 완료, 나머지 ${m[2]}대 수락 대기 중...`,
        'zh-TW': `已傳送 ${m[1]} 台，等待其餘 ${m[2]} 台確認...`,
        es: `Enviado a ${m[1]}, esperando a ${m[2]} más...`,
        fr: `Envoyé à ${m[1]}, en attente de ${m[2]} autre(s)...`,
        de: `An ${m[1]} gesendet, warte auf ${m[2]} weitere...`
      })
    },
    {
      re: /^等待对方确认接收\.\.\.\s*\((\d+)\s*台待确认\)$/,
      fn: (m, l) => pick(l, {
        en: `Waiting for recipient confirmation... (${m[1]} pending)`,
        ja: `相手の受信承認を待機中... (${m[1]} 台未承認)`,
        ko: `상대방 수신 수락 대기 중... (${m[1]}대 대기)`,
        'zh-TW': `等待對方確認接收... (${m[1]} 台待確認)`,
        es: `Esperando confirmación... (${m[1]} pendiente(s))`,
        fr: `En attente d’acceptation... (${m[1]} en attente)`,
        de: `Warte auf Bestätigung... (${m[1]} ausstehend)`
      })
    },
    {
      re: /^登录失败次数过多，当前 IP 已临时封禁，请\s*(.+?)后再试$/,
      fn: (m, l) => {
        const wait = translateCore(m[1].trim(), l);
        return pick(l, {
          en: `Too many failed login attempts; your IP is temporarily locked. Retry in ${wait}.`,
          ja: `ログイン失敗回数が上限に達したため、現在のIPは一時ロックされました。${wait}後に再試行してください。`,
          ko: `로그인 실패 횟수 초과로 현재 IP가 일시 차단되었습니다. ${wait} 후 다시 시도하세요.`,
          'zh-TW': `登入失敗次數過多，目前 IP 已臨時封鎖，請 ${wait}後再試`,
          es: `Demasiados intentos fallidos; IP bloqueada temporalmente. Reintenta en ${wait}.`,
          fr: `Trop d’échecs de connexion ; IP temporairement bloquée. Réessayez dans ${wait}.`,
          de: `Zu viele Fehlversuche; Ihre IP ist vorübergehend gesperrt. Bitte in ${wait} erneut versuchen.`
        });
      }
    },
    {
      re: /^✓\s*后台安全入口路径已更新并立即生效：(.+)$/,
      fn: (m, l) => pick(l, {
        en: `✓ Secret admin entrance path updated and active immediately: ${m[1]}`,
        ja: `✓ 秘密エントリパスを更新し、即時反映しました：${m[1]}`,
        ko: `✓ 보안 진입 경로가 업데이트되어 즉시 적용되었습니다: ${m[1]}`,
        'zh-TW': `✓ 後台安全入口路徑已更新並立即生效：${m[1]}`,
        es: `✓ Ruta secreta actualizada y activa al instante: ${m[1]}`,
        fr: `✓ Chemin d’accès secret mis à jour et actif immédiatement : ${m[1]}`,
        de: `✓ Geheimer Zugangspfad aktualisiert und sofort aktiv: ${m[1]}`
      })
    },
    {
      re: /^当前 IP 上传过于频繁（限每\s*(\d+)\s*秒\s*(\d+)\s*次），请\s*(\d+)\s*秒后再试$/,
      fn: (m, l) => pick(l, {
        en: `Too many uploads from your IP (max ${m[2]} per ${m[1]}s). Please retry in ${m[3]}s.`,
        ja: `現在のIPからの送信が頻繁すぎます（${m[1]}秒あたり最大${m[2]}回）。${m[3]}秒後に再試行してください。`,
        ko: `현재 IP의 업로드가 너무 빈번합니다 (${m[1]}초당 최대 ${m[2]}회). ${m[3]}초 후 다시 시도하세요.`,
        'zh-TW': `目前 IP 上傳過於頻繁（限每 ${m[1]} 秒 ${m[2]} 次），請 ${m[3]} 秒後再試`,
        es: `Demasiadas subidas desde tu IP (máx. ${m[2]} cada ${m[1]}s). Reintenta en ${m[3]}s.`,
        fr: `Trop d’envois depuis votre IP (max ${m[2]} par ${m[1]}s). Réessayez dans ${m[3]}s.`,
        de: `Zu viele Uploads von Ihrer IP (max. ${m[2]} pro ${m[1]}s). Bitte in ${m[3]}s erneut versuchen.`
      })
    },
    {
      re: /^当前 IP 同时在存中转项已达上限（最多\s*(\d+)\s*项），请等待旧内容到期或手动销毁后再试$/,
      fn: (m, l) => pick(l, {
        en: `Your IP has reached the active items limit (max ${m[1]} active items). Wait for older items to expire or destroy them first.`,
        ja: `現在のIPの同時保管上限（最大${m[1]}件）に達しました。古いアイテムの期限切れを待つか手動消去してください。`,
        ko: `현재 IP의 동시 보관 항목 상한(최대 ${m[1]}개)에 도달했습니다. 이전 항목이 만료되거나 수동 파기한 후 다시 시도하세요.`,
        'zh-TW': `目前 IP 同時在存中轉項已達上限（最多 ${m[1]} 項），請等待舊內容到期或手動銷毀後再試`,
        es: `Tu IP alcanzó el límite de elementos activos (máx. ${m[1]}). Espera a que caduquen o destrúyelos primero.`,
        fr: `Votre IP a atteint la limite d’éléments actifs (max ${m[1]}). Attendez leur expiration ou détruisez-les d’abord.`,
        de: `Ihre IP hat das Limit aktiver Einträge erreicht (max. ${m[1]}). Warten Sie auf den Ablauf oder löschen Sie alte Einträge.`
      })
    },
    {
      re: /^当前 IP 同时占用在存空间已超上限（上限\s*(\d+)\s*MB，当前已占\s*(.+)），请先手动销毁旧中转项或等待到期释放$/,
      fn: (m, l) => pick(l, {
        en: `Your IP has reached the active storage limit (max ${m[1]} MB, currently using ${m[2]}). Destroy older items or wait for expiry.`,
        ja: `現在のIPの同時保管容量上限（上限 ${m[1]} MB、現在 ${m[2]}）を超えています。古いアイテムを消去するか期限切れをお待ちください。`,
        ko: `현재 IP의 동시 보관 용량 상한(최대 ${m[1]} MB, 현재 사용 ${m[2]})을 초과했습니다. 이전 항목을 파기하거나 만료를 기다려 주세요.`,
        'zh-TW': `目前 IP 同時佔用在存空間已超上限（上限 ${m[1]} MB，目前已佔 ${m[2]}），請先手動銷毀舊中轉項或等待到期釋放`,
        es: `Tu IP superó el límite de almacenamiento activo (máx. ${m[1]} MB, en uso ${m[2]}). Destruye elementos antiguos o espera su caducidad.`,
        fr: `Votre IP dépasse le quota d’espace actif (max ${m[1]} Mo, utilisé ${m[2]}). Détruisez vos anciens éléments ou attendez leur expiration.`,
        de: `Ihre IP überschreitet das aktive Speicherlimit (max. ${m[1]} MB, belegt ${m[2]}). Löschen Sie alte Einträge oder warten Sie auf Ablauf.`
      })
    },
    {
      re: /^当前 IP 在\s*(\d+)\s*秒窗口内累计上传流量已达上限（上限\s*(\d+)\s*MB，已用\s*(.+)），请\s*(\d+)\s*秒后再试$/,
      fn: (m, l) => pick(l, {
        en: `Your IP reached the ${m[1]}s upload traffic cap (max ${m[2]} MB, used ${m[3]}). Retry in ${m[4]}s.`,
        ja: `現在のIPの ${m[1]} 秒間累計アップロード上限（上限 ${m[2]} MB、使用済み ${m[3]}）に達しました。${m[4]} 秒後に再試行してください。`,
        ko: `현재 IP의 ${m[1]}초 누적 업로드 트래픽 상한(최대 ${m[2]} MB, 사용 ${m[3]})에 도달했습니다. ${m[4]}초 후 다시 시도하세요.`,
        'zh-TW': `目前 IP 在 ${m[1]} 秒視窗內累計上傳流量已達上限（上限 ${m[2]} MB，已用 ${m[3]}），請 ${m[4]} 秒後再試`,
        es: `Tu IP alcanzó el límite de tráfico de ${m[2]} MB en ${m[1]}s (usado ${m[3]}). Reintenta en ${m[4]}s.`,
        fr: `Votre IP a atteint le plafond de trafic de ${m[2]} Mo sur ${m[1]}s (utilisé ${m[3]}). Réessayez dans ${m[4]}s.`,
        de: `Ihre IP hat das Upload-Volumenlimit von ${m[2]} MB in ${m[1]}s erreicht (${m[3]} genutzt). Bitte in ${m[4]}s erneut versuchen.`
      })
    },
    {
      re: /^当前 IP 提交反馈过于频繁（限每\s*(\d+)\s*秒\s*(\d+)\s*条），请\s*(\d+)\s*秒后再试$/,
      fn: (m, l) => pick(l, {
        en: `Too many feedback submissions from your IP (max ${m[2]} per ${m[1]}s). Retry in ${m[3]}s.`,
        ja: `現在のIPからのフィードバック送信が多すぎます（${m[1]}秒あたり最大${m[2]}件）。${m[3]}秒後に再試行してください。`,
        ko: `현재 IP에서 피드백 제출이 너무 빈번합니다(${m[1]}초당 최대 ${m[2]}건). ${m[3]}초 후 다시 시도하세요.`,
        'zh-TW': `目前 IP 提交回饋過於頻繁（限每 ${m[1]} 秒 ${m[2]} 條），請 ${m[3]} 秒後再試`,
        es: `Demasiadas sugerencias desde tu IP (máx. ${m[2]} cada ${m[1]}s). Reintenta en ${m[3]}s.`,
        fr: `Trop de retours envoyés depuis votre IP (max ${m[2]} par ${m[1]}s). Réessayez dans ${m[3]}s.`,
        de: `Zu viele Feedback-Beiträge von Ihrer IP (max. ${m[2]} pro ${m[1]}s). Bitte in ${m[3]}s erneut versuchen.`
      })
    },
    // Structured [ERROR_CODE] prefix wrapper
    {
      re: /^\[([A-Z0-9_]+)\]\s+(.+?)(?:（(.+)）)?$/,
      fn: (m, l) => {
        const body = translateCore(m[2].trim(), l);
        const hint = m[3] ? translateCore(m[3].trim(), l) : '';
        return hint ? `[${m[1]}] ${body} (${hint})` : `[${m[1]}] ${body}`;
      }
    },
    // Quota specs chips in /pan, /img, /txt
    {
      re: /^单文件 ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `File ≤ ${m[1]}`, ja: `単一ファイル ≤ ${m[1]}`, ko: `단일 파일 ≤ ${m[1]}`, 'zh-TW': `單檔案 ≤ ${m[1]}`, es: `Archivo ≤ ${m[1]}`, fr: `Fichier ≤ ${m[1]}`, de: `Einzeldatei ≤ ${m[1]}` })
    },
    {
      re: /^单图 ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `Image ≤ ${m[1]}`, ja: `単一画像 ≤ ${m[1]}`, ko: `단일 이미지 ≤ ${m[1]}`, 'zh-TW': `單圖 ≤ ${m[1]}`, es: `Imagen ≤ ${m[1]}`, fr: `Image ≤ ${m[1]}`, de: `Einzelbild ≤ ${m[1]}` })
    },
    {
      re: /^单批总计 ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `Batch ≤ ${m[1]}`, ja: `一括合計 ≤ ${m[1]}`, ko: `묶음 합계 ≤ ${m[1]}`, 'zh-TW': `單批總計 ≤ ${m[1]}`, es: `Lote ≤ ${m[1]}`, fr: `Lot ≤ ${m[1]}`, de: `Stapel ≤ ${m[1]}` })
    },
    {
      re: /^单条文本 ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `Text ≤ ${m[1]}`, ja: `テキスト ≤ ${m[1]}`, ko: `텍스트 ≤ ${m[1]}`, 'zh-TW': `單條文字 ≤ ${m[1]}`, es: `Texto ≤ ${m[1]}`, fr: `Texte ≤ ${m[1]}`, de: `Text ≤ ${m[1]}` })
    },
    {
      re: /^单批最多 (\d+) (个|张)$/,
      fn: (m, l) => pick(l, { en: `Max ${m[1]} files/batch`, ja: `最大 ${m[1]} 件/回`, ko: `최대 ${m[1]}개/회`, 'zh-TW': `單批最多 ${m[1]} ${m[2]}`, es: `Máx. ${m[1]}/lote`, fr: `Max ${m[1]}/lot`, de: `Max. ${m[1]}/Stapel` })
    },
    {
      re: /^单 IP 在存 ≤ (\d+) 项$/,
      fn: (m, l) => pick(l, { en: `IP Active Items ≤ ${m[1]}`, ja: `IP同時保管 ≤ ${m[1]} 件`, ko: `IP 동시 보관 ≤ ${m[1]}건`, 'zh-TW': `單 IP 在存 ≤ ${m[1]} 項`, es: `Elementos activos IP ≤ ${m[1]}`, fr: `Éléments actifs IP ≤ ${m[1]}`, de: `IP-Einträge ≤ ${m[1]}` })
    },
    {
      re: /^单 IP 在存(?:空间)? ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `IP Active Quota ≤ ${m[1]}`, ja: `IP同時保管 ≤ ${m[1]}`, ko: `IP 동시 보관 ≤ ${m[1]}`, 'zh-TW': `單 IP 在存 ≤ ${m[1]}`, es: `Espacio activo IP ≤ ${m[1]}`, fr: `Quota actif IP ≤ ${m[1]}`, de: `IP-Speicher ≤ ${m[1]}` })
    },
    {
      re: /^单 IP 窗口流量 ≤ (.+)$/,
      fn: (m, l) => pick(l, { en: `IP Window Traffic ≤ ${m[1]}`, ja: `IP時間枠通信量 ≤ ${m[1]}`, ko: `IP 시간 창 트래픽 ≤ ${m[1]}`, 'zh-TW': `單 IP 視窗流量 ≤ ${m[1]}`, es: `Tráfico ventana IP ≤ ${m[1]}`, fr: `Trafic fenêtre IP ≤ ${m[1]}`, de: `IP-Fenster-Traffic ≤ ${m[1]}` })
    },
    {
      re: /^文件中转负荷 \(单文件上限 (.+)\)：$/,
      fn: (m, l) => pick(l, { en: `File Relay Load (Max ${m[1]}/file):`, ja: `ファイル中継負荷 (単一上限 ${m[1]})：`, ko: `파일 릴레이 부하 (단일 상한 ${m[1]}):`, 'zh-TW': `檔案中轉負荷 (單檔案上限 ${m[1]})：`, es: `Carga de archivos (Máx. ${m[1]}/archivo):`, fr: `Charge fichiers (Max ${m[1]}/fichier) :`, de: `Datei-Relay-Last (Max. ${m[1]}/Datei):` })
    },
    {
      re: /^已全选 (\d+) 个文件(?:\s*\((.+)\))?$/,
      fn: (m, l) => {
        const sz = m[2] ? ` (${m[2]})` : '';
        return pick(l, { en: `All ${m[1]} files selected${sz}`, ja: `全 ${m[1]} 件を選択中${sz}`, ko: `전체 ${m[1]}개 파일 선택됨${sz}`, 'zh-TW': `已全選 ${m[1]} 個檔案${sz}`, es: `Todos los ${m[1]} archivos seleccionados${sz}`, fr: `Les ${m[1]} fichiers sélectionnés${sz}`, de: `Alle ${m[1]} Dateien ausgewählt${sz}` });
      }
    },
    {
      re: /^已勾选 (\d+) \/ (\d+) 个文件 \((.+)\)$/,
      fn: (m, l) => pick(l, { en: `Selected ${m[1]} / ${m[2]} files (${m[3]})`, ja: `${m[1]} / ${m[2]} 件を選択中 (${m[3]})`, ko: `${m[1]} / ${m[2]}개 파일 선택됨 (${m[3]})`, 'zh-TW': `已勾選 ${m[1]} / ${m[2]} 個檔案 (${m[3]})`, es: `${m[1]} / ${m[2]} archivos seleccionados (${m[3]})`, fr: `${m[1]} / ${m[2]} fichiers sélectionnés (${m[3]})`, de: `${m[1]} / ${m[2]} Dateien ausgewählt (${m[3]})` })
    },
    {
      re: /^约合 (.+) · 不限文件类型$/,
      fn: (m, l) => pick(l, { en: `Approx. ${m[1]} · Any file type`, ja: `約 ${m[1]} · 形式無制限`, ko: `약 ${m[1]} · 파일 형식 무제한`, 'zh-TW': `約合 ${m[1]} · 不限檔案類型`, es: `Aprox. ${m[1]} · Cualquier formato`, fr: `Env. ${m[1]} · Tout format`, de: `Ca. ${m[1]} · Alle Dateitypen` })
    },
    {
      re: /^全选当前列表（已选 (\d+)(?: \/ (\d+))? 项）$/,
      fn: (m, l) => {
        const ratio = m[2] ? `${m[1]} / ${m[2]}` : m[1];
        return pick(l, { en: `Select All (${ratio} selected)`, ja: `すべて選択（${ratio} 件選択中）`, ko: `전체 선택 (${ratio}개 선택됨)`, 'zh-TW': `全選目前列表（已選 ${ratio} 項）`, es: `Seleccionar todo (${ratio})`, fr: `Tout sélectionner (${ratio})`, de: `Alle auswählen (${ratio})` });
      }
    },
    {
      re: /^全选本页（已选 (\d+)(?: \/ (\d+))? 条）$/,
      fn: (m, l) => {
        const ratio = m[2] ? `${m[1]} / ${m[2]}` : m[1];
        return pick(l, { en: `Select Page (${ratio} selected)`, ja: `このページを全選択（${ratio} 件選択中）`, ko: `이 페이지 전체 선택 (${ratio}건 선택됨)`, 'zh-TW': `全選本頁（已選 ${ratio} 條）`, es: `Seleccionar página (${ratio})`, fr: `Sélectionner la page (${ratio})`, de: `Seite auswählen (${ratio})` });
      }
    },
    {
      re: /^(\d+) 字符 · (.+) \/ (.+)$/,
      fn: (m, l) => pick(l, { en: `${m[1]} chars · ${m[2]} / ${m[3]}`, ja: `${m[1]} 文字 · ${m[2]} / ${m[3]}`, ko: `${m[1]}자 · ${m[2]} / ${m[3]}`, 'zh-TW': `${m[1]} 字元 · ${m[2]} / ${m[3]}`, es: `${m[1]} caract. · ${m[2]} / ${m[3]}`, fr: `${m[1]} caract. · ${m[2]} / ${m[3]}`, de: `${m[1]} Zeichen · ${m[2]} / ${m[3]}` })
    },
    {
      re: /^(\d+)\s*\/\s*(\d+)\s*字符$/,
      fn: (m, l) => pick(l, { en: `${m[1]} / ${m[2]} chars`, ja: `${m[1]} / ${m[2]} 文字`, ko: `${m[1]} / ${m[2]}자`, 'zh-TW': `${m[1]} / ${m[2]} 字元`, es: `${m[1]} / ${m[2]} caract.`, fr: `${m[1]} / ${m[2]} caract.`, de: `${m[1]} / ${m[2]} Zeichen` })
    },
    {
      re: /^第\s*(\d+)\s*\/\s*(\d+)\s*页（共\s*(\d+)\s*条）$/,
      fn: (m, l) => pick(l, { en: `Page ${m[1]} / ${m[2]} (${m[3]} total)`, ja: `${m[1]} / ${m[2]} ページ（全 ${m[3]} 件）`, ko: `${m[1]} / ${m[2]} 페이지 (총 ${m[3]}건)`, 'zh-TW': `第 ${m[1]} / ${m[2]} 頁（共 ${m[3]} 條）`, es: `Página ${m[1]} / ${m[2]} (${m[3]} total)`, fr: `Page ${m[1]} / ${m[2]} (${m[3]} au total)`, de: `Seite ${m[1]} / ${m[2]} (${m[3]} gesamt)` })
    },
    {
      re: /^总计\s*(\d+)\s*条 · 待处理\s*(\d+)\s*· 已采纳\s*(\d+)$/,
      fn: (m, l) => pick(l, { en: `Total ${m[1]} · Pending ${m[2]} · Adopted ${m[3]}`, ja: `合計 ${m[1]} 件 · 未対応 ${m[2]} · 採用済み ${m[3]}`, ko: `총 ${m[1]}건 · 대기 ${m[2]} · 채택 ${m[3]}`, 'zh-TW': `總計 ${m[1]} 條 · 待處理 ${m[2]} · 已採納 ${m[3]}`, es: `Total ${m[1]} · Pendientes ${m[2]} · Adoptadas ${m[3]}`, fr: `Total ${m[1]} · En attente ${m[2]} · Adoptées ${m[3]}`, de: `Gesamt ${m[1]} · Offen ${m[2]} · Angenommen ${m[3]}` })
    },
    {
      re: /^共\s*(\d+)\s*条 · 待处理\s*(\d+)$/,
      fn: (m, l) => pick(l, { en: `Total ${m[1]} · Pending ${m[2]}`, ja: `全 ${m[1]} 件 · 未対応 ${m[2]}`, ko: `총 ${m[1]}건 · 대기 ${m[2]}`, 'zh-TW': `共 ${m[1]} 條 · 待處理 ${m[2]}`, es: `Total ${m[1]} · Pendientes ${m[2]}`, fr: `Total ${m[1]} · En attente ${m[2]}`, de: `Gesamt ${m[1]} · Offen ${m[2]}` })
    },
    {
      re: /^当前限制约\s*(.+)（旧项销毁即释放）$/,
      fn: (m, l) => pick(l, { en: `Approx. ${m[1]} cap (freed on destroy/expiry)`, ja: `上限 約 ${m[1]}（消去・期限切れで即解放）`, ko: `현재 상한 약 ${m[1]} (파기 시 즉시 반환)`, 'zh-TW': `目前限制約 ${m[1]}（舊項銷毀即釋放）`, es: `Límite aprox. ${m[1]} (se libera al destruir)`, fr: `Limite env. ${m[1]} (libéré après destruction)`, de: `Limit ca. ${m[1]} (wird beim Löschen frei)` })
    },
    {
      re: /^每窗口最多累计上传\s*(.+)$/,
      fn: (m, l) => pick(l, { en: `Max ${m[1]} cumulative upload per window`, ja: `時間枠あたり最大累計 ${m[1]}`, ko: `시간 창당 최대 누적 ${m[1]}`, 'zh-TW': `每視窗最多累計上傳 ${m[1]}`, es: `Máx. ${m[1]} acumulados por ventana`, fr: `Max ${m[1]} cumulés par fenêtre`, de: `Max. ${m[1]} kumuliert pro Zeitfenster` })
    },
    // Chunked resumable upload dynamic progress, retry, pause & resume templates
    {
      re: /^已保存进度\s+(.+)\s*\/\s*(.+)\s*\((\d+)%\)$/,
      fn: (m, l) => pick(l, {
        en: `Saved progress ${m[1]} / ${m[2]} (${m[3]}%)`,
        ja: `保存済み進捗 ${m[1]} / ${m[2]} (${m[3]}%)`,
        ko: `저장된 진행률 ${m[1]} / ${m[2]} (${m[3]}%)`,
        'zh-TW': `已儲存進度 ${m[1]} / ${m[2]} (${m[3]}%)`,
        es: `Progreso guardado ${m[1]} / ${m[2]} (${m[3]}%)`,
        fr: `Progression enregistrée ${m[1]} / ${m[2]} (${m[3]}%)`,
        de: `Gespeicherter Fortschritt ${m[1]} / ${m[2]} (${m[3]}%)`
      })
    },
    {
      re: /^已匹配云端断点：已上传\s+(.+)\s*\/\s*(.+)\s*\((\d+)%\)，点击上传将直接续传剩余\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Server checkpoint matched: ${m[1]} / ${m[2]} (${m[3]}%) already uploaded — clicking Upload will resume remaining ${m[4]}`,
        ja: `サーバー保存データと一致：${m[1]} / ${m[2]} (${m[3]}%) 転送済み · アップロードを押すと残り ${m[4]} から再開します`,
        ko: `서버 이어올리기 지점 일치: ${m[1]} / ${m[2]} (${m[3]}%) 완료 · 업로드 클릭 시 남은 ${m[4]}부터 이어서 전송합니다`,
        'zh-TW': `已匹配雲端斷點：已上傳 ${m[1]} / ${m[2]} (${m[3]}%)，點擊上傳將直接續傳剩餘 ${m[4]}`,
        es: `Punto de reanudación detectado: ${m[1]} / ${m[2]} (${m[3]}%) ya subidos — al subir se reanudarán los ${m[4]} restantes`,
        fr: `Point de reprise trouvé : ${m[1]} / ${m[2]} (${m[3]}%) déjà envoyés — cliquer sur Envoyer reprendra les ${m[4]} restants`,
        de: `Server-Checkpoint erkannt: ${m[1]} / ${m[2]} (${m[3]}%) bereits geladen — Upload setzt die restlichen ${m[4]} fort`
      })
    },
    {
      re: /^正在分片上传\.\.\.\s*(\d+)%\s*\((.+)\/s\s*·\s*剩余约\s+(.+)\)$/,
      fn: (m, l) => {
        const eta = translateCore(m[3].trim(), l);
        return pick(l, {
          en: `Uploading chunks... ${m[1]}% (${m[2]}/s · ~${eta} left)`,
          ja: `分割アップロード中... ${m[1]}% (${m[2]}/s · 残り約 ${eta})`,
          ko: `청크 업로드 중... ${m[1]}% (${m[2]}/s · 약 ${eta} 남음)`,
          'zh-TW': `正在分片上傳... ${m[1]}% (${m[2]}/s · 剩餘約 ${eta})`,
          es: `Subiendo fragmentos... ${m[1]}% (${m[2]}/s · ~${eta} restantes)`,
          fr: `Envoi par fragments... ${m[1]}% (${m[2]}/s · ~${eta} restant)`,
          de: `Fragment-Upload... ${m[1]}% (${m[2]}/s · ca. ${eta} verbleibend)`
        });
      }
    },
    {
      re: /^正在分片上传\.\.\.\s*(\d+)%\s*\((.+)\/s\)$/,
      fn: (m, l) => pick(l, {
        en: `Uploading chunks... ${m[1]}% (${m[2]}/s)`,
        ja: `分割アップロード中... ${m[1]}% (${m[2]}/s)`,
        ko: `청크 업로드 중... ${m[1]}% (${m[2]}/s)`,
        'zh-TW': `正在分片上傳... ${m[1]}% (${m[2]}/s)`,
        es: `Subiendo fragmentos... ${m[1]}% (${m[2]}/s)`,
        fr: `Envoi par fragments... ${m[1]}% (${m[2]}/s)`,
        de: `Fragment-Upload... ${m[1]}% (${m[2]}/s)`
      })
    },
    {
      re: /^分片\s+(\d+)\s*\/\s*(\d+)\s*·\s*(.+)\s*\/\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Chunk ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        ja: `チャンク ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        ko: `청크 ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        'zh-TW': `分片 ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        es: `Fragmento ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        fr: `Fragment ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`,
        de: `Fragment ${m[1]} / ${m[2]} · ${m[3]} / ${m[4]}`
      })
    },
    {
      re: /^每片\s+(.+)\s*·\s*弱网断线自动从断点重连$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} / chunk · Auto-resumes from checkpoint on network drops`,
        ja: `1チャンク ${m[1]} · 回線切断時は中断位置から自動再接続`,
        ko: `청크당 ${m[1]} · 네트워크 끊김 시 중단 지점부터 자동 재연결`,
        'zh-TW': `每片 ${m[1]} · 弱網斷線自動從斷點重連`,
        es: `${m[1]} / fragmento · Reanudación automática ante cortes de red`,
        fr: `${m[1]} / fragment · Reprise automatique en cas de coupure réseau`,
        de: `${m[1]} / Fragment · Automatische Wiederaufnahme bei Netzabbruch`
      })
    },
    {
      re: /^网络波动，正在自动重连续传\s*\(第\s*(\d+)\/(\d+)\s*次\)\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Network unstable — auto-reconnecting from checkpoint (retry ${m[1]}/${m[2]})...`,
        ja: `通信不安定 · 中断位置から自動再接続中 (${m[1]}/${m[2]} 回目)...`,
        ko: `네트워크 불안정 · 중단 지점부터 자동 재연결 중 (${m[1]}/${m[2]}회)...`,
        'zh-TW': `網路波動，正在自動重連續傳 (第 ${m[1]}/${m[2]} 次)...`,
        es: `Red inestable — reconectando desde el punto guardado (intento ${m[1]}/${m[2]})...`,
        fr: `Réseau instable — reconnexion depuis le point sauvegardé (essai ${m[1]}/${m[2]})...`,
        de: `Netzwerk instabil — automatische Wiederaufnahme (Versuch ${m[1]}/${m[2]})...`
      })
    },
    {
      re: /^已暂停断点续传\s*·\s*已保存\s+(.+)\s*\((\d+)%\)$/,
      fn: (m, l) => pick(l, {
        en: `Upload paused · Saved ${m[1]} (${m[2]}%)`,
        ja: `一時停止中 · ${m[1]} (${m[2]}%) 保存済み`,
        ko: `업로드 일시정지됨 · ${m[1]} (${m[2]}%) 저장됨`,
        'zh-TW': `已暫停斷點續傳 · 已儲存 ${m[1]} (${m[2]}%)`,
        es: `Subida en pausa · Guardado ${m[1]} (${m[2]}%)`,
        fr: `Envoi en pause · ${m[1]} (${m[2]}%) enregistrés`,
        de: `Upload pausiert · ${m[1]} (${m[2]}%) gespeichert`
      })
    },
    {
      re: /^网络持续中断，已自动暂停并保存进度\s+(.+)\s*\((\d+)%\)$/,
      fn: (m, l) => pick(l, {
        en: `Connection lost — auto-paused with ${m[1]} (${m[2]}%) safely saved`,
        ja: `通信切断が続くため自動一時停止しました · ${m[1]} (${m[2]}%) 保存済み`,
        ko: `네트워크 끊김 지속으로 자동 일시정지됨 · ${m[1]} (${m[2]}%) 안전 저장`,
        'zh-TW': `網路持續中斷，已自動暫停並儲存進度 ${m[1]} (${m[2]}%)`,
        es: `Sin conexión: en pausa automática con ${m[1]} (${m[2]}%) guardados`,
        fr: `Connexion perdue : mise en pause auto avec ${m[1]} (${m[2]}%) sauvegardés`,
        de: `Verbindung unterbrochen — automatisch pausiert, ${m[1]} (${m[2]}%) gespeichert`
      })
    },
    {
      re: /^当前 IP 同时进行的未完成分片上传任务过多（上限\s*(\d+)\s*个），请继续完成或取消旧任务后再试$/,
      fn: (m, l) => pick(l, {
        en: `Too many concurrent unfinished uploads for this IP (max ${m[1]}). Finish or cancel an existing upload first.`,
        ja: `同一IPの未完了アップロードが上限（${m[1]} 件）に達しました。既存タスクを完了または中止してください。`,
        ko: `현재 IP의 동시 미완료 업로드가 상한(${m[1]}개)에 도달했습니다. 기존 작업을 완료하거나 취소하세요.`,
        'zh-TW': `目前 IP 同時進行的未完成分片上傳任務過多（上限 ${m[1]} 個），請先完成或取消舊任務後再試`,
        es: `Demasiadas subidas incompletas desde esta IP (máx. ${m[1]}). Finaliza o cancela una anterior.`,
        fr: `Trop d’envois inachevés simultanés pour cette IP (max ${m[1]}). Terminez ou annulez une tâche existante.`,
        de: `Zu viele gleichzeitige offene Uploads für diese IP (max. ${m[1]}). Bitte alte Aufgabe beenden oder abbrechen.`
      })
    },
    // Page <title> templates for SPA routes
    {
      re: /^文件临时中转站 - 不限文件类型 · 单文件默认2GB与批量打包 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `Temporary File Relay - Any Format · 2GB Default & Batch ZIP - DropRelay`,
        ja: `一時ファイル中継 - 形式無制限 · 2GB標準＆一括ZIP - DropRelay`,
        ko: `임시 파일 릴레이 - 형식 무제한 · 기본 2GB 및 일괄 ZIP - DropRelay`,
        'zh-TW': `檔案臨時中轉站 - 不限檔案類型 · 單檔預設2GB與批次打包 - DropRelay`,
        es: `Relé de Archivos - Cualquier formato · 2GB y lote ZIP - DropRelay`,
        fr: `Relais de Fichiers - Tout format · 2 Go et lot ZIP - DropRelay`,
        de: `Datei-Relay - Alle Formate · 2 GB & Stapel-ZIP - DropRelay`
      })
    },
    {
      re: /^游客反馈与功能建议 - 社区共建与采纳回复 - (.+)$/,
      fn: (m, l) => pick(l, {
        en: `Guest Feedback & Suggestions - Community Board - DropRelay`,
        ja: `フィードバック＆機能提案 - コミュニティボード - DropRelay`,
        ko: `피드백 및 기능 제안 - 커뮤니티 보드 - DropRelay`,
        'zh-TW': `遊客回饋與功能建議 - 社群共建與採納回覆 - DropRelay`,
        es: `Sugerencias y Comentarios - Comunidad - DropRelay`,
        fr: `Retours et Suggestions - Communauté - DropRelay`,
        de: `Gäste-Feedback & Vorschläge - Community - DropRelay`
      })
    },
    // P2P QR Auto-Pairing & Pending File Confirmation dynamic messages
    {
      re: /^使用手机相机、微信或对端「扫一扫」扫描，自动与\s+(.+)\s+\((\d{6})\)\s+建立点对点连接$/,
      fn: (m, l) => pick(l, {
        en: `Scan with your phone camera or peer scanner to auto-pair with ${m[1]} (${m[2]})`,
        ja: `スマホのカメラまたは「QRをスキャン」で読み取ると ${m[1]} (${m[2]}) と自動ペアリングします`,
        ko: `휴대폰 카메라나 상대방 QR 스캔으로 읽으면 ${m[1]} (${m[2]}) 기기와 자동 연결됩니다`,
        'zh-TW': `使用手機相機、微信或對端「掃一掃」掃描，自動與 ${m[1]} (${m[2]}) 建立點對點連線`,
        es: `Escanea con la cámara para emparejar automáticamente con ${m[1]} (${m[2]})`,
        fr: `Scannez avec l’appareil photo pour vous appairer automatiquement à ${m[1]} (${m[2]})`,
        de: `Mit Smartphone-Kamera scannen, um automatisch mit ${m[1]} (${m[2]}) zu koppeln`
      })
    },
    {
      re: /^正在与设备\s+\((\d{6})\)\s+自动配对连接\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Auto-pairing with device (${m[1]})...`,
        ja: `端末 (${m[1]}) と自動ペアリング接続中...`,
        ko: `기기 (${m[1]})와 자동 페어링 연결 중...`,
        'zh-TW': `正在與裝置 (${m[1]}) 自動配對連線...`,
        es: `Emparejando automáticamente con (${m[1]})...`,
        fr: `Appairage automatique avec l’appareil (${m[1]})...`,
        de: `Automatische Kopplung mit Gerät (${m[1]})...`
      })
    },
    {
      re: /^等待设备\s+\((\d{6})\)\s+响应，正在自动重试配对\s+\((\d+)\/(\d+)\)\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Waiting for device (${m[1]}), retrying auto-pair (${m[2]}/${m[3]})...`,
        ja: `端末 (${m[1]}) の応答を待機中、自動再試行 (${m[2]}/${m[3]})...`,
        ko: `기기 (${m[1]}) 응답 대기 중, 자동 재시도 (${m[2]}/${m[3]})...`,
        'zh-TW': `等待裝置 (${m[1]}) 回應，正在自動重試配對 (${m[2]}/${m[3]})...`,
        es: `Esperando al dispositivo (${m[1]}), reintentando (${m[2]}/${m[3]})...`,
        fr: `En attente de (${m[1]}), nouvelle tentative (${m[2]}/${m[3]})...`,
        de: `Warte auf Gerät (${m[1]}), Wiederholung (${m[2]}/${m[3]})...`
      })
    },
    {
      re: /^扫码自动配对成功：已与\s+(.+)\s+\((\d{6})\)\s+建立连接$/,
      fn: (m, l) => pick(l, {
        en: `QR auto-paired: Connected with ${m[1]} (${m[2]})`,
        ja: `QR自動ペアリング完了：${m[1]} (${m[2]}) と接続しました`,
        ko: `QR 자동 페어링 성공: ${m[1]} (${m[2]}) 기기와 연결됨`,
        'zh-TW': `掃碼自動配對成功：已與 ${m[1]} (${m[2]}) 建立連線`,
        es: `Emparejado por QR: Conectado con ${m[1]} (${m[2]})`,
        fr: `Appairage QR réussi : Connecté à ${m[1]} (${m[2]})`,
        de: `QR-Kopplung erfolgreich: Verbunden mit ${m[1]} (${m[2]})`
      })
    },
    {
      re: /^已自动配对\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Auto-paired with ${m[1]}`,
        ja: `${m[1]} と自動ペアリングしました`,
        ko: `${m[1]} 기기와 자동 페어링됨`,
        'zh-TW': `已自動配對 ${m[1]}`,
        es: `Emparejado con ${m[1]}`,
        fr: `Appairé avec ${m[1]}`,
        de: `Automatisch gekoppelt mit ${m[1]}`
      })
    },
    {
      re: /^(.+)\s+\((\d{6})\)\s+已扫码与您自动配对$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} (${m[2]}) scanned your QR code and auto-paired`,
        ja: `${m[1]} (${m[2]}) がQRをスキャンして自動ペアリングしました`,
        ko: `${m[1]} (${m[2]}) 기기가 QR을 스캔하여 자동 페어링되었습니다`,
        'zh-TW': `${m[1]} (${m[2]}) 已掃碼與您自動配對`,
        es: `${m[1]} (${m[2]}) escaneó tu QR y se emparejó automáticamente`,
        fr: `${m[1]} (${m[2]}) a scanné votre QR et s’est appairé`,
        de: `${m[1]} (${m[2]}) hat Ihren QR-Code gescannt und gekoppelt`
      })
    },
    {
      re: /^(.+)\s+已扫码自动配对$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} auto-paired via QR`,
        ja: `${m[1]} がQRスキャンで接続しました`,
        ko: `${m[1]} QR 자동 페어링 완료`,
        'zh-TW': `${m[1]} 已掃碼自動配對`,
        es: `${m[1]} emparejado por QR`,
        fr: `${m[1]} appairé par QR`,
        de: `${m[1]} per QR gekoppelt`
      })
    },
    {
      re: /^收到\s+(\d+)\s*个待确认文件\s*\((.+)\)$/,
      fn: (m, l) => pick(l, {
        en: `${m[1]} incoming file(s) awaiting confirmation (${m[2]})`,
        ja: `受信確認待ちファイル ${m[1]} 件 (${m[2]})`,
        ko: `수신 확인 대기 파일 ${m[1]}개 (${m[2]})`,
        'zh-TW': `收到 ${m[1]} 個待確認檔案 (${m[2]})`,
        es: `${m[1]} archivo(s) esperando confirmación (${m[2]})`,
        fr: `${m[1]} fichier(s) en attente de confirmation (${m[2]})`,
        de: `${m[1]} Datei(en) warten auf Bestätigung (${m[2]})`
      })
    },
    {
      re: /^单独发送：(.+)$/,
      fn: (m, l) => pick(l, {
        en: `1-on-1 Send: ${m[1]}`,
        ja: `個別送信：${m[1]}`,
        ko: `1:1 개별 전송: ${m[1]}`,
        'zh-TW': `單獨傳送：${m[1]}`,
        es: `Envío 1 a 1: ${m[1]}`,
        fr: `Envoi direct : ${m[1]}`,
        de: `Einzelversand: ${m[1]}`
      })
    },
    {
      re: /^单独发送给\s+(.+)\s+\(Enter 发送，支持拖拽文件与 Ctrl\+V 贴图\)\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Send only to ${m[1]} (Enter to send, drag files or Ctrl+V image)...`,
        ja: `${m[1]} へ個別送信（Enterで送信、ファイルドロップ・Ctrl+V対応）...`,
        ko: `${m[1]} 기기에만 개별 전송 (Enter 전송, 파일 드래그·Ctrl+V 지원)...`,
        'zh-TW': `單獨傳送給 ${m[1]} (Enter 傳送，支援拖曳檔案與 Ctrl+V 貼圖)...`,
        es: `Enviar solo a ${m[1]} (Enter envía, arrastra archivos o Ctrl+V)...`,
        fr: `Envoyer uniquement à ${m[1]} (Entrée, glisser-déposer ou Ctrl+V)...`,
        de: `Nur an ${m[1]} senden (Enter zum Senden, Dateien ziehen oder Strg+V)...`
      })
    },
    {
      re: /^单独发送\s*→\s*(.+)$/,
      fn: (m, l) => pick(l, {
        en: `1-on-1 → ${m[1]}`,
        ja: `個別 → ${m[1]}`,
        ko: `개별 → ${m[1]}`,
        'zh-TW': `單獨傳送 → ${m[1]}`,
        es: `Directo → ${m[1]}`,
        fr: `Direct → ${m[1]}`,
        de: `Direkt → ${m[1]}`
      })
    },
    {
      re: /^收到来自\s+(.+)\s+的单独消息$/,
      fn: (m, l) => pick(l, {
        en: `New 1-on-1 message from ${m[1]}`,
        ja: `${m[1]} から個別メッセージが届きました`,
        ko: `${m[1]} 기기로부터 1:1 메시지가 도착했습니다`,
        'zh-TW': `收到來自 ${m[1]} 的單獨訊息`,
        es: `Nuevo mensaje directo de ${m[1]}`,
        fr: `Nouveau message direct de ${m[1]}`,
        de: `Neue Direktnachricht von ${m[1]}`
      })
    },
    {
      re: /^松开鼠标即可单独发送给\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `Release to send exclusively to ${m[1]}`,
        ja: `ドロップして ${m[1]} へ個別送信`,
        ko: `마우스를 놓아 ${m[1]} 기기에만 개별 전송`,
        'zh-TW': `放開滑鼠即可單獨傳送給 ${m[1]}`,
        es: `Suelta para enviar solo a ${m[1]}`,
        fr: `Relâchez pour envoyer uniquement à ${m[1]}`,
        de: `Loslassen, um direkt an ${m[1]} zu senden`
      })
    },
    {
      re: /^同网自动发现：已与\s+(.+)\s+\((\d{6})\)\s+自动建立连接$/,
      fn: (m, l) => pick(l, {
        en: `LAN Auto-Discovery: Connected automatically with ${m[1]} (${m[2]})`,
        ja: `同一LAN自動検出：${m[1]} (${m[2]}) と自動接続しました`,
        ko: `동일 네트워크 자동 탐색: ${m[1]} (${m[2]}) 기기와 자동 연결됨`,
        'zh-TW': `同網自動發現：已與 ${m[1]} (${m[2]}) 自動建立連線`,
        es: `Autodescubrimiento LAN: Conectado automáticamente con ${m[1]} (${m[2]})`,
        fr: `Découverte auto LAN : Connecté automatiquement à ${m[1]} (${m[2]})`,
        de: `LAN-Auto-Erkennung: Automatisch verbunden mit ${m[1]} (${m[2]})`
      })
    },
    {
      re: /^同网自动发现：已连接\s+(.+)$/,
      fn: (m, l) => pick(l, {
        en: `LAN Auto-Discovery: Connected to ${m[1]}`,
        ja: `同一LAN自動検出：${m[1]} と接続しました`,
        ko: `동일 네트워크 자동 탐색: ${m[1]} 연결됨`,
        'zh-TW': `同網自動發現：已連線 ${m[1]}`,
        es: `Autodescubrimiento LAN: Conectado a ${m[1]}`,
        fr: `Découverte auto LAN : Connecté à ${m[1]}`,
        de: `LAN-Auto-Erkennung: Verbunden mit ${m[1]}`
      })
    },
    {
      re: /^暂停发送\s+(\d+)%\s*·\s*亮屏或重连后自动续传\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Paused at ${m[1]}% · Auto-resumes when screen wakes or reconnects...`,
        ja: `送信一時停止 ${m[1]}% · 画面復帰または再接続で自動再開...`,
        ko: `전송 일시정지 ${m[1]}% · 화면 켜짐 또는 재연결 시 자동 이어전송...`,
        'zh-TW': `暫停傳送 ${m[1]}% · 亮屏或重連後自動續傳...`,
        es: `Pausado al ${m[1]}% · Se reanudará al encender pantalla o reconectar...`,
        fr: `Envoi en pause (${m[1]}%) · Reprise auto au réveil de l’écran...`,
        de: `Pausiert bei ${m[1]}% · Automatische Fortsetzung nach Aufwachen...`
      })
    },
    {
      re: /^暂停接收\s+(\d+)%\s*·\s*等待发送方亮屏重连续传\.\.\.$/,
      fn: (m, l) => pick(l, {
        en: `Receive paused at ${m[1]}% · Waiting for sender to wake & resume...`,
        ja: `受信一時停止 ${m[1]}% · 送信側の復帰・自動再送を待機中...`,
        ko: `수신 일시정지 ${m[1]}% · 발신 기기 화면 복귀 및 이어전송 대기 중...`,
        'zh-TW': `暫停接收 ${m[1]}% · 等待傳送方亮屏重連續傳...`,
        es: `Recepción en pausa (${m[1]}%) · Esperando reconexión del emisor...`,
        fr: `Réception en pause (${m[1]}%) · En attente du réveil de l’expéditeur...`,
        de: `Empfang pausiert (${m[1]}%) · Warte auf Fortsetzung durch Sender...`
      })
    }
  ];

  function translateCore(norm, lang) {
    if (!norm || lang === 'zh-CN') return norm;
    const idx = TUPLE_IDX[lang];
    if (idx === undefined) return norm;

    const hit = PHRASES[norm];
    if (hit && hit[idx]) return hit[idx];

    // Smart quoted text e.g. “...”
    if (norm.length > 2 && norm.startsWith('“') && norm.endsWith('”')) {
      const inner = norm.slice(1, -1).trim();
      const trInner = translateCore(inner, lang);
      if (trInner !== inner) {
        return lang === 'ja' || lang === 'zh-TW' ? `「${trInner}」` : `“${trInner}”`;
      }
    }

    for (let i = 0; i < PATTERNS.length; i++) {
      const m = norm.match(PATTERNS[i].re);
      if (m) return PATTERNS[i].fn(m, lang);
    }

    // Compound segment fallback: "A · B · C" or "A | B"
    if (norm.includes(' · ')) {
      const parts = norm.split(' · ');
      let changed = false;
      const out = parts.map((p) => {
        const t = translateCore(p.trim(), lang);
        if (t !== p.trim()) changed = true;
        return t;
      });
      if (changed) return out.join(' · ');
    }
    if (norm.includes(' | ')) {
      const parts = norm.split(' | ');
      let changed = false;
      const out = parts.map((p) => {
        const t = translateCore(p.trim(), lang);
        if (t !== p.trim()) changed = true;
        return t;
      });
      if (changed) return out.join(' | ');
    }

    return norm;
  }

  let currentLang = detectInitialLang();
  let isApplying = false;
  let docTitleSrc = document.title || '';
  let docTitleLastOut = '';

  function translatePreservingWhitespace(raw, lang = currentLang) {
    const str = String(raw ?? '');
    if (!str.trim()) return str;
    const leadMatch = str.match(/^\s*/);
    const trailMatch = str.match(/\s*$/);
    const lead = leadMatch ? leadMatch[0] : '';
    const trail = trailMatch ? trailMatch[0] : '';
    const norm = str.trim().replace(/\s+/g, ' ');
    if (lang === 'zh-CN') return lead + norm + trail;
    const tr = translateCore(norm, lang);
    if (tr === norm) return str;
    return lead + tr + trail;
  }

  function shouldSkipElement(el) {
    if (!el || el.nodeType !== 1) return false;
    let cur = el;
    while (cur && cur.nodeType === 1) {
      if (SKIP_TAGS.has(cur.tagName)) return true;
      if (cur.id && SKIP_IDS.has(cur.id)) return true;
      if (cur.hasAttribute && cur.hasAttribute('data-no-i18n')) return true;
      const cls = cur.classList;
      if (cls) {
        for (let i = 0; i < SKIP_CLASSES.length; i++) {
          if (cls.contains(SKIP_CLASSES[i])) return true;
        }
        // Skip admin custom announcement text while still allowing maintenance banner translation
        if (cls.contains('site-callout-body') && cur.parentElement && cur.parentElement.classList.contains('announcement')) {
          return true;
        }
      }
      cur = cur.parentElement;
    }
    return false;
  }

  function translateAttributes(el) {
    if (!el || el.nodeType !== 1) return;
    if (el.hasAttribute('data-no-i18n')) return;
    const attrs = ['placeholder', 'title', 'aria-label'];
    for (let i = 0; i < attrs.length; i++) {
      const attr = attrs[i];
      if (!el.hasAttribute(attr)) continue;
      const curVal = el.getAttribute(attr) || '';
      const srcKey = `__viAttrSrc_${attr}`;
      const outKey = `__viAttrOut_${attr}`;
      if (el[srcKey] === undefined || (curVal !== el[outKey] && curVal !== el[srcKey])) {
        el[srcKey] = curVal;
      }
      const nextVal = translatePreservingWhitespace(el[srcKey], currentLang);
      el[outKey] = nextVal;
      if (curVal !== nextVal) {
        el.setAttribute(attr, nextVal);
      }
    }
  }

  function translateTextNode(node) {
    if (!node || node.nodeType !== 3) return;
    const parent = node.parentElement;
    if (parent && shouldSkipElement(parent)) return;
    const curVal = node.nodeValue || '';
    if (!curVal.trim()) return;

    if (node.__viSrc === undefined || (curVal !== node.__viOut && curVal !== node.__viSrc)) {
      node.__viSrc = curVal;
    }
    const nextVal = translatePreservingWhitespace(node.__viSrc, currentLang);
    node.__viOut = nextVal;
    if (curVal !== nextVal) {
      node.nodeValue = nextVal;
    }
  }

  function translateSubtree(root) {
    if (!root) return;
    isApplying = true;
    try {
      if (root.nodeType === 3) {
        translateTextNode(root);
        return;
      }
      if (root.nodeType === 1) {
        translateAttributes(root);
        if (SKIP_TAGS.has(root.tagName)) return;
      }
      if (root.querySelectorAll) {
        root.querySelectorAll('[placeholder],[title],[aria-label]').forEach(translateAttributes);
      }
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
      let n = walker.nextNode();
      while (n) {
        translateTextNode(n);
        n = walker.nextNode();
      }
    } finally {
      isApplying = false;
    }
  }

  function syncDocumentMeta() {
    document.documentElement.setAttribute('lang', currentLang);
    const curTitle = document.title || '';
    if (!docTitleSrc || (curTitle !== docTitleLastOut && curTitle !== docTitleSrc)) {
      docTitleSrc = curTitle;
    }
    const nextTitle = translatePreservingWhitespace(docTitleSrc, currentLang);
    docTitleLastOut = nextTitle;
    if (curTitle !== nextTitle) {
      document.title = nextTitle;
    }
  }

  // ================= Sleek Glassmorphic Language Switcher UI =================
  function resetLangMenuPosition(sw) {
    const menu = sw && sw.querySelector('.vi-lang-menu');
    if (menu) {
      menu.style.transform = '';
      menu.style.maxWidth = '';
      menu.style.minWidth = '';
    }
  }

  function getSafeAreaHorizontalPad() {
    let leftPad = 8;
    let rightPad = 8;
    try {
      const rootStyle = window.getComputedStyle(document.documentElement);
      const smLeft = parseFloat(rootStyle.scrollMarginLeft);
      const smRight = parseFloat(rootStyle.scrollMarginRight);
      if (Number.isFinite(smLeft) && smLeft > 0) leftPad = Math.max(leftPad, Math.ceil(smLeft) + 8);
      if (Number.isFinite(smRight) && smRight > 0) rightPad = Math.max(rightPad, Math.ceil(smRight) + 8);
    } catch (_) {}
    const topbar = document.querySelector('.mobile-topbar');
    if (topbar) {
      try {
        const tbStyle = window.getComputedStyle(topbar);
        if (tbStyle.display !== 'none') {
          const pl = parseFloat(tbStyle.paddingLeft);
          const pr = parseFloat(tbStyle.paddingRight);
          if (Number.isFinite(pl)) leftPad = Math.max(leftPad, Math.ceil(pl));
          if (Number.isFinite(pr)) rightPad = Math.max(rightPad, Math.ceil(pr));
        }
      } catch (_) {}
    }
    return { leftPad, rightPad };
  }

  function adjustLangMenuPosition(sw) {
    const menu = sw && sw.querySelector('.vi-lang-menu');
    if (!menu) return;
    menu.style.transform = '';
    menu.style.maxWidth = '';
    menu.style.minWidth = '';

    const vw = (window.visualViewport && window.visualViewport.width) || window.innerWidth || document.documentElement.clientWidth || 360;
    const basePad = 8;
    const { leftPad, rightPad } = getSafeAreaHorizontalPad();
    let minLeft = leftPad;
    let maxRight = vw - rightPad;

    const sidebar = sw.closest('.sidebar');
    if (sidebar) {
      const sbRect = sidebar.getBoundingClientRect();
      if (sbRect.width > 0 && sbRect.right > 0 && sbRect.left < vw) {
        let sbPadLeft = basePad;
        try {
          const sbPl = parseFloat(window.getComputedStyle(sidebar).paddingLeft);
          if (Number.isFinite(sbPl) && sbPl > 0) sbPadLeft = Math.max(basePad, Math.ceil(sbPl) + 6);
        } catch (_) {}
        minLeft = Math.max(minLeft, sbRect.left + sbPadLeft);
        maxRight = Math.min(maxRight, sbRect.right - basePad);
      }
    }

    const availWidth = Math.floor(maxRight - minLeft);
    if (availWidth > 0) {
      menu.style.maxWidth = `${availWidth}px`;
      if (availWidth < 184) {
        menu.style.minWidth = `${availWidth}px`;
      }
    }

    const rect = menu.getBoundingClientRect();
    let shiftX = 0;
    if (rect.right > maxRight) {
      shiftX = maxRight - rect.right;
    }
    if (rect.left + shiftX < minLeft) {
      shiftX = minLeft - rect.left;
    }
    if (Math.abs(shiftX) >= 0.5) {
      menu.style.transform = `translateX(${Math.round(shiftX)}px)`;
    }
  }

  function closeAllLangSwitchers() {
    document.querySelectorAll('.vi-lang-switcher.open').forEach((sw) => {
      sw.classList.remove('open');
      resetLangMenuPosition(sw);
      const b = sw.querySelector('.vi-lang-btn');
      if (b) b.setAttribute('aria-expanded', 'false');
    });
  }

  function createSwitcherWidget(compact = false) {
    const wrap = document.createElement('div');
    wrap.className = `vi-lang-switcher${compact ? ' compact' : ''}`;
    wrap.setAttribute('data-no-i18n', '1');

    const globeSvg = typeof window.viIcon === 'function'
      ? window.viIcon('globe', 14)
      : '🌐';
    const chevSvg = typeof window.viIcon === 'function'
      ? window.viIcon('chevronDown', 12)
      : '▾';

    const curMeta = LOCALES.find((x) => x.code === currentLang) || LOCALES[0];
    const autoText = translatePreservingWhitespace('跟随浏览器语言', currentLang);

    wrap.innerHTML = `
      <button type="button" class="vi-lang-btn" aria-haspopup="listbox" aria-expanded="false">
        <span class="vi-lang-globe">${globeSvg}</span>
        <span class="vi-lang-cur">${curMeta.short}</span>
        <span class="vi-lang-chev">${chevSvg}</span>
      </button>
      <div class="vi-lang-menu" role="listbox">
        <button
          type="button"
          class="vi-lang-opt ${langMode === 'auto' ? 'active' : ''}"
          role="option"
          aria-selected="${langMode === 'auto'}"
          data-lang-code="auto"
        >
          <span class="vi-lang-auto-label">${autoText}</span>
          <span class="vi-lang-code">AUTO</span>
        </button>
        ${LOCALES.map((loc) => `
          <button
            type="button"
            class="vi-lang-opt ${langMode !== 'auto' && loc.code === currentLang ? 'active' : ''}"
            role="option"
            aria-selected="${langMode !== 'auto' && loc.code === currentLang}"
            data-lang-code="${loc.code}"
          >
            <span>${loc.label}</span>
            <span class="vi-lang-code">${loc.code}</span>
          </button>
        `).join('')}
      </div>
    `;

    const btn = wrap.querySelector('.vi-lang-btn');
    const menu = wrap.querySelector('.vi-lang-menu');
    const getOpts = () => Array.from(wrap.querySelectorAll('.vi-lang-opt'));

    const openMenu = (focusMode) => {
      closeAllLangSwitchers();
      resetLangMenuPosition(wrap);
      wrap.classList.add('open');
      btn.setAttribute('aria-expanded', 'true');
      adjustLangMenuPosition(wrap);
      if (focusMode) {
        const opts = getOpts();
        if (opts.length) {
          const activeOpt = opts.find((o) => o.classList.contains('active'));
          const target = focusMode === 'last'
            ? opts[opts.length - 1]
            : focusMode === 'first'
              ? opts[0]
              : (activeOpt || opts[0]);
          if (target) target.focus();
        }
      }
    };

    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const willOpen = !wrap.classList.contains('open');
      if (willOpen) {
        openMenu(null);
      } else {
        closeAllLangSwitchers();
      }
    });

    btn.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        if (!wrap.classList.contains('open')) {
          openMenu(e.key === 'ArrowUp' ? 'last' : 'active');
        } else {
          const opts = getOpts();
          const target = e.key === 'ArrowUp' ? opts[opts.length - 1] : opts[0];
          if (target) target.focus();
        }
      }
    });

    if (menu) {
      menu.addEventListener('keydown', (e) => {
        const opts = getOpts();
        if (!opts.length) return;
        const idx = opts.indexOf(document.activeElement);
        if (e.key === 'ArrowDown') {
          e.preventDefault();
          const nextIdx = idx < 0 ? 0 : (idx + 1) % opts.length;
          opts[nextIdx].focus();
        } else if (e.key === 'ArrowUp') {
          e.preventDefault();
          const prevIdx = idx <= 0 ? opts.length - 1 : idx - 1;
          opts[prevIdx].focus();
        } else if (e.key === 'Home') {
          e.preventDefault();
          opts[0].focus();
        } else if (e.key === 'End') {
          e.preventDefault();
          opts[opts.length - 1].focus();
        } else if (e.key === 'Tab') {
          closeAllLangSwitchers();
        }
      });
    }

    wrap.querySelectorAll('[data-lang-code]').forEach((opt) => {
      opt.addEventListener('click', (e) => {
        e.stopPropagation();
        wrap.classList.remove('open');
        resetLangMenuPosition(wrap);
        btn.setAttribute('aria-expanded', 'false');
        const next = opt.getAttribute('data-lang-code');
        setLang(next);
        btn.focus();
      });
    });

    return wrap;
  }

  function updateAllSwitchersUI() {
    const curMeta = LOCALES.find((x) => x.code === currentLang) || LOCALES[0];
    const tip = translatePreservingWhitespace('切换界面语言', currentLang);
    const menuLabel = translatePreservingWhitespace('界面语言', currentLang);
    const autoText = translatePreservingWhitespace('跟随浏览器语言', currentLang);
    document.querySelectorAll('.vi-lang-switcher').forEach((sw) => {
      const btn = sw.querySelector('.vi-lang-btn');
      if (btn) {
        btn.setAttribute('title', tip);
        btn.setAttribute('aria-label', `${curMeta.short} - ${tip}`);
      }
      const menu = sw.querySelector('.vi-lang-menu');
      if (menu) {
        menu.setAttribute('aria-label', menuLabel);
      }
      const cur = sw.querySelector('.vi-lang-cur');
      if (cur) cur.textContent = curMeta.short;
      const autoLbl = sw.querySelector('.vi-lang-auto-label');
      if (autoLbl) autoLbl.textContent = autoText;
      sw.querySelectorAll('[data-lang-code]').forEach((opt) => {
        const code = opt.getAttribute('data-lang-code');
        const active = code === 'auto'
          ? langMode === 'auto'
          : (langMode !== 'auto' && code === currentLang);
        opt.classList.toggle('active', active);
        opt.setAttribute('aria-selected', String(active));
      });
    });
  }

  function mountSwitchers() {
    const mounts = [
      { id: 'desktopLangMount', compact: false },
      { id: 'mobileLangMount', compact: true },
      { id: 'loginLangMount', compact: false },
      { id: 'adminDesktopLangMount', compact: false },
      { id: 'adminMobileLangMount', compact: true }
    ];
    mounts.forEach(({ id, compact }) => {
      const host = document.getElementById(id);
      if (host && !host.querySelector('.vi-lang-switcher')) {
        host.appendChild(createSwitcherWidget(compact));
      }
    });
    updateAllSwitchersUI();
  }

  function setLang(nextRaw) {
    if (String(nextRaw || '').trim().toLowerCase() === 'auto') {
      langMode = 'auto';
      try {
        localStorage.removeItem(STORAGE_KEY);
      } catch (_) {}
      const detected = detectBrowserLang();
      const changed = detected !== currentLang;
      currentLang = detected;
      updateAllSwitchersUI();
      if (changed) {
        syncDocumentMeta();
        translateSubtree(document.body);
        window.dispatchEvent(new CustomEvent('vi-lang-changed', { detail: { lang: currentLang, mode: 'auto' } }));
      }
      return currentLang;
    }

    const next = normalizeLangCode(nextRaw);
    if (!next) return currentLang;
    const prevLang = currentLang;
    langMode = 'manual';
    currentLang = next;
    try {
      localStorage.setItem(STORAGE_KEY, currentLang);
    } catch (_) {}

    updateAllSwitchersUI();
    if (prevLang !== currentLang) {
      syncDocumentMeta();
      translateSubtree(document.body);
      window.dispatchEvent(new CustomEvent('vi-lang-changed', { detail: { lang: currentLang, mode: 'manual' } }));
    }
    return currentLang;
  }

  window.addEventListener('languagechange', () => {
    if (langMode !== 'auto') return;
    const next = detectBrowserLang();
    if (next && next !== currentLang) {
      currentLang = next;
      updateAllSwitchersUI();
      syncDocumentMeta();
      translateSubtree(document.body);
      window.dispatchEvent(new CustomEvent('vi-lang-changed', { detail: { lang: currentLang, mode: 'auto' } }));
    }
  });

  // Batched MutationObserver for zero-flicker translation of dynamic SPA views, modals, and toasts
  const pendingRoots = new Set();
  let flushScheduled = false;

  function scheduleFlush() {
    if (flushScheduled) return;
    flushScheduled = true;
    queueMicrotask(() => {
      flushScheduled = false;
      if (isApplying) return;
      const items = Array.from(pendingRoots);
      pendingRoots.clear();
      for (let i = 0; i < items.length; i++) {
        translateSubtree(items[i]);
      }
      syncDocumentMeta();
    });
  }

  function startObserver() {
    if (!window.MutationObserver || !document.documentElement) return;
    const obs = new MutationObserver((mutations) => {
      if (isApplying) return;
      for (let i = 0; i < mutations.length; i++) {
        const m = mutations[i];
        if (m.type === 'childList') {
          m.addedNodes.forEach((n) => {
            if (n.nodeType === 1 || n.nodeType === 3) pendingRoots.add(n);
          });
        } else if (m.type === 'characterData') {
          pendingRoots.add(m.target);
        } else if (m.type === 'attributes' && m.target && m.target.nodeType === 1) {
          pendingRoots.add(m.target);
        }
      }
      if (pendingRoots.size > 0) scheduleFlush();
    });

    obs.observe(document.documentElement, {
      childList: true,
      subtree: true,
      characterData: true,
      attributes: true,
      attributeFilter: ['placeholder', 'title', 'aria-label']
    });
  }

  document.addEventListener('click', () => {
    closeAllLangSwitchers();
  });

  // Priority 1 Escape handler (capture phase): close open language menu, restore focus, stop propagation
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    const openSw = document.querySelector('.vi-lang-switcher.open');
    if (!openSw) return;
    const triggerBtn = openSw.querySelector('.vi-lang-btn');
    closeAllLangSwitchers();
    e.preventDefault();
    e.stopImmediatePropagation();
    if (triggerBtn && typeof triggerBtn.focus === 'function') {
      triggerBtn.focus();
    }
  }, true);

  document.addEventListener('transitionend', (e) => {
    if (e.propertyName !== 'transform') return;
    const target = e.target;
    if (!target || !target.classList || !target.classList.contains('sidebar')) return;
    target.querySelectorAll('.vi-lang-switcher.open').forEach((sw) => {
      adjustLangMenuPosition(sw);
    });
  });

  window.addEventListener('resize', () => {
    document.querySelectorAll('.vi-lang-switcher.open').forEach((sw) => {
      adjustLangMenuPosition(sw);
    });
  });

  function init() {
    syncDocumentMeta();
    mountSwitchers();
    if (document.body) {
      translateSubtree(document.body);
    }
    startObserver();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }

  window.ViI18n = {
    LOCALES,
    getLang: () => currentLang,
    setLang,
    t: translatePreservingWhitespace,
    translateRoot: translateSubtree,
    mountSwitchers
  };
})();
