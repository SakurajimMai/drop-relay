// DropRelay Multilingual Dictionary — Part 1: Common, Public Workspace (/pan, /img, /txt, /p2p, /mcp-hub) & API Errors
// Tuple order for each zh-CN source key: [en, ja, ko, zh-TW, es, fr, de]
(function () {
  const UI_PHRASES = {
    // Public controls and user guide
    '加密模块不可用，已停止上传': [
      'Encryption unavailable. Upload stopped.',
      '暗号化できないため、アップロードを停止しました。',
      '암호화를 사용할 수 없어 업로드를 중지했습니다.',
      '無法使用加密功能，已停止上傳',
      'Cifrado no disponible. Se ha detenido la subida.',
      'Chiffrement indisponible. Envoi interrompu.',
      'Verschlüsselung nicht verfügbar. Upload gestoppt.'
    ],
    '二维码不可用，请复制链接': [
      'QR code unavailable. Copy the link instead.',
      'QR コードを表示できません。リンクをコピーしてください。',
      'QR 코드를 표시할 수 없습니다. 링크를 복사하세요.',
      '無法顯示 QR 碼，請複製連結',
      'El código QR no está disponible. Copia el enlace.',
      'Code QR indisponible. Copiez le lien.',
      'QR-Code nicht verfügbar. Bitte den Link kopieren.'
    ],
    '同网发现': ['Discover', '自動検出', '기기 검색', '同網探索', 'Detectar', 'Détecter', 'Suche'],
    '设备': ['Devices', '端末', '기기', '裝置', 'Equipos', 'Appareils', 'Geräte'],
    '聊天': ['Chat', 'チャット', '채팅', '聊天', 'Chat', 'Discussion', 'Chat'],
    '使用文档': ['User guide', '使い方', '사용 가이드', '使用文件', 'Guía de uso', 'Guide d’utilisation', 'Anleitung'],
    '文件、图片与文本中转、加密提取、设备互传和 MCP 接入指南。': [
      'Learn how to share files, images and text, open encrypted links, pair devices and set up MCP.',
      'ファイル・画像・テキストの共有、暗号化したデータの受け取り、端末のペアリングと MCP 接続の手順。',
      '파일, 이미지, 텍스트 공유와 암호화된 데이터 받기, 기기 연결 및 MCP 설정 방법을 안내합니다.',
      '檔案、圖片與文字中轉、加密提取、裝置互傳和 MCP 接入指南。',
      'Cómo compartir archivos, imágenes y texto, abrir enlaces cifrados, conectar dispositivos y configurar MCP.',
      'Partage de fichiers, d’images et de texte, ouverture de liens chiffrés, association d’appareils et configuration de MCP.',
      'Dateien, Bilder und Texte teilen, verschlüsselte Links öffnen, Geräte koppeln und MCP einrichten.'
    ],
    '文件中转': ['Files', 'ファイル', '파일', '檔案中轉', 'Archivos', 'Fichiers', 'Dateien'],
    '图片中转': ['Images', '画像', '이미지', '圖片中轉', 'Imágenes', 'Images', 'Bilder'],
    '文本中转': ['Text', 'テキスト', '텍스트', '文字中轉', 'Texto', 'Texte', 'Text'],
    '提取与安全': ['Access and security', '受け取りと保護', '받기 및 보안', '提取與安全', 'Acceso y seguridad', 'Accès et sécurité', 'Abruf und Schutz'],
    '设备互传': ['Device transfer', '端末間転送', '기기 간 전송', '裝置互傳', 'Entre dispositivos', 'Entre appareils', 'Gerätetransfer'],
    'MCP 接入': ['MCP setup', 'MCP 接続', 'MCP 연결', 'MCP 接入', 'Configurar MCP', 'Configurer MCP', 'MCP einrichten'],
    '意见反馈': ['Feedback', 'フィードバック', '의견 보내기', '意見回饋', 'Comentarios', 'Avis', 'Feedback'],
    '拖入任意格式的文件，或选择整个文件夹。展开「上传限制」可查看当前的大小、数量和 IP 配额。': [
      'Drop files of any type or choose a folder. Open Upload limits to see size, count and IP quotas for this site.',
      '形式を問わずファイルをドロップするか、フォルダーを選びます。アップロード制限で容量、件数、IP ごとの上限を確認できます。',
      '형식에 관계없이 파일을 끌어 놓거나 폴더를 선택하세요. 업로드 제한에서 크기, 수량 및 IP별 한도를 확인할 수 있습니다.',
      '拖入任意格式的檔案，或選擇整個資料夾。展開「上傳限制」可查看目前的大小、數量與 IP 配額。',
      'Arrastra archivos de cualquier formato o elige una carpeta. Abre los límites de subida para ver el tamaño, la cantidad y las cuotas por IP.',
      'Déposez des fichiers de tout format ou choisissez un dossier. Dépliez les limites d’envoi pour consulter les plafonds de taille, de nombre et par IP.',
      'Dateien beliebigen Formats ablegen oder einen Ordner wählen. Unter Upload-Limits stehen die Grenzen für Größe, Anzahl und IP-Adresse.'
    ],
    '大文件会自动分片上传。中断后，在同一浏览器重新选择原文件，匹配到进度后即可续传。': [
      'Large uploads are split into chunks. After an interruption, select the same files in the same browser to resume from the saved progress.',
      '大きなファイルは自動的に分割して送信します。中断したら、同じブラウザーで元のファイルを再選択して再開します。',
      '대용량 파일은 자동으로 분할됩니다. 중단되면 같은 브라우저에서 원본 파일을 다시 선택해 이어 올리세요.',
      '大檔案會自動分段上傳。中斷後，在同一瀏覽器重新選擇原檔案，找到進度後即可續傳。',
      'Los archivos grandes se suben por partes. Tras una interrupción, vuelve a elegir los mismos archivos en el mismo navegador para reanudar la subida.',
      'Les gros fichiers sont envoyés par blocs. Après une interruption, sélectionnez les mêmes fichiers dans le même navigateur pour reprendre l’envoi.',
      'Große Dateien werden in Teilen hochgeladen. Nach einer Unterbrechung dieselben Dateien im selben Browser erneut auswählen, um fortzufahren.'
    ],
    '接收方可下载单个文件，或勾选多个文件打包为 ZIP。仅可提取一次时，建议一次下载全部。': [
      'Download a single file or select several for a ZIP. For a one-time transfer, download everything together.',
      '個別にダウンロードするか、複数選択して ZIP で保存できます。受け取りが 1 回限りの場合は一括保存してください。',
      '개별 파일을 받거나 여러 파일을 선택해 ZIP으로 받을 수 있습니다. 한 번만 받을 수 있다면 한꺼번에 저장하세요.',
      '接收方可下載單一檔案，或勾選多個檔案打包為 ZIP。僅可提取一次時，建議一次下載全部。',
      'Descarga un archivo o selecciona varios para crear un ZIP. Si solo se permite una descarga, guarda todo junto.',
      'Téléchargez un fichier ou regroupez votre sélection dans un ZIP. En cas d’accès unique, téléchargez tout en une fois.',
      'Einzelne Dateien oder eine Auswahl als ZIP herunterladen. Bei einmaligem Abruf am besten alles zusammen speichern.'
    ],
    '拖入多张图片，或用 Ctrl+V 粘贴截图。提取后可逐张预览、保存原图，或打包下载。': [
      'Drop multiple images or paste a screenshot with Ctrl+V. Browse the gallery, save originals or download a ZIP.',
      '複数の画像をドロップするか、Ctrl+V でスクリーンショットを貼り付けます。受け取り後にプレビュー、原寸保存、ZIP 保存ができます。',
      '이미지를 여러 장 끌어 놓거나 Ctrl+V로 스크린샷을 붙여 넣으세요. 미리 보기, 원본 저장, ZIP 다운로드가 가능합니다.',
      '拖入多張圖片，或用 Ctrl+V 貼上截圖。提取後可逐張預覽、儲存原圖或打包下載。',
      'Arrastra varias imágenes o pega una captura con Ctrl+V. Revisa la galería, guarda originales o descarga un ZIP.',
      'Déposez plusieurs images ou collez une capture avec Ctrl+V. Parcourez la galerie, enregistrez les originaux ou téléchargez un ZIP.',
      'Mehrere Bilder ablegen oder einen Screenshot mit Strg+V einfügen. Die Galerie bietet Vorschau, Originale und einen ZIP-Download.'
    ],
    '粘贴文本或代码，换行和缩进会保留。接收方可复制全文或下载 .txt 文件。': [
      'Paste text or code. Line breaks and indentation are preserved. The recipient can copy the text or save a .txt file.',
      'テキストやコードの改行とインデントを保持します。受け取ったら全文コピーまたは .txt で保存できます。',
      '텍스트나 코드를 붙여 넣으면 줄바꿈과 들여쓰기가 유지됩니다. 전체 복사 또는 .txt 저장이 가능합니다.',
      '貼上文字或程式碼，換行與縮排會保留。接收方可複製全文或下載 .txt 檔案。',
      'Pega texto o código. Se conservan los saltos de línea y la sangría. Puedes copiar el texto o guardarlo en un archivo .txt.',
      'Collez du texte ou du code. Les sauts de ligne et les retraits sont conservés. Le destinataire peut copier le texte ou enregistrer un fichier .txt.',
      'Text oder Code einfügen. Zeilenumbrüche und Einrückungen bleiben erhalten. Der Inhalt lässt sich kopieren oder als .txt speichern.'
    ],
    '选好有效期并上传，分享提取码、链接或二维码。接收方可在侧栏输入 4 位或 6 位提取码，也可直接粘贴完整链接。': [
      'Choose an expiry time and upload, then share the code, link or QR code. Enter the 4- or 6-character code in the sidebar or paste the full link.',
      '有効期間を選んで送信し、受取コード、リンク、QR コードのいずれかを共有します。サイドバーに 4 桁または 6 桁のコードかリンク全体を入力します。',
      '유효 기간을 설정하고 업로드한 뒤 코드, 링크 또는 QR 코드를 공유하세요. 사이드바에 4자 또는 6자 코드를 입력하거나 전체 링크를 붙여 넣으세요.',
      '選好有效期並上傳，分享提取碼、連結或 QR 碼。接收方可在側欄輸入 4 位或 6 位提取碼，或貼上完整連結。',
      'Elige la duración, sube el contenido y comparte el código, el enlace o el QR. En la barra lateral, escribe el código de 4 o 6 caracteres o pega el enlace completo.',
      'Choisissez la durée, envoyez le contenu et partagez le code, le lien ou le QR code. Dans la barre latérale, saisissez le code à 4 ou 6 caractères ou collez le lien entier.',
      'Gültigkeit wählen, hochladen und Code, Link oder QR-Code teilen. In der Seitenleiste den 4- oder 6-stelligen Code eingeben oder den gesamten Link einfügen.'
    ],
    '到期或用完提取次数后，内容会自动清理。开启阅后即焚后只能提取一次。清空本机记录不会删除服务器上的内容。': [
      'Items are removed after expiry or the last allowed use. Burn after reading allows one retrieval. Clearing local history leaves server copies in place.',
      '期限切れや回数上限で自動削除されます。閲覧後消去の場合は一度だけ受け取れます。端末の履歴を消してもサーバー上のデータは残ります。',
      '만료되거나 횟수를 모두 쓰면 자동 삭제됩니다. 읽은 후 삭제를 켜면 한 번만 받을 수 있습니다. 로컬 기록을 지워도 서버의 내용은 남습니다.',
      '到期或用完提取次數後，內容會自動清理。開啟閱後即焚後只能提取一次。清空本機記錄不會刪除伺服器上的內容。',
      'Los datos se borran al caducar o agotar los usos. La lectura única permite un solo acceso. Borrar el historial local conserva la copia del servidor.',
      'Les données sont supprimées à expiration ou après le dernier accès autorisé. La lecture unique permet un seul accès. Vider l’historique local conserve la copie sur le serveur.',
      'Nach Ablauf der Frist oder dem letzten erlaubten Abruf werden Inhalte gelöscht. Einmalabruf erlaubt nur einen Zugriff. Das Leeren des lokalen Verlaufs lässt die Serverkopie bestehen.'
    ],
    '设置访问密码后，请单独告知接收方。开启端到端加密时，浏览器会在上传前加密内容。请保存含 #key 的完整链接或密钥，丢失后无法恢复。': [
      'Share the access password separately. With end-to-end encryption, the browser encrypts content before upload. Keep the full link including #key or save the key separately. A lost key cannot be recovered.',
      'アクセス用パスワードは別途伝えます。エンドツーエンド暗号化ではブラウザーが送信前に暗号化します。#key を含むリンク全体または鍵を保存してください。鍵は再発行できません。',
      '접근 비밀번호는 따로 전달하세요. 종단 간 암호화를 켜면 브라우저가 업로드 전에 내용을 암호화합니다. #key가 포함된 전체 링크나 키를 보관하세요. 분실한 키는 복구할 수 없습니다.',
      '請另外告知接收方存取密碼。開啟端對端加密時，瀏覽器會在上傳前加密內容。請保留含 #key 的完整連結或金鑰，遺失後無法復原。',
      'Envía la contraseña por separado. Con el cifrado de extremo a extremo, el navegador cifra el contenido antes de subirlo. Guarda el enlace completo con #key o la clave. Una clave perdida no se puede recuperar.',
      'Transmettez le mot de passe séparément. Le chiffrement de bout en bout s’effectue dans le navigateur avant l’envoi. Conservez le lien entier avec #key ou la clé. Toute clé perdue est irrécupérable.',
      'Das Passwort getrennt mitteilen. Bei Ende-zu-Ende-Verschlüsselung verschlüsselt der Browser vor dem Upload. Den vollständigen Link mit #key oder den Schlüssel aufbewahren. Verlorene Schlüssel sind nicht wiederherstellbar.'
    ],
    '两台设备都打开设备互传，扫码或输入对方的 6 位 ID。双方都开启同网自动发现时，可在同一网络下自动配对。': [
      'Open Device transfer on both devices. Scan the QR code or enter the other device’s 6-digit ID. On the same network, enable discovery on both devices to pair automatically.',
      '両方の端末で端末間転送を開き、QR コードをスキャンするか相手の 6 桁の ID を入力します。同じネットワークで双方が自動検出を有効にすると自動でペアリングします。',
      '양쪽에서 기기 간 전송을 열고 QR 코드를 스캔하거나 상대의 6자리 ID를 입력하세요. 같은 네트워크에서 두 기기 모두 자동 검색을 켜면 자동으로 연결됩니다.',
      '兩台裝置都開啟裝置互傳，掃碼或輸入對方的 6 位 ID。雙方都開啟同網自動探索時，可在同一網路下自動配對。',
      'Abre la transferencia en ambos dispositivos. Escanea el QR o introduce el ID de 6 dígitos del otro dispositivo. Activa la detección en ambos para vincularlos automáticamente en la misma red.',
      'Ouvrez le transfert sur les deux appareils. Scannez le QR code ou saisissez l’identifiant à 6 chiffres de l’autre appareil. Activez la détection sur les deux pour les associer automatiquement sur le même réseau.',
      'Auf beiden Geräten den Gerätetransfer öffnen. QR-Code scannen oder die sechsstellige ID der Gegenseite eingeben. Für automatisches Koppeln im selben Netz die Erkennung auf beiden Geräten einschalten.'
    ],
    '选择设备可单独发送，群发会发给所有已连接设备。可拖入文件或粘贴截图。若对方开启了接收确认，需等待对方接受。': [
      'Choose a device for a private transfer. Broadcast sends to all connected devices. Drop files or paste screenshots. If confirmation is enabled, wait for the recipient to accept.',
      '個別送信は端末を選択します。一斉送信では接続中の全端末に届きます。ファイルをドロップするか画像を貼り付けてください。受信確認が有効なら相手の承認を待ちます。',
      '특정 기기를 선택하거나 연결된 모든 기기에 보낼 수 있습니다. 파일을 끌어 놓거나 스크린샷을 붙여 넣으세요. 받기 확인이 켜져 있으면 상대가 수락할 때까지 기다리세요.',
      '選擇裝置可單獨傳送，群發會傳給所有已連線裝置。可拖入檔案或貼上截圖。若對方開啟了接收確認，需等待對方接受。',
      'Elige un dispositivo para enviar en privado. La difusión llega a todos los conectados. Arrastra archivos o pega capturas. Si se exige confirmación, espera a que el destinatario acepte.',
      'Sélectionnez un appareil pour un envoi individuel. La diffusion vise tous les appareils connectés. Déposez des fichiers ou collez des captures. Si la confirmation est activée, attendez l’accord du destinataire.',
      'Ein Gerät wählen oder an alle verbundenen Geräte senden. Dateien ablegen oder Screenshots einfügen. Ist eine Bestätigung erforderlich, auf die Annahme warten.'
    ],
    '优先使用 WebRTC 直连，无法直连时可经服务器转发。手机锁屏可能导致传输暂停，亮屏后请返回原页面等待重连。': [
      'Transfers prefer WebRTC and may use a server relay when a direct connection fails. Locking a phone can pause transfers. Return to the original tab to reconnect.',
      'WebRTC で直接接続できない場合はサーバーで中継します。スマホのロックで中断した場合は元のタブに戻って再接続を待ちます。',
      'WebRTC로 직접 연결할 수 없으면 서버가 중계할 수 있습니다. 화면 잠금으로 전송이 멈추면 원래 탭으로 돌아가 재연결을 기다리세요.',
      '優先使用 WebRTC 直連，無法直連時可經伺服器轉發。手機鎖定螢幕可能暫停傳輸，請回到原分頁等待重新連線。',
      'Se prioriza WebRTC. Si falla la conexión directa, el servidor puede retransmitir los datos. Si el bloqueo del móvil pausa el envío, vuelve a la pestaña original para reconectar.',
      'WebRTC est prioritaire. Si la connexion directe échoue, le serveur peut relayer les données. En cas de pause au verrouillage du téléphone, revenez à l’onglet initial pour la reconnexion.',
      'Wenn die direkte WebRTC-Verbindung fehlschlägt, kann der Server die Daten weiterleiten. Bei einer Pause durch die Bildschirmsperre den ursprünglichen Tab zur Wiederverbindung öffnen.'
    ],
    '选择客户端和传输方式，按站点要求填写令牌，再复制生成的 JSON 到客户端。配置可能包含令牌，请勿公开。': [
      'Choose a client and transport, enter a token if required, then copy the JSON into your client. Keep the configuration private if it includes a token.',
      'クライアントと接続方法を選び、必要ならトークンを入力して生成した JSON をクライアントにコピーします。トークンを含む設定は公開しないでください。',
      '클라이언트와 전송 방식을 선택한 뒤 필요한 경우 토큰을 입력하고 생성된 JSON을 복사하세요. 토큰이 포함된 설정은 공개하지 마세요.',
      '選擇用戶端與傳輸方式，依站點要求填寫權杖，再複製產生的 JSON 至用戶端。設定可能含權杖，請勿公開。',
      'Elige el cliente y el transporte, añade un token si se requiere y copia el JSON al cliente. No compartas configuraciones que incluyan tokens.',
      'Choisissez le client et le mode de transport. Ajoutez un jeton si nécessaire et copiez le JSON dans votre client. Ne publiez pas de configuration contenant un jeton.',
      'Client und Transport wählen, bei Bedarf ein Token eingeben und das JSON in den Client kopieren. Konfigurationen mit Token vertraulich behandeln.'
    ],
    '通常选择 Streamable HTTP（/mcp）。旧客户端可用 SSE（/mcp/sse）。只有本地 Stdio 模式支持通过 local_path 上传本机文件。': [
      'Use Streamable HTTP (/mcp) by default or SSE (/mcp/sse) for older clients. Only local Stdio can upload files using local_path.',
      '通常は Streamable HTTP（/mcp）を選びます。旧クライアントは SSE（/mcp/sse）に対応します。local_path でのファイル送信はローカル Stdio のみです。',
      '기본은 Streamable HTTP(/mcp)이며 구형 클라이언트는 SSE(/mcp/sse)를 사용할 수 있습니다. local_path는 로컬 Stdio에서만 지원합니다.',
      '通常選擇 Streamable HTTP（/mcp）。舊版用戶端可用 SSE（/mcp/sse）。僅本機 Stdio 支援透過 local_path 上傳本機檔案。',
      'Usa Streamable HTTP (/mcp) o SSE (/mcp/sse) para clientes antiguos. Solo Stdio local permite subir archivos mediante local_path.',
      'Utilisez Streamable HTTP (/mcp) ou SSE (/mcp/sse) pour les anciens clients. Seul Stdio en local accepte les envois par local_path.',
      'Streamable HTTP (/mcp) ist die Standardwahl. Ältere Clients können SSE (/mcp/sse) nutzen. Dateien per local_path hochzuladen ist nur mit lokalem Stdio möglich.'
    ],
    '选择类型并描述问题。标题、称呼和正文可能公开，联系方式和 IP 仅管理员可见。请用提交时的浏览器在「我的提交」查看进度。': [
      'Choose a category and describe the issue. Your title, display name and message may be public. Only administrators see your contact details and IP. Check My submissions in the same browser for updates.',
      '種類を選んで内容を記入します。タイトル、名前、本文は公開される場合があります。連絡先と IP は管理者のみ閲覧できます。同じブラウザーで自分の投稿を確認してください。',
      '유형을 선택하고 내용을 작성하세요. 제목, 이름, 본문은 공개될 수 있으며 연락처와 IP는 관리자만 볼 수 있습니다. 같은 브라우저의 내 제출 내역에서 진행 상황을 확인하세요.',
      '選擇類型並描述問題。標題、稱呼和內文可能公開，聯絡方式與 IP 僅管理員可見。請用提交時的瀏覽器在「我的提交」查看進度。',
      'Elige una categoría y describe el problema. El título, el nombre y el texto pueden ser públicos. Solo los administradores ven tus datos de contacto e IP. Consulta tus envíos en el mismo navegador.',
      'Choisissez une catégorie et décrivez le problème. Le titre, le nom et le texte peuvent être publics. Les coordonnées et l’IP sont réservées aux administrateurs. Consultez vos envois dans le même navigateur.',
      'Kategorie wählen und Anliegen beschreiben. Titel, Name und Nachricht können öffentlich sein. Kontakt und IP sehen nur Administratoren. Den Status im selben Browser unter den eigenen Beiträgen prüfen.'
    ],
    '提取码或链接': ['Code or link', '受取コードかリンク', '코드 또는 링크', '提取碼或連結', 'Código o enlace', 'Code ou lien', 'Code oder Link'],
    '站点状态': ['Site status', '稼働状況', '사이트 상태', '站點狀態', 'Estado del sitio', 'État du site', 'Systemstatus'],
    '维护中，暂停上传，仍可提取。': [
      'Maintenance in progress. Downloads remain available.',
      'メンテナンス中です。受け取りは可能です。',
      '점검 중입니다. 받기는 가능합니다.',
      '維護中，暫停上傳，仍可提取。',
      'En mantenimiento. Puedes seguir descargando.',
      'Maintenance en cours. Les retraits restent disponibles.',
      'Wartung läuft. Abrufe sind weiter möglich.'
    ],
    '上传': ['Upload', 'アップロード', '업로드', '上傳', 'Subir', 'Envoyer', 'Hochladen'],
    '暂存': ['Save', '保存', '저장', '暫存', 'Guardar', 'Enregistrer', 'Speichern'],
    '粘贴': ['Paste', '貼り付け', '붙여넣기', '貼上', 'Pegar', 'Coller', 'Einfügen'],
    '输入或粘贴文本': ['Type or paste text', 'テキストを入力または貼り付け', '텍스트 입력 또는 붙여넣기', '輸入或貼上文字', 'Escribe o pega texto', 'Saisissez ou collez du texte', 'Text eingeben oder einfügen'],
    '拖放或粘贴图片': ['Drop or paste images', '画像をドロップまたは貼り付け', '이미지 놓기 또는 붙여넣기', '拖放或貼上圖片', 'Arrastra o pega imágenes', 'Déposez ou collez des images', 'Bilder ablegen oder einfügen'],
    '拖放文件或文件夹': ['Drop files or folders', 'ファイルやフォルダーをドロップ', '파일 또는 폴더 놓기', '拖放檔案或資料夾', 'Arrastra archivos o carpetas', 'Déposez des fichiers ou dossiers', 'Dateien oder Ordner ablegen'],
    '选择图片': ['Choose images', '画像を選択', '이미지 선택', '選擇圖片', 'Elegir imágenes', 'Choisir des images', 'Bilder wählen'],
    '选择文件': ['Choose files', 'ファイルを選択', '파일 선택', '選擇檔案', 'Elegir archivos', 'Fichiers', 'Dateien wählen'],
    '选择文件夹': ['Choose folder', 'フォルダーを選択', '폴더 선택', '選擇資料夾', 'Elegir carpeta', 'Dossier', 'Ordner wählen'],
    '上传限制': ['Upload limits', 'アップロード制限', '업로드 제한', '上傳限制', 'Límites de subida', 'Limites d’envoi', 'Upload-Limits'],
    '存储用量': ['Storage used', '使用状況', '저장소 사용량', '儲存用量', 'Uso del espacio', 'Espace utilisé', 'Speicherbelegung'],
    '有效期': ['Expires in', '有効期間', '유효 기간', '有效期', 'Caduca en', 'Durée', 'Gültigkeit'],
    '提取次数': ['Download limit', '受取回数', '받기 횟수', '提取次數', 'Límite de descargas', 'Nombre de retraits', 'Abruflimit'],
    '不限次数': ['Unlimited', '無制限', '무제한', '不限次數', 'Sin límite', 'Illimité', 'Unbegrenzt'],
    '端到端加密': ['End-to-end encryption', 'エンドツーエンド暗号化', '종단 간 암호화', '端對端加密', 'Cifrado de extremo a extremo', 'Chiffrement de bout en bout', 'Ende-zu-Ende-Verschlüsselung'],
    '访问密码（至少 4 位）': ['Password (4+ characters)', 'パスワード（4 文字以上）', '비밀번호(4자 이상)', '存取密碼（至少 4 位）', 'Contraseña (mín. 4 caracteres)', 'Mot de passe (4 caractères min.)', 'Passwort (mind. 4 Zeichen)'],
    '请保存含密钥的链接，密钥丢失后无法解密。': [
      'Keep the link with the key. A lost key cannot be recovered.',
      '鍵付きリンクを保存してください。鍵を失うと復号できません。',
      '키가 포함된 링크를 보관하세요. 키를 잃으면 복호화할 수 없습니다.',
      '請儲存含金鑰的連結，金鑰遺失後無法解密。',
      'Guarda el enlace con la clave. Sin ella no podrás descifrar los datos.',
      'Gardez le lien avec la clé. Sans elle, le déchiffrement sera impossible.',
      'Link mit Schlüssel aufbewahren. Ohne ihn ist keine Entschlüsselung möglich.'
    ],
    '生成提取码': ['Create code', '受取コードを発行', '코드 생성', '產生提取碼', 'Crear código', 'Générer un code', 'Code erstellen'],
    '上传并生成提取码': ['Upload and get code', 'アップロードしてコードを発行', '업로드 및 코드 생성', '上傳並產生提取碼', 'Subir y obtener código', 'Envoyer et obtenir le code', 'Hochladen und Code erhalten'],
    '已启用端到端加密': ['End-to-end encrypted', '暗号化済み', '종단 간 암호화됨', '已啟用端對端加密', 'Cifrado de extremo a extremo', 'Chiffrement de bout en bout activé', 'Ende-zu-Ende verschlüsselt'],
    '链接和二维码含密钥。只分享提取码时，请另发密钥。': [
      'The link and QR code include the key. Send the key separately if you share only the code.',
      'リンクと QR コードには鍵が含まれます。受取コードだけを送る場合は鍵も別途共有してください。',
      '링크와 QR 코드에는 키가 포함됩니다. 코드만 공유하면 키도 따로 보내세요.',
      '連結和 QR 碼含金鑰。僅分享提取碼時，請另傳金鑰。',
      'El enlace y el QR incluyen la clave. Si compartes solo el código, envía la clave aparte.',
      'Le lien et le QR code incluent la clé. Si vous partagez le code seul, transmettez la clé à part.',
      'Link und QR-Code enthalten den Schlüssel. Bei Weitergabe des Codes den Schlüssel separat senden.'
    ],
    '已生成提取码': ['Code ready', 'コード発行済み', '코드 생성 완료', '已產生提取碼', 'Código listo', 'Code créé', 'Code erstellt'],
    '复制含密钥链接': ['Copy link with key', '鍵付きリンクをコピー', '키 포함 링크 복사', '複製含金鑰連結', 'Copiar enlace con clave', 'Copier le lien avec clé', 'Link mit Schlüssel kopieren'],
    '复制链接': ['Copy link', 'リンクをコピー', '링크 복사', '複製連結', 'Copiar enlace', 'Copier le lien', 'Link kopieren'],
    '仅可提取一次，提取后将自动销毁。': [
      'One use only. This item will be deleted after retrieval.',
      '受け取りは 1 回限りです。受け取り後に削除されます。',
      '한 번만 받을 수 있으며 이후 자동 삭제됩니다.',
      '僅可提取一次，提取後將自動銷毀。',
      'Un solo uso. El contenido se borrará al recuperarlo.',
      'Accès unique. Le contenu sera supprimé après le retrait.',
      'Nur einmal abrufbar. Danach wird der Inhalt gelöscht.'
    ],
    '确认提取': ['Confirm retrieval', '受け取る', '받기 확인', '確認提取', 'Confirmar acceso', 'Confirmer le retrait', 'Abruf bestätigen'],
    '本机记录': ['Local history', '端末の履歴', '로컬 기록', '本機記錄', 'Historial local', 'Historique local', 'Lokaler Verlauf'],
    '重新选择原文件即可续传。': [
      'Select the original files to resume.',
      '元のファイルを選んで再開します。',
      '원본 파일을 선택해 이어 올리세요.',
      '重新選擇原檔案即可續傳。',
      'Elige los archivos originales para reanudar.',
      'Sélectionnez les fichiers d’origine pour reprendre.',
      'Zum Fortsetzen die Originaldateien wählen.'
    ],
    '未完成的上传': ['Unfinished upload', '未完了のアップロード', '미완료 업로드', '未完成的上傳', 'Subida pendiente', 'Envoi interrompu', 'Unvollständiger Upload'],
    '粘贴密钥或完整分享链接，在本机解密。': [
      'Paste the key or full link to decrypt locally.',
      '鍵かリンク全体を貼り付けて端末で復号します。',
      '키 또는 전체 링크를 붙여 넣어 로컬에서 복호화하세요.',
      '貼上金鑰或完整分享連結，在本機解密。',
      'Pega la clave o el enlace completo para descifrar en tu dispositivo.',
      'Collez la clé ou le lien entier pour déchiffrer en local.',
      'Schlüssel oder vollständigen Link zum lokalen Entschlüsseln einfügen.'
    ],
    '解密密钥或链接': ['Key or link', '復号鍵またはリンク', '키 또는 링크', '解密金鑰或連結', 'Clave o enlace', 'Clé ou lien', 'Schlüssel oder Link'],
    '扫码或输入对方 ID 配对': [
      'Scan a QR code or enter a device ID',
      'QR コードか相手の ID でペアリング',
      'QR 스캔 또는 기기 ID로 연결',
      '掃碼或輸入對方 ID 配對',
      'Escanea el QR o escribe el ID',
      'Scannez le QR code ou entrez l’identifiant',
      'QR-Code scannen oder Geräte-ID eingeben'
    ],
    '暂无消息': ['No messages yet', 'メッセージはありません', '메시지 없음', '暫無訊息', 'Sin mensajes', 'Aucun message', 'Keine Nachrichten'],
    '输入消息': ['Message', 'メッセージ', '메시지 입력', '輸入訊息', 'Mensaje', 'Message', 'Nachricht'],
    '发送给所有设备': ['Message all devices', '全端末に送信', '모든 기기로 보내기', '傳送給所有裝置', 'Enviar a todos', 'Envoyer à tous', 'An alle senden'],
    '附近设备': ['Nearby devices', '近くの端末', '주변 기기', '附近裝置', 'Dispositivos cercanos', 'Appareils à proximité', 'Geräte in der Nähe'],
    '扫一扫': ['Scan', 'スキャン', '스캔', '掃描', 'Escanear', 'Scanner', 'Scannen'],
    '等待对方扫码': ['Waiting for scan', 'スキャン待ち', '스캔 대기 중', '等待對方掃碼', 'Esperando escaneo', 'En attente du scan', 'Warte auf Scan'],
    '扫描对方的配对码': [
      'Scan the other device’s QR code',
      '相手の QR コードをスキャン',
      '상대 기기의 QR 코드 스캔',
      '掃描對方的配對碼',
      'Escanea el QR del otro dispositivo',
      'Scannez le QR code de l’autre appareil',
      'QR-Code des anderen Geräts scannen'
    ],
    '反馈内容': ['Message', '内容', '내용', '回饋內容', 'Mensaje', 'Message', 'Nachricht'],
    '描述问题或建议': ['Describe an issue or suggestion', '問題や提案を入力', '문제나 제안 입력', '描述問題或建議', 'Describe el problema o la sugerencia', 'Décrivez le problème ou la suggestion', 'Problem oder Vorschlag beschreiben'],
    '补充信息（选填）': ['More details (optional)', '追加情報（任意）', '추가 정보(선택)', '補充資訊（選填）', 'Más datos (opcional)', 'Précisions (facultatif)', 'Weitere Angaben (optional)'],
    '标题': ['Title', 'タイトル', '제목', '標題', 'Título', 'Titre', 'Titel'],
    '称呼': ['Name', 'お名前', '이름', '稱呼', 'Nombre', 'Nom', 'Name'],
    '联系方式（仅管理员可见）': ['Contact (admins only)', '連絡先（管理者のみ）', '연락처(관리자만 공개)', '聯絡方式（僅管理員可見）', 'Contacto (solo administradores)', 'Contact (administrateurs uniquement)', 'Kontakt (nur für Admins)'],
    '审核通过后公开，可在「我的提交」查看进度。': [
      'Published after review. Track it in My submissions.',
      '審査後に公開されます。自分の投稿で確認できます。',
      '검토 후 공개됩니다. 내 제출 내역에서 확인하세요.',
      '審核後公開，可在「我的提交」查看進度。',
      'Se publicará tras la revisión. Consulta tus envíos.',
      'Publication après validation. Consultez vos envois.',
      'Veröffentlichung nach Prüfung. Status unter eigenen Beiträgen.'
    ],
    '反馈可能公开，请勿填写敏感信息。': [
      'Feedback may be public. Omit sensitive details.',
      '公開される場合があります。機密情報は記入しないでください。',
      '공개될 수 있으니 민감한 정보는 제외하세요.',
      '回饋可能公開，請勿填寫敏感資訊。',
      'El mensaje puede ser público. Omite datos sensibles.',
      'Ce message peut être public. Évitez les données sensibles.',
      'Beiträge können öffentlich sein. Keine sensiblen Daten angeben.'
    ],
    '提交反馈': ['Send feedback', '送信', '의견 보내기', '提交回饋', 'Enviar', 'Envoyer', 'Absenden'],
    '搜索反馈': ['Search feedback', '投稿を検索', '의견 검색', '搜尋回饋', 'Buscar', 'Rechercher', 'Suchen'],
    '已暂停接收反馈。': ['Feedback is paused.', '現在、受付を停止しています。', '의견 접수가 중지되었습니다.', '已暫停接收回饋。', 'Envíos en pausa.', 'Envois suspendus.', 'Keine neuen Beiträge möglich.'],
    '客户端配置': ['Client configuration', 'クライアント設定', '클라이언트 구성', '用戶端設定', 'Configuración del cliente', 'Configuration du client', 'Clientkonfiguration'],
    '复制 JSON': ['Copy JSON', 'JSON をコピー', 'JSON 복사', '複製 JSON', 'Copiar JSON', 'Copier le JSON', 'JSON kopieren'],
    '需令牌': ['Token required', 'トークン必須', '토큰 필요', '需權杖', 'Requiere token', 'Jeton requis', 'Token erforderlich'],
    '免密': ['No token needed', 'トークン不要', '토큰 불필요', '免權杖', 'Sin token', 'Sans jeton', 'Ohne Token'],
    '文档目录': ['Contents', '目次', '목차', '文件目錄', 'Índice', 'Sommaire', 'Inhalt'],
    '客户端设置': ['Client settings', 'クライアント設定', '클라이언트 설정', '用戶端設定', 'Ajustes del cliente', 'Paramètres du client', 'Client-Einstellungen'],
    '对话示例': ['Example prompts', 'プロンプト例', '프롬프트 예시', '對話範例', 'Ejemplos de mensajes', 'Exemples de requêtes', 'Beispielanfragen'],
    '工具与资源': ['Tools and resources', 'ツールとリソース', '도구 및 리소스', '工具與資源', 'Herramientas y recursos', 'Outils et ressources', 'Werkzeuge und Ressourcen'],
    '提取码': ['Code', '受取コード', '코드', '提取碼', 'Código', 'Code', 'Code'],

    // ================= Brand, Page Titles & Global Shell =================
    'DropRelay 临时中转站 - 极简安全文件中转与局域网飞传': [
      'DropRelay — Zero-Login Temporary File Relay & LAN P2P Hub',
      'DropRelay 一時中継ステーション - 安全なファイル共有・LAN P2P転送',
      'DropRelay 임시 릴레이 스테이션 - 초간편 보안 파일 전송 및 LAN P2P',
      'DropRelay 臨時中轉站 - 極簡安全檔案中轉與區域網路飛傳',
      'DropRelay — Retransmisión temporal de archivos y transferencia P2P LAN',
      'DropRelay — Relais temporaire de fichiers et transfert P2P LAN',
      'DropRelay — Temporärer Datei-Relay & LAN-P2P-Transfer-Hub'
    ],
    'DropRelay 管理控制台 - 多云存储引擎与安全策略中心': [
      'DropRelay Admin Console — Multi-Cloud Storage & Security Policy Hub',
      'DropRelay 管理コンソール - マルチクラウドストレージ＆セキュリティ管理',
      'DropRelay 관리 콘솔 - 멀티 클라우드 스토리지 및 보안 정책 센터',
      'DropRelay 管理控制台 - 多雲儲存引擎與安全策略中心',
      'DropRelay Consola de Administración — Almacenamiento Multinube y Seguridad',
      'Console Admin DropRelay — Stockage Multi-Cloud et Politiques de Sécurité',
      'DropRelay Admin-Konsole — Multi-Cloud-Speicher & Sicherheitsrichtlinien'
    ],
    '极简安全临时中转与跨屏飞传': [
      'Zero-Login Temporary Relay & LAN P2P',
      'ログイン不要の一時中継＆LAN P2P転送',
      '무로그인 임시 릴레이 & LAN P2P 전송',
      '極簡安全臨時中轉與跨螢幕飛傳',
      'Relé temporal sin registro y P2P en LAN',
      'Relais temporaire sans compte et P2P LAN',
      'Temporärer Relay ohne Login & LAN-P2P'
    ],
    '松开鼠标即可添加中转文件': [
      'Drop files anywhere to add to relay queue',
      'ドロップして中継ファイルを追加',
      '마우스를 놓아 릴레이 파일 추가',
      '放開滑鼠即可新增中轉檔案',
      'Suelta los archivos para añadirlos a la cola',
      'Relâchez pour ajouter les fichiers au relais',
      'Dateien loslassen, um sie zur Warteschlange hinzuzufügen'
    ],
    '松开鼠标即可添加中转图片': [
      'Drop images anywhere to add to gallery queue',
      'ドロップして中継画像を追加',
      '마우스를 놓아 릴레이 이미지 추가',
      '放開滑鼠即可新增中轉圖片',
      'Suelta las imágenes para añadirlas a la galería',
      'Relâchez pour ajouter les images à la galerie',
      'Bilder loslassen, um sie zur Galerie hinzuzufügen'
    ],
    '松开鼠标即可向当前会话极速飞传文件': [
      'Drop files to send directly to active P2P session',
      'ドロップして現在のセッションへP2P即時送信',
      '마우스를 놓아 현재 세션으로 즉시 P2P 전송',
      '放開滑鼠即可向目前工作階段極速飛傳檔案',
      'Suelta archivos para enviarlos por P2P a la sesión actual',
      'Relâchez pour envoyer en P2P à la session active',
      'Dateien loslassen, um sie direkt per P2P zu senden'
    ],
    '打开导航菜单': [
      'Open navigation menu',
      'ナビゲーションメニューを開く',
      '내비게이션 메뉴 열기',
      '開啟導覽選單',
      'Abrir menú de navegación',
      'Ouvrir le menu de navigation',
      'Navigationsmenü öffnen'
    ],
    '关闭菜单': [
      'Close menu',
      'メニューを閉じる',
      '메뉴 닫기',
      '關閉選單',
      'Cerrar menú',
      'Fermer le menu',
      'Menü schließen'
    ],
    '关闭导航': [
      'Close navigation',
      'ナビゲーションを閉じる',
      '내비게이션 닫기',
      '關閉導覽',
      'Cerrar navegación',
      'Fermer la navigation',
      'Navigation schließen'
    ],
    '关闭弹窗': [
      'Close dialog',
      'ダイアログを閉じる',
      '대화상자 닫기',
      '關閉彈窗',
      'Cerrar ventana',
      'Fermer la fenêtre',
      'Dialog schließen'
    ],
    '输入 4 位提取码直达...': [
      'Enter 4-digit PIN...',
      '4桁の受取コードを入力...',
      '4자리 추출 코드 입력...',
      '輸入 4 位提取碼直達...',
      'Código PIN de 4 dígitos...',
      'Code PIN à 4 chiffres...',
      '4-stelligen PIN eingeben...'
    ],
    '全局 4 位提取码': [
      'Global 4-digit extraction PIN',
      'グローバル4桁受取コード',
      '전역 4자리 추출 코드',
      '全域 4 位提取碼',
      'Código PIN global de 4 dígitos',
      'Code PIN global à 4 chiffres',
      'Globaler 4-stelliger Abruf-PIN'
    ],
    '提取': [
      'Fetch',
      '受取',
      '추출',
      '提取',
      'Extraer',
      'Extraire',
      'Abrufen'
    ],
    '中转模块导航': [
      'Relay modules navigation',
      '中継モジュールナビゲーション',
      '릴레이 모듈 내비게이션',
      '中轉模組導覽',
      'Navegación de módulos',
      'Navigation des modules',
      'Modulnavigation'
    ],
    '临时中转与跨屏传输': [
      'Temporary Relay & Cross-Screen Transfer',
      '一時中継＆クロスデバイス転送',
      '임시 릴레이 및 크로스 디바이스 전송',
      '臨時中轉與跨螢幕傳輸',
      'Relé Temporal y Transferencia P2P',
      'Relais Temporaire & Transfert P2P',
      'Temporärer Relay & P2P-Transfer'
    ],
    '小文件中转站': [
      'File Relay',
      'ファイル一時中継',
      '파일 임시 릴레이',
      '小檔案中轉站',
      'Relé de Archivos',
      'Relais de Fichiers',
      'Datei-Relay'
    ],
    '小文件临时中转站': [
      'Temporary File Relay',
      'ファイル一時中継ステーション',
      '임시 파일 릴레이 스테이션',
      '小檔案臨時中轉站',
      'Estación Temporal de Archivos',
      'Relais Temporaire de Fichiers',
      'Temporärer Datei-Relay'
    ],
    '多文件 · ZIP打包 · 4位提取码': [
      'Multi-file · Stream ZIP · 4-digit PIN',
      '複数ファイル · ZIP一括 · 4桁コード',
      '다중 파일 · ZIP 압축 · 4자리 코드',
      '多檔案 · ZIP打包 · 4位提取碼',
      'Multifichero · ZIP en vivo · PIN 4 dígitos',
      'Multi-fichiers · ZIP flux · PIN 4 chiffres',
      'Mehrere Dateien · Live-ZIP · 4-stelliger PIN'
    ],
    '多文件批量中转 · 在线 ZIP 打包 · 4 位提取码与扫码直达': [
      'Streaming multi-file drops · On-the-fly ZIP · 4-digit PIN & QR share',
      '複数ファイル一括中継 · ストリーミングZIP · 4桁コード＆QRコード共有',
      '다중 파일 일괄 전송 · 실시간 ZIP 패키징 · 4자리 코드 및 QR 공유',
      '多檔案批次中轉 · 線上 ZIP 打包 · 4 位提取碼與掃碼直達',
      'Subida multifichero · ZIP al vuelo · PIN de 4 dígitos y código QR',
      'Envoi multi-fichiers · ZIP à la volée · PIN à 4 chiffres et QR code',
      'Multi-Datei-Upload · Live-ZIP · 4-stelliger PIN & QR-Code'
    ],
    '图片临时中转': [
      'Image Gallery',
      '画像一時中継',
      '이미지 임시 릴레이',
      '圖片臨時中轉',
      'Galería Temporal',
      'Galerie d’Images',
      'Bild-Relay'
    ],
    '临时图片中转站': [
      'Temporary Image Gallery',
      '画像一時中継ギャラリー',
      '임시 이미지 갤러리 릴레이',
      '臨時圖片中轉站',
      'Galería Temporal de Imágenes',
      'Galerie d’Images Temporaire',
      'Temporäre Bildergalerie'
    ],
    'Ctrl+V贴图 · 在线画廊 · 阅后自毁': [
      'Ctrl+V Paste · HD Gallery · Auto-Burn',
      'Ctrl+V貼付 · ギャラリー · 閲覧後消去',
      'Ctrl+V 붙여넣기 · 갤러리 · 열람 후 파기',
      'Ctrl+V貼圖 · 線上畫廊 · 閱後自毀',
      'Pegar Ctrl+V · Galería HD · Autodestrucción',
      'Coller Ctrl+V · Galerie HD · Auto-destruction',
      'Strg+V Einfügen · HD-Galerie · Selbstlöschung'
    ],
    '支持 Ctrl+V 直接粘贴截图 · 多图在线画廊 · 阅后自毁': [
      'Paste screenshots via Ctrl+V · Multi-image lightbox gallery · Burn-after-viewing',
      'Ctrl+Vでスクショ直接貼付 · 複数画像ギャラリー · 閲覧後の自動消去',
      'Ctrl+V 스크린샷 바로 붙여넣기 · 다중 이미지 갤러리 · 열람 후 자동 파기',
      '支援 Ctrl+V 直接貼上截圖 · 多圖線上畫廊 · 閱後自毀',
      'Pega capturas con Ctrl+V · Galería con visor HD · Autodestrucción tras ver',
      'Collez vos captures via Ctrl+V · Galerie multi-images · Auto-destruction après lecture',
      'Screenshots per Strg+V einfügen · Multi-Bild-Galerie · Selbstlöschung nach Ansicht'
    ],
    '文本临时中转': [
      'Burn-After-Read Text',
      'テキスト一時中継',
      '텍스트 임시 릴레이',
      '文字臨時中轉',
      'Texto Efímero',
      'Texte Éphémère',
      'Text-Relay'
    ],
    '文本临时中转站': [
      'Temporary Text & Secret Scratchpad',
      'テキスト・機密メモ一時中継',
      '임시 텍스트 및 보안 메모 릴레이',
      '文字臨時中轉站',
      'Relé Temporal de Texto y Secretos',
      'Relais Temporaire de Texte & Secrets',
      'Temporärer Text- & Secret-Relay'
    ],
    '密码凭据 · 字节保真 · 阅后即焚': [
      'Secrets · Byte-Exact · Burn-After-Read',
      '認証情報 · バイト完全保持 · 読後焼却',
      '비밀번호/토큰 · 바이트 무손실 · 열람 후 파기',
      '密碼憑證 · 位元組保真 · 閱後即焚',
      'Credenciales · Exactitud byte · Lectura única',
      'Secrets · Fidélité octet · Lecture unique',
      'Zugangsdaten · Bytegenau · Nach Lesen löschen'
    ],
    '纯文本与密码凭据暂存 · 字节级高保真 · 阅后即焚': [
      'Temporary plain-text, code & credential drops · 100% byte-exact · Burn-after-read',
      'テキスト・コード・認証情報の一時保管 · バイト単位で完全再現 · 読後自動消去',
      '일반 텍스트·코드·자격 증명 임시 보관 · 100% 바이트 무손실 · 열람 후 즉시 파기',
      '純文字與密碼憑證暫存 · 位元組級高保真 · 閱後即焚',
      'Notas temporales de código y claves · 100 % exactitud de bytes · Quemar tras leer',
      'Dépôt temporaire de texte, code et clés · Fidélité octet 100 % · Brûler après lecture',
      'Temporäre Text-, Code- & Secret-Ablage · 100 % bytegenau · Nach dem Lesen löschen'
    ],
    '局域网飞传': [
      'LAN P2P Drop',
      'LAN P2P高速転送',
      'LAN P2P 빠른 전송',
      '區域網路飛傳',
      'Transferencia P2P LAN',
      'Transfert P2P LAN',
      'LAN-P2P-Direkttransfer'
    ],
    '局域网飞传 (/p2p)': [
      'LAN P2P Drop (/p2p)',
      'LAN P2P転送 (/p2p)',
      'LAN P2P 전송 (/p2p)',
      '區域網路飛傳 (/p2p)',
      'P2P en LAN (/p2p)',
      'Transfert P2P LAN (/p2p)',
      'LAN-P2P-Transfer (/p2p)'
    ],
    'P2P直连 · 同网发现 · 跨屏互传': [
      'WebRTC Direct · Auto-Discovery · Zero-Disk',
      'P2P直結 · 同一LAN検出 · サーバー非保存',
      'P2P 직결 · 동일 네트워크 탐색 · 무저장 전송',
      'P2P直連 · 同網發現 · 跨螢幕互傳',
      'WebRTC directo · Autodescubrimiento · Cero disco',
      'WebRTC direct · Découverte LAN · Zéro disque',
      'WebRTC-Direkt · LAN-Erkennung · Ohne Server-Disk'
    ],
    'AI 智能体与开发者生态': [
      'AI Agents & Developer Ecosystem',
      'AIエージェント＆開発者連携',
      'AI 에이전트 및 개발자 생태계',
      'AI 智慧體與開發者生態',
      'Agentes IA y Ecosistema Dev',
      'Agents IA & Écosystème Dév',
      'KI-Agenten & Entwickler-Ökosystem'
    ],
    'MCP 智能接入': [
      'MCP Integration Hub',
      'MCP スマート連携',
      'MCP 스마트 연동',
      'MCP 智慧接入',
      'Integración MCP',
      'Intégration MCP',
      'MCP-Integration'
    ],
    'MCP 智能接入中心': [
      'MCP Smart Integration Hub',
      'MCP スマート連携センター',
      'MCP 스마트 연동 허브',
      'MCP 智慧接入中心',
      'Centro de Integración MCP',
      'Centre d’Intégration MCP',
      'MCP-Integrationszentrum'
    ],
    'Kettu · Claude · Cursor · 一键配置': [
      'Kettu · Claude · Cursor · 1-Click JSON',
      'Kettu · Claude · Cursor · ワンクリック設定',
      'Kettu · Claude · Cursor · 원클릭 설정',
      'Kettu · Claude · Cursor · 一鍵設定',
      'Kettu · Claude · Cursor · Config en 1 clic',
      'Kettu · Claude · Cursor · Config en 1 clic',
      'Kettu · Claude · Cursor · 1-Klick-Konfig'
    ],
    '文件中转池': [
      'File Relay Pool',
      'ファイル中継プール',
      '파일 릴레이 풀',
      '檔案中轉池',
      'Pool de archivos',
      'Pool de fichiers',
      'Datei-Pool'
    ],
    '图片 / 文本暂存': [
      'Images / Text Pool',
      '画像 / テキスト保管',
      '이미지 / 텍스트 보관',
      '圖片 / 文字暫存',
      'Imágenes / Texto',
      'Images / Textes',
      'Bilder / Texte'
    ],
    '飞传在线设备': [
      'LAN P2P Online',
      'P2Pオンライン端末',
      'P2P 온라인 기기',
      '飛傳線上裝置',
      'Dispositivos P2P',
      'Appareils P2P en ligne',
      'P2P-Geräte online'
    ],
    '累计完成中转': [
      'Total Relayed',
      '累計中継完了数',
      '누적 전송 완료',
      '累計完成中轉',
      'Total transferido',
      'Total transféré',
      'Gesamt übertragen'
    ],
    '© DropRelay · 到期物理擦除': [
      '© DropRelay · Auto Physical Wipe',
      '© DropRelay · 期限切れ物理消去',
      '© DropRelay · 만료 시 물리적 삭제',
      '© DropRelay · 到期物理擦除',
      '© DropRelay · Borrado físico automático',
      '© DropRelay · Effacement physique auto',
      '© DropRelay · Physische Löschung'
    ],
    '打开系统管理后台': [
      'Open Admin Console',
      'システム管理コンソールを開く',
      '시스템 관리 콘솔 열기',
      '開啟系統管理後台',
      'Abrir consola de administración',
      'Ouvrir la console d’administration',
      'Admin-Konsole öffnen'
    ],
    '管理后台': [
      'Admin',
      '管理画面',
      '관리 콘솔',
      '管理後台',
      'Admin',
      'Admin',
      'Admin'
    ],
    '语言': [
      'Language',
      '言語',
      '언어',
      '語言',
      'Idioma',
      'Langue',
      'Sprache'
    ],
    '切换界面语言': [
      'Switch interface language',
      '表示言語を切り替え',
      '인터페이스 언어 변경',
      '切換介面語言',
      'Cambiar idioma de la interfaz',
      'Changer la langue de l’interface',
      'Oberflächensprache wechseln'
    ],

    // ================= Common Buttons, Modals & Lightbox =================
    '手机扫码提取': [
      'Scan QR Code on Mobile',
      'スマホでQR読取・受取',
      '모바일 QR 스캔 추출',
      '手機掃碼提取',
      'Escanear QR con el móvil',
      'Scanner le QR sur mobile',
      'QR-Code mit Smartphone scannen'
    ],
    '手机扫码一键提取': [
      'Scan QR Code to Fetch Instantly',
      'スマホでQRをスキャンして即時受取',
      '모바일 QR 스캔으로 즉시 추출',
      '手機掃碼一鍵提取',
      'Escanea el QR para descargar al instante',
      'Scannez le QR pour récupérer instantanément',
      'QR-Code scannen zum sofortigen Abruf'
    ],
    '手机扫码一键直连配对': [
      'Scan QR Code to Pair P2P Directly',
      'スマホでQRをスキャンしてP2P直結ペアリング',
      '모바일 QR 스캔으로 즉시 P2P 페어링',
      '手機掃碼一鍵直連配對',
      'Escanea el QR para emparejar por P2P',
      'Scannez le QR pour appairer en P2P',
      'QR-Code scannen für direktes P2P-Pairing'
    ],
    '提取二维码': [
      'Extraction QR Code',
      '受取用QRコード',
      '추출용 QR 코드',
      '提取二維碼',
      'Código QR de extracción',
      'QR code de récupération',
      'Abruf-QR-Code'
    ],
    '扫码提取二维码': [
      'Scan QR Code to Extract',
      'スキャンして受け取るQRコード',
      '스캔하여 추출하는 QR 코드',
      '掃碼提取二維碼',
      'Código QR para extraer',
      'QR code d’extraction',
      'QR-Code zum Abrufen'
    ],
    '复制专属直连链接': [
      'Copy Direct Share Link',
      '専用ダイレクトリンクをコピー',
      '전용 다이렉트 링크 복사',
      '複製專屬直連連結',
      'Copiar enlace directo',
      'Copier le lien direct',
      'Direktlink kopieren'
    ],
    '专属直连链接已复制': [
      'Direct link copied to clipboard',
      '専用ダイレクトリンクをコピーしました',
      '전용 다이렉트 링크가 복사되었습니다',
      '專屬直連連結已複製',
      'Enlace directo copiado',
      'Lien direct copié',
      'Direktlink kopiert'
    ],
    '专属一键提取链接已复制': [
      'Share link copied to clipboard',
      'ワンクリック受取リンクをコピーしました',
      '원클릭 추출 링크가 복사되었습니다',
      '專屬一鍵提取連結已複製',
      'Enlace de extracción copiado',
      'Lien de récupération copié',
      'Abruflink in die Zwischenablage kopiert'
    ],
    '确认操作': [
      'Confirm Action',
      '操作の確認',
      '작업 확인',
      '確認操作',
      'Confirmar acción',
      'Confirmer l’action',
      'Aktion bestätigen'
    ],
    '安全确认': [
      'Security Confirmation',
      'セキュリティ確認',
      '보안 확인',
      '安全確認',
      'Confirmación de seguridad',
      'Confirmation de sécurité',
      'Sicherheitsbestätigung'
    ],
    '安全操作确认': [
      'Confirm Security Operation',
      'セキュリティ操作の確認',
      '보안 작업 확인',
      '安全操作確認',
      'Confirmar operación de seguridad',
      'Confirmer l’opération de sécurité',
      'Sicherheitsvorgang bestätigen'
    ],
    '确认执行': [
      'Confirm',
      '実行する',
      '실행 확인',
      '確認執行',
      'Confirmar',
      'Confirmer',
      'Bestätigen'
    ],
    '取消': [
      'Cancel',
      'キャンセル',
      '취소',
      '取消',
      'Cancelar',
      'Annuler',
      'Abbrechen'
    ],
    '保存': [
      'Save',
      '保存',
      '저장',
      '儲存',
      'Guardar',
      'Enregistrer',
      'Speichern'
    ],
    '关闭': [
      'Close',
      '閉じる',
      '닫기',
      '關閉',
      'Cerrar',
      'Fermer',
      'Schließen'
    ],
    '复制': [
      'Copy',
      'コピー',
      '복사',
      '複製',
      'Copiar',
      'Copier',
      'Kopieren'
    ],
    '清空': [
      'Clear',
      'クリア',
      '비우기',
      '清空',
      'Limpiar',
      'Effacer',
      'Leeren'
    ],
    '查询': [
      'Search',
      '検索',
      '조회',
      '查詢',
      'Buscar',
      'Rechercher',
      'Suchen'
    ],
    '下载': [
      'Download',
      'ダウンロード',
      '다운로드',
      '下載',
      'Descargar',
      'Télécharger',
      'Herunterladen'
    ],
    '销毁': [
      'Destroy',
      '消去',
      '파기',
      '銷毀',
      'Destruir',
      'Détruire',
      'Vernichten'
    ],
    '确认销毁': [
      'Destroy Now',
      '完全に消去する',
      '즉시 파기',
      '確認銷毀',
      'Confirmar destrucción',
      'Confirmer la destruction',
      'Endgültig vernichten'
    ],
    '修改设置': [
      'Edit Setting',
      '設定を変更',
      '설정 변경',
      '修改設定',
      'Editar ajuste',
      'Modifier le paramètre',
      'Einstellung ändern'
    ],
    '修改昵称': [
      'Edit Nickname',
      'ニックネーム変更',
      '닉네임 변경',
      '修改暱稱',
      'Cambiar apodo',
      'Modifier le pseudo',
      'Spitznamen ändern'
    ],
    '原图预览': [
      'Original Image Preview',
      '元画像プレビュー',
      '원본 이미지 미리보기',
      '原圖預覽',
      'Vista previa original',
      'Aperçu de l’image originale',
      'Originalbild-Vorschau'
    ],
    '上一张': [
      'Prev',
      '前へ',
      '이전',
      '上一張',
      'Anterior',
      'Précédent',
      'Zurück'
    ],
    '下一张': [
      'Next',
      '次へ',
      '다음',
      '下一張',
      'Siguiente',
      'Suivant',
      'Weiter'
    ],
    '下载原图': [
      'Original',
      '元画像を保存',
      '원본 다운로드',
      '下載原圖',
      'Descargar original',
      'Télécharger l’original',
      'Original laden'
    ],
    '原图': [
      'Original',
      '元画像',
      '원본',
      '原圖',
      'Original',
      'Original',
      'Original'
    ],
    '已复制到剪贴板': [
      'Copied to clipboard',
      'クリップボードにコピーしました',
      '클립보드에 복사되었습니다',
      '已複製到剪貼簿',
      'Copiado al portapapeles',
      'Copié dans le presse-papiers',
      'In die Zwischenablage kopiert'
    ],
    '浏览器限制自动复制，请手动选中复制': [
      'Browser blocked auto-copy; please select and copy manually',
      'ブラウザの制限により自動コピーできません。手動でコピーしてください',
      '브라우저 제한으로 자동 복사가 차단되었습니다. 직접 선택해 복사해 주세요',
      '瀏覽器限制自動複製，請手動選取複製',
      'El navegador bloqueó la copia automática; copia manualmente',
      'Copie auto bloquée par le navigateur ; copiez manuellement',
      'Automatisches Kopieren vom Browser blockiert; bitte manuell kopieren'
    ],
    '复制受浏览器限制，请手动复制': [
      'Browser blocked auto-copy; please copy manually',
      'ブラウザ制限のため手動でコピーしてください',
      '브라우저 제한으로 인해 수동으로 복사해 주세요',
      '複製受瀏覽器限制，請手動複製',
      'Copia bloqueada por el navegador; copia manualmente',
      'Copie bloquée par le navigateur ; copiez manuellement',
      'Kopieren vom Browser eingeschränkt; bitte manuell kopieren'
    ],
    '已到期': [
      'Expired',
      '期限切れ',
      '만료됨',
      '已到期',
      'Caducado',
      'Expiré',
      'Abgelaufen'
    ],
    '加载中...': [
      'Loading...',
      '読み込み中...',
      '불러오는 중...',
      '載入中...',
      'Cargando...',
      'Chargement...',
      'Wird geladen...'
    ],
    '系统维护模式：': [
      'Maintenance Mode: ',
      'メンテナンスモード：',
      '시스템 점검 모드: ',
      '系統維護模式：',
      'Modo mantenimiento: ',
      'Mode maintenance : ',
      'Wartungsmodus: '
    ],
    '当前已暂停新文件与文本上传，已有 4 位提取码仍可正常提取下载。': [
      'New file and text uploads are temporarily paused. Existing 4-digit PINs can still be extracted normally.',
      '現在新規アップロードを一時停止しています。発行済みの4桁コードは引き続き受取・ダウンロード可能です。',
      '현재 새 파일 및 텍스트 업로드가 일시 중지되었습니다. 기존 4자리 추출 코드는 정상적으로 다운로드할 수 있습니다.',
      '目前已暫停新檔案與文字上傳，既有 4 位提取碼仍可正常提取下載。',
      'Las nuevas subidas están en pausa. Los códigos PIN existentes siguen disponibles para descarga.',
      'Les nouveaux envois sont suspendus. Les codes PIN existants restent téléchargeables.',
      'Neue Uploads sind pausiert. Bestehende 4-stellige PINs können weiterhin abgerufen werden.'
    ],
    '站点公告': [
      'Site Announcement',
      'サイトのお知らせ',
      '사이트 공지',
      '站點公告',
      'Anuncio del sitio',
      'Annonce du site',
      'Ankündigung'
    ],

    // ================= Relay Modules (/pan, /img, /txt) =================
    '上传分享': [
      'Upload & Share',
      'アップロード共有',
      '업로드 공유',
      '上傳分享',
      'Subir y compartir',
      'Envoyer & partager',
      'Hochladen & teilen'
    ],
    '上传图片': [
      'Upload Images',
      '画像をアップロード',
      '이미지 업로드',
      '上傳圖片',
      'Subir imágenes',
      'Envoyer des images',
      'Bilder hochladen'
    ],
    '存入分享': [
      'Save & Share',
      'テキストを保存・共有',
      '저장 및 공유',
      '存入分享',
      'Guardar y compartir',
      'Enregistrer & partager',
      'Speichern & teilen'
    ],
    '提取 / 销毁': [
      'Extract / Destroy',
      '受取 / 消去',
      '추출 / 파기',
      '提取 / 銷毀',
      'Extraer / Destruir',
      'Extraire / Détruire',
      'Abrufen / Vernichten'
    ],
    '提取看图': [
      'View Gallery',
      'コードで閲覧',
      '갤러리 열람',
      '提取看圖',
      'Ver galería',
      'Voir la galerie',
      'Galerie öffnen'
    ],
    '节点存储负载：': [
      'Node Storage Load:',
      'ノードストレージ負荷：',
      '노드 스토리지 부하:',
      '節點儲存負載：',
      'Carga de almacenamiento:',
      'Charge de stockage :',
      'Speicherauslastung:'
    ],
    '活跃便签池状态：': [
      'Active Scratchpad Pool:',
      'テキスト保管プール状況：',
      '활성 메모 풀 상태:',
      '活躍便籤池狀態：',
      'Estado del pool de notas:',
      'État du pool de notes :',
      'Status des Notiz-Pools:'
    ],
    '请输入 4 位数字提取码': [
      'Enter 4-Digit Extraction PIN',
      '4桁の受取コードを入力してください',
      '4자리 숫자 추출 코드를 입력하세요',
      '請輸入 4 位數字提取碼',
      'Introduce el código PIN de 4 dígitos',
      'Saisissez le code PIN à 4 chiffres',
      '4-stelligen Abruf-PIN eingeben'
    ],
    '支持直接粘贴提取链接 · 全局自动识别文件 / 图片 / 文本提取码': [
      'Paste a full share URL or 4-digit PIN · Auto-routes across file, image & text drops',
      '共有URLの直接貼り付け対応 · ファイル / 画像 / テキストを自動判別',
      '공유 링크 바로 붙여넣기 지원 · 파일 / 이미지 / 텍스트 코드 자동 식별',
      '支援直接貼上提取連結 · 全域自動識別檔案 / 圖片 / 文字提取碼',
      'Acepta enlaces completos o PIN · Detecta archivo, imagen o texto automáticamente',
      'Collez un lien complet ou un PIN · Détection auto fichier / image / texte',
      'Direktes Einfügen von Links oder PINs · Automatische Typ-Erkennung'
    ],
    '立即提取': [
      'Extract Now',
      '今すぐ受け取る',
      '즉시 추출',
      '立即提取',
      'Extraer ahora',
      'Extraire maintenant',
      'Jetzt abrufen'
    ],
    '提前物理销毁': [
      'Destroy Early',
      '即時物理消去',
      '조기 물리적 파기',
      '提前物理銷毀',
      'Destrucción física anticipada',
      'Destruction physique immédiate',
      'Vorzeitig physisch löschen'
    ],
    '点击选择或将文件全屏拖拽至此处': [
      'Click to select files, or drag & drop anywhere on screen',
      'クリックして選択、または画面の任意の場所へファイルをドラッグ＆ドロップ',
      '클릭하여 선택하거나 화면 아무 곳에나 파일을 드래그 앤 드롭하세요',
      '點擊選擇或將檔案全螢幕拖曳至此處',
      'Haz clic para elegir archivos o arrástralos a cualquier parte',
      'Cliquez pour choisir des fichiers ou glissez-déposez-les ici',
      'Klicken zum Auswählen oder Dateien beliebig hierher ziehen'
    ],
    '点击选择或将图片拖拽至此处': [
      'Click to select images, drag & drop, or press Ctrl + V to paste',
      'クリックして画像を選択、ドラッグ＆ドロップ、または Ctrl + V で貼付',
      '클릭하여 이미지 선택, 드래그 앤 드롭 또는 Ctrl + V 붙여넣기',
      '點擊選擇或將圖片拖曳至此處',
      'Haz clic para elegir imágenes, arrástralas o pega con Ctrl + V',
      'Cliquez pour choisir des images, glissez-déposez ou collez avec Ctrl + V',
      'Klicken, Bilder hineinziehen oder per Strg + V einfügen'
    ],
    '支持多文件批量上传（自动支持一键 ZIP 打包下载）· 支持办公文档、压缩包、APK、工程文件等': [
      'Batch multi-file upload with 1-click streaming ZIP download · Documents, archives, APKs, source bundles & more',
      '複数ファイル一括アップロード（ワンクリックZIPダウンロード対応）· 文書・圧縮ファイル・APK・開発資産など',
      '다중 파일 일괄 업로드(원클릭 ZIP 다운로드 자동 지원) · 문서, 압축파일, APK, 프로젝트 파일 등',
      '支援多檔案批次上傳（自動支援一鍵 ZIP 打包下載）· 支援辦公文件、壓縮包、APK、專案檔案等',
      'Subida múltiple con descarga ZIP en un clic · Documentos, comprimidos, APK, código y más',
      'Envoi groupé avec téléchargement ZIP en 1 clic · Documents, archives, APK, projets, etc.',
      'Multi-Datei-Upload mit 1-Klick-ZIP-Download · Dokumente, Archive, APKs, Projektdateien u.v.m.'
    ],
    '支持多图批量上传 · 支持直接按 Ctrl + V 粘贴剪贴板截图 · 原画无损存储': [
      'Multi-image batch upload · Direct Ctrl + V clipboard screenshot paste · Lossless original storage',
      '複数画像の一括送信 · Ctrl + V でクリップボードのスクショを直接貼付 · 無劣化オリジナル保存',
      '다중 이미지 일괄 업로드 · Ctrl + V 클립보드 스크린샷 바로 붙여넣기 · 원본 무손실 저장',
      '支援多圖批次上傳 · 支援直接按 Ctrl + V 貼上剪貼簿截圖 · 原畫無損儲存',
      'Subida múltiple · Pegado directo de capturas con Ctrl + V · Calidad original sin pérdidas',
      'Envoi multi-images · Collage direct de captures via Ctrl + V · Qualité originale sans perte',
      'Multi-Bild-Upload · Direktes Einfügen per Strg + V · Verlustfreie Originalspeicherung'
    ],
    '移除图片': [
      'Remove image',
      '画像を削除',
      '이미지 제거',
      '移除圖片',
      'Quitar imagen',
      'Retirer l’image',
      'Bild entfernen'
    ],
    '移除文件': [
      'Remove file',
      'ファイルを削除',
      '파일 제거',
      '移除檔案',
      'Quitar archivo',
      'Retirer le fichier',
      'Datei entfernen'
    ],
    '清空全部': [
      'Clear All',
      'すべてクリア',
      '전체 비우기',
      '清空全部',
      'Vaciar todo',
      'Tout effacer',
      'Alles leeren'
    ],
    '清空队列': [
      'Clear Queue',
      'キューをクリア',
      '대기열 비우기',
      '清空佇列',
      'Vaciar cola',
      'Vider la file',
      'Warteschlange leeren'
    ],
    '粘贴剪贴板': [
      'Paste Clipboard',
      'クリップボード貼付',
      '클립보드 붙여넣기',
      '貼上剪貼簿',
      'Pegar portapapeles',
      'Coller le presse-papiers',
      'Zwischenablage einfügen'
    ],
    '在此输入或粘贴纯文本、密码凭据、API Token、代码片段或配置内容（底层字节级原样保存）...': [
      'Type or paste plain text, passwords, API tokens, code snippets, or configs (stored byte-for-byte verbatim)...',
      'テキスト、パスワード、APIトークン、コード断片、設定内容を入力または貼り付け（バイト単位でそのまま保存）...',
      '일반 텍스트, 비밀번호, API 토큰, 코드 스니펫 또는 설정 내용을 입력/붙여넣으세요 (바이트 단위 원본 그대로 저장)...',
      '在此輸入或貼上純文字、密碼憑證、API Token、程式碼片段或設定內容（底層位元組級原樣儲存）...',
      'Escribe o pega texto plano, contraseñas, tokens API, código o configuraciones (guardado byte a byte)...',
      'Saisissez ou collez du texte brut, mots de passe, jetons API, code ou configs (conservé octet par octet)...',
      'Text, Passwörter, API-Tokens, Code-Snippets oder Konfigurationen eingeben/einfügen (bytegenau gespeichert)...'
    ],
    '自动物理销毁时间': [
      'Auto-Destruct Timer (TTL)',
      '自動物理消去までの時間',
      '자동 물리적 파기 시간 (TTL)',
      '自動物理銷毀時間',
      'Tiempo de autodestrucción (TTL)',
      'Délai d’auto-destruction (TTL)',
      'Automatische Löschzeit (TTL)'
    ],
    '5 分钟': ['5 Minutes', '5分', '5분', '5 分鐘', '5 minutos', '5 minutes', '5 Minuten'],
    '30 分钟': ['30 Minutes', '30分', '30분', '30 分鐘', '30 minutos', '30 minutes', '30 Minuten'],
    '1 小时': ['1 Hour', '1時間', '1시간', '1 小時', '1 hora', '1 heure', '1 Stunde'],
    '2 小时': ['2 Hours', '2時間', '2시간', '2 小時', '2 horas', '2 heures', '2 Stunden'],
    '6 小时': ['6 Hours', '6時間', '6시간', '6 小時', '6 horas', '6 heures', '6 Stunden'],
    '24 小时': ['24 Hours', '24時間', '24시간', '24 小時', '24 horas', '24 heures', '24 Stunden'],
    '30分': ['30m', '30分', '30분', '30分', '30m', '30m', '30m'],
    '1小时': ['1h', '1時間', '1시간', '1小時', '1h', '1h', '1Std'],
    '6小时': ['6h', '6時間', '6시간', '6小時', '6h', '6h', '6Std'],
    '24小时': ['24h', '24時間', '24시간', '24小時', '24h', '24h', '24Std'],
    '3天': ['3d', '3日', '3일', '3天', '3d', '3j', '3T'],
    '7天': ['7d', '7日', '7일', '7天', '7d', '7j', '7T'],
    '5 分钟后销毁': [
      'Destroy after 5 minutes',
      '5分後に自動消去',
      '5분 후 자동 파기',
      '5 分鐘後銷毀',
      'Destruir tras 5 minutos',
      'Détruire après 5 minutes',
      'Nach 5 Minuten löschen'
    ],
    '30 分钟后销毁': [
      'Destroy after 30 minutes',
      '30分後に自動消去',
      '30분 후 자동 파기',
      '30 分鐘後銷毀',
      'Destruir tras 30 minutos',
      'Détruire après 30 minutes',
      'Nach 30 Minuten löschen'
    ],
    '2 小时后销毁': [
      'Destroy after 2 hours',
      '2時間後に自動消去',
      '2시간 후 자동 파기',
      '2 小時後銷毀',
      'Destruir tras 2 horas',
      'Détruire après 2 heures',
      'Nach 2 Stunden löschen'
    ],
    '24 小时后销毁': [
      'Destroy after 24 hours',
      '24時間後に自動消去',
      '24시간 후 자동 파기',
      '24 小時後銷毀',
      'Destruir tras 24 horas',
      'Détruire après 24 heures',
      'Nach 24 Stunden löschen'
    ],
    '阅后即焚模式': [
      'Burn-After-Read Mode',
      '読後焼却モード',
      '열람 후 즉시 파기 모드',
      '閱後即焚模式',
      'Modo quemar tras leer',
      'Mode brûler après lecture',
      'Nach-Lesen-Löschen-Modus'
    ],
    '首次提取后立即销毁': [
      'Destroy immediately after first extraction',
      '最初の受取後に即座に物理消去',
      '최초 추출 직후 즉시 파기',
      '首次提取後立即銷毀',
      'Destruir tras la primera extracción',
      'Détruire dès la première lecture',
      'Sofort nach erstem Abruf löschen'
    ],
    '阅后自毁保护': [
      'Burn-After-Viewing Protection',
      '閲覧後自動消去保護',
      '열람 후 자동 파기 보호',
      '閱後自毀保護',
      'Autodestrucción tras visualizar',
      'Auto-destruction après visualisation',
      'Selbstlöschung nach Ansicht'
    ],
    '查看一次即锁定自毁': [
      'Lock & auto-destroy after first gallery view',
      '1回閲覧するとロックして自動消去',
      '1회 열람 시 잠금 및 자동 파기',
      '查看一次即鎖定自毀',
      'Bloquear y destruir tras la primera vista',
      'Verrouiller et détruire après 1re vue',
      'Nach erster Ansicht sperren & löschen'
    ],
    '提取次数限制 / 阅后即焚': [
      'Download Limit / Burn-After-Read',
      '受取回数制限 / 読後焼却',
      '다운로드 횟수 제한 / 열람 후 파기',
      '提取次數限制 / 閱後即焚',
      'Límite de descargas / Quemar tras leer',
      'Limite de téléchargements / Lecture unique',
      'Download-Limit / Nach Abruf löschen'
    ],
    '不限次数 (到期自动销毁)': [
      'Unlimited (auto-destroy on expiry)',
      '回数無制限（期限切れで自動消去）',
      '횟수 무제한 (만료 시 자동 파기)',
      '不限次數 (到期自動銷毀)',
      'Sin límite (destruir al caducar)',
      'Illimité (détruit à expiration)',
      'Unbegrenzt (Löschung bei Ablauf)'
    ],
    '1 次 (阅后即焚)': [
      '1 Time (Burn-After-Read)',
      '1回のみ（読後焼却）',
      '1회 (열람 후 즉시 파기)',
      '1 次 (閱後即焚)',
      '1 vez (quemar tras leer)',
      '1 fois (brûler après lecture)',
      '1× (Nach Abruf löschen)'
    ],
    '限下载 3 次': ['Max 3 Downloads', '最大 3 回', '최대 3회 다운로드', '限下載 3 次', 'Máx. 3 descargas', 'Max 3 téléchargements', 'Max. 3 Downloads'],
    '限下载 5 次': ['Max 5 Downloads', '最大 5 回', '최대 5회 다운로드', '限下載 5 次', 'Máx. 5 descargas', 'Max 5 téléchargements', 'Max. 5 Downloads'],
    '限下载 10 次': ['Max 10 Downloads', '最大 10 回', '최대 10회 다운로드', '限下載 10 次', 'Máx. 10 descargas', 'Max 10 téléchargements', 'Max. 10 Downloads'],
    '访问密码保护': [
      'Access Password Protection',
      'アクセスパスワード保護',
      '접근 비밀번호 보호',
      '存取密碼保護',
      'Protección con contraseña',
      'Protection par mot de passe',
      'Passwortschutz'
    ],
    '访问密码保护 (可选)': [
      'Access Password Protection (Optional)',
      'アクセスパスワード保護（任意）',
      '접근 비밀번호 보호 (선택)',
      '存取密碼保護 (可選)',
      'Protección con contraseña (opcional)',
      'Protection par mot de passe (optionnel)',
      'Passwortschutz (optional)'
    ],
    '无需密码 (仅凭提取码)': [
      'No password (PIN only)',
      'パスワードなし（4桁コードのみ）',
      '비밀번호 없음 (추출 코드만 사용)',
      '無需密碼 (僅憑提取碼)',
      'Sin contraseña (solo código PIN)',
      'Sans mot de passe (code PIN seul)',
      'Kein Passwort (nur PIN)'
    ],
    '已启用访问密码': [
      'Access password enabled',
      'アクセスパスワード有効',
      '접근 비밀번호 활성화됨',
      '已啟用存取密碼',
      'Contraseña de acceso activada',
      'Mot de passe d’accès activé',
      'Zugriffspasswort aktiviert'
    ],
    '设置访问密码 (至少 4 位，提取时需验证)': [
      'Set access password (min 4 chars, required to extract)',
      'アクセスパスワードを設定（4文字以上、受取時に必要）',
      '접근 비밀번호 설정 (최소 4자, 추출 시 필요)',
      '設定存取密碼 (至少 4 位，提取時需驗證)',
      'Contraseña de acceso (mín. 4 caracteres)',
      'Mot de passe d’accès (4 caractères min.)',
      'Zugriffspasswort festlegen (mind. 4 Zeichen)'
    ],
    '设置访问密码 (至少 4 位，提取者需输入密码解锁)': [
      'Set access password (min 4 chars, recipient must unlock)',
      'アクセスパスワードを設定（4文字以上、受取時にロック解除が必要）',
      '접근 비밀번호 설정 (최소 4자, 수신자가 잠금 해제 필요)',
      '設定存取密碼 (至少 4 位，提取者需輸入密碼解鎖)',
      'Contraseña de acceso (mín. 4 caracteres para desbloquear)',
      'Mot de passe d’accès (4 caractères min. pour déverrouiller)',
      'Zugriffspasswort (mind. 4 Zeichen zum Entsperren)'
    ],
    '文件备注 (可选)': [
      'Batch Note / Title (Optional)',
      'ファイル備考・タイトル（任意）',
      '파일 메모 / 제목 (선택)',
      '檔案備註 (可選)',
      'Nota o título del lote (opcional)',
      'Note / titre du lot (optionnel)',
      'Notiz / Titel (optional)'
    ],
    '例如：项目构建包 v1.2': [
      'e.g. Release build v1.2',
      '例：リリースビルド v1.2',
      '예: 프로젝트 빌드 패키지 v1.2',
      '例如：專案建置包 v1.2',
      'Ej.: Paquete compilado v1.2',
      'Ex. : Build projet v1.2',
      'z. B. Projekt-Build v1.2'
    ],
    '上传并生成 4 位提取码与二维码': [
      'Upload & Generate 4-Digit PIN + QR',
      'アップロードして4桁コード＆QRを発行',
      '업로드 및 4자리 추출 코드·QR 생성',
      '上傳並產生 4 位提取碼與二維碼',
      'Subir y generar PIN de 4 dígitos + QR',
      'Envoyer et générer le PIN à 4 chiffres + QR',
      'Hochladen & 4-stelligen PIN + QR erzeugen'
    ],
    '暂存文本并生成 4 位提取码': [
      'Save Text & Generate 4-Digit PIN',
      'テキストを保存して4桁コードを発行',
      '텍스트 저장 및 4자리 추출 코드 생성',
      '暫存文字並產生 4 位提取碼',
      'Guardar texto y generar PIN de 4 dígitos',
      'Enregistrer le texte et générer le PIN',
      'Text speichern & 4-stelligen PIN erzeugen'
    ],
    '正在流式上传... 0%': [
      'Streaming upload... 0%',
      'ストリーミング送信中... 0%',
      '스트리밍 업로드 중... 0%',
      '正在串流上傳... 0%',
      'Subiendo en streaming... 0%',
      'Envoi en flux... 0%',
      'Streaming-Upload... 0%'
    ],
    '暂存就绪！接收方凭此 4 位提取码或扫码即可提取：': [
      'Ready! Share this 4-digit PIN or QR code with the recipient:',
      '準備完了！この4桁コードまたはQRコードで受け取れます：',
      '준비 완료! 수신자는 아래 4자리 코드 또는 QR 스캔으로 추출할 수 있습니다:',
      '暫存就緒！接收方憑此 4 位提取碼或掃碼即可提取：',
      '¡Listo! Comparte este PIN de 4 dígitos o código QR:',
      'Prêt ! Partagez ce code PIN à 4 chiffres ou ce QR code :',
      'Bereit! Teilen Sie diesen 4-stelligen PIN oder QR-Code:'
    ],
    '阅后即焚 (1次)': [
      'Burn-After-Read (1x)',
      '読後焼却（1回）',
      '열람 후 파기 (1회)',
      '閱後即焚 (1次)',
      'Quemar tras leer (1 vez)',
      'Brûler après lecture (1×)',
      'Nach Abruf löschen (1×)'
    ],
    '已设密码保护': [
      'Password Protected',
      'パスワード保護あり',
      '비밀번호 보호됨',
      '已設密碼保護',
      'Protegido con contraseña',
      'Protégé par mot de passe',
      'Passwortgeschützt'
    ],
    '密码保护': [
      'Password Locked',
      'パスワード保護',
      '비밀번호 보호',
      '密碼保護',
      'Con contraseña',
      'Mot de passe',
      'Passwort'
    ],
    '阅后即焚': [
      'Burn-After-Read',
      '読後焼却',
      '열람 후 파기',
      '閱後即焚',
      'Quemar tras leer',
      'Lecture unique',
      'Einmal-Abruf'
    ],
    '已触发焚毁': [
      'Burned',
      '焼却済み',
      '파기됨',
      '已觸發焚毀',
      'Quemado',
      'Brûlé',
      'Vernichtet'
    ],
    '复制提取码': [
      'Copy PIN',
      'コードをコピー',
      '추출 코드 복사',
      '複製提取碼',
      'Copiar PIN',
      'Copier le PIN',
      'PIN kopieren'
    ],
    '复制一键提取链接': [
      'Copy Share Link',
      '共有リンクをコピー',
      '공유 링크 복사',
      '複製一鍵提取連結',
      'Copiar enlace',
      'Copier le lien',
      'Link kopieren'
    ],
    '放大扫码': [
      'Show QR',
      'QRを拡大',
      'QR 확대',
      '放大掃碼',
      'Ampliar QR',
      'Agrandir le QR',
      'QR vergrößern'
    ],
    '点击放大二维码': [
      'Click to enlarge QR code',
      'クリックしてQRコードを拡大',
      '클릭하여 QR 코드 확대',
      '點擊放大二維碼',
      'Clic para ampliar código QR',
      'Cliquer pour agrandir le QR code',
      'Klicken zum Vergrößern des QR-Codes'
    ],
    '点击放大查看原图': [
      'Click to view full-size image',
      'クリックして元画像を拡大表示',
      '클릭하여 원본 이미지 확대',
      '點擊放大查看原圖',
      'Clic para ver imagen original',
      'Cliquer pour agrandir l’original',
      'Klicken für Vollbildansicht'
    ],
    '点击复制 4 位提取码': [
      'Click to copy 4-digit PIN',
      'クリックして4桁コードをコピー',
      '클릭하여 4자리 추출 코드 복사',
      '點擊複製 4 位提取碼',
      'Clic para copiar PIN de 4 dígitos',
      'Cliquer pour copier le PIN à 4 chiffres',
      'Klicken, um 4-stelligen PIN zu kopieren'
    ],
    '输入访问密码...': [
      'Enter access password...',
      'アクセスパスワードを入力...',
      '접근 비밀번호 입력...',
      '輸入存取密碼...',
      'Introduce la contraseña...',
      'Mot de passe d’accès...',
      'Zugriffspasswort eingeben...'
    ],
    '解锁提取': [
      'Unlock & Extract',
      'ロック解除して受取',
      '잠금 해제 및 추출',
      '解鎖提取',
      'Desbloquear',
      'Déverrouiller',
      'Entsperren & abrufen'
    ],
    '检测到「阅后即焚」保护内容': [
      'Burn-After-Read Protected Item Detected',
      '「読後焼却」保護コンテンツを検出しました',
      '「열람 후 즉시 파기」 보호 콘텐츠 감지됨',
      '偵測到「閱後即焚」保護內容',
      'Contenido protegido con «Quemar tras leer»',
      'Contenu protégé « Brûler après lecture » détecté',
      '„Nach Lesen löschen“-Inhalt erkannt'
    ],
    '为防止聊天软件链接预览自动消耗次数，请手动点击下方按钮提取（提取后云端将自动物理销毁）。': [
      'To prevent chat link-preview bots from consuming your single use, click below to extract manually (the item will be physically wiped afterward).',
      'チャットアプリのURLプレビューによる誤消去を防ぐため、下のボタンを押して受け取ってください（受取後に物理消去されます）。',
      '메신저 링크 미리보기 봇이 횟수를 소모하지 않도록 아래 버튼을 직접 눌러 추출하세요 (추출 후 서버에서 즉시 물리적으로 파기됩니다).',
      '為防止聊天軟體連結預覽自動消耗次數，請手動點擊下方按鈕提取（提取後雲端將自動物理銷毀）。',
      'Para evitar que las vistas previas de chats consuman la lectura única, pulsa abajo para extraer manualmente.',
      'Pour éviter que les aperçus de liens ne consomment l’accès unique, cliquez ci-dessous pour extraire.',
      'Um zu verhindern, dass Link-Vorschauen den Einmal-Abruf verbrauchen, klicken Sie unten manuell.'
    ],
    '确认并立即提取': [
      'Confirm & Extract Now',
      '確認して今すぐ受け取る',
      '확인 및 즉시 추출',
      '確認並立即提取',
      'Confirmar y extraer ahora',
      'Confirmer et extraire',
      'Bestätigen & jetzt abrufen'
    ],
    '已触发阅后即焚 · 云端已锁定销毁': [
      'Burn-After-Read triggered · Wiped from server',
      '読後焼却発動済み · サーバーから消去ロック',
      '열람 후 파기 발동 · 서버에서 삭제 완료',
      '已觸發閱後即焚 · 雲端已鎖定銷毀',
      'Lectura única consumida · Eliminado del servidor',
      'Lecture unique consommée · Effacé du serveur',
      'Einmal-Abruf ausgelöst · Vom Server gelöscht'
    ],
    '一键复制全文': [
      'Copy Full Text',
      '全文をコピー',
      '전체 텍스트 복사',
      '一鍵複製全文',
      'Copiar todo el texto',
      'Copier tout le texte',
      'Gesamten Text kopieren'
    ],
    '下载 .txt': [
      'Download .txt',
      '.txt を保存',
      '.txt 다운로드',
      '下載 .txt',
      'Descargar .txt',
      'Télécharger .txt',
      '.txt herunterladen'
    ],
    '立即物理销毁': [
      'Destroy Physically Now',
      '今すぐ物理消去',
      '즉시 물리적 파기',
      '立即物理銷毀',
      'Destruir físicamente ahora',
      'Détruire physiquement',
      'Jetzt physisch vernichten'
    ],
    '打包下载全部原图 (ZIP)': [
      'Download All Originals (ZIP)',
      'すべての元画像を一括保存 (ZIP)',
      '전체 원본 이미지 다운로드 (ZIP)',
      '打包下載全部原圖 (ZIP)',
      'Descargar originales (ZIP)',
      'Tout télécharger (ZIP)',
      'Alle Originale laden (ZIP)'
    ],
    'ZIP 打包': [
      'Download ZIP',
      'ZIP保存',
      'ZIP 다운로드',
      'ZIP 打包',
      'Descargar ZIP',
      'Archive ZIP',
      'Als ZIP'
    ],
    '彻底销毁云端文件': [
      'Destroy Remote Files',
      'サーバー上のファイルを完全消去',
      '서버 파일 완전 파기',
      '徹底銷毀雲端檔案',
      'Destruir archivos del servidor',
      'Détruire les fichiers distants',
      'Serverdateien endgültig löschen'
    ],
    '彻底物理销毁确认': [
      'Confirm Permanent Physical Destruction',
      '完全物理消去の確認',
      '완전 물리적 파기 확인',
      '徹底物理銷毀確認',
      'Confirmar destrucción física permanente',
      'Confirmer la destruction physique permanente',
      'Endgültige physische Löschung bestätigen'
    ],
    '本机最近创建的中转记录 (仅保存在您的浏览器本地)': [
      'Recent Drops Created on This Browser (Stored Locally Only)',
      'このブラウザで最近作成した中継履歴（ローカルのみ保存）',
      '이 브라우저에서 최근 생성한 릴레이 기록 (로컬 브라우저에만 저장됨)',
      '本機最近建立的中轉紀錄 (僅儲存在您的瀏覽器本機)',
      ' Historial reciente en este navegador (guardado solo localmente)',
      'Dépôts récents de ce navigateur (stockés uniquement en local)',
      'Kürzlich in diesem Browser erstellt (nur lokal gespeichert)'
    ],
    '清除本机列表': [
      'Clear Local List',
      '履歴をクリア',
      '로컬 목록 지우기',
      '清除本機清單',
      'Borrar lista local',
      'Effacer la liste locale',
      'Lokale Liste leeren'
    ],
    '扫码/链接': [
      'QR / Link',
      'QR / リンク',
      'QR / 링크',
      '掃碼/連結',
      'QR / Enlace',
      'QR / Lien',
      'QR / Link'
    ],
    '提取页': [
      'Open',
      '受取画面',
      '추출 페이지',
      '提取頁',
      'Abrir',
      'Ouvrir',
      'Öffnen'
    ],
    '文件': ['File', 'ファイル', '파일', '檔案', 'Archivo', 'Fichier', 'Datei'],
    '图片': ['Image', '画像', '이미지', '圖片', 'Imagen', 'Image', 'Bild'],
    '文本': ['Text', 'テキスト', '텍스트', '文字', 'Texto', 'Texte', 'Text'],
    '纯文本便签': [
      'Plain-text note',
      'テキストメモ',
      '일반 텍스트 메모',
      '純文字便籤',
      'Nota de texto',
      'Note texte',
      'Textnotiz'
    ],
    '纯文本加密便签': [
      'Encrypted / Plain Text Note',
      'テキストセキュアメモ',
      '텍스트 보안 메모',
      '純文字加密便籤',
      'Nota de texto',
      'Note texte sécurisée',
      'Textnotiz'
    ],

    // Notice boxes in /pan, /img, /txt
    '安全与保真说明：': [
      'Security & Byte-Fidelity Notes:',
      'セキュリティ＆完全再現仕様：',
      '보안 및 바이트 무손실 안내:',
      '安全與保真說明：',
      'Seguridad y fidelidad de datos:',
      'Sécurité et fidélité des octets :',
      'Sicherheits- & Byte-Integritätshinweise:'
    ],
    '1. 底层采用原始字节存储，长密码、特殊转义字符、代码缩进与多语言字符均 100% 原样还原。': [
      '1. Stored as raw byte streams — long passwords, escape characters, code indentation, and Unicode text round-trip 100% verbatim.',
      '1. 生バイト列として保存されるため、長いパスワード、エスケープ文字、インデント、多言語文字も100%そのまま復元されます。',
      '1. 원시 바이트 스트림으로 저장되어 긴 비밀번호, 특수 이스케이프 문자, 코드 들여쓰기 및 다국어 문자가 100% 원본 그대로 복원됩니다.',
      '1. 底層採用原始位元組儲存，長密碼、特殊跳脫字元、程式碼縮排與多語言字元均 100% 原樣還原。',
      '1. Almacenamiento en bytes puros: contraseñas largas, caracteres especiales, sangría y Unicode se restauran al 100 %.',
      '1. Stockage en octets bruts : mots de passe longs, caractères d’échappement, indentation et Unicode sont restitués à 100 %.',
      '1. Speicherung als Roh-Bytes: Lange Passwörter, Escape-Zeichen, Einrückungen und Unicode bleiben zu 100 % erhalten.'
    ],
    '2. 开启「阅后即焚」或到达销毁时间后，服务端执行': [
      '2. Once Burn-After-Read triggers or TTL expires, the server performs ',
      '2. 「読後焼却」発動または有効期限到達時、サーバー側で',
      '2. 「열람 후 파기」 발동 또는 유효시간 만료 시 서버에서 ',
      '2. 開啟「閱後即焚」或到達銷毀時間後，伺服器端執行',
      '2. Al activarse «Quemar tras leer» o vencer el TTL, el servidor ejecuta ',
      '2. Dès la lecture unique ou l’expiration atteinte, le serveur exécute un ',
      '2. Nach Einmal-Abruf oder Ablauf der Frist führt der Server eine '
    ],
    '零字节覆写并彻底物理擦除': [
      'zero-byte overwrite and permanent physical erasure',
      'ゼロバイト上書きによる完全物理消去',
      '제로 바이트 덮어쓰기 및 완전 물리적 삭제',
      '零位元組覆寫並徹底物理擦除',
      'sobrescritura con ceros y borrado físico permanente',
      'écrasement par zéros et effacement physique définitif',
      'Null-Byte-Überschreibung und physische Löschung'
    ],
    '，绝不留存历史。': [
      ' with zero retained history.',
      'を実行し、履歴を一切残しません。',
      '를 수행하며 기록을 절대 남기지 않습니다.',
      '，絕不留存歷史。',
      ', sin dejar historial.',
      ', sans conserver d’historique.',
      ' durch, ohne Verlaufsspuren.'
    ],
    '图片中转与隐私规范：': [
      'Image Relay & Privacy Policy:',
      '画像中継＆プライバシー仕様：',
      '이미지 릴레이 및 개인정보 보호 안내:',
      '圖片中轉與隱私規範：',
      'Política de privacidad de imágenes:',
      'Confidentialité du relais d’images :',
      'Bild-Relay & Datenschutz:'
    ],
    '1. 电脑端截图后可直接在本页按': [
      '1. After taking a screenshot on desktop, press ',
      '1. PCでスクリーンショット撮影後、この画面で直接 ',
      '1. PC에서 스크린샷 캡처 후 이 페이지에서 바로 ',
      '1. 電腦端截圖後可直接在本頁按',
      '1. Tras capturar pantalla en el ordenador, pulsa ',
      '1. Après une capture d’écran sur PC, appuyez sur ',
      '1. Nach einem Screenshot am PC direkt '
    ],
    '快速粘贴图片，支持多图一键打包 ZIP 原图下载。': [
      ' right on this page to paste instantly, with 1-click original ZIP download.',
      ' を押すだけで即座に貼り付け可能。複数元画像のZIP一括保存に対応。',
      ' 키를 눌러 즉시 붙여넣을 수 있으며, 다중 원본 ZIP 일괄 다운로드를 지원합니다.',
      ' 快速貼上圖片，支援多圖一鍵打包 ZIP 原圖下載。',
      ' en esta página para pegar al instante y descargar originales en ZIP.',
      ' sur cette page pour coller instantanément et télécharger le ZIP original.',
      ' drücken zum Einfügen – inkl. 1-Klick-Original-ZIP-Download.'
    ],
    '2. 到期或触发阅后自毁后，服务端自动对图像文件执行': [
      '2. On expiry or burn-after-viewing, the server automatically performs ',
      '2. 期限切れまたは閲覧後自動消去時、サーバーは画像ファイルに対して自動的に',
      '2. 만료 또는 열람 후 파기 시 서버가 이미지 파일에 대해 자동으로 ',
      '2. 到期或觸發閱後自毀後，伺服器端自動對圖像檔案執行',
      '2. Al caducar o autodestruirse, el servidor aplica automáticamente ',
      '2. À expiration ou auto-destruction, le serveur applique un ',
      '2. Bei Ablauf oder Selbstlöschung führt der Server automatisch eine '
    ],
    '零覆写物理销毁': [
      'zero-overwrite physical destruction',
      'ゼロ上書き物理消去を実行します',
      '제로 덮어쓰기 물리적 파기를 수행합니다',
      '零覆寫物理銷毀',
      'destrucción física con sobrescritura cero',
      'effacement physique par écrasement zéro',
      'physische Null-Überschreibung durch'
    ],
    '资源与清理机制声明：': [
      'Storage & Automatic Erasure Notice:',
      'ストレージ＆自動消去ポリシー：',
      '스토리지 및 자동 정리 안내:',
      '資源與清理機制聲明：',
      'Aviso de almacenamiento y limpieza automática:',
      'Politique de stockage et d’effacement automatique :',
      'Speicher- & automatische Löschrichtlinie:'
    ],
    '1. 支持任意页面位置拖拽单个或多个文件上传，多文件支持提取端': [
      '1. Drag & drop single or multiple files anywhere; recipients get ',
      '1. 画面のどこへでも単一・複数ファイルをドロップ可能。受取側は',
      '1. 페이지 어디서나 단일/다중 파일 드래그 업로드 가능하며, 수신 측은 ',
      '1. 支援任意頁面位置拖曳單個或多個檔案上傳，多檔案支援提取端',
      '1. Arrastra uno o varios archivos en cualquier lugar; el receptor dispone de ',
      '1. Glissez un ou plusieurs fichiers n’importe où ; le destinataire dispose du ',
      '1. Einzel- oder Mehrfachdateien beliebig hineinziehen; Empfänger erhalten '
    ],
    '单文件下载或一键 ZIP 打包下载': [
      'per-file download or 1-click streaming ZIP download',
      '個別ダウンロードとワンクリックZIP一括保存に対応',
      '개별 다운로드 또는 원클릭 스트리밍 ZIP 다운로드 지원',
      '單檔案下載或一鍵 ZIP 打包下載',
      'descarga individual o ZIP completo en un clic',
      'téléchargement individuel ou ZIP complet en 1 clic',
      'Einzel-Download oder 1-Klick-Streaming-ZIP'
    ],
    '2. 上传自动生成': [
      '2. Every upload issues a ',
      '2. アップロード時に',
      '2. 업로드 시 자동으로 ',
      '2. 上傳自動產生',
      '2. Cada subida genera un ',
      '2. Chaque envoi génère un ',
      '2. Jeder Upload erzeugt '
    ],
    '4 位数字提取码 + 手机扫码二维码': [
      '4-digit PIN + mobile QR code',
      '4桁の受取コード＋スマホ用QRコード',
      '4자리 추출 코드 + 모바일 QR 코드',
      '4 位數字提取碼 + 手機掃碼二維碼',
      'PIN de 4 dígitos + código QR móvil',
      'code PIN à 4 chiffres + QR code mobile',
      '4-stelligen PIN + Mobil-QR-Code'
    ],
    '；到期或达到提取次数上限后立即自动物理清理。': [
      '; data is physically wiped immediately upon expiry or reaching max downloads.',
      'を発行。期限切れまたは上限回数到達で即座に物理消去されます。',
      '가 생성되며, 만료 또는 다운로드 한도 도달 시 즉시 물리적으로 삭제됩니다.',
      '；到期或達到提取次數上限後立即自動物理清理。',
      '; los datos se borran físicamente al caducar o agotar descargas.',
      ' ; les données sont effacées dès l’expiration ou le quota atteint.',
      '; Daten werden bei Ablauf oder Erreichen des Limits sofort physisch gelöscht.'
    ],

    // ================= LAN P2P Module (/p2p) =================
    '局域网飞传 · P2P 跨屏极速互传': [
      'LAN P2P Drop · Cross-Device Direct Transfer',
      'LAN P2P高速転送 · デバイス間ダイレクト共有',
      'LAN P2P 빠른 전송 · 기기 간 다이렉트 공유',
      '區域網路飛傳 · P2P 跨螢幕極速互傳',
      'Transferencia P2P LAN · Envío directo entre dispositivos',
      'Transfert P2P LAN · Partage direct inter-appareils',
      'LAN-P2P-Drop · Direkter Geräte-zu-Geräte-Transfer'
    ],
    '扫码配对': [
      'QR Pair',
      'QRペアリング',
      'QR 페어링',
      '掃碼配對',
      'Emparejar QR',
      'Appairer QR',
      'QR-Pairing'
    ],
    '复制直连链接': [
      'Copy Pair Link',
      '直結リンクをコピー',
      '직결 링크 복사',
      '複製直連連結',
      'Copiar enlace P2P',
      'Copier lien P2P',
      'P2P-Link kopieren'
    ],
    '正在连接信令节点...': [
      'Connecting to signaling hub...',
      'シグナリングノードへ接続中...',
      '시그널링 노드에 연결 중...',
      '正在連線信令節點...',
      'Conectando al nodo de señalización...',
      'Connexion au serveur de signalisation...',
      'Verbinde mit Signaling-Knoten...'
    ],
    '信令网络已就绪': [
      'Signaling Ready · Online',
      'シグナリング接続完了',
      '시그널링 네트워크 준비됨',
      '信令網路已就緒',
      'Red de señalización lista',
      'Réseau de signalisation prêt',
      'Signaling bereit · Online'
    ],
    '连接已断开，正在重连...': [
      'Disconnected, reconnecting...',
      '切断されました。再接続中...',
      '연결 끊김, 재연결 중...',
      '連線已中斷，正在重新連線...',
      'Desconectado, reconectando...',
      'Déconnecté, reconnexion...',
      'Getrennt, verbinde neu...'
    ],
    '网络异常': [
      'Network error',
      'ネットワークエラー',
      '네트워크 오류',
      '網路異常',
      'Error de red',
      'Erreur réseau',
      'Netzwerkfehler'
    ],
    '修改设备昵称': [
      'Edit device nickname',
      '端末ニックネームを変更',
      '기기 닉네임 변경',
      '修改裝置暱稱',
      'Cambiar nombre del dispositivo',
      'Modifier le nom de l’appareil',
      'Gerätenamen ändern'
    ],
    '修改本机飞传昵称': [
      'Edit This Device Nickname',
      'この端末のニックネームを変更',
      '내 기기 닉네임 변경',
      '修改本機飛傳暱稱',
      'Editar apodo de este dispositivo',
      'Modifier le pseudo de cet appareil',
      'Gerätenamen bearbeiten'
    ],
    '输入设备昵称 (最多 16 字)': [
      'Enter device nickname (max 16 chars)',
      '端末ニックネームを入力（最大16文字）',
      '기기 닉네임 입력 (최대 16자)',
      '輸入裝置暱稱 (最多 16 字)',
      'Apodo del dispositivo (máx. 16 caracteres)',
      'Pseudo de l’appareil (16 caract. max)',
      'Gerätename eingeben (max. 16 Zeichen)'
    ],
    '设备昵称已更新': [
      'Device nickname updated',
      '端末ニックネームを更新しました',
      '기기 닉네임이 업데이트되었습니다',
      '裝置暱稱已更新',
      'Nombre de dispositivo actualizado',
      'Nom de l’appareil mis à jour',
      'Gerätename aktualisiert'
    ],
    '本机 ID:': [
      'My ID:',
      '自端末 ID:',
      '내 기기 ID:',
      '本機 ID:',
      'Mi ID:',
      'Mon ID :',
      'Meine ID:'
    ],
    '复制本机 6 位 ID': [
      'Copy my 6-digit device ID',
      '6桁の端末IDをコピー',
      '내 6자리 기기 ID 복사',
      '複製本機 6 位 ID',
      'Copiar mi ID de 6 dígitos',
      'Copier mon ID à 6 chiffres',
      'Meine 6-stellige ID kopieren'
    ],
    '输入对方 6 位 ID': [
      'Peer 6-digit ID',
      '相手の6桁IDを入力',
      '상대방 6자리 ID 입력',
      '輸入對方 6 位 ID',
      'ID de 6 dígitos del par',
      'ID à 6 chiffres du pair',
      '6-stellige Partner-ID'
    ],
    '连接': [
      'Pair',
      '接続',
      '연결',
      '連線',
      'Conectar',
      'Connecter',
      'Verbinden'
    ],
    '一键连接': [
      'Connect',
      'ワンクリック接続',
      '원클릭 연결',
      '一鍵連線',
      'Conectar',
      'Connecter',
      'Verbinden'
    ],
    '已配对': [
      'Paired',
      '接続済み',
      '페어링됨',
      '已配對',
      'Emparejado',
      'Appairé',
      'Verbunden'
    ],
    'P2P 直连': [
      'WebRTC Direct',
      'P2P 直結',
      'P2P 직결',
      'P2P 直連',
      'P2P Directo',
      'P2P Direct',
      'P2P-Direkt'
    ],
    'P2P直连': [
      'WebRTC Direct',
      'P2P直結',
      'P2P 직결',
      'P2P直連',
      'P2P Directo',
      'P2P Direct',
      'P2P-Direkt'
    ],
    '极速通道': [
      'Fast Stream',
      '高速ストリーム',
      '고속 스트림',
      '極速通道',
      'Canal rápido',
      'Flux rapide',
      'Schnellkanal'
    ],
    '接收文件前需确认': [
      'Confirm Before Receiving Files',
      'ファイル受信前に確認する',
      '파일 수신 전 확인 요청',
      '接收檔案前需確認',
      'Confirmar antes de recibir',
      'Confirmer avant réception',
      'Vor Dateiempfang bestätigen'
    ],
    '开启后收到文件需点击确认才开始传输；关闭后自动直接接收': [
      'When enabled, incoming files wait for your approval before streaming; when off, files download automatically',
      'ONにするとファイル受信時に手動確認が必要です。OFFにすると自動で直接受信します',
      '켜면 파일 수신 시 수락을 눌러야 전송이 시작되며, 끄면 자동으로 즉시 수신합니다',
      '開啟後收到檔案需點擊確認才開始傳輸；關閉後自動直接接收',
      'Activado: pide confirmación antes de recibir archivos; desactivado: recepción automática',
      'Activé : demande confirmation avant transfert ; désactivé : réception automatique',
      'Aktiv: Empfang muss bestätigt werden; Inaktiv: Dateien automatisch empfangen'
    ],
    '已开启：需确认后接收': [
      'ON: Ask before receiving',
      'ON：確認後に受信',
      '켜짐: 확인 후 수신',
      '已開啟：需確認後接收',
      'ON: Confirmar antes de recibir',
      'ON : Confirmer avant réception',
      'EIN: Vor Empfang fragen'
    ],
    '已关闭：自动直接接收': [
      'OFF: Auto-accept incoming files',
      'OFF：自動で直接受信',
      '꺼짐: 자동 즉시 수신',
      '已關閉：自動直接接收',
      'OFF: Recepción automática',
      'OFF : Réception automatique',
      'AUS: Automatisch empfangen'
    ],
    '已开启：接收文件前需手动确认': [
      'Enabled: Incoming files now require confirmation',
      'ON：ファイル受信前の手動確認を有効にしました',
      '켜짐: 파일 수신 전 수동 확인이 필요합니다',
      '已開啟：接收檔案前需手動確認',
      'Activado: se pedirá confirmación antes de recibir archivos',
      'Activé : confirmation requise avant réception',
      'Aktiviert: Dateiempfang erfordert Bestätigung'
    ],
    '已关闭：收到文件将自动直接接收': [
      'Disabled: Incoming files will be accepted automatically',
      'OFF：着信ファイルを自動で直接受信します',
      '꺼짐: 수신 파일을 자동으로 즉시 받습니다',
      '已關閉：收到檔案將自動直接接收',
      'Desactivado: los archivos entrantes se recibirán automáticamente',
      'Désactivé : réception automatique des fichiers',
      'Deaktiviert: Eingehende Dateien werden automatisch empfangen'
    ],
    '群发 (所有人)': [
      'Broadcast (All Peers)',
      '一斉送信（全員）',
      '전체 전송 (모든 기기)',
      '群發 (所有人)',
      'Difusión (Todos)',
      'Diffusion (Tous)',
      'Broadcast (Alle)'
    ],
    '向全部已配对设备广播': [
      'Broadcast to all paired peers',
      'ペアリング済みの全端末へ一斉送信',
      '페어링된 모든 기기에 브로드캐스트',
      '向全部已配對裝置廣播',
      'Enviar a todos los dispositivos conectados',
      'Diffuser à tous les appareils connectés',
      'An alle verbundenen Geräte senden'
    ],
    '附近同网在线设备 (点击即连)': [
      'Nearby Same-LAN Devices (Click to Pair)',
      '同じLAN内のオンライン端末（クリックで接続）',
      '동일 네트워크 주변 기기 (클릭하여 연결)',
      '附近同網線上裝置 (點擊即連)',
      'Dispositivos en la misma LAN (clic para conectar)',
      'Appareils sur le même réseau LAN (cliquer pour lier)',
      'Geräte im selben LAN (Klicken zum Verbinden)'
    ],
    '当前频道：群发 (所有已连设备)': [
      'Channel: Broadcast (All Connected Peers)',
      '現在のチャンネル：一斉送信（全接続端末）',
      '현재 채널: 전체 전송 (연결된 모든 기기)',
      '目前頻道：群發 (所有已連裝置)',
      'Canal actual: Difusión (todos los conectados)',
      'Canal actuel : Diffusion (tous les appareils)',
      'Aktueller Kanal: Broadcast (alle verbundenen Geräte)'
    ],
    '免登录跨屏极速互传': [
      'Zero-Login Cross-Device Instant P2P',
      'ログイン不要・クロスデバイス高速P2P転送',
      '무로그인 크로스 디바이스 초고속 P2P 전송',
      '免登入跨螢幕極速互傳',
      'Transferencia P2P instantánea sin registro',
      'Transfert P2P instantané sans inscription',
      'Sofortiger P2P-Transfer ohne Anmeldung'
    ],
    '内置本地信令与同网自动发现，文件与文字': [
      'Built-in local signaling & subnet auto-discovery — files and messages ',
      '内蔵シグナリング＆同一LAN自動検出により、ファイルもメッセージも',
      '내장 로컬 시그널링 및 동일 네트워크 자동 탐색으로 파일과 메시지가 ',
      '內建本機信令與同網自動發現，檔案與文字',
      'Señalización local integrada y autodescubrimiento LAN: archivos y textos ',
      'Signalisation locale et découverte LAN intégrées : fichiers et messages ',
      'Integriertes lokales Signaling & LAN-Erkennung – Dateien und Nachrichten '
    ],
    '绝不落盘服务器': [
      'never touch server disk',
      'サーバーのディスクに一切保存されません',
      '서버 디스크에 절대 저장되지 않습니다',
      '絕不落盤伺服器',
      'nunca se guardan en el disco del servidor',
      'ne sont jamais écrits sur le disque du serveur',
      'werden niemals auf der Server-Festplatte gespeichert'
    ],
    '1. 同网一键连：': [
      '1. 1-Click Same-LAN Discovery: ',
      '1. 同一LANワンクリック接続：',
      '1. 동일 네트워크 원클릭 연결: ',
      '1. 同網一鍵連：',
      '1. Conexión LAN en 1 clic: ',
      '1. Connexion LAN en 1 clic : ',
      '1. 1-Klick-LAN-Erkennung: '
    ],
    '同一局域网设备打开本页后，会自动出现在左侧「附近同网设备」，点击即可配对。': [
      'Devices on the same network appear automatically under Nearby LAN Devices on the left — click any peer to pair.',
      '同じWi-Fi / LAN内の端末がこの画面を開くと左側に自動表示され、クリックだけでペアリングできます。',
      '같은 네트워크의 기기가 이 페이지를 열면 왼쪽 주변 기기 목록에 자동 표시되며 클릭만으로 연결됩니다.',
      '同一區域網路裝置開啟本頁後，會自動出現在左側「附近同網裝置」，點擊即可配對。',
      'Los dispositivos en la misma red aparecen automáticamente a la izquierda; haz clic para emparejar.',
      'Les appareils du même réseau apparaissent automatiquement à gauche ; cliquez pour appairer.',
      'Geräte im selben Netzwerk erscheinen automatisch links – zum Verbinden einfach anklicken.'
    ],
    '2. 跨网 6 位码 / 扫码：': [
      '2. 6-Digit ID / Mobile QR Pairing: ',
      '2. 6桁ID / QRコード接続：',
      '2. 6자리 코드 / QR 페어링: ',
      '2. 跨網 6 位碼 / 掃碼：',
      '2. ID de 6 dígitos / Código QR: ',
      '2. ID à 6 chiffres / QR code : ',
      '2. 6-stellige ID / QR-Code: '
    ],
    '输入对方 6 位数字 ID，或手机扫描右上角「扫码配对」二维码自动直连。': [
      'Enter a peer’s 6-digit ID or scan the top-right QR Pair code from your phone to connect directly.',
      '相手の6桁IDを入力するか、右上の「QRペアリング」をスマホで読み取ると自動接続されます。',
      '상대방의 6자리 숫자 ID를 입력하거나 우측 상단 「QR 페어링」을 스마트폰으로 스캔하면 즉시 연결됩니다.',
      '輸入對方 6 位數字 ID，或手機掃描右上角「掃碼配對」二維碼自動直連。',
      'Introduce el ID de 6 dígitos o escanea el código QR superior derecho con tu móvil.',
      'Saisissez l’ID à 6 chiffres ou scannez le QR code en haut à droite depuis votre téléphone.',
      '6-stellige Partner-ID eingeben oder oben rechts den Pairing-QR-Code mit dem Smartphone scannen.'
    ],
    '3. 拖拽与贴图：': [
      '3. Drag Files & Paste Screenshots: ',
      '3. ドロップ送信＆スクショ貼付：',
      '3. 파일 드래그 및 스크린샷 붙여넣기: ',
      '3. 拖曳與貼圖：',
      '3. Arrastrar archivos y pegar capturas: ',
      '3. Glisser-déposer et captures : ',
      '3. Drag & Drop & Screenshots: '
    ],
    '配对后支持发送文字、': [
      'Once paired, send instant messages, ',
      'ペアリング後はテキスト送信、',
      '페어링 후 텍스트 메시지 전송, ',
      '配對後支援傳送文字、',
      'Una vez conectado, envía mensajes, ',
      'Une fois connecté, envoyez du texte, ',
      'Nach dem Verbinden Textnachrichten senden, '
    ],
    '拖拽任意大文件': [
      'drag & drop large files',
      '大容量ファイルのドラッグ＆ドロップ',
      '대용량 파일 드래그 앤 드롭',
      '拖曳任意大檔案',
      'arrastra archivos grandes',
      'glissez de gros fichiers',
      'große Dateien hineinziehen'
    ],
    '，或直接按': [
      ', or press ',
      '、または ',
      ', 또는 ',
      '，或直接按',
      ' o pulsa ',
      ' ou appuyez sur ',
      ' oder direkt '
    ],
    'Ctrl + V 发送剪贴板截图': [
      'Ctrl + V to send clipboard screenshots',
      'Ctrl + V でクリップボードのスクショを即時送信',
      'Ctrl + V로 클립보드 스크린샷 즉시 전송',
      'Ctrl + V 傳送剪貼簿截圖',
      'Ctrl + V para enviar capturas del portapapeles',
      'Ctrl + V pour envoyer une capture d’écran',
      'Strg + V drücken, um Screenshots zu senden'
    ],
    '发送文件或图片': [
      'Send files or images',
      'ファイルまたは画像を送信',
      '파일 또는 이미지 보내기',
      '傳送檔案或圖片',
      'Enviar archivos o imágenes',
      'Envoyer des fichiers ou images',
      'Dateien oder Bilder senden'
    ],
    '发送消息': [
      'Send message',
      'メッセージを送信',
      '메시지 보내기',
      '傳送訊息',
      'Enviar mensaje',
      'Envoyer le message',
      'Nachricht senden'
    ],
    '输入消息 (Enter 发送，支持拖拽文件或 Ctrl+V 粘贴截图)...': [
      'Type a message (Enter to send, drag files or Ctrl+V screenshot)...',
      'メッセージを入力（Enterで送信、ファイルドロップ・Ctrl+Vスクショ対応）...',
      '메시지 입력 (Enter 전송, 파일 드래그 및 Ctrl+V 스크린샷 지원)...',
      '輸入訊息 (Enter 傳送，支援拖曳檔案或 Ctrl+V 貼上截圖)...',
      'Escribe un mensaje (Enter envía, arrastra archivos o pega con Ctrl+V)...',
      'Message (Entrée pour envoyer, glissez un fichier ou Ctrl+V)...',
      'Nachricht eingeben (Enter zum Senden, Dateien ziehen oder Strg+V)...'
    ],
    '群发给所有已连设备 (Enter 发送，支持拖拽文件与 Ctrl+V 贴图)...': [
      'Broadcast to all connected peers (Enter to send, drag files or Ctrl+V)...',
      '接続中の全端末へ一斉送信（Enterで送信、ドロップ・Ctrl+V対応）...',
      '연결된 모든 기기에 전체 전송 (Enter 전송, 파일 드래그·Ctrl+V 지원)...',
      '群發給所有已連裝置 (Enter 傳送，支援拖曳檔案與 Ctrl+V 貼圖)...',
      'Enviar a todos los dispositivos conectados (Enter envía, Ctrl+V pega)...',
      'Diffuser à tous les appareils connectés (Entrée pour envoyer, Ctrl+V)...',
      'An alle verbundenen Geräte senden (Enter zum Senden, Strg+V)...'
    ],
    '准备接收...': [
      'Preparing to receive...',
      '受信準備中...',
      '수신 준비 중...',
      '準備接收...',
      'Preparando recepción...',
      'Préparation de la réception...',
      'Empfang wird vorbereitet...'
    ],
    '等待对方确认接收...': [
      'Waiting for peer confirmation...',
      '相手の受信確認を待っています...',
      '상대방의 수신 확인 대기 중...',
      '等待對方確認接收...',
      'Esperando confirmación del destinatario...',
      'En attente de confirmation du pair...',
      'Warte auf Bestätigung der Gegenseite...'
    ],
    '等待您确认是否接收': [
      'Waiting for your approval to receive',
      '受信の確認待ちです',
      '수신 수락 대기 중',
      '等待您確認是否接收',
      'Esperando tu confirmación para recibir',
      'En attente de votre confirmation',
      'Wartet auf Ihre Empfangsbestätigung'
    ],
    '已确认，连接传输中...': [
      'Accepted, starting transfer...',
      '承認済み、転送を開始しています...',
      '수락됨, 전송 연결 중...',
      '已確認，連線傳輸中...',
      'Aceptado, iniciando transferencia...',
      'Accepté, transfert en cours...',
      'Bestätigt, Übertragung startet...'
    ],
    '接收': ['Accept', '受信する', '수락', '接收', 'Aceptar', 'Accepter', 'Annehmen'],
    '拒绝': ['Decline', '拒否', '거절', '拒絕', 'Rechazar', 'Refuser', 'Ablehnen'],
    '保存文件': ['Save File', 'ファイルを保存', '파일 저장', '儲存檔案', 'Guardar archivo', 'Enregistrer', 'Datei speichern'],
    '已拒绝接收': ['Declined', '受信を拒否しました', '수신 거절됨', '已拒絕接收', 'Recepción rechazada', 'Réception refusée', 'Abgelehnt'],
    '已取消接收': ['Receive cancelled', '受信をキャンセルしました', '수신 취소됨', '已取消接收', 'Recepción cancelada', 'Réception annulée', 'Empfang abgebrochen'],
    '已取消发送': ['Send cancelled', '送信をキャンセルしました', '전송 취소됨', '已取消傳送', 'Envío cancelado', 'Envoi annulé', 'Senden abgebrochen'],
    '对方已取消发送': ['Sender cancelled transfer', '送信側がキャンセルしました', '발신자가 전송을 취소했습니다', '對方已取消傳送', 'El remitente canceló el envío', 'L’expéditeur a annulé l’envoi', 'Absender hat abgebrochen'],
    '对方已取消接收': ['Recipient cancelled transfer', '受信側がキャンセルしました', '수신자가 수신을 취소했습니다', '對方已取消接收', 'El receptor canceló la transferencia', 'Le destinataire a annulé', 'Empfänger hat abgebrochen'],
    '对方已拒绝接收': ['Recipient declined file', '相手が受信を拒否しました', '상대방이 수신을 거절했습니다', '對方已拒絕接收', 'El destinatario rechazó el archivo', 'Le destinataire a refusé le fichier', 'Empfänger hat abgelehnt'],
    '连接已断开，传输中断': ['Connection lost, transfer interrupted', '接続が切断され、転送が中断しました', '연결이 끊어져 전송이 중단되었습니다', '連線已中斷，傳輸中斷', 'Conexión perdida, transferencia interrumpida', 'Connexion perdue, transfert interrompu', 'Verbindung getrennt, Übertragung abgebrochen'],
    '发送方已断开连接，无法接收': ['Sender disconnected; unable to receive', '送信側が切断されたため受信できません', '발신자 연결이 끊어져 수신할 수 없습니다', '傳送方已中斷連線，無法接收', 'El remitente se desconectó', 'L’expéditeur s’est déconnecté', 'Absender getrennt; Empfang nicht möglich'],
    '极速秒传': ['Instant transfer', '瞬時転送', '초고속 즉시 전송', '極速秒傳', 'Instantáneo', 'Instantané', 'Sofortübertragung'],
    '极速秒传 (0 B/s)': ['Instant (0 B/s)', '瞬時転送 (0 B/s)', '즉시 전송 (0 B/s)', '極速秒傳 (0 B/s)', 'Instantáneo (0 B/s)', 'Instantané (0 B/s)', 'Sofort (0 B/s)'],
    '直连配对链接已复制，发给对方打开即连': [
      'Direct P2P pairing URL copied — send it to your peer to connect instantly',
      '直結ペアリングリンクをコピーしました。相手に送って開くだけで接続できます',
      '다이렉트 페어링 링크가 복사되었습니다. 상대방이 열면 즉시 연결됩니다',
      '直連配對連結已複製，傳給對方開啟即連',
      'Enlace de emparejamiento copiado; envíalo para conectar al instante',
      'Lien d’appairage direct copié ; ouvrez-le sur l’autre appareil',
      'Direkter Pairing-Link kopiert – zum Verbinden auf dem Zielgerät öffnen'
    ],
    '请输入有效的 6 位数字设备 ID': [
      'Please enter a valid 6-digit device ID',
      '有効な6桁の端末IDを入力してください',
      '유효한 6자리 숫자 기기 ID를 입력하세요',
      '請輸入有效的 6 位數字裝置 ID',
      'Introduce un ID de dispositivo válido de 6 dígitos',
      'Veuillez saisir un ID d’appareil valide à 6 chiffres',
      'Bitte eine gültige 6-stellige Geräte-ID eingeben'
    ],
    '不能连接本机自己的设备 ID': [
      'Cannot pair with your own device ID',
      '自分自身の端末IDには接続できません',
      '현재 기기 자신의 ID로는 연결할 수 없습니다',
      '不能連線本機自己的裝置 ID',
      'No puedes conectarte a tu propio ID',
      'Impossible de vous connecter à votre propre ID',
      'Verbindung mit der eigenen Geräte-ID nicht möglich'
    ],
    '已在该设备的会话中': [
      'Already connected to this peer',
      'すでにこの端末と接続中です',
      '이미 해당 기기와 연결되어 있습니다',
      '已在該裝置的工作階段中',
      'Ya estás conectado con este dispositivo',
      'Déjà connecté à cet appareil',
      'Bereits mit diesem Gerät verbunden'
    ],
    '请先连接至少一台设备（点击左侧同网设备或输入对方 6 位 ID）': [
      'Connect at least one peer first (click a nearby LAN device or enter a 6-digit ID)',
      '先に1台以上の端末と接続してください（左側の同一LAN端末をクリックするか6桁IDを入力）',
      '먼저 최소 한 대의 기기와 연결하세요 (왼쪽 주변 기기 클릭 또는 6자리 ID 입력)',
      '請先連線至少一台裝置（點擊左側同網裝置或輸入對方 6 位 ID）',
      'Conecta al menos un dispositivo primero (clic en LAN cercana o ID de 6 dígitos)',
      'Connectez d’abord au moins un appareil (appareil LAN à gauche ou ID à 6 chiffres)',
      'Bitte zuerst mindestens ein Gerät verbinden (LAN-Gerät links anklicken oder 6-stellige ID eingeben)'
    ],
    '目标设备已离线': [
      'Target device is offline',
      '相手端末はオフラインです',
      '대상 기기가 오프라인 상태입니다',
      '目標裝置已離線',
      'El dispositivo de destino está desconectado',
      'L’appareil cible est hors ligne',
      'Zielgerät ist offline'
    ],
    '配对失败': ['Pairing failed', 'ペアリングに失敗しました', '페어링 실패', '配對失敗', 'Error de emparejamiento', 'Échec de l’appairage', 'Pairing fehlgeschlagen'],
    '读取本地文件失败，已中止': ['Failed to read local file; aborted', 'ローカルファイルの読み込みに失敗しました', '로컬 파일 읽기 실패로 중단됨', '讀取本機檔案失敗，已中止', 'Error al leer el archivo local', 'Échec de lecture du fichier local', 'Lokale Datei konnte nicht gelesen werden'],
    '重组文件失败': ['Failed to reassemble received file', '受信ファイルの再構築に失敗しました', '수신 파일 재조립 실패', '重組檔案失敗', 'Error al reconstruir el archivo', 'Échec de reconstitution du fichier', 'Dateizusammensetzung fehlgeschlagen'],
    '群': ['ALL', '全員', '전체', '群', 'TODOS', 'TOUS', 'ALLE'],
    '我': ['Me', '自分', '나', '我', 'Yo', 'Moi', 'Ich'],

    // ================= MCP Integration Hub (/mcp-hub) =================
    '内置标准 Model Context Protocol (Streamable HTTP + SSE + CLI Stdio)，让 AI 助手一句话完成文件/代码暂存、4 位提取码分发与跨设备提取。': [
      'Built-in standard Model Context Protocol (Streamable HTTP + SSE + CLI Stdio) — let AI agents upload files/snippets, issue 4-digit PINs, and extract drops via natural language.',
      '標準 Model Context Protocol（Streamable HTTP + SSE + CLI Stdio）を内蔵。AIアシスタントから自然言語でファイル/コードの一時保存・4桁コード発行・受取が可能です。',
      '표준 Model Context Protocol (Streamable HTTP + SSE + CLI Stdio) 내장 — AI 어시스턴트가 자연어 한마디로 파일/코드 임시 보관, 4자리 코드 발급 및 추출을 수행합니다.',
      '內建標準 Model Context Protocol (Streamable HTTP + SSE + CLI Stdio)，讓 AI 助手一句話完成檔案/程式碼暫存、4 位提取碼分發與跨裝置提取。',
      'Model Context Protocol integrado (Streamable HTTP + SSE + CLI Stdio) para que tus agentes IA suban y extraigan archivos con códigos de 4 dígitos.',
      'Model Context Protocol intégré (Streamable HTTP + SSE + CLI Stdio) permettant aux agents IA de déposer et d’extraire fichiers ou code par PIN à 4 chiffres.',
      'Integriertes Model Context Protocol (Streamable HTTP + SSE + CLI Stdio) – KI-Assistenten können Dateien & Code per 4-stelligem PIN ablegen und abrufen.'
    ],
    '运行中 · 免密开箱即用': [
      'Running · Open (No Token Required)',
      '稼働中 · トークン不要ですぐ利用可能',
      '실행 중 · 무인증 즉시 사용 가능',
      '執行中 · 免密開箱即用',
      'Activo · Abierto sin token',
      'Actif · Accès libre sans jeton',
      'Aktiv · Offen (kein Token nötig)'
    ],
    '运行中 · 需 Bearer Token 鉴权': [
      'Running · Bearer Token Required',
      '稼働中 · Bearer トークン認証必須',
      '실행 중 · Bearer 토큰 인증 필수',
      '執行中 · 需 Bearer Token 鑑權',
      'Activo · Requiere Bearer Token',
      'Actif · Jeton Bearer requis',
      'Aktiv · Bearer-Token erforderlich'
    ],
    'MCP 服务已关闭（需管理员在 /admin 开启）': [
      'MCP Disabled (Enable in /admin)',
      'MCP 無効（管理者が /admin で有効化できます）',
      'MCP 비활성화됨 (/admin에서 활성화 필요)',
      'MCP 服務已關閉（需管理員在 /admin 開啟）',
      'MCP desactivado (activar en /admin)',
      'MCP désactivé (à activer dans /admin)',
      'MCP deaktiviert (unter /admin aktivierbar)'
    ],
    'Streamable HTTP 主端点（推荐）': [
      'Streamable HTTP Primary Endpoint (Recommended)',
      'Streamable HTTP メインエンドポイント（推奨）',
      'Streamable HTTP 기본 엔드포인트 (권장)',
      'Streamable HTTP 主端點（推薦）',
      'Endpoint principal Streamable HTTP (Recomendado)',
      'Point d’accès principal Streamable HTTP (Recommandé)',
      'Streamable-HTTP-Hauptendpunkt (Empfohlen)'
    ],
    'HTTP + SSE 兼容端点': [
      'Legacy HTTP + SSE Endpoint',
      'HTTP + SSE 互換エンドポイント',
      'HTTP + SSE 호환 엔드포인트',
      'HTTP + SSE 相容端點',
      'Endpoint compatible HTTP + SSE',
      'Point d’accès compatible HTTP + SSE',
      'Kompatibler HTTP + SSE-Endpunkt'
    ],
    '复制地址': [
      'Copy URL',
      'URLをコピー',
      'URL 복사',
      '複製位址',
      'Copiar URL',
      'Copier l’URL',
      'URL kopieren'
    ],
    'Streamable HTTP 接入地址已复制': [
      'Streamable HTTP endpoint URL copied',
      'Streamable HTTP URLをコピーしました',
      'Streamable HTTP 주소가 복사되었습니다',
      'Streamable HTTP 接入位址已複製',
      'URL de Streamable HTTP copiada',
      'URL Streamable HTTP copiée',
      'Streamable-HTTP-URL kopiert'
    ],
    'Streamable HTTP 地址已复制': [
      'Streamable HTTP URL copied',
      'Streamable HTTP URLをコピーしました',
      'Streamable HTTP 주소가 복사되었습니다',
      'Streamable HTTP 位址已複製',
      'URL de Streamable HTTP copiada',
      'URL Streamable HTTP copiée',
      'Streamable-HTTP-URL kopiert'
    ],
    'SSE 兼容接入地址已复制': [
      'SSE endpoint URL copied',
      'SSE互換URLをコピーしました',
      'SSE 호환 주소가 복사되었습니다',
      'SSE 相容接入位址已複製',
      'URL compatible SSE copiada',
      'URL compatible SSE copiée',
      'SSE-URL kopiert'
    ],
    'SSE 兼容地址已复制': [
      'SSE URL copied',
      'SSE URLをコピーしました',
      'SSE 주소가 복사되었습니다',
      'SSE 相容位址已複製',
      'URL SSE copiada',
      'URL SSE copiée',
      'SSE-URL kopiert'
    ],
    '支持单端点': [
      'Single-endpoint ',
      '単一エンドポイント ',
      '단일 엔드포인트 ',
      '支援單端點',
      'Soporta ',
      'Point unique ',
      'Einzel-Endpunkt '
    ],
    '与': [' and ', ' と ', ' 및 ', '與', ' y ', ' et ', ' und '],
    '会话管理，适配 Kettu、Cursor、Windsurf、Cline 等现代客户端。': [
      ' session management for modern clients like Kettu, Cursor, Windsurf, and Cline.',
      ' セッション管理に対応。Kettu、Cursor、Windsurf、Cline などの最新クライアント向け。',
      ' 세션 관리를 지원하며 Kettu, Cursor, Windsurf, Cline 등 최신 클라이언트에 최적화되어 있습니다.',
      '工作階段管理，適配 Kettu、Cursor、Windsurf、Cline 等現代用戶端。',
      ' con gestión de sesión para Kettu, Cursor, Windsurf, Cline y más.',
      ' avec gestion de session pour Kettu, Cursor, Windsurf, Cline, etc.',
      ' Session-Management für Kettu, Cursor, Windsurf, Cline u. a.'
    ],
    '传统双通道 SSE 兼容模式，连接后自动下发': [
      'Legacy dual-channel SSE transport that automatically dispatches the ',
      '従来の2チャンネルSSE互換モード。接続後に自動で ',
      '기존 이중 채널 SSE 호환 모드로 연결 후 자동으로 ',
      '傳統雙通道 SSE 相容模式，連線後自動下發',
      'Modo clásico SSE de doble canal que asigna automáticamente ',
      'Mode SSE classique à double canal distribuant automatiquement ',
      'Klassischer SSE-Modus mit automatischer Zuweisung des '
    ],
    '消息通道。': [
      ' message channel upon connect.',
      ' メッセージチャネルを通知します。',
      ' 메시지 채널을 전달합니다.',
      '訊息通道。',
      ' al conectar.',
      ' après connexion.',
      '-Nachrichtenkanals.'
    ],
    '可视化客户端配置生成器': [
      'Interactive Client Config Generator',
      'クライアント設定JSONジェネレーター',
      '클라이언트 설정 JSON 생성기',
      '視覺化用戶端設定產生器',
      'Generador Visual de Configuración JSON',
      'Générateur Visuel de Configuration Client',
      'Interaktiver Client-Konfigurationsgenerator'
    ],
    '选择你使用的 AI 客户端，可选填入 MCP 访问令牌后自动生成对应 JSON 配置并一键复制。': [
      'Pick your AI client and optionally paste a vtk_ token to generate ready-to-copy JSON configuration locally in your browser.',
      '利用するAIクライアントを選択し、必要に応じてMCPトークンを入力すると設定JSONを自動生成してワンクリックでコピーできます。',
      '사용 중인 AI 클라이언트를 선택하고 선택적으로 MCP 토큰을 입력하면 맞춤형 JSON 설정을 즉시 생성·복사할 수 있습니다.',
      '選擇你使用的 AI 用戶端，可選填入 MCP 存取權杖後自動產生對應 JSON 設定並一鍵複製。',
      'Elige tu cliente IA e introduce opcionalmente un token MCP para generar y copiar el JSON.',
      'Choisissez votre client IA et renseignez optionnellement un jeton MCP pour générer le JSON.',
      'KI-Client wählen, optional MCP-Token einfügen und fertige JSON-Konfiguration mit einem Klick kopieren.'
    ],
    'MCP 访问令牌（Bearer Token）': [
      'MCP Access Token (Bearer Token)',
      'MCP アクセストークン（Bearer Token）',
      'MCP 액세스 토큰 (Bearer Token)',
      'MCP 存取權杖（Bearer Token）',
      'Token de acceso MCP (Bearer Token)',
      'Jeton d’accès MCP (Bearer Token)',
      'MCP-Zugriffstoken (Bearer Token)'
    ],
    '免密可选': [
      'Optional (Open Mode)',
      '任意（認証なし開放中）',
      '선택 사항 (무인증 모드)',
      '免密可選',
      'Opcional (modo abierto)',
      'Optionnel (mode ouvert)',
      'Optional (offener Modus)'
    ],
    '当前免密（可选填入）': [
      'Optional (Token Auth Off)',
      '現在トークン任意',
      '현재 무인증 (선택 입력)',
      '目前免密（可選填入）',
      'Opcional (sin token obligatorio)',
      'Optionnel (sans jeton requis)',
      'Optional (Token nicht erzwungen)'
    ],
    '当前站点必填': [
      'Required on This Server',
      'このサーバーでは必須',
      '현재 서버 필수 항목',
      '目前站點必填',
      'Obligatorio en este servidor',
      'Obligatoire sur ce serveur',
      'Auf diesem Server erforderlich'
    ],
    '输入管理员签发的 vtk_... 访问令牌（仅本地在浏览器内存拼装 JSON，不会上传）': [
      'Paste admin-issued vtk_... token (assembled strictly in browser memory, never uploaded)',
      '管理者が発行した vtk_... トークンを入力（ブラウザ内でのみJSON生成に使用、送信されません）',
      '관리자가 발급한 vtk_... 토큰 입력 (브라우저 메모리에서만 JSON 조립에 사용되며 전송되지 않음)',
      '輸入管理員簽發的 vtk_... 存取權杖（僅在本機瀏覽器記憶體拼裝 JSON，不會上傳）',
      'Pega el token vtk_... emitido por el admin (solo se usa localmente en el navegador)',
      'Collez le jeton vtk_... émis par l’admin (assemblé uniquement en mémoire locale)',
      'Vom Admin ausgestelltes vtk_...-Token einfügen (nur lokal im Browser verarbeitet)'
    ],
    '显示或隐藏令牌': [
      'Show or hide token',
      'トークンを表示/非表示',
      '토큰 표시 또는 숨기기',
      '顯示或隱藏權杖',
      'Mostrar u ocultar token',
      'Afficher ou masquer le jeton',
      'Token anzeigen/verbergen'
    ],
    'AI 客户端选择': [
      'Select AI Client',
      'AIクライアント選択',
      'AI 클라이언트 선택',
      'AI 用戶端選擇',
      'Selección de cliente IA',
      'Choix du client IA',
      'KI-Client-Auswahl'
    ],
    'Claude Desktop (HTTP 与 Stdio)': [
      'Claude Desktop (HTTP & Stdio)',
      'Claude Desktop (HTTP & Stdio)',
      'Claude Desktop (HTTP & Stdio)',
      'Claude Desktop (HTTP 與 Stdio)',
      'Claude Desktop (HTTP y Stdio)',
      'Claude Desktop (HTTP & Stdio)',
      'Claude Desktop (HTTP & Stdio)'
    ],
    '双模式': ['Dual Mode', '両モード対応', '듀얼 모드', '雙模式', 'Modo dual', 'Double mode', 'Dual-Modus'],
    '远程 Streamable HTTP': ['Remote HTTP', 'リモート HTTP', '원격 Streamable HTTP', '遠端 Streamable HTTP', 'HTTP remoto', 'HTTP distant', 'Remote-HTTP'],
    '本地 CLI Stdio（支持本地文件上传）': [
      'Local CLI Stdio (Supports Local File Upload)',
      'ローカル CLI Stdio（ローカルファイル送信対応）',
      '로컬 CLI Stdio (로컬 파일 업로드 지원)',
      '本機 CLI Stdio（支援本機檔案上傳）',
      'CLI Stdio local (soporta archivos locales)',
      'CLI Stdio local (envoi de fichiers locaux)',
      'Lokales CLI-Stdio (lokaler Datei-Upload)'
    ],
    '传统 SSE 兼容 (/mcp/sse)': ['Legacy SSE (/mcp/sse)', '従来型 SSE (/mcp/sse)', '레거시 SSE (/mcp/sse)', '傳統 SSE 相容 (/mcp/sse)', 'SSE clásico (/mcp/sse)', 'SSE classique (/mcp/sse)', 'Legacy-SSE (/mcp/sse)'],
    '在 Kettu 的 MCP Servers 配置中添加 drop-relay（推荐原生 Streamable HTTP 传输协议，零本地依赖开箱即用）：': [
      'Add drop-relay to Kettu MCP Servers (native Streamable HTTP transport recommended — zero local binary needed):',
      'Kettu の MCP Servers 設定に drop-relay を追加します（ローカル依存ゼロの Streamable HTTP 推奨）：',
      'Kettu의 MCP Servers 설정에 drop-relay를 추가하세요 (로컬 의존성 없는 네이티브 Streamable HTTP 권장):',
      '在 Kettu 的 MCP Servers 設定中新增 drop-relay（推薦原生 Streamable HTTP 傳輸協定，零本機依賴開箱即用）：',
      'Añade drop-relay en MCP Servers de Kettu (se recomienda Streamable HTTP nativo sin dependencias locales):',
      'Ajoutez drop-relay dans les serveurs MCP de Kettu (Streamable HTTP natif recommandé, zéro dépendance) :',
      'drop-relay in Kettu unter MCP Servers hinzufügen (natives Streamable HTTP empfohlen):'
    ],
    '写入 ~/.cursor/mcp.json（或项目 .cursor/mcp.json）及 Windsurf ~/.codeium/windsurf/mcp_config.json：': [
      'Paste into ~/.cursor/mcp.json (or project .cursor/mcp.json) or Windsurf ~/.codeium/windsurf/mcp_config.json:',
      '~/.cursor/mcp.json（またはプロジェクトの .cursor/mcp.json）や Windsurf の mcp_config.json に追記：',
      '~/.cursor/mcp.json (또는 프로젝트 .cursor/mcp.json) 및 Windsurf mcp_config.json에 추가:',
      '寫入 ~/.cursor/mcp.json（或專案 .cursor/mcp.json）及 Windsurf ~/.codeium/windsurf/mcp_config.json：',
      'Guárdalo en ~/.cursor/mcp.json (o .cursor/mcp.json del proyecto) o en mcp_config.json de Windsurf:',
      'Ajoutez dans ~/.cursor/mcp.json (ou .cursor/mcp.json du projet) ou mcp_config.json de Windsurf :',
      'In ~/.cursor/mcp.json (bzw. .cursor/mcp.json) oder Windsurf mcp_config.json eintragen:'
    ],
    '支持原生远程 HTTP 模式与本地 ./drop-relay -mcp-stdio 子进程模式（Stdio 模式额外支持读取客户端本地文件 local_path 直传中转站）：': [
      'Supports remote HTTP mode or local ./drop-relay -mcp-stdio subprocess mode (Stdio additionally allows uploading client files directly via local_path):',
      'リモートHTTPモードとローカル ./drop-relay -mcp-stdio サブプロセスモードに対応（Stdioでは local_path によるクライアントローカルファイルの直接送信が可能）：',
      '원격 HTTP 모드와 로컬 ./drop-relay -mcp-stdio 서브프로세스 모드를 지원합니다 (Stdio 모드는 클라이언트 로컬 파일 local_path 직전송 추가 지원):',
      '支援原生遠端 HTTP 模式與本機 ./drop-relay -mcp-stdio 子行程模式（Stdio 模式額外支援讀取用戶端本機檔案 local_path 直傳中轉站）：',
      'Soporta modo HTTP remoto y subproceso local ./drop-relay -mcp-stdio (Stdio permite subir archivos locales con local_path):',
      'Compatible HTTP distant et sous-processus local ./drop-relay -mcp-stdio (Stdio permet l’envoi de fichiers locaux via local_path) :',
      'Unterstützt Remote-HTTP sowie lokalen ./drop-relay -mcp-stdio-Modus (Stdio erlaubt direkten Upload lokaler Dateien über local_path):'
    ],
    '适用于 Cherry Studio、Cline、Roo Code 等客户端的 Streamable HTTP 与传统 SSE 兼容配置：': [
      'Streamable HTTP and legacy SSE configuration compatible with Cherry Studio, Cline, Roo Code, and similar clients:',
      'Cherry Studio、Cline、Roo Code などのクライアント向け Streamable HTTP / SSE 互換設定：',
      'Cherry Studio, Cline, Roo Code 등의 클라이언트를 위한 Streamable HTTP 및 레거시 SSE 호환 설정:',
      '適用於 Cherry Studio、Cline、Roo Code 等用戶端的 Streamable HTTP 與傳統 SSE 相容設定：',
      'Configuración Streamable HTTP y SSE compatible con Cherry Studio, Cline, Roo Code y otros:',
      'Configuration Streamable HTTP et SSE compatible avec Cherry Studio, Cline, Roo Code, etc. :',
      'Streamable-HTTP- und Legacy-SSE-Konfiguration für Cherry Studio, Cline, Roo Code u. a.:'
    ],
    '一键复制 JSON 配置': [
      'Copy JSON Config',
      'JSON設定をコピー',
      'JSON 설정 복사',
      '一鍵複製 JSON 設定',
      'Copiar configuración JSON',
      'Copier la config JSON',
      'JSON-Konfig kopieren'
    ],
    'MCP 客户端 JSON 配置已复制到剪贴板': [
      'MCP client JSON configuration copied to clipboard',
      'MCPクライアント設定JSONをコピーしました',
      'MCP 클라이언트 JSON 설정이 복사되었습니다',
      'MCP 用戶端 JSON 設定已複製到剪貼簿',
      'Configuración JSON MCP copiada al portapapeles',
      'Configuration JSON MCP copiée',
      'MCP-Client-JSON in die Zwischenablage kopiert'
    ],
    '自然语言对话示例（点击即可复制提问）': [
      'Natural-Language Prompt Examples (Click Any Card to Copy)',
      '自然言語プロンプト例（クリックして質問をコピー）',
      '자연어 프롬프트 예시 (클릭하여 복사)',
      '自然語言對話範例（點擊即可複製提問）',
      'Ejemplos de prompts en lenguaje natural (clic para copiar)',
      'Exemples d’invites en langage naturel (cliquer pour copier)',
      'Natürliche Prompt-Beispiele (zum Kopieren anklicken)'
    ],
    '接入完成后，无需记忆任何命令参数，直接在对话框中用自然语言吩咐 AI 即可调用中转站。': [
      'Once connected, no CLI flags needed — just ask your AI assistant in plain language to upload, inspect, or extract drops.',
      '連携完了後はコマンド引数を覚える必要はありません。チャットで自然に指示するだけで中継機能を利用できます。',
      '연동 완료 후 명령어를 외울 필요 없이 채팅창에서 자연어로 AI에게 요청하면 바로 릴레이를 호출합니다.',
      '接入完成後，無需記憶任何命令參數，直接在對話框中用自然語言吩咐 AI 即可呼叫中轉站。',
      'Tras conectar, pídele a tu asistente IA en lenguaje natural que suba o extraiga archivos.',
      'Une fois connecté, demandez simplement en langage naturel à votre IA de déposer ou récupérer vos fichiers.',
      'Nach der Einrichtung genügt eine Anfrage in natürlicher Sprache an Ihren KI-Assistenten.'
    ],
    '点击复制此对话示例': [
      'Click to copy this prompt example',
      'クリックしてこのプロンプト例をコピー',
      '클릭하여 이 프롬프트 예시 복사',
      '點擊複製此對話範例',
      'Clic para copiar este ejemplo',
      'Cliquer pour copier cet exemple',
      'Klicken, um dieses Beispiel zu kopieren'
    ],
    '复制话术': ['Copy Prompt', 'プロンプトをコピー', '프롬프트 복사', '複製話術', 'Copiar prompt', 'Copier l’invite', 'Prompt kopieren'],
    '对话示例已复制，可直接粘贴发送给 AI 助手': [
      'Prompt copied — paste it directly into your AI assistant',
      'プロンプト例をコピーしました。AIアシスタントに貼り付けて送信できます',
      '프롬프트 예시가 복사되었습니다. AI 어시스턴트에 바로 붙여넣어 보세요',
      '對話範例已複製，可直接貼上傳送給 AI 助手',
      'Ejemplo copiado; pégalo en tu asistente IA',
      'Invite copiée ; collez-la dans votre assistant IA',
      'Prompt kopiert – direkt in Ihren KI-Assistenten einfügen'
    ],
    '阅后即焚便签': ['Burn-After-Read Note', '読後焼却メモ', '열람 후 파기 메모', '閱後即焚便籤', 'Nota autodestruible', 'Note à lecture unique', 'Einmal-Notiz'],
    '多文件打包分享': ['Multi-File ZIP Drop', '複数ファイル一括共有', '다중 파일 ZIP 공유', '多檔案打包分享', 'Lote ZIP multifichero', 'Partage ZIP multi-fichiers', 'Multi-Datei-ZIP-Freigabe'],
    '提取码智能读取': ['Smart PIN Reader', 'コード内容の自動解析', '추출 코드 스마트 분석', '提取碼智慧讀取', 'Lectura inteligente por PIN', 'Lecture intelligente par PIN', 'Intelligenter PIN-Abruf'],
    '本地文件直传 (Stdio)': ['Local File Upload (Stdio)', 'ローカルファイル直送 (Stdio)', '로컬 파일 직전송 (Stdio)', '本機檔案直傳 (Stdio)', 'Subida local (Stdio)', 'Envoi fichier local (Stdio)', 'Lokaler Datei-Upload (Stdio)'],
    '帮我把这段配置存到 DropRelay 中转站，设成阅后即焚、有效期 30 分钟，并给我提取码和二维码链接。': [
      'Save this config snippet to DropRelay as burn-after-read with a 30-minute TTL, and give me the PIN and QR link.',
      'この設定を DropRelay に「読後焼却・有効期限30分」で保存して、受取コードとQRリンクを教えてください。',
      '이 설정 내용을 DropRelay에 열람 후 즉시 파기, 유효시간 30분으로 저장하고 추출 코드와 QR 링크를 알려줘.',
      '幫我把這段設定存到 DropRelay 中轉站，設成閱後即焚、有效期 30 分鐘，並給我提取碼和二維碼連結。',
      'Guarda esta configuración en DropRelay con quemar tras leer y 30 min de validez, y dame el PIN y el enlace QR.',
      'Enregistre cette config sur DropRelay en lecture unique (30 min) et donne-moi le code PIN ainsi que le lien QR.',
      'Speichere diese Konfiguration bei DropRelay als Einmal-Abruf (30 Min. gültig) und gib mir den PIN sowie QR-Link.'
    ],
    '把刚才生成的 docker-compose.yml 和 .env.example 上传到 DropRelay 文件中转站，设置提取密码 8899，给我提取码和 ZIP 下载直链。': [
      'Upload the generated docker-compose.yml and .env.example to DropRelay with password 8899, and return the PIN and direct ZIP download URL.',
      'さっき生成した docker-compose.yml と .env.example をパスワード 8899 で DropRelay にアップロードし、コードとZIP直リンクをください。',
      '방금 생성한 docker-compose.yml과 .env.example을 비밀번호 8899로 DropRelay에 업로드하고 코드와 ZIP 다운로드 링크를 알려줘.',
      '把剛才產生的 docker-compose.yml 和 .env.example 上傳到 DropRelay 檔案中轉站，設定提取密碼 8899，給我提取碼和 ZIP 下載直連。',
      'Sube docker-compose.yml y .env.example a DropRelay con contraseña 8899 y dame el PIN y el enlace ZIP.',
      'Envoie docker-compose.yml et .env.example sur DropRelay avec le mot de passe 8899 et donne-moi le PIN et le lien ZIP.',
      'Lade docker-compose.yml und .env.example mit Passwort 8899 zu DropRelay hoch und gib mir den PIN sowie den ZIP-Link.'
    ],
    '帮我查看 DropRelay 中转站提取码 4826 里的内容，如果是报错日志或代码文件请直接读出来帮我分析原因。': [
      'Inspect PIN 4826 on DropRelay — if it contains an error log or source file, read it directly and analyze the root cause.',
      'DropRelay の受取コード 4826 の中身を確認し、エラーログやコードであれば直接読み取って原因を分析してください。',
      'DropRelay 추출 코드 4826의 내용을 확인해서 에러 로그나 코드 파일이면 바로 읽고 원인을 분석해 줘.',
      '幫我查看 DropRelay 中轉站提取碼 4826 裡的內容，如果是報錯日誌或程式碼檔案請直接讀出來幫我分析原因。',
      'Revisa el código 4826 en DropRelay; si es un log de error o código fuente, léelo y analiza la causa.',
      ' Vérifie le code 4826 sur DropRelay ; s’il s’agit d’un journal d’erreur ou de code, lis-le et analyse la cause.',
      'Prüfe PIN 4826 auf DropRelay – falls es ein Fehlerprotokoll oder Code ist, lies ihn direkt aus und analysiere die Ursache.'
    ],
    '用 DropRelay 把我本地 ./README.md 上传到中转站，限制最多下载 3 次，把提取码和分享链接发给我。': [
      'Use DropRelay to upload my local ./README.md with a 3-download limit, and give me the PIN and share link.',
      'DropRelay を使ってローカルの ./README.md を最大3回ダウンロード制限でアップロードし、コードと共有リンクを教えてください。',
      'DropRelay로 내 로컬 ./README.md 파일을 최대 3회 다운로드 제한으로 업로드하고 코드와 공유 링크를 보내줘.',
      '用 DropRelay 把我本機 ./README.md 上傳到中轉站，限制最多下載 3 次，把提取碼和分享連結傳給我。',
      'Usa DropRelay para subir mi ./README.md local con límite de 3 descargas y dame el PIN y el enlace.',
      'Utilise DropRelay pour envoyer mon ./README.md local (max 3 téléchargements) et donne-moi le PIN et le lien.',
      'Lade meine lokale ./README.md über DropRelay mit maximal 3 Downloads hoch und gib mir den PIN samt Link.'
    ],
    '内置 MCP 工具、资源与提示词清单': [
      'Built-In MCP Tools, Resources & Prompts',
      '内蔵 MCP ツール・リソース・プロンプト一覧',
      '내장 MCP 도구, 리소스 및 프롬프트 목록',
      '內建 MCP 工具、資源與提示詞清單',
      'Herramientas, Recursos y Prompts MCP Integrados',
      'Outils, Ressources et Invites MCP Intégrés',
      'Integrierte MCP-Tools, Ressourcen & Prompts'
    ],
    '共内置 7 个核心中转工具、2 类实时资源 URI 与 2 套快捷提示词模板，受全局维护模式与审计日志保护。': [
      'Ships 7 core relay tools, 2 live resource URIs, and 2 prompt templates — protected by global maintenance mode and redacted audit logs.',
      '7つの中継ツール、2種類のリアルタイムリソースURI、2つのプロンプトテンプレートを内蔵。メンテナンスモードと監査ログで保護されます。',
      '7개 핵심 릴레이 도구, 2종 실시간 리소스 URI, 2종 프롬프트 템플릿이 내장되어 있으며 전역 점검 모드와 감사 로그로 보호됩니다.',
      '共內建 7 個核心中轉工具、2 類即時資源 URI 與 2 套快捷提示詞範本，受全域維護模式與稽核日誌保護。',
      'Incluye 7 herramientas MCP, 2 URI de recursos en vivo y 2 plantillas de prompt bajo control de mantenimiento y auditoría.',
      'Inclut 7 outils MCP, 2 URI de ressources temps réel et 2 modèles d’invites protégés par le journal d’audit.',
      'Enthält 7 Kern-Tools, 2 Live-Ressourcen-URIs und 2 Prompt-Vorlagen – geschützt durch Wartungsmodus & Audit-Logs.'
    ],
    '无必填参数': ['No required parameters', '必須パラメータなし', '필수 매개변수 없음', '無必填參數', 'Sin parámetros obligatorios', 'Aucun paramètre requis', 'Keine Pflichtparameter'],
    '必填': ['Required', '必須', '필수', '必填', 'Obligatorio', 'Requis', 'Pflicht'],
    '可选': ['Optional', '任意', '선택', '可選', 'Opcional', 'Optionnel', 'Optional'],
    '文本便签创建': ['Create Text Note', 'テキストメモ作成', '텍스트 메모 생성', '文字便籤建立', 'Crear nota de texto', 'Créer une note texte', 'Textnotiz erstellen'],
    '文本提取': ['Extract Text', 'テキスト受取', '텍스트 추출', '文字提取', 'Extraer texto', 'Extraire un texte', 'Text abrufen'],
    '多文件 / 图片上传': ['File / Gallery Upload', 'ファイル / 画像送信', '파일 / 이미지 업로드', '多檔案 / 圖片上傳', 'Subir archivos / imágenes', 'Envoi fichiers / images', 'Datei- / Bild-Upload'],
    '无损元数据检视': ['Zero-Burn Peek', '非消費メタデータ確認', '무소모 메타데이터 조회', '無損元資料檢視', 'Inspección sin consumo', 'Inspection sans consommation', 'Metadaten-Peek ohne Verbrauch'],
    '智能内容读取': ['Smart Content Reader', 'スマート内容読取', '스마트 콘텐츠 읽기', '智慧內容讀取', 'Lectura inteligente', 'Lecture intelligente', 'Intelligentes Lesen'],
    '节点配额查询': ['Node Status & Quotas', 'ノード状態・クォータ', '노드 상태 및 할당량', '節點配額查詢', 'Estado y cuotas del nodo', 'État et quotas du nœud', 'Knotenstatus & Quoten'],
    '创建临时文本、代码片段、配置或密钥便签，底层字节级无损存储，返回提取码、直达分享链接、二维码与 manage_token。': [
      'Create a temporary text, code, config, or secret note with byte-exact storage; returns PIN, share URL, QR code, and manage_token.',
      'テキスト・コード・設定・機密メモをバイト単位無劣化で一時保存し、コード、共有URL、QRコード、manage_token を返します。',
      '임시 텍스트, 코드, 설정 또는 비밀 메모를 바이트 무손실로 저장하고 코드, 공유 링크, QR 및 manage_token을 반환합니다.',
      '建立臨時文字、程式碼片段、設定或金鑰便籤，底層位元組級無損儲存，傳回提取碼、直達分享連結、二維碼與 manage_token。',
      'Crea una nota temporal de texto, código o clave con exactitud de bytes; devuelve PIN, enlace, QR y manage_token.',
      'Crée une note temporaire (texte, code, secret) conservée octet par octet ; renvoie PIN, lien, QR et manage_token.',
      'Erstellt eine bytegenaue temporäre Text-, Code- oder Secret-Notiz und gibt PIN, Link, QR & manage_token zurück.'
    ],
    '按提取码提取文本中转原文，返回完整内容、剩余有效期与是否已触发阅后即焚销毁。': [
      'Extract raw text by PIN; returns full content, remaining TTL, and whether burn-after-read erasure triggered.',
      '受取コードでテキスト原文を取得し、全文・残り有効時間・読後焼却が作動したかを返します。',
      '추출 코드로 텍스트 원문을 추출하며 전체 내용, 남은 유효시간 및 열람 후 파기 여부를 반환합니다.',
      '按提取碼提取文字中轉原文，傳回完整內容、剩餘有效期與是否已觸發閱後即焚銷毀。',
      'Extrae el texto original por PIN, devolviendo contenido, TTL restante y estado de autodestrucción.',
      'Extrait le texte brut via le PIN, avec durée restante et état d’auto-destruction.',
      'Ruft Rohtext per PIN ab – inkl. Restlaufzeit und Burn-After-Read-Status.'
    ],
    '批量上传文件 (kind=pan) 或图片画廊 (kind=img)，返回提取码、分享链接、ZIP 打包直链、各文件 SHA-256 与二维码。本地 -mcp-stdio 模式额外支持 local_path 直传客户端本地文件。': [
      'Upload batches of files (kind=pan) or image galleries (kind=img); returns PIN, share URL, ZIP URL, per-file SHA-256, and QR. Local -mcp-stdio also supports client local_path uploads.',
      'ファイル一括（kind=pan）または画像ギャラリー（kind=img）を送信し、コード・共有URL・ZIPリンク・SHA-256・QRを返します。ローカル -mcp-stdio では local_path 送信にも対応。',
      '파일(kind=pan) 또는 이미지 갤러리(kind=img)를 일괄 업로드하고 코드, 공유/ZIP 링크, SHA-256 및 QR을 반환합니다. 로컬 -mcp-stdio는 local_path 직전송을 추가 지원합니다.',
      '批次上傳檔案 (kind=pan) 或圖片畫廊 (kind=img)，傳回提取碼、分享連結、ZIP 打包直連、各檔案 SHA-256 與二維碼。本機 -mcp-stdio 模式額外支援 local_path 直傳用戶端本機檔案。',
      'Sube lotes de archivos (kind=pan) o imágenes (kind=img); devuelve PIN, enlace, ZIP, SHA-256 y QR. -mcp-stdio admite local_path.',
      'Envoie des lots de fichiers (pan) ou d’images (img) ; renvoie PIN, lien, ZIP, SHA-256 et QR. -mcp-stdio accepte local_path.',
      'Lädt Dateien (pan) oder Bildergalerien (img) hoch; liefert PIN, Link, ZIP, SHA-256 & QR. Lokal per -mcp-stdio auch mit local_path.'
    ],
    '不消耗下载次数或阅后即焚配额，安全查看提取码的类型、剩余时间与文件清单（支持传入 password 解锁受保护文件列表）。': [
      'Inspect a PIN’s type, remaining TTL, and file manifest without consuming download count or triggering burn-after-read (pass password to unlock protected file lists).',
      'ダウンロード回数や読後焼却枠を消費せずに、コードの種別・残り時間・ファイル一覧を安全に確認します。',
      '다운로드 횟수나 열람 후 파기 할당량을 소모하지 않고 코드의 유형, 남은 시간 및 파일 목록을 안전하게 조회합니다.',
      '不消耗下載次數或閱後即焚配額，安全查看提取碼的類型、剩餘時間與檔案清單（支援傳入 password 解鎖受保護檔案清單）。',
      'Consulta tipo, TTL restante y lista de archivos de un PIN sin consumir descargas ni activar quemar tras leer.',
      'Inspecte le type, le TTL restant et la liste des fichiers d’un PIN sans consommer de quota.',
      'Prüft Typ, Restlaufzeit und Dateiliste eines PINs, ohne Downloads oder Einmal-Abruf zu verbrauchen.'
    ],
    '读取中转文件内容：文本/代码文件（≤5MB）直接返回 UTF-8 文本块；图片（≤5MB）直接返回 MCP image 视觉块；大文件或二进制压缩包不误焚并返回直链与 ZIP 下载地址。': [
      'Read relayed files: returns UTF-8 text blocks for text/code (≤5 MB), MCP image blocks for images (≤5 MB), or direct/ZIP download URLs for large binaries without burning quota.',
      '中継ファイルを読取：テキスト/コード（≤5MB）はUTF-8テキスト、画像（≤5MB）はMCP imageブロックを返し、大容量バイナリは誤焼却せず直リンクを返します。',
      '파일 내용 읽기: 텍스트/코드(≤5MB)는 UTF-8 텍스트 블록, 이미지(≤5MB)는 MCP image 블록을 반환하며 대용량 바이너리는 파기하지 않고 다운로드 링크를 반환합니다.',
      '讀取中轉檔案內容：文字/程式碼檔案（≤5MB）直接傳回 UTF-8 文字區塊；圖片（≤5MB）直接傳回 MCP image 視覺區塊；大檔案或二進位壓縮包不誤焚並傳回直連與 ZIP 下載位址。',
      'Lee archivos: devuelve texto UTF-8 (≤5 MB), bloques image MCP (≤5 MB) o enlaces directos sin quemar archivos grandes.',
      'Lit les fichiers : texte UTF-8 (≤5 Mo), bloc image MCP (≤5 Mo) ou liens directs sans brûler les gros binaires.',
      'Liest Dateien: UTF-8-Text (≤5 MB), MCP-Bildblock (≤5 MB) oder Direkt-/ZIP-Links bei großen Binärdateien ohne Fehlverbrauch.'
    ],
    '按提取码立即对本地或云端存储对象执行物理擦除销毁，防止敏感临时数据继续驻留。': [
      'Immediately wipe local or cloud storage objects associated with a PIN so sensitive temporary data never lingers.',
      'コードに紐づくローカルまたはクラウド上のオブジェクトを即座に物理消去し、機密データの残留を防ぎます。',
      '코드에 연결된 로컬 또는 클라우드 객체를 즉시 물리적으로 삭제하여 민감한 데이터 잔류를 방지합니다.',
      '按提取碼立即對本機或雲端儲存物件執行物理擦除銷毀，防止敏感臨時資料繼續駐留。',
      'Borra físicamente de inmediato los objetos locales o en la nube asociados a un PIN.',
      'Efface physiquement et immédiatement les objets locaux ou cloud liés à un code PIN.',
      'Löscht lokale oder Cloud-Objekte eines PINs sofort physisch.'
    ],
    '实时查询中转站上传开放状态、当前生效存储引擎、单文件/批次体积上限及各中转池容量水位。': [
      'Query real-time upload availability, active storage driver, file/batch size limits, and pool capacity watermarks.',
      'アップロード受付状態、現在のストレージエンジン、サイズ上限、各プールの使用状況をリアルタイム取得します。',
      '업로드 허용 상태, 현재 스토리지 엔진, 파일/배치 크기 한도 및 각 풀의 실시간 사용량을 조회합니다.',
      '即時查詢中轉站上傳開放狀態、目前生效儲存引擎、單檔案/批次體積上限及各中轉池容量水位。',
      'Consulta en tiempo real el estado de subidas, motor activo, límites de tamaño y uso de los pools.',
      'Interroge en temps réel l’état des envois, le moteur de stockage actif, les limites et l’occupation.',
      'Fragt Upload-Status, aktiven Speichertreiber, Größenlimits und Pool-Auslastung in Echtzeit ab.'
    ],
    '文本或代码内容': ['Text or code content', 'テキストまたはコード内容', '텍스트 또는 코드 내용', '文字或程式碼內容', 'Contenido de texto o código', 'Contenu texte ou code', 'Text- oder Codeinhalt'],
    '标题备注': ['Title / note', 'タイトル備考', '제목 메모', '標題備註', 'Título / nota', 'Titre / note', 'Titel / Notiz'],
    '有效秒数': ['TTL in seconds', '有効秒数', '유효 초(TTL)', '有效秒數', 'TTL en segundos', 'Durée en secondes', 'TTL in Sekunden'],
    '提取次数上限': ['Max extractions', '最大受取回数', '최대 추출 횟수', '提取次數上限', 'Máx. extracciones', 'Max extractions', 'Max. Abrufe'],
    '访问保护密码': ['Access password', 'アクセスパスワード', '접근 비밀번호', '存取保護密碼', 'Contraseña de acceso', 'Mot de passe', 'Zugriffspasswort'],
    '4 位数字提取码': ['4-digit numeric PIN', '4桁の受取コード', '4자리 숫자 코드', '4 位數字提取碼', 'PIN numérico de 4 dígitos', 'Code PIN à 4 chiffres', '4-stelliger PIN'],
    '访问密码': ['Access password', 'アクセスパスワード', '접근 비밀번호', '存取密碼', 'Contraseña', 'Mot de passe', 'Passwort'],
    'manage_token 免密提取': ['manage_token bypass', 'manage_token 認証省略', 'manage_token 무인증 추출', 'manage_token 免密提取', 'manage_token directo', 'manage_token direct', 'manage_token-Direktabruf'],
    'filename + text_content / content_base64（Stdio 支持 local_path）': [
      'filename + text_content / content_base64 (Stdio supports local_path)',
      'filename + text_content / content_base64（Stdioは local_path 対応）',
      'filename + text_content / content_base64 (Stdio는 local_path 지원)',
      'filename + text_content / content_base64（Stdio 支援 local_path）',
      'filename + text_content / content_base64 (Stdio admite local_path)',
      'filename + text_content / content_base64 (Stdio accepte local_path)',
      'filename + text_content / content_base64 (Stdio unterstützt local_path)'
    ],
    '批次标题': ['Batch title', 'バッチタイトル', '배치 제목', '批次標題', 'Título del lote', 'Titre du lot', 'Batch-Titel'],
    '最大下载次数': ['Max downloads', '最大ダウンロード数', '최대 다운로드 횟수', '最大下載次數', 'Máx. descargas', 'Max téléchargements', 'Max. Downloads'],
    '解锁文件清单密码': ['Password to unlock manifest', '一覧ロック解除パスワード', '목록 잠금 해제 비밀번호', '解鎖檔案清單密碼', 'Contraseña de lista', 'Mot de passe liste', 'Passwort für Dateiliste'],
    'manage_token 或访问令牌': ['manage_token or lease token', 'manage_token またはトークン', 'manage_token 또는 접근 토큰', 'manage_token 或存取權杖', 'manage_token o token', 'manage_token ou jeton', 'manage_token oder Token'],
    '文件 ID 或文件名（默认首个）': ['File ID or name (defaults to first)', 'ファイルIDまたは名前（既定は先頭）', '파일 ID 또는 이름 (기본 첫 파일)', '檔案 ID 或檔名（預設首個）', 'ID o nombre (1.º por defecto)', 'ID ou nom (1er par défaut)', 'Datei-ID oder Name (Standard: erste)'],
    '访问令牌': ['Access / lease token', 'アクセストークン', '액세스 토큰', '存取權杖', 'Token de acceso', 'Jeton d’accès', 'Zugriffstoken'],
    '创建时的 manage_token': ['Creator manage_token', '作成時の manage_token', '생성 시 manage_token', '建立時的 manage_token', 'manage_token de creación', 'manage_token de création', 'Ersteller-manage_token'],
    'MCP Resources（资源读取）': ['MCP Resources', 'MCP リソース読取', 'MCP 리소스 읽기', 'MCP Resources（資源讀取）', 'Recursos MCP', 'Ressources MCP', 'MCP-Ressourcen'],
    'MCP Prompts（快捷模板）': ['MCP Prompts', 'MCP クイックプロンプト', 'MCP 프롬프트 템플릿', 'MCP Prompts（快捷範本）', 'Prompts MCP', 'Invites MCP', 'MCP-Prompts'],
    '— 节点实时配额、存储引擎与上传状态 JSON': [
      '— Live node quotas, active storage backend & upload status JSON',
      '— ノードのリアルタイムクォータ・ストレージ・受付状態 JSON',
      '— 노드 실시간 할당량, 스토리지 엔진 및 업로드 상태 JSON',
      '— 節點即時配額、儲存引擎與上傳狀態 JSON',
      '— JSON en vivo de cuotas, motor de almacenamiento y estado',
      '— JSON temps réel des quotas, du stockage actif et du statut',
      '— Live-JSON zu Quoten, Speichertreiber & Upload-Status'
    ],
    '— 按提取码无损读取公开中转项元数据': [
      '— Zero-burn public metadata lookup by PIN',
      '— コードによる公開メタデータの非消費読取',
      '— 추출 코드로 공개 메타데이터 무소모 조회',
      '— 按提取碼無損讀取公開中轉項元資料',
      '— Lectura sin consumo de metadatos públicos por PIN',
      '— Lecture sans consommation des métadonnées publiques par PIN',
      '— Verbrauchsfreier Metadaten-Abruf per PIN'
    ],
    '— 一键将代码或配置存入中转站并生成提取码': [
      '— Package code or configs into DropRelay and return a PIN',
      '— コードや設定を一時保存してコードを発行',
      '— 코드나 설정을 릴레이에 저장하고 추출 코드 발급',
      '— 一鍵將程式碼或設定存入中轉站並產生提取碼',
      '— Guardar código o configuración y obtener un PIN',
      '— Déposer du code ou une config et générer un PIN',
      '— Code oder Konfiguration ablegen und PIN erzeugen'
    ],
    '— 按提取码自动检视类型并提取内容': [
      '— Inspect a PIN first, then safely extract its content',
      '— コードの種別を確認してから安全に内容を取得',
      '— 코드의 유형을 먼저 확인한 뒤 안전하게 내용 추출',
      '— 按提取碼自動檢視類型並提取內容',
      '— Inspeccionar tipo por PIN y extraer contenido',
      '— Inspecter le type via PIN puis extraire le contenu',
      '— Typ per PIN prüfen und Inhalt sicher abrufen'
    ],

    // ================= Frontend Toasts & Backend API Error Messages =================
    '上传成功，已生成 4 位提取码与二维码！': [
      'Upload complete! 4-digit PIN and QR code generated.',
      'アップロード完了！4桁コードとQRコードを発行しました。',
      '업로드 완료! 4자리 추출 코드와 QR 코드가 생성되었습니다.',
      '上傳成功，已產生 4 位提取碼與二維碼！',
      '¡Subida completada! PIN de 4 dígitos y QR generados.',
      'Envoi réussi ! Code PIN à 4 chiffres et QR générés.',
      'Upload erfolgreich! 4-stelliger PIN und QR-Code erstellt.'
    ],
    '上传失败，请稍后重试': ['Upload failed; please try again', 'アップロードに失敗しました', '업로드 실패, 잠시 후 다시 시도하세요', '上傳失敗，請稍後重試', 'Error al subir; inténtalo de nuevo', 'Échec de l’envoi ; réessayez', 'Upload fehlgeschlagen; bitte erneut versuchen'],
    '网络连接中断，上传失败': ['Network interrupted; upload failed', '通信が切断されアップロードに失敗しました', '네트워크 연결이 끊어져 업로드에 실패했습니다', '網路連線中斷，上傳失敗', 'Conexión interrumpida; falló la subida', 'Connexion interrompue ; échec de l’envoi', 'Netzwerkverbindung unterbrochen; Upload fehlgeschlagen'],
    '请先选择或拖入需要中转的文件': ['Select or drag at least one file first', '中継するファイルを選択またはドロップしてください', '전송할 파일을 먼저 선택하거나 드래그하세요', '請先選擇或拖入需要中轉的檔案', 'Selecciona o arrastra archivos primero', 'Sélectionnez ou glissez d’abord un fichier', 'Bitte zuerst Dateien auswählen oder hineinziehen'],
    '请先选择或粘贴至少一张图片': ['Select, drop, or paste at least one image first', '画像を1枚以上選択または貼り付けてください', '이미지를 최소 한 장 선택하거나 붙여넣으세요', '請先選擇或貼上至少一張圖片', 'Selecciona o pega al menos una imagen', 'Sélectionnez ou collez au moins une image', 'Bitte mindestens ein Bild auswählen oder einfügen'],
    '访问密码长度至少需要 4 位': ['Access password must be at least 4 characters', 'アクセスパスワードは4文字以上で設定してください', '접근 비밀번호는 최소 4자 이상이어야 합니다', '存取密碼長度至少需要 4 位', 'La contraseña debe tener al menos 4 caracteres', 'Le mot de passe doit contenir au moins 4 caractères', 'Das Passwort muss mindestens 4 Zeichen lang sein'],
    '已从剪贴板填入文本': ['Pasted text from clipboard', 'クリップボードからテキストを貼り付けました', '클립보드에서 텍스트를 붙여넣었습니다', '已從剪貼簿填入文字', 'Texto pegado desde el portapapeles', 'Texte collé depuis le presse-papiers', 'Text aus Zwischenablage eingefügt'],
    '剪贴板中没有文本内容': ['No text found in clipboard', 'クリップボードにテキストがありません', '클립보드에 텍스트가 없습니다', '剪貼簿中沒有文字內容', 'No hay texto en el portapapeles', 'Aucun texte dans le presse-papiers', 'Kein Text in der Zwischenablage'],
    '请按 Ctrl+V 粘贴内容': ['Press Ctrl+V to paste directly', 'Ctrl+V キーで貼り付けてください', 'Ctrl+V를 눌러 붙여넣으세요', '請按 Ctrl+V 貼上內容', 'Pulsa Ctrl+V para pegar', 'Appuyez sur Ctrl+V pour coller', 'Bitte mit Strg+V einfügen'],
    '文本内容不能为空': ['Text content cannot be empty', 'テキスト内容を入力してください', '텍스트 내용을 입력하세요', '文字內容不能為空', 'El texto no puede estar vacío', 'Le contenu texte ne peut pas être vide', 'Textinhalt darf nicht leer sein'],
    '文本暂存成功，已生成 4 位提取码！': ['Text saved! 4-digit PIN generated.', 'テキストを保存し、4桁コードを発行しました！', '텍스트 저장 완료! 4자리 추출 코드가 생성되었습니다.', '文字暫存成功，已產生 4 位提取碼！', '¡Texto guardado! PIN de 4 dígitos generado.', 'Texte enregistré ! PIN à 4 chiffres généré.', 'Text gespeichert! 4-stelliger PIN erstellt.'],
    '文本内容已完整复制': ['Full text copied to clipboard', '全文をコピーしました', '전체 텍스트가 복사되었습니다', '文字內容已完整複製', 'Texto completo copiado', 'Texte complet copié', 'Gesamter Text kopiert'],
    '暂存失败': ['Failed to save text', '保存に失敗しました', '임시 저장 실패', '暫存失敗', 'Error al guardar', 'Échec de l’enregistrement', 'Speichern fehlgeschlagen'],
    '网络异常，暂存失败': ['Network error; failed to save', '通信エラーにより保存できませんでした', '네트워크 오류로 저장에 실패했습니다', '網路異常，暫存失敗', 'Error de red al guardar', 'Erreur réseau lors de l’enregistrement', 'Netzwerkfehler beim Speichern'],
    '请输入完整的 4 位数字提取码': ['Please enter a valid 4-digit numeric PIN', '4桁の数字コードをすべて入力してください', '4자리 숫자 추출 코드를 정확히 입력하세요', '請輸入完整的 4 位數字提取碼', 'Introduce los 4 dígitos del código PIN', 'Saisissez un code PIN complet à 4 chiffres', 'Bitte vollständigen 4-stelligen PIN eingeben'],
    '请先输入需要销毁的 4 位提取码': ['Enter the 4-digit PIN you want to destroy first', '消去したい4桁コードを先に入力してください', '파기할 4자리 추출 코드를 먼저 입력하세요', '請先輸入需要銷毀的 4 位提取碼', 'Introduce primero el PIN de 4 dígitos a destruir', 'Saisissez d’abord le PIN à 4 chiffres à détruire', 'Bitte zuerst den zu löschenden 4-stelligen PIN eingeben'],
    '提取码不存在或已过期销毁': ['PIN not found, expired, or already destroyed', 'コードが存在しないか、期限切れ・消去済みです', '추출 코드가 없거나 만료·파기되었습니다', '提取碼不存在或已過期銷毀', 'El código PIN no existe o ya caducó', 'Code PIN introuvable, expiré ou détruit', 'PIN existiert nicht oder wurde bereits gelöscht'],
    '提取码不存在或已被销毁': ['PIN not found or already destroyed', 'コードが存在しないか既に消去されています', '추출 코드가 없거나 이미 파기되었습니다', '提取碼不存在或已被銷毀', 'El PIN no existe o ya fue destruido', 'Code PIN introuvable ou déjà détruit', 'PIN nicht gefunden oder bereits vernichtet'],
    '提取码不存在、已过期或已物理销毁': ['PIN not found, expired, or physically destroyed', 'コードが存在しないか、期限切れ・物理消去済みです', '추출 코드가 존재하지 않거나 만료/물리적 파기되었습니다', '提取碼不存在、已過期或已物理銷毀', 'El PIN no existe, caducó o fue destruido físicamente', 'Code PIN introuvable, expiré ou effacé physiquement', 'PIN nicht gefunden, abgelaufen oder physisch gelöscht'],
    '该内容已触发阅后即焚或达到提取次数上限，已自动销毁': ['Item reached its download limit or burn-after-read and was destroyed', '読後焼却またはダウンロード上限に達したため自動消去されました', '열람 후 파기 또는 다운로드 한도에 도달하여 자동 파기되었습니다', '該內容已觸發閱後即焚或達到提取次數上限，已自動銷毀', 'El contenido alcanzó su límite o lectura única y fue destruido', 'Contenu détruit après lecture unique ou quota atteint', 'Inhalt wurde nach Einmal-Abruf bzw. Download-Limit gelöscht'],
    '该内容受访问密码保护，请输入密码': ['Password required to unlock this item', 'このコンテンツはパスワードで保護されています', '비밀번호로 보호된 항목입니다. 비밀번호를 입력하세요', '該內容受存取密碼保護，請輸入密碼', 'Contenido protegido; introduce la contraseña', 'Contenu protégé ; saisissez le mot de passe', 'Passwortgeschützt; bitte Passwort eingeben'],
    '访问密码错误': ['Incorrect access password', 'アクセスパスワードが正しくありません', '접근 비밀번호가 올바르지 않습니다', '存取密碼錯誤', 'Contraseña incorrecta', 'Mot de passe incorrect', 'Falsches Zugriffspasswort'],
    '服务器当前中转配额已满，请稍后再试': ['Server relay quota is currently full; please try again later', 'サーバーの中継クォータが上限に達しています。しばらくしてから再試行してください', '서버 릴레이 할당량이 가득 찼습니다. 잠시 후 다시 시도하세요', '伺服器目前中轉配額已滿，請稍後再試', 'La cuota del servidor está llena; inténtalo más tarde', 'Quota du serveur plein ; réessayez plus tard', 'Server-Kontingent erschöpft; bitte später erneut versuchen'],
    '请求参数不合法': ['Invalid request parameters', 'リクエストパラメータが不正です', '잘못된 요청 매개변수입니다', '請求參數不合法', 'Parámetros de solicitud no válidos', 'Paramètres de requête invalides', 'Ungültige Anfrageparameter'],
    '提取失败': ['Extraction failed', '受取に失敗しました', '추출 실패', '提取失敗', 'Error al extraer', 'Échec de l’extraction', 'Abruf fehlgeschlagen'],
    '网络通信异常，提取失败': ['Network error; extraction failed', '通信エラーにより受け取れませんでした', '네트워크 오류로 추출에 실패했습니다', '網路通訊異常，提取失敗', 'Error de red al extraer', 'Erreur réseau lors de l’extraction', 'Netzwerkfehler beim Abruf'],
    '已触发最后一次提取，下载完成后云端文件自动物理擦除': [
      'Final allowed download started — server files will be physically wiped upon completion',
      '最後の受取を開始しました。ダウンロード完了後にサーバーから自動物理消去されます',
      '마지막 허용 추출이 시작되었습니다. 다운로드 완료 후 서버 파일이 물리적으로 삭제됩니다',
      '已觸發最後一次提取，下載完成後雲端檔案自動物理擦除',
      'Última descarga iniciada; el archivo se borrará físicamente al terminar',
      'Dernier téléchargement lancé ; effacement physique automatique à la fin',
      'Letzter erlaubter Download gestartet – Datei wird danach physisch gelöscht'
    ],
    '请输入该内容的访问密码': ['Enter access password for this item', 'このコンテンツのパスワードを入力', '이 항목의 접근 비밀번호 입력', '請輸入該內容的存取密碼', 'Introduce la contraseña del elemento', 'Mot de passe de cet élément', 'Zugriffspasswort dieses Eintrags eingeben'],
    '云端文件已完成零覆写并彻底物理擦除': [
      'Zero-overwrite physical erasure completed on server',
      'サーバー上のデータをゼロ上書きして完全に物理消去しました',
      '서버 파일에 대한 제로 덮어쓰기 및 물리적 파기가 완료되었습니다',
      '雲端檔案已完成零覆寫並徹底物理擦除',
      'Sobrescritura cero y borrado físico completados',
      'Écrasement zéro et effacement physique effectués',
      'Null-Überschreibung und physische Löschung abgeschlossen'
    ],
    '销毁失败': ['Destruction failed', '消去に失敗しました', '파기 실패', '銷毀失敗', 'Error al destruir', 'Échec de la destruction', 'Löschen fehlgeschlagen'],
    '网络请求异常，销毁失败': ['Network error; destruction failed', '通信エラーにより消去できませんでした', '네트워크 오류로 파기에 실패했습니다', '網路請求異常，銷毀失敗', 'Error de red al destruir', 'Erreur réseau lors de la destruction', 'Netzwerkfehler beim Löschen'],
    '（注意：该内容开启了阅后即焚）': [
      ' (Note: Burn-After-Read is active)',
      '（注意：読後焼却が有効です）',
      ' (주의: 열람 후 즉시 파기가 설정됨)',
      '（注意：該內容開啟了閱後即焚）',
      ' (Nota: Quemar tras leer activado)',
      ' (Note : lecture unique activée)',
      ' (Hinweis: Einmal-Abruf aktiv)'
    ],
    '界面语言': ['Language', '表示言語', '인터페이스 언어', '介面語言', 'Idioma', 'Langue', 'Sprache'],
    'Cherry Studio / Cline (SSE 兼容模式)': [
      'Cherry Studio / Cline (Legacy SSE Mode)',
      'Cherry Studio / Cline (SSE互換モード)',
      'Cherry Studio / Cline (SSE 호환 모드)',
      'Cherry Studio / Cline (SSE 相容模式)',
      'Cherry Studio / Cline (Modo SSE compatible)',
      'Cherry Studio / Cline (Mode SSE compatible)',
      'Cherry Studio / Cline (Legacy-SSE-Modus)'
    ],
    'Kettu MCP 配置 (JSON)': [
      'Kettu MCP Config (JSON)',
      'Kettu MCP 設定 (JSON)',
      'Kettu MCP 설정 (JSON)',
      'Kettu MCP 設定 (JSON)',
      'Configuración MCP de Kettu (JSON)',
      'Configuration MCP Kettu (JSON)',
      'Kettu-MCP-Konfiguration (JSON)'
    ],
    'vtk_在此替换为你的访问令牌': [
      'vtk_replace_with_your_token',
      'vtk_ここにトークンを入力',
      'vtk_여기에_액세스_토큰_입력',
      'vtk_在此替換為你的存取權杖',
      'vtk_reemplaza_con_tu_token',
      'vtk_remplacez_par_votre_jeton',
      'vtk_hier_eigenes_token_einsetzen'
    ],
    '图片预览': ['Image Preview', '画像プレビュー', '이미지 미리보기', '圖片預覽', 'Vista previa', 'Aperçu image', 'Bildvorschau'],
    '极速': ['Turbo', '高速', '초고속', '極速', 'Turbo', 'Turbo', 'Turbo'],
    '量子': ['Quantum', '量子', '퀀텀', '量子', 'Quantum', 'Quantum', 'Quantum'],
    '闪电': ['Flash', '閃光', '플래시', '閃電', 'Flash', 'Flash', 'Blitz'],
    '星空': ['Stellar', '星雲', '스텔라', '星空', 'Estelar', 'Stellaire', 'Stellar'],
    '隐秘': ['Stealth', 'ステルス', '스텔스', '隱秘', 'Sigilo', 'Furtif', 'Stealth'],
    '光年': ['Lightyear', '光年', '광년', '光年', 'AñoLuz', 'AnnéeLum', 'Lichtjahr'],
    '赛博': ['Cyber', 'サイバー', '사이버', '賽博', 'Cyber', 'Cyber', 'Cyber'],
    '极客': ['Geek', 'ギーク', '긱', '極客', 'Geek', 'Geek', 'Geek'],
    '飞鸟': ['Swift', 'スイフト', '스위프트', '飛鳥', 'Halcón', 'Faucon', 'Falke'],
    '海豚': ['Dolphin', 'ドルフィン', '돌핀', '海豚', 'Delfín', 'Dauphin', 'Delfin'],
    '工匠': ['Artisan', 'アルチザン', '아티장', '工匠', 'Artesano', 'Artisan', 'Handwerker'],
    '旅人': ['Voyager', 'ボイジャー', '보이저', '旅人', 'Viajero', 'Voyageur', 'Voyager'],
    '节点': ['Node', 'ノード', '노드', '節點', 'Nodo', 'Nœud', 'Knoten'],
    '引擎': ['Engine', 'エンジン', '엔진', '引擎', 'Motor', 'Moteur', 'Engine'],
    '猎鹰': ['Falcon', 'ファルコン', '팔콘', '獵鷹', 'Halcón', 'Faucon', 'Falcon'],
    '方舟': ['Ark', 'アーク', '아크', '方舟', 'Arca', 'Arche', 'Arche'],
    '重新填写': ['Reset Form', 'やり直す', '다시 입력', '重新填寫', 'Restablecer', 'Réinitialiser', 'Zurücksetzen'],
    'MCP 服务已关闭（需管理员在后台控制台开启）': [
      'MCP Disabled (Enable in Admin Console)',
      'MCP 無効（管理コンソールで有効化できます）',
      'MCP 비활성화됨 (관리 콘솔에서 활성화 필요)',
      'MCP 服務已關閉（需管理員在後台主控台開啟）',
      'MCP desactivado (activar en la consola de administración)',
      'MCP désactivé (à activer dans la console d’administration)',
      'MCP deaktiviert (in der Admin-Konsole aktivierbar)'
    ],

    // ================= Guest Feedback & Suggestions Wall (/feedback) & Error Hints =================
    '社区共建与意见反馈': [
      'Community & Feedback',
      'コミュニティ＆フィードバック',
      '커뮤니티 및 피드백',
      '社群共建與意見回饋',
      'Comunidad y sugerencias',
      'Communauté & retours',
      'Community & Feedback'
    ],
    '游客反馈建议': [
      'Guest Feedback',
      'ゲスト要望・フィードバック',
      '방문자 피드백 제안',
      '訪客回饋建議',
      'Sugerencias de visitantes',
      ' Avis & suggestions',
      'Gäste-Feedback'
    ],
    '功能许愿 · 问题反馈 · 官方采纳': [
      'Feature Ideas · Bug Reports · Adopted',
      '機能リクエスト · 不具合報告 · 公式採用',
      '기능 제안 · 오류 제보 · 공식 채택',
      '功能許願 · 問題回饋 · 官方採納',
      'Ideas · Errores · Adoptadas',
      'Idées · Bugs · Adoptées',
      'Wünsche · Bugs · Angenommen'
    ],
    '游客反馈与功能建议': [
      'Guest Feedback & Feature Suggestions',
      'ゲストフィードバック＆機能提案ボード',
      '방문자 피드백 및 기능 제안 게시판',
      '訪客回饋與功能建議',
      'Muro de Sugerencias y Comentarios',
      'Mur de Suggestions et Retours',
      'Gäste-Feedback & Funktionsvorschläge'
    ],
    '欢迎提出新功能许愿、使用问题或公益站点改进建议 · 优秀建议将被管理员标记为「已采纳」并公开回复': [
      'Share feature wishes, bug reports, or improvement ideas — great suggestions are marked "Adopted" and replied to by the administrator.',
      '新機能のリクエスト、不具合報告、改善アイデアをお寄せください。優れた提案は管理者が「採用済み」として公開返信します。',
      '새로운 기능 제안, 오류 제보 또는 개선 아이디어를 남겨주세요. 우수 제안은 관리자가 "채택됨"으로 표시하고 공식 답변합니다.',
      '歡迎提出新功能許願、使用問題或公益站點改進建議 · 優秀建議將被管理員標記為「已採納」並公開回覆',
      'Comparte ideas de funciones, errores o mejoras; las mejores propuestas se marcan como «Adoptadas» con respuesta oficial.',
      'Partagez vos idées, bugs ou améliorations ; les meilleures suggestions sont marquées « Adoptée » avec réponse officielle.',
      'Teilen Sie Funktionswünsche, Fehlerberichte oder Ideen – gute Vorschläge werden als „Angenommen“ markiert und beantwortet.'
    ],
    '公开建议': ['Public', '公開提案', '공개 제안', '公開建議', 'Públicas', 'Publiques', 'Öffentlich'],
    '已采纳': ['Adopted', '採用済み', '채택됨', '已採納', 'Adoptada', 'Adoptée', 'Angenommen'],
    '已回复': ['Replied', '返信済み', '답변 완료', '已回覆', 'Respondida', 'Répondue', 'Beantwortet'],
    '管理员已回复': ['Admin Replied', '管理者返信済み', '관리자 답변 완료', '管理員已回覆', 'Respondida por admin', 'Réponse admin', 'Admin-Antwort'],
    '待处理': ['Pending', '対応待ち', '검토 대기', '待處理', 'Pendiente', 'En attente', 'Ausstehend'],
    '已归档': ['Archived', 'アーカイブ', '보관됨', '已歸檔', 'Archivada', 'Archivée', 'Archiviert'],
    '我的提交': ['My Submission', '自分の投稿', '내 제출', '我的提交', 'Mi envío', 'Mon envoi', 'Mein Beitrag'],
    '待审核 · 仅本人可见': [
      'Awaiting Review · Visible Only to You',
      '承認待ち・本人のみ表示',
      '검토 대기 · 본인에게만 표시',
      '待審核 · 僅本人可見',
      'En revisión · Solo visible para ti',
      'En modération · Visible par vous seul',
      'In Prüfung · Nur für Sie sichtbar'
    ],
    '管理员当前已暂停接收新的游客反馈建议。': [
      'New guest feedback submissions are temporarily paused by the administrator.',
      '現在、管理者により新規フィードバックの受付が一時停止されています。',
      '현재 관리자에 의해 신규 피드백 접수가 일시 중지되었습니다.',
      '管理員目前暫停接收新的訪客回饋建議。',
      'El administrador ha pausado temporalmente el envío de nuevas sugerencias.',
      'L’envoi de nouveaux retours est temporairement suspendu par l’administrateur.',
      'Neue Feedback-Einsendungen sind derzeit vom Administrator pausiert.'
    ],
    '反馈类型': ['Category', 'フィードバック種別', '피드백 유형', '回饋類型', 'Categoría', 'Catégorie', 'Kategorie'],
    '功能建议': ['Feature Idea', '機能提案', '기능 제안', '功能建議', 'Idea de función', 'Idée de fonction', 'Funktionswunsch'],
    '问题反馈': ['Bug Report', '不具合報告', '오류 제보', '問題回饋', 'Reporte de error', 'Signalement de bug', 'Fehlerbericht'],
    '体验优化': ['UX Polish', 'UI/UX改善', '사용성 개선', '體驗最佳化', 'Mejora UX', 'Amélioration UX', 'UX-Verbesserung'],
    '其他留言': ['General Note', 'その他', '기타 의견', '其他留言', 'Otro comentario', 'Autre message', 'Sonstiges'],
    '您的称呼（选填）': ['Nickname (optional)', 'ニックネーム（任意）', '닉네임 (선택)', '您的稱呼（選填）', 'Apodo (opcional)', 'Pseudo (optionnel)', 'Spitzname (optional)'],
    '留空默认显示为「匿名游客」': [
      'Defaults to "Anonymous Guest" if left blank',
      '空欄の場合は「匿名ゲスト」として表示',
      '비워두면 "익명 방문자"로 표시',
      '留空預設顯示為「匿名訪客」',
      'Por defecto se muestra como «Visitante anónimo»',
      'Affiché comme « Visiteur anonyme » si vide',
      'Leer lassen für „Anonymer Gast“'
    ],
    '匿名游客': ['Anonymous Guest', '匿名ゲスト', '익명 방문자', '匿名訪客', 'Visitante anónimo', 'Visiteur anonyme', 'Anonymer Gast'],
    '联系方式（选填 · 仅管理员可见）': [
      'Private Contact (optional · visible only to admin)',
      '連絡先（任意・管理者のみ閲覧可）',
      '연락처 (선택 · 관리자에게만 공개)',
      '聯絡方式（選填 · 僅管理員可見）',
      'Contacto privado (opcional · solo visible al admin)',
      'Contact privé (optionnel · visible uniquement par l’admin)',
      'Kontakt (optional · nur für Admin sichtbar)'
    ],
    '邮箱 / GitHub / 微信，绝不在前台公开展示': [
      'Email / GitHub / Handle — strictly private, never shown publicly',
      'メール / GitHub 等（公開ボードには一切表示されません）',
      '이메일 / GitHub 등 — 공개 게시판에 절대 노출되지 않습니다',
      '信箱 / GitHub / 微信，絕不在前台公開展示',
      'Email / GitHub — nunca se muestra públicamente',
      'E-mail / GitHub — jamais affiché publiquement',
      'E-Mail / GitHub – wird niemals öffentlich angezeigt'
    ],
    '简要标题（选填）': ['Short Title (optional)', '件名・タイトル（任意）', '간단한 제목 (선택)', '簡要標題（選填）', 'Título breve (opcional)', 'Titre court (optionnel)', 'Kurztitel (optional)'],
    '一句话概括建议主题，留空将自动提取正文首句': [
      'Brief summary; auto-filled from your first line if left blank',
      '一言で要約（空欄時は本文の1行目から自動抽出）',
      '한 줄 요약 (비워두면 본문 첫 줄에서 자동 추출)',
      '一句話概括建議主題，留空將自動提取正文首句',
      'Resumen breve; se genera de la primera línea si queda vacío',
      'Résumé court ; extrait de la première ligne si laissé vide',
      'Kurze Zusammenfassung; wird bei Leerfeld automatisch erzeugt'
    ],
    '详细建议或问题描述 *': [
      'Detailed Suggestion or Issue Description *',
      '提案内容・不具合の詳細 *',
      '상세 제안 또는 문제 설명 *',
      '詳細建議或問題描述 *',
      'Descripción detallada de la sugerencia o problema *',
      'Description détaillée de la suggestion ou du problème *',
      'Detaillierter Vorschlag oder Problembeschreibung *'
    ],
    '请描述您希望增加的功能场景、遇到的错误提示码（如 [FILE_TOO_LARGE]）或改进想法...': [
      'Describe your feature idea, use case, or any error code encountered (e.g. [FILE_TOO_LARGE])...',
      '追加してほしい機能、利用シーン、発生したエラーコード（例：[FILE_TOO_LARGE]）などを記入してください...',
      '원하는 기능 시나리오, 발생한 오류 코드(예: [FILE_TOO_LARGE]) 또는 개선 아이디어를 작성해 주세요...',
      '請描述您希望增加的功能場景、遇到的錯誤提示碼（如 [FILE_TOO_LARGE]）或改進想法...',
      'Describe la función deseada, caso de uso o código de error (ej. [FILE_TOO_LARGE])...',
      'Décrivez votre idée, cas d’usage ou code d’erreur rencontré (ex. [FILE_TOO_LARGE])...',
      'Beschreiben Sie Ihren Funktionswunsch, Anwendungsfall oder Fehlercode (z. B. [FILE_TOO_LARGE])...'
    ],
    '当前站点已开启「先审后发」防垃圾保护：提交后您可立即在本机「我的提交」查看管理员回复与采纳进度，审核通过后将展示到公开墙。': [
      'Pre-moderation is enabled to prevent spam: after submitting, you can track admin replies and adoption right here under "My Submissions" before public listing.',
      'スパム防止のため事前承認モードが有効です。投稿後は「自分の投稿」から返信・採用状況をすぐ確認でき、承認後に公開されます。',
      '스팸 방지를 위해 사전 검토 모드가 켜져 있습니다. 제출 후 "내 제출" 탭에서 답변 및 채택 상태를 바로 확인할 수 있으며 승인 후 공개됩니다.',
      '目前站點已開啟「先審後發」防垃圾保護：提交後您可立即在本機「我的提交」查看管理員回覆與採納進度，審核通過後將展示到公開牆。',
      'Moderación previa activa: tras enviar podrás ver el estado y respuesta en «Mis envíos» y se publicará al aprobarse.',
      'Modération préalable activée : suivez la réponse dans « Mes envois » avant publication sur le mur public.',
      'Vorab-Moderation aktiv: Nach dem Absenden sehen Sie Antworten sofort unter „Meine Beiträge“.'
    ],
    '严格隐私保护：您的 IP 与选填联系方式仅后台管理员可见': [
      'Privacy protected: your IP and optional contact are visible only to the administrator',
      'プライバシー保護：IPアドレスと任意連絡先は管理者のみ閲覧可能です',
      '개인정보 보호: IP 주소와 선택 연락처는 관리자에게만 표시됩니다',
      '嚴格隱私保護：您的 IP 與選填聯絡方式僅後台管理員可見',
      'Privacidad protegida: tu IP y contacto opcional solo son visibles para el administrador',
      'Confidentialité garantie : votre IP et contact optionnel ne sont visibles que par l’admin',
      'Datenschutz: Ihre IP und optionale Kontaktdaten sind nur für den Administrator sichtbar'
    ],
    '提交反馈建议': ['Submit Feedback', 'フィードバックを送信', '피드백 제출', '提交回饋建議', 'Enviar sugerencia', 'Envoyer la suggestion', 'Feedback absenden'],
    '全部公开': ['All Public', 'すべて公開', '전체 공개', '全部公開', 'Todas', 'Toutes', 'Alle'],
    '全部分类': ['All Categories', '全カテゴリ', '전체 분류', '全部分類', 'Todas las categorías', 'Toutes catégories', 'Alle Kategorien'],
    '按反馈分类筛选': ['Filter by feedback category', 'カテゴリで絞り込み', '피드백 분류별 필터', '按回饋分類篩選', 'Filtrar por categoría', 'Filtrer par catégorie', 'Nach Kategorie filtern'],
    '搜索建议标题、内容或管理员回复...': [
      'Search titles, content, or admin replies...',
      'タイトル・本文・管理者返信を検索...',
      '제목, 내용 또는 관리자 답변 검색...',
      '搜尋建議標題、內容或管理員回覆...',
      'Buscar títulos, contenido o respuestas...',
      'Rechercher titres, contenus ou réponses...',
      'Titel, Inhalt oder Admin-Antworten suchen...'
    ],
    '刷新': ['Refresh', '更新', '새로고침', '重新整理', 'Actualizar', 'Actualiser', 'Aktualisieren'],
    '正在加载反馈建议列表...': [
      'Loading feedback & suggestions...',
      'フィードバック一覧を読み込み中...',
      '피드백 목록을 불러오는 중...',
      '正在載入回饋建議列表...',
      'Cargando sugerencias...',
      'Chargement des suggestions...',
      'Feedback-Liste wird geladen...'
    ],
    '管理员官方回复': ['Official Admin Reply', '管理者からの公式返信', '관리자 공식 답변', '管理員官方回覆', 'Respuesta oficial del administrador', 'Réponse officielle de l’administrateur', 'Offizielle Admin-Antwort'],
    '本机暂无提交记录': ['No submissions saved on this browser yet', 'このブラウザからの投稿履歴はありません', '이 브라우저에서 제출한 기록이 없습니다', '本機暫無提交記錄', 'Sin envíos guardados en este navegador', 'Aucun envoi enregistré sur ce navigateur', 'Noch keine Beiträge in diesem Browser'],
    '暂无匹配的反馈建议': ['No matching feedback entries', '該当するフィードバックがありません', '일치하는 피드백이 없습니다', '暫無匹配的回饋建議', 'No hay sugerencias coincidentes', 'Aucune suggestion correspondante', 'Keine passenden Einträge gefunden'],
    '可尝试切换筛选标签或清空搜索词': [
      'Try switching filter tabs or clearing your search query',
      'フィルターを切り替えるか検索キーワードをクリアしてください',
      '필터 탭을 변경하거나 검색어를 지워 보세요',
      '可嘗試切換篩選標籤或清空搜尋詞',
      'Prueba a cambiar el filtro o borrar la búsqueda',
      'Essayez de changer de filtre ou d’effacer la recherche',
      'Filter wechseln oder Suchbegriff löschen'
    ],
    '欢迎在上方留下第一条改进建议，优秀点子将被采纳实现！': [
      'Be the first to share an idea above — great suggestions get adopted!',
      '上のフォームから最初の提案を投稿してみましょう！',
      '위 양식에서 첫 번째 개선 제안을 남겨 보세요!',
      '歡迎在上方留下第一條改進建議，優秀點子將被採納實現！',
      '¡Sé el primero en dejar una sugerencia arriba!',
      'Soyez le premier à proposer une idée ci-dessus !',
      'Schreiben Sie oben den ersten Vorschlag!'
    ],
    '上一页': ['Previous', '前へ', '이전', '上一頁', 'Anterior', 'Précédent', 'Zurück'],
    '下一页': ['Next', '次へ', '다음', '下一頁', 'Siguiente', 'Suivant', 'Weiter'],
    '已刷新反馈建议墙': ['Feedback board refreshed', 'フィードバックボードを更新しました', '피드백 게시판을 새로고침했습니다', '已重新整理回饋建議牆', 'Muro de sugerencias actualizado', 'Mur de suggestions actualisé', 'Feedback-Board aktualisiert'],
    '感谢您的反馈建议！已成功发布至公开反馈墙': [
      'Thank you! Your feedback is now live on the public feedback board.',
      'フィードバックありがとうございます！公開ボードに掲載されました。',
      '소중한 피드백 감사합니다! 공개 피드백 게시판에 등록되었습니다.',
      '感謝您的回饋建議！已成功發佈至公開回饋牆',
      '¡Gracias! Tu sugerencia ya está publicada en el muro.',
      'Merci ! Votre suggestion est publiée sur le mur public.',
      'Vielen Dank! Ihr Feedback wurde auf der Pinnwand veröffentlicht.'
    ],
    '感谢您的反馈建议！已提交至管理员后台，审核或回复后将公开展示（您可在本机随时查看处理进度）': [
      'Thank you! Submitted for admin review — you can track replies right here under "My Submissions".',
      'ありがとうございます！管理者に送信されました（「自分の投稿」から進捗を確認できます）。',
      '감사합니다! 관리자 검토 후 공개되며 "내 제출" 탭에서 진행 상황을 확인할 수 있습니다.',
      '感謝您的回饋建議！已提交至管理員後台，審核或回覆後將公開展示（您可在本機隨時查看處理進度）',
      '¡Gracias! Enviado a revisión; puedes seguir el estado en «Mis envíos».',
      'Merci ! Soumis à validation ; suivez l’avancement dans « Mes envois ».',
      'Vielen Dank! Zur Prüfung eingereicht – Status unter „Meine Beiträge“ einsehbar.'
    ],
    '非图片格式请切换至「小文件中转站 (/pan)」上传': [
      'Use File Relay (/pan) to upload non-image files',
      '画像以外のファイルは「ファイル中継 (/pan)」からアップロードしてください',
      '이미지가 아닌 파일은 "파일 릴레이 (/pan)"에서 업로드하세요',
      '非圖片格式請切換至「小檔案中轉站 (/pan)」上傳',
      'Usa el Relé de Archivos (/pan) para subir archivos que no sean imágenes',
      'Utilisez le Relais de fichiers (/pan) pour les fichiers non-images',
      'Nicht-Bilddateien bitte über Datei-Relay (/pan) hochladen'
    ],
    '请移除空文件后重新选择': [
      'Remove empty 0-byte files and select again',
      '0バイトの空ファイルを除外して再選択してください',
      '0바이트 빈 파일을 제외하고 다시 선택하세요',
      '請移除空檔案後重新選擇',
      'Elimina los archivos vacíos de 0 bytes y vuelve a intentarlo',
      'Retirez les fichiers vides de 0 octet et réessayez',
      'Leere 0-Byte-Dateien entfernen und erneut wählen'
    ],
    '请压缩分卷或使用「局域网飞传 (/p2p)」无限制直连传输': [
      'Compress/split the file or use LAN P2P Drop (/p2p) for unlimited direct transfer',
      'ファイルを圧縮・分割するか、容量無制限の「LAN P2P直送 (/p2p)」をご利用ください',
      '파일을 압축/분할하거나 용량 제한 없는 "LAN P2P 직송 (/p2p)"을 이용하세요',
      '請壓縮分卷或使用「區域網路飛傳 (/p2p)」無限制直連傳輸',
      'Comprime el archivo o usa P2P LAN (/p2p) sin límite de tamaño',
      'Compressez le fichier ou utilisez le transfert P2P LAN (/p2p) sans limite',
      'Datei komprimieren oder unbegrenztes LAN-P2P (/p2p) nutzen'
    ],
    '请分批上传，或移除队列中体积较大的文件': [
      'Upload in separate batches or remove large files from the queue',
      '複数回に分けてアップロードするか、大きなファイルをキューから外してください',
      '여러 번 나누어 업로드하거나 대기열에서 큰 파일을 제거하세요',
      '請分批上傳，或移除佇列中體積較大的檔案',
      'Sube en varios lotes o quita archivos grandes de la cola',
      'Envoyez en plusieurs lots ou retirez les gros fichiers',
      'In mehreren Stapeln hochladen oder große Dateien entfernen'
    ],
    '请精简文件大小或分时中转': [
      'Reduce file size or destroy older active items to free per-IP storage quota',
      'ファイルサイズを縮小するか、古い保管アイテムを消去して枠を空けてください',
      '파일 크기를 줄이거나 이전 항목을 먼저 파기해 공간을 확보하세요',
      '請精簡檔案大小或分時中轉',
      'Reduce el tamaño o destruye elementos anteriores para liberar espacio',
      'Réduisez la taille ou détruisez vos anciens éléments pour libérer du quota',
      'Dateigröße reduzieren oder alte Einträge löschen'
    ],
    '更多零散小文件建议先打包为单个压缩包再上传': [
      'Bundle many small files into a single .zip archive before uploading',
      '多数の小ファイルは事前に1つのZIPにまとめてからアップロードしてください',
      '많은 소형 파일은 하나의 ZIP 압축파일로 묶어서 업로드하세요',
      '更多零散小檔案建議先打包為單個壓縮包再上傳',
      'Empaqueta muchos archivos pequeños en un solo .zip antes de subir',
      'Regroupez les petits fichiers dans une archive .zip avant l’envoi',
      'Viele kleine Dateien vorab in ein einzelnes ZIP-Archiv packen'
    ],
    '超长日志或大文本请保存为文件后通过「小文件中转站 (/pan)」上传': [
      'Save long logs or large text as a file and upload via File Relay (/pan)',
      '長文ログや大容量テキストはファイルとして保存し「ファイル中継 (/pan)」で送信してください',
      '긴 로그나 대용량 텍스트는 파일로 저장한 뒤 "파일 릴레이 (/pan)"로 업로드하세요',
      '超長日誌或大文字請儲存為檔案後透過「小檔案中轉站 (/pan)」上傳',
      'Guarda textos largos como archivo y súbelos por Relé de Archivos (/pan)',
      'Enregistrez les longs textes en fichier et envoyez-les via /pan',
      'Lange Texte als Datei speichern und über Datei-Relay (/pan) hochladen'
    ],
    '文件中转站': ['File Relay', 'ファイル中継', '파일 릴레이', '檔案中轉站', 'Relé de Archivos', 'Relais de Fichiers', 'Datei-Relay'],
    '文件临时中转站': ['Temporary File Relay', '一時ファイル中継ステーション', '임시 파일 릴레이 스테이션', '檔案臨時中轉站', 'Estación de Relé de Archivos', 'Station Relais de Fichiers', 'Temporäre Datei-Relay-Station'],
    '不限格式 · 单文件2GB · 批量打包': [
      'Any Format · 2GB/File · Batch ZIP',
      '形式無制限 · 1ファイル2GB · 一括ZIP',
      '형식 무제한 · 단일 2GB · 일괄 ZIP',
      '不限格式 · 單檔2GB · 批次打包',
      'Cualquier formato · 2GB · Lote ZIP',
      'Tout format · 2 Go · Lot ZIP',
      'Alle Formate · 2 GB · Stapel-ZIP'
    ],
    '不限制文件格式类型 · 默认单文件上限 2 GB · 支持多文件与文件夹批量中转及勾选 ZIP 打包': [
      'Unrestricted file types · 2 GB default single-file limit · Multi-file & whole-folder batch upload with selective ZIP download',
      'ファイル形式制限なし · 既定で単一ファイル最大 2 GB · 複数ファイル＆フォルダ一括転送・選択ZIPダウンロード対応',
      '파일 형식 무제한 · 기본 단일 파일 최대 2 GB · 다중 파일 및 폴더 일괄 업로드와 선택 ZIP 다운로드 지원',
      '不限制檔案格式類型 · 預設單檔案上限 2 GB · 支援多檔案與資料夾批次中轉及勾選 ZIP 打包',
      'Sin restricción de formato · Hasta 2 GB por archivo por defecto · Subida por lotes/carpetas y descarga ZIP selectiva',
      'Aucune restriction de format · 2 Go par fichier par défaut · Envoi groupé de fichiers/dossiers et ZIP sélectif',
      'Keine Dateityp-Beschränkung · Standard 2 GB pro Datei · Datei-/Ordner-Batch-Upload & selektiver ZIP-Download'
    ],
    '不限文件格式类型': ['Any File Type', 'ファイル形式無制限', '파일 형식 무제한', '不限檔案格式類型', 'Cualquier tipo de archivo', 'Tout type de fichier', 'Alle Dateitypen'],
    '点击选择或将文件 / 文件夹全屏拖拽至此处': [
      'Click to select or drag & drop files / folders anywhere on screen',
      'クリックして選択、またはファイル / フォルダを画面へドラッグ＆ドロップ',
      '클릭하여 선택하거나 파일 / 폴더를 화면에 드래그 앤 드롭하세요',
      '點擊選擇或將檔案 / 資料夾全螢幕拖曳至此處',
      'Haz clic para elegir o arrastra archivos / carpetas a la pantalla',
      'Cliquez pour choisir ou glissez des fichiers / dossiers sur l’écran',
      'Klicken zum Auswählen oder Dateien / Ordner hierher ziehen'
    ],
    '不限制任何文件格式类型（安装包、镜像、压缩包、音视频、工程文件均可）· 支持多文件与整个文件夹批量上传打包': [
      'All file types accepted (installers, ISOs, archives, media, engineering bundles) · Supports multi-file & whole-folder batch upload',
      'あらゆるファイル形式に対応（インストーラ・ISO・圧縮・動画・設計データ等）· 複数ファイルやフォルダごとの一括アップロード対応',
      '모든 파일 형식 지원(설치 파일, ISO, 압축파일, 미디어, 프로젝트 등) · 다중 파일 및 전체 폴더 일괄 업로드 지원',
      '不限制任何檔案格式類型（安裝包、映像檔、壓縮包、音視訊、工程檔案均可）· 支援多檔案與整個資料夾批次上傳打包',
      'Acepta cualquier formato (instaladores, ISO, archivos comprimidos, vídeo, proyectos) · Subida por lotes y carpetas',
      'Tous formats acceptés (installateurs, ISO, archives, médias, projets) · Envoi groupé de fichiers et dossiers',
      'Alle Dateiformate erlaubt (Installer, ISOs, Archive, Medien, Projekte) · Unterstützt Datei- & Ordner-Stapelupload'
    ],
    '批量选择文件': ['Select Files', 'ファイルを複数選択', '파일 일괄 선택', '批次選擇檔案', 'Elegir archivos', 'Choisir des fichiers', 'Dateien auswählen'],
    '选择整个文件夹批量添加': ['Add Entire Folder', 'フォルダごと一括追加', '폴더 전체 일괄 추가', '選擇整個資料夾批次加入', 'Añadir carpeta completa', 'Ajouter un dossier entier', 'Ganzen Ordner hinzufügen'],
    '继续添加文件': ['Add Files', 'ファイル追加', '파일 추가', '繼續加入檔案', 'Añadir archivos', 'Ajouter fichiers', 'Dateien hinzufügen'],
    '添加文件夹': ['Add Folder', 'フォルダ追加', '폴더 추가', '加入資料夾', 'Añadir carpeta', 'Ajouter dossier', 'Ordner hinzufügen'],
    '批量打包下载所选 (ZIP)': ['Download Selected (ZIP)', '選択分を一括ZIP保存', '선택 파일 일괄 다운로드 (ZIP)', '批次打包下載所選 (ZIP)', 'Descargar seleccionados (ZIP)', 'Télécharger la sélection (ZIP)', 'Auswahl als ZIP herunterladen'],
    '勾选文件': ['Select file', 'ファイルを選択', '파일 선택', '勾選檔案', 'Seleccionar archivo', 'Sélectionner le fichier', 'Datei auswählen'],

    // ================= Chunked Resumable Upload UI & Error Hints =================
    '分片断点续传': ['Chunked Resumable Upload', '分割レジューム転送', '청크 이어받기 업로드', '分片斷點續傳', 'Subida fragmentada reanudable', 'Envoi fragmenté avec reprise', 'Fragmentierter Wiederaufnahme-Upload'],
    '检测到未完成的分片上传任务': [
      'Unfinished Chunked Upload Detected',
      '未完了の分割アップロードを検出しました',
      '완료되지 않은 청크 업로드를 감지했습니다',
      '偵測到未完成的分片上傳任務',
      'Se detectó una subida fragmentada pendiente',
      'Envoi fragmenté inachevé détecté',
      'Unvollständiger fragmentierter Upload erkannt'
    ],
    '重新选择或拖入原文件即可从已保存断点继续续传，无需重头上传': [
      'Re-select or drop the original file(s) to resume directly from the saved byte offset without starting over',
      '元のファイルを再選択またはドロップすると、保存済み位置からそのまま再開できます（最初からやり直す必要はありません）',
      '원본 파일을 다시 선택하거나 드롭하면 처음부터 다시 올릴 필요 없이 저장된 지점부터 이어서 업로드합니다',
      '重新選擇或拖入原檔案即可從已儲存斷點繼續續傳，無需重頭上傳',
      'Vuelve a elegir o arrastrar los archivos originales para reanudar desde el punto guardado sin empezar de cero',
      'Resélectionnez ou glissez les fichiers d’origine pour reprendre à l’octet enregistré sans recommencer',
      'Originaldatei(en) erneut wählen oder hineinziehen, um direkt ab dem gespeicherten Offset fortzufahren'
    ],
    '选择原文件续传': ['Select File(s) to Resume', '元ファイルを選んで再開', '원본 파일 선택하여 이어올리기', '選擇原檔案續傳', 'Elegir archivos y reanudar', 'Choisir fichiers et reprendre', 'Dateien wählen & fortsetzen'],
    '放弃断点': ['Discard', '破棄する', '기록 삭제', '放棄斷點', 'Descartar', 'Abandonner', 'Verwerfen'],
    '已放弃并清理未完成的分片上传记录': [
      'Discarded and cleaned up the unfinished upload session',
      '未完了の分割アップロード記録を破棄・クリーンアップしました',
      '미완료 청크 업로드 기록을 삭제하고 정리했습니다',
      '已放棄並清理未完成的分片上傳記錄',
      'Se descartó y limpió la sesión de subida incompleta',
      'Session d’envoi inachevée abandonnée et nettoyée',
      'Unvollständige Upload-Sitzung verworfen und bereinigt'
    ],
    '分片断点续传已启用': ['Resumable Upload Active', '分割レジューム有効', '청크 이어올리기 활성화됨', '分片斷點續傳已啟用', 'Subida reanudable activa', 'Reprise sur coupure active', 'Wiederaufnahme-Upload aktiv'],
    '正在初始化分片续传会话...': [
      'Initializing resumable upload session...',
      '分割レジュームセッションを初期化中...',
      '청크 이어올리기 세션 초기화 중...',
      '正在初始化分片續傳工作階段...',
      'Inicializando sesión de subida reanudable...',
      'Initialisation de la session d’envoi avec reprise...',
      'Wiederaufnahme-Uploadsitzung wird initialisiert...'
    ],
    '弱网断线将自动从已落盘字节断点重连': [
      'Auto-reconnects from the exact saved byte offset if weak network drops',
      '回線切断時も保存済みバイト位置から自動再接続します',
      '불안정한 네트워크 끊김 시 저장된 바이트 지점부터 자동 재연결됩니다',
      '弱網斷線將自動從已落盤位元組斷點重連',
      'Se reconecta automáticamente desde el byte guardado ante cortes de red',
      'Reconnexion automatique à l’octet enregistré en cas de coupure réseau',
      'Verbindet bei Netzabbruch automatisch ab dem gespeicherten Byte-Offset neu'
    ],
    '暂停上传': ['Pause', '一時停止', '일시정지', '暫停上傳', 'Pausar', 'Pause', 'Pausieren'],
    '继续续传': ['Resume', '再開する', '이어올리기', '繼續續傳', 'Reanudar', 'Reprendre', 'Fortsetzen'],
    '取消上传': ['Cancel', '中止', '업로드 취소', '取消上傳', 'Cancelar', 'Annuler', 'Abbrechen'],
    '已取消上传并清理云端分片暂存': [
      'Upload cancelled and server staging chunks cleaned up',
      'アップロードを中止し、サーバーの一時チャンクを消去しました',
      '업로드를 취소하고 서버 임시 청크를 정리했습니다',
      '已取消上傳並清理雲端分片暫存',
      'Subida cancelada y fragmentos temporales eliminados',
      'Envoi annulé et fragments temporaires nettoyés',
      'Upload abgebrochen und temporäre Server-Fragmente gelöscht'
    ],
    '上传进行中，请先暂停或取消当前任务后再修改队列': [
      'Upload is active — cancel the current task before modifying the file queue',
      'アップロード進行中です。キューを変更するには現在のタスクを中止してください',
      '업로드가 진행 중입니다. 대기열을 수정하려면 먼저 현재 작업을 취소하세요',
      '上傳進行中，請先取消目前任務後再修改佇列',
      'Subida en curso: cancela la tarea actual antes de modificar la cola',
      'Envoi en cours : annulez la tâche actuelle avant de modifier la file',
      'Upload läuft: Bitte aktuelle Aufgabe abbrechen, bevor die Warteschlange geändert wird'
    ],
    '分片传输完成，正在校验 SHA-256 并生成提取码...': [
      'All chunks transferred — verifying SHA-256 & issuing 4-digit PIN...',
      '全チャンク転送完了 · SHA-256 検証と 4桁コードを発行中...',
      '모든 청크 전송 완료 · SHA-256 검증 및 4자리 추출 코드 발급 중...',
      '分片傳輸完成，正在校驗 SHA-256 並產生提取碼...',
      'Fragmentos completados — verificando SHA-256 y generando PIN de 4 dígitos...',
      'Fragments transférés — vérification SHA-256 et génération du PIN à 4 chiffres...',
      'Alle Fragmente übertragen — SHA-256 wird geprüft & 4-stellige PIN erstellt...'
    ],
    '网络已恢复，点击「继续续传」即可从断点继续': [
      'Network restored — click "Resume" to continue from saved progress',
      'ネットワークが復旧しました。「再開する」を押すと続きから転送します',
      '네트워크가 복구되었습니다. "이어올리기"를 클릭하면 중단 지점부터 계속됩니다',
      '網路已恢復，點擊「繼續續傳」即可從斷點繼續',
      'Red restablecida: pulsa "Reanudar" para continuar desde el punto guardado',
      'Réseau rétabli : cliquez sur « Reprendre » pour continuer depuis le point sauvegardé',
      'Netzwerk wiederhergestellt — auf „Fortsetzen“ klicken, um weiterzuladen'
    ],
    '网络连接中断，分片断点已保留，重新点击上传即可继续续传': [
      'Connection interrupted — progress is saved; click Upload again to resume',
      '通信が中断されましたが進捗は保存されています。再度アップロードを押すと再開します',
      '네트워크가 끊겼지만 진행 상태가 저장되었습니다. 업로드를 다시 누르면 이어집니다',
      '網路連線中斷，分片斷點已保留，重新點擊上傳即可繼續續傳',
      'Conexión interrumpida: progreso guardado, pulsa Subir para reanudar',
      'Connexion interrompue : progression sauvegardée, recliquez sur Envoyer pour reprendre',
      'Verbindung unterbrochen — Fortschritt gespeichert, erneut auf Upload klicken zum Fortsetzen'
    ],
    '上传初始化失败': ['Failed to initialize upload', 'アップロード初期化に失敗しました', '업로드 초기화 실패', '上傳初始化失敗', 'Error al inicializar la subida', 'Échec de l’initialisation de l’envoi', 'Upload-Initialisierung fehlgeschlagen'],
    '合并提交失败': ['Failed to finalize upload', 'アップロード完了処理に失敗しました', '업로드 병합 완료 실패', '合併提交失敗', 'Error al finalizar la subida', 'Échec de la finalisation de l’envoi', 'Upload-Abschluss fehlgeschlagen'],
    '分片上传会话不存在、已过期或已清理': [
      'Upload session not found, expired, or cleaned up',
      '分割アップロードセッションが存在しないか期限切れです',
      '청크 업로드 세션이 없거나 만료되어 정리되었습니다',
      '分片上傳工作階段不存在、已過期或已清理',
      'La sesión de subida no existe, expiró o fue limpiada',
      'Session d’envoi introuvable, expirée ou nettoyée',
      'Upload-Sitzung nicht gefunden, abgelaufen oder bereinigt'
    ],
    '分片会话可能已超时清理或已取消，请重新发起上传会话': [
      'The upload session expired or was cancelled; please start a new upload',
      'セッションがタイムアウトまたは中止されたため、再度アップロードを開始してください',
      '세션이 만료되었거나 취소되었습니다. 새로 업로드를 시작해 주세요',
      '分片工作階段可能已逾時清理或已取消，請重新發起上傳',
      'La sesión expiró o fue cancelada; inicia una nueva subida',
      'La session a expiré ou a été annulée ; veuillez relancer l’envoi',
      'Die Sitzung ist abgelaufen oder wurde abgebrochen; bitte neu starten'
    ],
    '分片上传会话凭证无效或缺失': [
      'Invalid or missing upload session token',
      '分割アップロードセッションのトークンが無効または不足しています',
      '청크 업로드 세션 토큰이 없거나 유효하지 않습니다',
      '分片上傳工作階段憑證無效或缺失',
      'Token de sesión de subida inválido o ausente',
      'Jeton de session d’envoi invalide ou manquant',
      'Ungültiges oder fehlendes Upload-Sitzungstoken'
    ],
    '分片 SHA-256 校验不一致，数据在弱网传输中受损': [
      'Chunk SHA-256 mismatch — data corrupted in transit',
      'チャンクの SHA-256 が一致しません（通信中に破損しました）',
      '청크 SHA-256 검증 불일치 (전송 중 데이터 손상)',
      '分片 SHA-256 校驗不一致，資料在弱網傳輸中受損',
      'El SHA-256 del fragmento no coincide (datos dañados en tránsito)',
      'Somme SHA-256 du fragment incorrecte (données altérées pendant le transfert)',
      'Fragment-SHA-256 stimmt nicht überein (Daten bei Übertragung beschädigt)'
    ],
    '当前分片在弱网传输中受损，服务端已回滚该分片，请重新发送当前分片': [
      'Chunk corrupted in transit and rolled back; please retry this chunk',
      'チャンクが破損したためロールバックされました。再送してください',
      '전송 중 손상된 청크가 롤백되었습니다. 해당 청크를 다시 전송하세요',
      '目前分片在弱網傳輸中受損，伺服器端已回滾該分片，請重送該分片',
      'Fragmento dañado revertido por el servidor; reintenta este fragmento',
      'Fragment altéré annulé par le serveur ; veuillez renvoyer ce fragment',
      'Beschädigtes Fragment wurde zurückgesetzt; bitte Fragment erneut senden'
    ],
    '已上传的字节已安全落盘，网络恢复后直接从 received_bytes 偏移处续传即可': [
      'Received bytes are safely saved on disk; resume directly from received_bytes once online',
      '受信済みバイトは保存されています。回線復旧後にそのまま再開できます',
      '수신된 바이트가 안전하게 저장되었습니다. 연결 복구 후 바로 이어올릴 수 있습니다',
      '已上傳的位元組已安全落盤，網路恢復後直接從斷點處續傳即可',
      'Los bytes recibidos están guardados; reanuda desde el punto guardado al volver la red',
      'Les octets reçus sont sauvegardés ; reprenez dès le retour du réseau',
      'Empfangene Bytes sind gespeichert; nach Netzrückkehr direkt ab Offset fortsetzen'
    ],
    '当前 IP 同时存在过多未完成的分片上传任务，请继续完成或取消旧任务后再试': [
      'Too many unfinished upload sessions from this IP; finish or cancel existing sessions first',
      '同一IPの未完了アップロードが多すぎます。既存タスクを完了または破棄してください',
      '현재 IP에 미완료 업로드 세션이 너무 많습니다. 기존 작업을 완료하거나 취소하세요',
      '目前 IP 同時存在過多未完成的分片上傳任務，請先完成或取消舊任務',
      'Demasiadas subidas pendientes desde esta IP; completa o cancela las anteriores',
      'Trop d’envois inachevés depuis cette IP ; terminez ou annulez les précédents',
      'Zu viele offene Upload-Sitzungen von dieser IP; alte Sitzungen abschließen oder abbrechen'
    ],

    // ================= 3-Day / 7-Day TTL, Light/Dark Theme Toggle & Browser Locale Auto-Follow =================
    '3 天': ['3 Days', '3 日間', '3일', '3 天', '3 días', '3 jours', '3 Tage'],
    '7 天': ['7 Days', '7 日間', '7일', '7 天', '7 días', '7 jours', '7 Tage'],
    '3 天后销毁': ['Destroy after 3 days', '3 日後に消去', '3일 후 파기', '3 天後銷毀', 'Destruir tras 3 días', 'Détruire après 3 jours', 'Nach 3 Tagen löschen'],
    '7 天后销毁': ['Destroy after 7 days', '7 日後に消去', '7일 후 파기', '7 天後銷毀', 'Destruir tras 7 días', 'Détruire après 7 jours', 'Nach 7 Tagen löschen'],
    '切换为深色模式': ['Switch to Dark Mode', 'ダークモードに切替', '다크 모드로 전환', '切換為深色模式', 'Cambiar a modo oscuro', 'Passer en mode sombre', 'Zum Dunkelmodus wechseln'],
    '切换为浅色模式': ['Switch to Light Mode', 'ライトモードに切替', '라이트 모드로 전환', '切換為淺色模式', 'Cambiar a modo claro', 'Passer en mode clair', 'Zum Hellmodus wechseln'],
    '切换深色模式': ['Switch to Dark Mode', 'ダークモードに切替', '다크 모드로 전환', '切換深色模式', 'Modo oscuro', 'Mode sombre', 'Dunkelmodus'],
    '切换深色或浅色主题': [
      'Toggle light or dark theme',
      'ライト / ダークテーマを切替',
      '라이트 / 다크 테마 전환',
      '切換深色或淺色主題',
      'Alternar tema claro u oscuro',
      'Basculer le thème clair ou sombre',
      'Helles oder dunkles Design umschalten'
    ],
    '跟随浏览器语言': ['Follow Browser', 'ブラウザ言語に追従', '브라우저 언어 따르기', '跟隨瀏覽器語言', 'Idioma del navegador', 'Langue du navigateur', 'Browsersprache'],

    // ================= P2P Smart QR Auto-Pairing & Batch Confirm-to-Receive =================
    '正在与扫码设备自动配对连接...': [
      'Auto-pairing with scanned device...',
      'スキャンした端末と自動ペアリング中...',
      '스캔한 기기와 자동 페어링 연결 중...',
      '正在與掃碼裝置自動配對連線...',
      'Emparejando automáticamente con el dispositivo escaneado...',
      'Appairage automatique avec l’appareil scanné...',
      'Automatische Kopplung mit gescanntem Gerät...'
    ],
    '有待确认接收的文件': [
      'Incoming files awaiting confirmation',
      '受信確認待ちのファイルがあります',
      '수신 확인 대기 중인 파일이 있습니다',
      '有待確認接收的檔案',
      'Archivos entrantes pendientes de confirmación',
      'Fichiers entrants en attente de confirmation',
      'Eingehende Dateien warten auf Bestätigung'
    ],
    '全部接收': ['Accept All', 'すべて受信', '모두 수락', '全部接收', 'Aceptar todo', 'Tout accepter', 'Alle annehmen'],
    '全部拒绝': ['Decline All', 'すべて拒否', '모두 거절', '全部拒絕', 'Rechazar todo', 'Tout refuser', 'Alle ablehnen'],
    '查看会话': ['View Chat', 'チャットを表示', '대화 보기', '查看會話', 'Ver sesión', 'Voir session', 'Chat anzeigen'],
    '查看全部会话与群发广播': [
      'View all chats & broadcast to all peers',
      '全チャット表示＆接続端末へ一括送信',
      '모든 대화 보기 및 전체 기기 브로드캐스트',
      '查看全部會話與群發廣播',
      'Ver todos los chats y difundir a todos',
      'Voir toutes les sessions et diffuser à tous',
      'Alle Chats anzeigen & an alle senden'
    ],
    '扫码一键自动配对': [
      'QR Code Instant Auto-Pairing',
      'QRコード自動ペアリング',
      'QR 코드 즉시 자동 페어링',
      '掃碼一鍵自動配對',
      'Emparejamiento automático por QR',
      'Appairage automatique par code QR',
      'Automatische QR-Kopplung'
    ],
    '我的配对码': ['My QR Code', '自分のQRコード', '내 페어링 QR', '我的配對碼', 'Mi código QR', 'Mon code QR', 'Mein QR-Code'],
    '扫一扫连对方': ['Scan Peer QR', 'QRをスキャン', '상대방 QR 스캔', '掃一掃連對方', 'Escanear QR', 'Scanner un QR', 'QR scannen'],
    '扫码访问地址：': ['LAN Address:', 'スキャン接続先：', '스캔 접속 주소:', '掃碼造訪位址：', 'Dirección LAN:', 'Adresse LAN :', 'LAN-Adresse:'],
    'P2P 自动配对二维码': ['P2P Auto-Pairing QR Code', 'P2P自動ペアリングQR', 'P2P 자동 페어링 QR 코드', 'P2P 自動配對二維碼', 'Código QR de emparejamiento P2P', 'Code QR d’appairage P2P', 'P2P-Pairing-QR-Code'],
    '配对 ID:': ['Pairing ID:', 'ペアリングID:', '페어링 ID:', '配對 ID:', 'ID de par:', 'ID d’appairage :', 'Pairing-ID:'],
    '等待对方扫码... 扫码后将自动配对并进入会话': [
      'Waiting for scan... Auto-pairs and opens session immediately upon scan',
      'スキャン待機中... 読み取ると自動でペアリングしチャットへ移動します',
      '스캔 대기 중... 스캔 즉시 자동 페어링되어 대화창으로 이동합니다',
      '等待對方掃碼... 掃碼後將自動配對並進入會話',
      'Esperando escaneo... Se emparejará y abrirá el chat automáticamente',
      'En attente de scan... Appairage et ouverture automatiques dès le scan',
      'Warte auf Scan... Koppelt und öffnet den Chat automatisch nach dem Scan'
    ],
    '复制直连配对链接': [
      'Copy Direct Auto-Pair Link',
      '直結自動ペアリングURLをコピー',
      '자동 페어링 직결 링크 복사',
      '複製直連配對連結',
      'Copiar enlace de auto-emparejamiento',
      'Copier le lien d’appairage direct',
      'Direkten Auto-Pairing-Link kopieren'
    ],
    '对准另一台设备的配对二维码，识别成功后将自动完成配对': [
      'Point at the other device’s pairing QR code to auto-pair immediately',
      '相手端末のペアリングQRを映すと自動で接続されます',
      '다른 기기의 페어링 QR 코드를 비추면 자동으로 연결됩니다',
      '對準另一台裝置的配對二維碼，識別成功後將自動完成配對',
      'Apunta al código QR del otro dispositivo para emparejar al instante',
      'Visez le code QR de l’autre appareil pour un appairage automatique',
      'Auf den QR-Code des anderen Geräts richten, um automatisch zu koppeln'
    ],
    '点击下方按钮开启摄像头扫码，或拍摄/选择二维码图片': [
      'Start camera scanner below, or capture / pick a QR code image',
      '下のボタンでカメラを起動するか、QR画像を選択してください',
      '아래 버튼으로 카메라 스캔을 시작하거나 QR 이미지를 선택하세요',
      '點擊下方按鈕開啟攝影機掃碼，或拍攝/選擇二維碼圖片',
      'Inicia la cámara abajo o selecciona una imagen con el código QR',
      'Activez la caméra ci-dessous ou choisissez une image de code QR',
      'Kamera unten starten oder ein QR-Code-Bild aufnehmen/auswählen'
    ],
    '启动摄像头扫码': ['Start Camera Scan', 'カメラでスキャン', '카메라 스캔 시작', '啟動攝影機掃碼', 'Iniciar cámara', 'Démarrer la caméra', 'Kamera-Scan starten'],
    '停止摄像头': ['Stop Camera', 'カメラを停止', '카메라 중지', '停止攝影機', 'Detener cámara', 'Arrêter la caméra', 'Kamera stoppen'],
    '拍照 / 选图识别': ['Scan QR Image', '画像から認識', '사진 / 이미지 인식', '拍照 / 選圖識別', 'Imagen QR', 'Image QR', 'QR-Bild scannen'],
    '粘贴配对链接或输入对方 6 位 ID': [
      'Paste pairing URL or enter 6-digit ID',
      'ペアリングURLを貼付または6桁IDを入力',
      '페어링 링크 붙여넣기 또는 6자리 ID 입력',
      '貼上配對連結或輸入對方 6 位 ID',
      'Pega el enlace o introduce el ID de 6 dígitos',
      'Collez le lien ou saisissez l’ID à 6 chiffres',
      'Pairing-Link einfügen oder 6-stellige ID eingeben'
    ],
    '立即配对': ['Pair Now', '今すぐ接続', '즉시 페어링', '立即配對', 'Emparejar', 'Appairer', 'Jetzt koppeln'],
    '当前浏览器暂不支持页内摄像头解码，请直接用手机系统相机扫码，或在下方输入对方 6 位 ID': [
      'In-page QR decoding is unavailable in this browser; scan with your phone’s system camera or enter the 6-digit ID below',
      'このブラウザはページ内QR認識に未対応です。標準カメラアプリでスキャンするか下に6桁IDを入力してください',
      '현재 브라우저는 페이지 내 QR 스캔을 지원하지 않습니다. 기본 카메라 앱으로 스캔하거나 아래에 6자리 ID를 입력하세요',
      '目前瀏覽器暫不支援頁內攝影機解碼，請直接用手機系統相機掃碼，或在下方輸入對方 6 位 ID',
      'Este navegador no admite escaneo QR integrado; usa la cámara del teléfono o ingresa el ID de 6 dígitos abajo',
      'Ce navigateur ne prend pas en charge le scan QR intégré ; utilisez l’appareil photo du téléphone ou l’ID à 6 chiffres',
      'In-Page-QR-Scan wird hier nicht unterstützt; bitte Systemkamera nutzen oder unten 6-stellige ID eingeben'
    ],
    '未在二维码中识别到有效的 6 位配对 ID': [
      'No valid 6-digit pairing ID found in QR code',
      'QRコードから有効な6桁ペアリングIDを検出できませんでした',
      'QR 코드에서 유효한 6자리 페어링 ID를 찾지 못했습니다',
      '未在二維碼中識別到有效的 6 位配對 ID',
      'No se encontró un ID válido de 6 dígitos en el QR',
      'Aucun ID d’appairage à 6 chiffres valide trouvé dans le QR',
      'Keine gültige 6-stellige Pairing-ID im QR-Code gefunden'
    ],
    '不能扫描本机自己的配对二维码': [
      'Cannot scan your own device’s pairing QR code',
      '自分自身のペアリングQRコードはスキャンできません',
      '현재 기기 자신의 페어링 QR 코드는 스캔할 수 없습니다',
      '不能掃描本機自己的配對二維碼',
      'No puedes escanear tu propio código QR',
      'Impossible de scanner votre propre code QR',
      'Eigener Pairing-QR-Code kann nicht gescannt werden'
    ],
    '当前浏览器不支持页内扫码，请使用手机系统相机扫码或直接输入 6 位 ID': [
      'In-page scanning is not supported here; use your phone camera or enter the 6-digit ID',
      'ページ内スキャン非対応です。スマホの標準カメラまたは6桁IDをご利用ください',
      '페이지 내 스캔을 지원하지 않습니다. 기본 카메라 앱이나 6자리 ID를 사용하세요',
      '目前瀏覽器不支援頁內掃碼，請使用手機系統相機掃碼或直接輸入 6 位 ID',
      'Escaneo integrado no compatible; usa la cámara del sistema o el ID de 6 dígitos',
      'Scan intégré non pris en charge ; utilisez la caméra système ou l’ID à 6 chiffres',
      'In-Page-Scan nicht unterstützt; bitte Systemkamera oder 6-stellige ID nutzen'
    ],
    '当前环境无法访问摄像头（需 HTTPS 或本地安全上下文），请使用系统相机扫码': [
      'Camera requires HTTPS or localhost; please scan with your phone’s system camera app',
      'カメラ利用にはHTTPSまたはlocalhostが必要です。スマホの標準カメラでスキャンしてください',
      '카메라 접근에는 HTTPS 또는 localhost가 필요합니다. 휴대폰 기본 카메라로 스캔하세요',
      '目前環境無法存取攝影機（需 HTTPS 或本機安全內容），請使用系統相機掃碼',
      'La cámara requiere HTTPS o localhost; escanea con la cámara del sistema',
      'La caméra nécessite HTTPS ou localhost ; scannez avec l’appareil photo du téléphone',
      'Kamerazugriff erfordert HTTPS oder localhost; bitte Systemkamera verwenden'
    ],
    '当前浏览器不支持二维码硬件识别，请使用手机系统相机直接扫码': [
      'QR hardware decoding unavailable; please scan directly with your phone camera',
      'QRデコード非対応のため、スマホのカメラで直接スキャンしてください',
      'QR 하드웨어 인식을 지원하지 않습니다. 휴대폰 기본 카메라로 스캔하세요',
      '目前瀏覽器不支援二維碼硬體識別，請使用手機系統相機直接掃碼',
      'Decodificación QR no disponible; escanea directamente con la cámara del móvil',
      'Décodage QR indisponible ; scannez directement avec l’appareil photo du mobile',
      'QR-Erkennung nicht verfügbar; bitte direkt mit der Smartphone-Kamera scannen'
    ],
    '无法启动摄像头，请检查摄像头权限或直接使用系统相机扫码': [
      'Unable to start camera; check camera permissions or use your phone’s camera app',
      'カメラを起動できません。権限を確認するか標準カメラでスキャンしてください',
      '카메라를 시작할 수 없습니다. 권한을 확인하거나 기본 카메라 앱을 사용하세요',
      '無法啟動攝影機，請檢查權限或直接使用系統相機掃碼',
      'No se pudo iniciar la cámara; revisa los permisos o usa la cámara del sistema',
      'Impossible de démarrer la caméra ; vérifiez les permissions ou utilisez l’appareil photo',
      'Kamera konnte nicht gestartet werden; Berechtigung prüfen oder Systemkamera nutzen'
    ],
    '当前浏览器暂不支持图片二维码识别，请使用手机相机扫码或输入 6 位 ID': [
      'Image QR decoding is not supported in this browser; use your phone camera or enter the 6-digit ID',
      'このブラウザは画像QR認識に未対応です。カメラでスキャンするか6桁IDを入力してください',
      '이 브라우저는 이미지 QR 인식을 지원하지 않습니다. 카메라 스캔 또는 6자리 ID를 입력하세요',
      '目前瀏覽器暫不支援圖片二維碼識別，請使用手機相機掃碼或輸入 6 位 ID',
      'Reconocimiento QR en imagen no compatible; usa la cámara o el ID de 6 dígitos',
      'Lecture QR sur image non prise en charge ; utilisez la caméra ou l’ID à 6 chiffres',
      'QR-Bilderkennung wird hier nicht unterstützt; Kamera oder 6-stellige ID verwenden'
    ],
    '图片中未识别到有效配对二维码，请重试或输入 6 位 ID': [
      'No valid pairing QR code detected in image; retry or enter the 6-digit ID',
      '画像からペアリングQRを検出できませんでした。再試行するか6桁IDを入力してください',
      '이미지에서 유효한 페어링 QR을 찾지 못했습니다. 다시 시도하거나 6자리 ID를 입력하세요',
      '圖片中未識別到有效配對二維碼，請重試或輸入 6 位 ID',
      'No se detectó un QR válido en la imagen; reintenta o escribe el ID de 6 dígitos',
      'Aucun QR d’appairage détecté dans l’image ; réessayez ou entrez l’ID à 6 chiffres',
      'Kein gültiger Pairing-QR im Bild erkannt; erneut versuchen oder 6-stellige ID eingeben'
    ],
    '二维码图片解析失败，请直接输入对方 6 位 ID': [
      'Failed to parse QR image; please enter the peer’s 6-digit ID directly',
      'QR画像の解析に失敗しました。6桁IDを直接入力してください',
      'QR 이미지 분석 실패. 상대방의 6자리 ID를 직접 입력하세요',
      '二維碼圖片解析失敗，請直接輸入對方 6 位 ID',
      'Error al analizar la imagen QR; introduce el ID de 6 dígitos',
      'Échec de lecture de l’image QR ; saisissez directement l’ID à 6 chiffres',
      'QR-Bild konnte nicht gelesen werden; bitte 6-stellige ID direkt eingeben'
    ],
    '已自动切换至该设备会话': [
      'Switched to this device’s chat session',
      'この端末のチャットへ自動切替しました',
      '해당 기기의 대화창으로 자동 전환되었습니다',
      '已自動切換至該裝置會話',
      'Cambiado a la sesión de este dispositivo',
      'Basculé vers la session de cet appareil',
      'Zur Sitzung dieses Geräts gewechselt'
    ],
    '已切换至该设备的会话': [
      'Switched to this device’s session',
      'この端末のセッションに切り替えました',
      '해당 기기의 세션으로 전환되었습니다',
      '已切換至該裝置的會話',
      'Cambiado a la sesión del dispositivo',
      'Basculé vers la session de l’appareil',
      'Zur Gerätesitzung gewechselt'
    ],
    '已取消自动配对': [
      'Auto-pairing cancelled',
      '自動ペアリングをキャンセルしました',
      '자동 페어링이 취소되었습니다',
      '已取消自動配對',
      'Auto-emparejamiento cancelado',
      'Appairage automatique annulé',
      'Automatische Kopplung abgebrochen'
    ],
    '请先连接至少一台设备（扫码配对、点击左侧同网设备或输入对方 6 位 ID）': [
      'Connect at least one device first (scan QR, click a nearby LAN peer, or enter a 6-digit ID)',
      '先に端末を接続してください（QRスキャン・同一LAN端末クリック・6桁ID入力）',
      '먼저 기기를 연결하세요 (QR 페어링, 왼쪽 동일 네트워크 기기 클릭 또는 6자리 ID 입력)',
      '請先連線至少一台裝置（掃碼配對、點擊左側同網裝置或輸入對方 6 位 ID）',
      'Conecta primero un dispositivo (escanear QR, clic en LAN cercana o ID de 6 dígitos)',
      'Connectez d’abord un appareil (scan QR, appareil LAN à gauche ou ID à 6 chiffres)',
      'Bitte zuerst ein Gerät verbinden (QR scannen, LAN-Gerät anklicken oder 6-stellige ID eingeben)'
    ],
    '直连配对链接已复制，发给对方打开即自动配对': [
      'Direct auto-pairing URL copied — open it on the other device to pair automatically',
      '自動ペアリングURLをコピーしました。相手端末で開くと自動接続されます',
      '자동 페어링 링크가 복사되었습니다. 상대 기기에서 열면 즉시 자동 연결됩니다',
      '直連配對連結已複製，傳給對方開啟即自動配對',
      'Enlace copiado; ábrelo en el otro dispositivo para emparejar automáticamente',
      'Lien copié ; ouvrez-le sur l’autre appareil pour un appairage automatique',
      'Auto-Pairing-Link kopiert – auf dem anderen Gerät öffnen zum automatischen Koppeln'
    ],
    '直连配对链接已复制，打开即可自动配对': [
      'Direct auto-pairing URL copied — open it to pair automatically',
      '自動ペアリングURLをコピーしました。開くだけで自動接続されます',
      '자동 페어링 링크 복사됨 — 열기만 하면 자동으로 페어링됩니다',
      '直連配對連結已複製，開啟即可自動配對',
      'Enlace copiado; ábrelo para emparejar automáticamente',
      'Lien copié ; ouvrez-le pour appairer automatiquement',
      'Link kopiert – zum automatischen Koppeln öffnen'
    ],
    '请输入有效的 6 位配对 ID 或直连配对链接': [
      'Please enter a valid 6-digit pairing ID or direct pairing URL',
      '有効な6桁ペアリングIDまたは直結リンクを入力してください',
      '유효한 6자리 페어링 ID 또는 직결 링크를 입력하세요',
      '請輸入有效的 6 位配對 ID 或直連配對連結',
      'Introduce un ID válido de 6 dígitos o un enlace de emparejamiento',
      'Saisissez un ID à 6 chiffres valide ou un lien d’appairage direct',
      'Bitte gültige 6-stellige Pairing-ID oder direkten Link eingeben'
    ],

    // ================= P2P Refresh-Persistent Pairing & 1-on-1 Direct Send =================
    '切换群发': ['Switch to Broadcast', '一括送信に切替', '전체 전송으로 전환', '切換群發', 'Cambiar a difusión', 'Passer en diffusion', 'Auf Rundsendung wechseln'],
    '内置本地信令与同网自动发现，页面刷新自动保持配对，文件与文字': [
      'Built-in local signaling & LAN discovery — pairings persist across page refreshes, and files/messages ',
      'ローカルシグナリング＆同一LAN自動検出内蔵（ページ更新でもペアリング維持）。ファイルとテキストは',
      '로컬 시그널링 및 동일 네트워크 자동 탐색 내장 — 새로고침해도 페어링이 유지되며 파일과 텍스트는 ',
      '內建本機信令與同網自動發現，頁面重新整理自動保持配對，檔案與文字',
      'Señalización local y detección LAN integradas: el emparejamiento persiste al recargar y los datos ',
      'Signalisation locale et découverte LAN : l’appairage survit au rechargement et vos fichiers ',
      'Lokale Signalisierung & LAN-Erkennung — Kopplung bleibt beim Neuladen erhalten, Dateien & Texte '
    ],
    '1. 同网直连与单独发送：': [
      '1. LAN Direct & 1-on-1 Send: ',
      '1. 同一LAN直結＆個別送信：',
      '1. 동일 네트워크 직결 및 개별 전송: ',
      '1. 同網直連與單獨傳送：',
      '1. Conexión LAN y envío individual: ',
      '1. Connexion LAN et envoi individuel : ',
      '1. LAN-Direkt & Einzelversand: '
    ],
    '左侧点击具体设备即可进入': [
      'Click any peer on the left to enter ',
      '左側の端末をクリックすると',
      '왼쪽에서 특정 기기를 클릭하면 ',
      '左側點擊具體裝置即可進入',
      'Haz clic en un dispositivo a la izquierda para ',
      'Cliquez sur un appareil à gauche pour passer en ',
      'Gerät links anklicken für '
    ],
    '单独发送': ['1-on-1 Direct', '個別送信', '개별 전송', '單獨傳送', 'Envío individual', 'Envoi direct', 'Einzelversand'],
    '，或直接点击设备右侧「发文件」定向投递。': [
      ', or click “Send File” next to a device for direct delivery.',
      'に切り替わり、右側の「ファイル送信」で直接送れます。',
      ' 모드로 전환되며, 기기 오른쪽의 「파일 전송」으로 바로 보낼 수 있습니다.',
      '，或直接點擊裝置右側「發檔案」定向投遞。',
      ', o pulsa «Enviar archivo» junto al dispositivo.',
      ', ou cliquez sur « Envoyer » à côté de l’appareil.',
      ', oder rechts auf „Datei senden“ klicken.'
    ],
    '支持发送文字、': [
      'Send text messages, ',
      'テキスト送信、',
      '텍스트 메시지, ',
      '支援傳送文字、',
      'Envía texto, ',
      'Envoyez du texte, ',
      'Text senden, '
    ],
    '，或按': [', or press ', '、または ', ', 또는 ', '，或按', ', o pulsa ', ', ou appuyez sur ', ', oder mit '],
    '已切换至该设备的单独发送会话': [
      'Switched to 1-on-1 direct session with this device',
      'この端末との個別送信セッションに切り替えました',
      '이 기기와의 1:1 개별 전송 대화로 전환했습니다',
      '已切換至該裝置的單獨傳送會話',
      'Cambiado al envío individual con este dispositivo',
      'Basculé vers l’envoi individuel avec cet appareil',
      'Zum 1:1-Einzelversand mit diesem Gerät gewechselt'
    ],
    '群发给所有已连设备 (Enter 发送，点击左侧设备可单独发送)...': [
      'Broadcast to all connected peers (Enter to send; click a peer on the left for 1-on-1 send)...',
      '全接続端末へ一括送信（Enterで送信、左の端末クリックで個別送信）...',
      '연결된 모든 기기에 전체 전송 (Enter 전송, 왼쪽 기기 클릭 시 1:1 개별 전송)...',
      '群發給所有已連裝置 (Enter 傳送，點擊左側裝置可單獨傳送)...',
      'Difundir a todos (Enter envía; clic en un dispositivo a la izquierda para envío 1 a 1)...',
      'Diffuser à tous (Entrée pour envoyer ; cliquez sur un appareil à gauche pour un envoi 1-à-1)...',
      'An alle senden (Enter zum Senden; Gerät links anklicken für 1:1-Einzelversand)...'
    ],
    '发文件': ['Send File', 'ファイル送信', '파일 전송', '發檔案', 'Enviar', 'Envoyer', 'Datei'],
    '单独发送文件给该用户': [
      'Send files exclusively to this user',
      'このユーザーにのみファイルを個別送信',
      '이 사용자에게만 파일 개별 전송',
      '單獨傳送檔案給該使用者',
      'Enviar archivos solo a este usuario',
      'Envoyer des fichiers uniquement à cet utilisateur',
      'Dateien nur an diesen Nutzer senden'
    ],
    '附近同网在线设备 (点击即单独发送)': [
      'Nearby LAN Devices (Click for 1-on-1 Send)',
      '同一ネットワーク内の端末（クリックで個別送信）',
      '주변 동일 네트워크 기기 (클릭하여 개별 전송)',
      '附近同網線上裝置 (點擊即單獨傳送)',
      'Dispositivos LAN cercanos (Clic para envío 1 a 1)',
      'Appareils LAN proches (Cliquer pour envoi direct)',
      'Geräte im selben LAN (Klicken für Einzelversand)'
    ],
    '自动连接并单独发送文件给该用户': [
      'Auto-pair and send files exclusively to this user',
      '自動接続してこのユーザーにファイルを個別送信',
      '자동 연결 후 이 사용자에게만 파일 전송',
      '自動連線並單獨傳送檔案給該使用者',
      'Conectar automáticamente y enviar archivos solo a este usuario',
      'Appairer automatiquement et envoyer à cet utilisateur',
      'Automatisch verbinden & Dateien direkt senden'
    ],
    '请先连接至少一台设备（点击左侧设备、扫码配对或输入对方 6 位 ID）': [
      'Connect at least one device first (click a device on the left, scan QR, or enter a 6-digit ID)',
      '先に端末を接続してください（左の端末をクリック、QRスキャン、または6桁IDを入力）',
      '먼저 기기를 연결하세요 (왼쪽 기기 클릭, QR 스캔 또는 6자리 ID 입력)',
      '請先連線至少一台裝置（點擊左側裝置、掃碼配對或輸入對方 6 位 ID）',
      'Conecta un dispositivo primero (clic a la izquierda, QR o ID de 6 dígitos)',
      'Connectez d’abord un appareil (clic à gauche, code QR ou ID à 6 chiffres)',
      'Bitte zuerst ein Gerät verbinden (links anklicken, QR scannen oder 6-stellige ID)'
    ],
    'P2P 局域网直连': [
      'P2P LAN Direct',
      'P2P 同一LAN直結',
      'P2P 로컬 LAN 직결',
      'P2P 區域網直連',
      'P2P LAN Directo',
      'P2P LAN Direct',
      'P2P-LAN-Direkt'
    ],
    '局域网直连': [
      'LAN Direct',
      'LAN直結',
      'LAN 직결',
      '區域網直連',
      'LAN Directo',
      'LAN Direct',
      'LAN-Direkt'
    ],
    'P2P 跨网直连': [
      'P2P WAN Direct',
      'P2P ネットワーク越え直結',
      'P2P 외부망 직결',
      'P2P 跨網直連',
      'P2P WAN Directo',
      'P2P WAN Direct',
      'P2P-WAN-Direkt'
    ],
    '跨网直连': [
      'WAN Direct',
      'WAN直結',
      'WAN 직결',
      '跨網直連',
      'WAN Directo',
      'WAN Direct',
      'WAN-Direkt'
    ],
    '同网自动发现并直连': [
      'LAN Auto-Discover & Direct P2P',
      '同一LAN自動検出＆P2P直結',
      '동일 네트워크 자동 탐색 및 P2P 직결',
      '同網自動發現並直連',
      'Autodescubrimiento y P2P LAN',
      'Découverte auto & P2P LAN',
      'LAN-Auto-Erkennung & Direkt-P2P'
    ],
    '勾选后同网同样勾选该项的设备将自动互相发现并建立 P2P 直连，免扫码免输 ID；未勾选设备互相不可见': [
      'When checked, devices on the same network with this checked auto-discover and connect via P2P without QR or ID; unchecked devices remain invisible',
      'オンにすると同一ネットワーク内で同じくオンにした端末同士がQRやID不要で自動P2P直結します（オフの端末は互いに非表示）',
      '체크하면 같은 네트워크에서 함께 체크한 기기끼리 QR이나 ID 없이 자동으로 P2P 직결되며, 체크하지 않은 기기는 서로 보이지 않습니다',
      '勾選後同網同樣勾選該項的裝置將自動互相發現並建立 P2P 直連，免掃碼免輸 ID；未勾選裝置互相不可見',
      'Al marcarlo, los dispositivos de la misma red que también lo marquen se conectan por P2P sin QR ni ID; los no marcados permanecen invisibles',
      'Une fois coché, les appareils du même réseau ayant coché cette option se connectent en P2P sans QR ni ID ; les autres restent invisibles',
      'Wenn aktiviert, verbinden sich Geräte im selben Netzwerk mit aktivierter Option automatisch per P2P ohne QR/ID; andere bleiben unsichtbar'
    ],
    '已勾选：同网已勾选设备自动互连，免扫码免 ID': [
      'Checked: Auto-pairs with opted-in LAN peers (no QR or ID needed)',
      'オン：同一LANのオン端末とQR・ID不要で自動直結',
      '체크됨: 같은 네트워크의 체크된 기기와 QR·ID 없이 자동 연결',
      '已勾選：同網已勾選裝置自動互連，免掃碼免 ID',
      'Marcado: Conexión automática con equipos LAN marcados (sin QR/ID)',
      'Coché : Connexion auto aux appareils LAN cochés (sans QR ni ID)',
      'Aktiv: Automatische Kopplung mit aktiven LAN-Geräten ohne QR/ID'
    ],
    '未勾选：对同网隐身，勾选后免扫码自动互连': [
      'Unchecked: Hidden on LAN — check to auto-connect without QR/ID',
      'オフ：LAN内で非表示（オンにするとQR不要で自動接続）',
      '미체크: 네트워크 내 숨김 — 체크 시 QR 없이 자동 연결',
      '未勾選：對同網隱身，勾選後免掃碼自動互連',
      'Sin marcar: Invisible en LAN — márcalo para conectar sin QR/ID',
      'Décoché : Invisible sur le LAN — cochez pour connecter sans QR',
      'Inaktiv: Im LAN unsichtbar — aktivieren für Auto-Kopplung ohne QR'
    ],
    '已开启同网自动发现：同网已勾选设备将自动建立 P2P 直连': [
      'LAN auto-discovery enabled: Opted-in peers on this network will auto-connect via P2P',
      '同一LAN自動検出をオンにしました：オンにした同網端末と自動でP2P直結します',
      '동일 네트워크 자동 탐색 켜짐: 함께 체크한 기기와 자동으로 P2P 직결됩니다',
      '已開啟同網自動發現：同網已勾選裝置將自動建立 P2P 直連',
      'Autodescubrimiento LAN activado: conexión P2P automática entre equipos marcados',
      'Découverte LAN activée : connexion P2P auto avec les appareils cochés',
      'LAN-Auto-Erkennung aktiviert: Automatische P2P-Verbindung mit aktiven Geräten'
    ],
    '已关闭同网自动发现：本机已对同网设备隐身': [
      'LAN auto-discovery disabled: This device is now hidden from nearby LAN peers',
      '同一LAN自動検出をオフにしました：この端末はLAN内で非表示になります',
      '동일 네트워크 자동 탐색 꺼짐: 이 기기는 주변 네트워크에서 숨겨집니다',
      '已關閉同網自動發現：本機已對同網裝置隱身',
      'Autodescubrimiento LAN desactivado: este dispositivo ahora es invisible en la red',
      'Découverte LAN désactivée : cet appareil est désormais invisible sur le réseau',
      'LAN-Auto-Erkennung deaktiviert: Gerät ist im lokalen Netzwerk jetzt unsichtbar'
    ],
    '1. 同网免扫码自动互连：': [
      '1. Zero-QR LAN Auto-Connect: ',
      '1. QR不要の同一LAN自動接続：',
      '1. QR 없는 동일 네트워크 자동 연결: ',
      '1. 同網免掃碼自動互連：',
      '1. Autoconexión LAN sin QR: ',
      '1. Connexion auto LAN sans QR : ',
      '1. LAN-Autoverbindung ohne QR: '
    ],
    '两台同网设备勾选左侧': [
      'Check ',
      '同じネットワークの端末で左側の',
      '같은 네트워크 기기에서 왼쪽 ',
      '兩台同網裝置勾選左側',
      'Marca ',
      'Cochez ',
      'Aktivieren Sie links '
    ],
    '「同网自动发现并直连」': [
      '“LAN Auto-Discover & Direct P2P”',
      '「同一LAN自動検出＆P2P直結」',
      '「동일 네트워크 자동 탐색 및 P2P 직결」',
      '「同網自動發現並直連」',
      '«Autodescubrimiento y P2P LAN»',
      '« Découverte auto & P2P LAN »',
      '„LAN-Auto-Erkennung & Direkt-P2P“'
    ],
    '即可自动配对直连，未勾选设备互相隐身。': [
      ' on nearby devices to auto-pair instantly; unchecked devices stay invisible.',
      'にチェックを入れると自動でP2P直結し、未チェック端末は互いに非表示のまま保護されます。',
      '을 체크하면 즉시 자동 연결되며, 체크하지 않은 기기는 서로 숨겨집니다.',
      '即可自動配對直連，未勾選裝置互相隱身。',
      ' en tus equipos cercanos para conectar al instante; los no marcados quedan ocultos.',
      ' sur vos appareils pour les connecter automatiquement ; les autres restent invisibles.',
      ' auf Ihren Geräten für sofortige Kopplung; andere Geräte bleiben unsichtbar.'
    ],
    '2. 单独发送与跨网连接：': [
      '2. 1-on-1 & Cross-Network: ',
      '2. 個別送信＆別ネットワーク接続：',
      '2. 개별 전송 및 외부망 연결: ',
      '2. 單獨傳送與跨網連線：',
      '2. Envío 1 a 1 y redes externas: ',
      '2. Envoi 1-à-1 & hors réseau : ',
      '2. Einzelversand & Fernverbindung: '
    ],
    '点击左侧设备进入': [
      'Click a device on the left for ',
      '左の端末をクリックして',
      '왼쪽 기기를 클릭해 ',
      '點擊左側裝置進入',
      'Haz clic en un equipo a la izquierda para ',
      'Cliquez sur un appareil à gauche pour ',
      'Links ein Gerät anklicken für '
    ],
    '，跨网可扫码或输入对方 6 位数字 ID。': [
      ', or scan QR / enter a 6-digit ID across networks.',
      'へ切替。別ネットワーク間はQRスキャンまたは6桁IDで接続できます。',
      '으로 전환하고, 다른 네트워크에서는 QR 스캔이나 6자리 ID를 입력하세요.',
      '，跨網可掃碼或輸入對方 6 位數字 ID。',
      ', o escanea el QR / ingresa el ID de 6 dígitos entre distintas redes.',
      ', ou scannez le QR / entrez l’ID à 6 chiffres hors du réseau local.',
      ', oder netzübergreifend QR scannen bzw. 6-stellige ID eingeben.'
    ],
    '3. 防熄屏断传与贴图：': [
      '3. Screen-Off Resume & Paste: ',
      '3. 画面消灯レジューム＆スクショ貼付：',
      '3. 화면 꺼짐 자동 이어받기 및 붙여넣기: ',
      '3. 防熄屏斷傳與貼圖：',
      '3. Reanudación tras bloqueo y pegado: ',
      '3. Reprise après veille & capture : ',
      '3. Display-Aus-Fortsetzung & Einfügen: '
    ],
    '支持手机熄屏亮屏': [
      'Supports mobile screen-sleep ',
      'スマホの画面消灯・復帰時の',
      '모바일 화면 꺼짐·켜짐 시 ',
      '支援手機熄屏亮屏',
      'Admite ',
      'Prend en charge la ',
      'Unterstützt '
    ],
    '自动断点续传': [
      'auto chunk-resume',
      '自動レジューム再送',
      '자동 이어전송',
      '自動斷點續傳',
      'reanudación automática',
      'reprise automatique après mise en veille',
      'automatische Fortsetzung nach Display-Ruhezustand'
    ],
    '、拖拽超大文件或按': [
      ', drag & drop huge files, or press ',
      '、大容量ファイルのドロップ、',
      ', 대용량 파일 드래그 및 ',
      '、拖曳超大檔案或按',
      ', arrastrar archivos enormes o pulsar ',
      ', le glisser-déposer de gros fichiers ou ',
      ', große Dateien per Drag & Drop oder '
    ],
    'Ctrl + V 发送截图': [
      'Ctrl + V to send screenshots',
      'Ctrl + V でスクショ送信に対応',
      'Ctrl + V 스크린샷 전송 지원',
      'Ctrl + V 傳送截圖',
      'Ctrl + V para enviar capturas',
      'Ctrl + V pour coller une capture',
      'Strg + V für Screenshots'
    ],
    '当前走服务器内存极速中转，点击可立即重新尝试建立 P2P 直连': [
      'Currently using zero-disk memory relay — click to retry direct P2P connection now',
      '現在メモリ中継モードです。クリックするとP2P直結の再確立を試行します',
      '현재 서버 메모리 릴레이 중입니다. 클릭하면 즉시 P2P 직결 재연결을 시도합니다',
      '目前走伺服器記憶體極速中轉，點擊可立即重新嘗試建立 P2P 直連',
      'Usando relé en memoria sin disco — haz clic para reintentar conexión P2P directa',
      'Relais mémoire actif — cliquez pour retenter une connexion P2P directe',
      'Aktuell Speicher-Relay — klicken, um P2P-Direktverbindung erneut aufzubauen'
    ],
    '正在重新尝试建立 P2P 直连通道...': [
      'Retrying direct WebRTC P2P connection...',
      'P2P直結チャンネルの再接続を試行中...',
      'P2P 직결 채널 재연결을 시도하는 중...',
      '正在重新嘗試建立 P2P 直連通道...',
      'Reintentando establecer canal P2P directo...',
      'Nouvelle tentative de connexion P2P directe...',
      'P2P-Direktverbindung wird erneut aufgebaut...'
    ],
    '同网自动发现': [
      'Auto-Discover',
      'LAN自動発見',
      'LAN 자동 발견',
      '同網自動發現',
      'Auto-descubrir',
      'Découverte LAN',
      'LAN-Erkennung'
    ],
    '设备与配对': [
      'Peers & Pair',
      'デバイス・接続',
      '기기 및 페어링',
      '裝置與配對',
      'Dispositivos',
      'Appareils',
      'Geräte'
    ],
    '返回聊天': [
      'Back to Chat',
      'チャットへ戻る',
      '채팅으로',
      '返回聊天',
      'Volver al chat',
      'Retour chat',
      'Zum Chat'
    ],
    '切换设备': [
      'Switch Peer',
      '機器切替',
      '기기 전환',
      '切換裝置',
      'Cambiar',
      'Changer',
      'Wechseln'
    ],
    '信令已连接': [
      'Signaling connected',
      'シグナリング接続済み',
      '시그널링 연결됨',
      '信令已連線',
      'Señalización conectada',
      'Signalisation connectée',
      'Signalisierung verbunden'
    ],
    '信令未连接': [
      'Signaling disconnected',
      'シグナリング未接続',
      '시그널링 연결 끊김',
      '信令未連線',
      'Señalización desconectada',
      'Signalisation déconnectée',
      'Signalisierung getrennt'
    ],
    '台已连设备': [
      'connected devices',
      '台の接続済みデバイス',
      '대 연결된 기기',
      '台已連線裝置',
      'dispositivos conectados',
      'appareils connectés',
      'verbundene Geräte'
    ],
    '有未读消息': [
      'Unread messages',
      '未読メッセージあり',
      '읽지 않은 메시지 있음',
      '有未讀訊息',
      'Mensajes sin leer',
      'Messages non lus',
      'Ungelesene Nachrichten'
    ],
    '按反馈处理状态筛选': [
      'Filter by feedback status',
      'フィードバック対応状況で絞り込み',
      '피드백 처리 상태별 필터',
      '按回饋處理狀態篩選',
      'Filtrar por estado de comentarios',
      'Filtrer par statut de retour',
      'Nach Feedback-Status filtern'
    ],
    '支持剪贴板 Ctrl+V 极速贴图、多图批量拖拽、高清在线画廊预览与一次性阅后自毁保护': [
      'Paste screenshots directly with Ctrl+V, drag-and-drop multi-image batches, preview in HD lightbox, and protect with one-time burn-after-view leases',
      'Ctrl+Vでのスクショ即貼付、複数画像の一括ドラッグ＆ドロップ、HDライトボックス閲覧、ワンタイム閲覧後自動消去に対応',
      'Ctrl+V 클립보드 즉시 붙여넣기, 다중 이미지 일괄 드롭, 고화질 라이트박스 미리보기 및 1회 열람 후 자동 파기 보호 지원',
      '支援剪貼簿 Ctrl+V 極速貼圖、多圖批次拖曳、高畫質線上畫廊預覽與一次性閱後自毀保護',
      'Pega capturas con Ctrl+V, arrastra lotes de imágenes, previsualiza en visor HD y protege con autodestrucción tras una visualización',
      'Collez vos captures avec Ctrl+V, glissez plusieurs images, prévisualisez en galerie HD et protégez par lecture unique auto-destructible',
      'Screenshots direkt per Strg+V einfügen, Bilderserien per Drag-and-Drop hochladen, HD-Lightbox nutzen und per Einmalansicht schützen'
    ],
    '原始字节流无损暂存代码片段、长密码与配置文件，4 位提取码直达，支持阅后即焚与密码保护': [
      'Store code snippets, long passwords, and config files as byte-exact streams with 4-digit PIN access, password lock, and instant burn-after-read',
      'コード断片・長いパスワード・設定ファイルを生バイトストリームで無劣化一時保管。4桁コード受取・パスワード保護・閲覧後即消去に対応',
      '코드 스니펫, 긴 비밀번호, 설정 파일을 원본 바이트 그대로 무손실 임시 보관하며 4자리 추출 코드, 암호 잠금 및 읽은 후 즉시 파기를 지원합니다',
      '原始位元組流無損暫存程式碼片段、長密碼與設定檔，4 位提取碼直達，支援閱後即焚與密碼保護',
      'Guarda código, contraseñas largas y archivos de configuración con fidelidad exacta de bytes, PIN de 4 dígitos, contraseña y autodestrucción al leer',
      'Stockez extraits de code, mots de passe et configurations à l’octet près avec accès par PIN à 4 chiffres, mot de passe et lecture unique',
      'Code-Snippets, Passwörter und Konfigurationen bytegenau per 4-stelliger PIN, Passwortschutz und Einmal-Abruf teilen'
    ],
    '免登录网页版局域网飞传，支持同网按需勾选免扫码自动发现直连、原生二进制 WebRTC 满速传输与手机熄屏断点续传，文件全程零落盘服务器': [
      'Zero-login browser LAN P2P transfer with opt-in zero-QR LAN auto-discovery, native binary WebRTC wire-speed streaming, mobile screen-off chunk resume, and zero server disk writes',
      'ログイン不要のブラウザLAN P2P高速転送。同一LANオン端末のQR不要自動直結、ネイティブバイナリWebRTC転送、スマホ画面消灯レジュームに対応しサーバー保存ゼロ',
      '로그인 없는 웹 LAN P2P 직송: 동일 네트워크 선택형 무QR 자동 직결, 네이티브 바이너리 WebRTC 풀스피드 전송, 모바일 화면 꺼짐 자동 이어전송 및 서버 무저장',
      '免登入網頁版區域網飛傳，支援同網按需勾選免掃碼自動發現直連、原生二進位 WebRTC 滿速傳輸與手機熄屏斷點續傳，檔案全程零落盤伺服器',
      'Transferencia P2P LAN en navegador sin registro con autoconexión opcional sin QR, motor binario WebRTC a máxima velocidad, reanudación móvil y cero escritura en servidor',
      'Transfert P2P LAN web sans compte avec découverte auto sans QR sur option, flux binaire WebRTC pleine vitesse, reprise après veille mobile et zéro stockage serveur',
      'Browser-LAN-P2P-Transfer ohne Login mit optionaler Auto-Kopplung ohne QR, nativem Binär-WebRTC, Smartphone-Standby-Fortsetzung und null Server-Speicherung'
    ],
    '原生内置 Streamable HTTP、SSE 与 CLI Stdio 三模式 Model Context Protocol 服务，一键生成主流 AI 客户端接入配置': [
      'Built-in Streamable HTTP, SSE, and CLI Stdio tri-mode Model Context Protocol (MCP) server with 1-click config generation for popular AI clients',
      'Streamable HTTP・SSE・CLI Stdio の3モード Model Context Protocol (MCP) サーバーを標準内蔵し、主要AIクライアント向け設定をワンクリック生成',
      'Streamable HTTP, SSE, CLI Stdio 3중 모드 Model Context Protocol(MCP) 서버를 기본 내장하고 주요 AI 클라이언트 연동 설정을 원클릭 생성합니다',
      '原生內建 Streamable HTTP、SSE 與 CLI Stdio 三模式 Model Context Protocol 服務，一鍵產生主流 AI 用戶端接入設定',
      'Servidor Model Context Protocol (MCP) nativo en tres modos (Streamable HTTP, SSE y CLI Stdio) con generación de configuración en 1 clic para clientes IA',
      'Serveur Model Context Protocol (MCP) tri-mode natif (Streamable HTTP, SSE et CLI Stdio) avec configuration en 1 clic pour les principaux clients IA',
      'Integrierter Tri-Mode Model Context Protocol (MCP) Server (Streamable HTTP, SSE & CLI Stdio) mit 1-Klick-Konfiguration für gängige KI-Clients'
    ],
    '免登录提交功能许愿与问题反馈，自动脱敏保护访客隐私，实时查看管理员官方回复与采纳进度': [
      'Submit feature requests and bug reports without login, automatically redacting visitor privacy while tracking official replies and adopted roadmap items',
      'ログイン不要で機能要望や不具合報告を送信。訪問者のプライバシーを自動保護し、管理者の公式返信や採用状況をリアルタイムに確認可能',
      '로그인 없이 기능 제안과 버그 제보를 등록하고 방문자 개인정보를 자동 마스킹하며 관리자 공식 답변과 채택 진행 상황을 실시간 확인합니다',
      '免登入提交功能許願與問題回報，自動脫敏保護訪客隱私，即時查看管理員官方回覆與採納進度',
      'Envía sugerencias y reportes de errores sin cuenta, con anonimización automática de privacidad y seguimiento en vivo de respuestas oficiales',
      'Soumettez vos idées et signalements sans inscription avec anonymisation automatique de la vie privée et suivi en direct des réponses officielles',
      'Funktionswünsche und Fehlerberichte ohne Login einreichen – mit automatischem Datenschutz sowie Live-Status offizieller Antworten und Übernahmen'
    ],
    '选择图片文件': [
      'Select Images',
      '画像を選択',
      '이미지 선택',
      '選擇圖片檔案',
      'Seleccionar imágenes',
      'Choisir des images',
      'Bilder auswählen'
    ],
    '输入提取码直达...': [
      'Enter pickup code...',
      '受取コードを入力...',
      '추출 코드 입력...',
      '輸入提取碼直達...',
      'Ingresa código de retiro...',
      'Saisir le code de retrait...',
      'Abholcode eingeben...'
    ],
    '全局提取码': [
      'Global pickup code',
      'グローバル受取コード',
      '전역 추출 코드',
      '全域提取碼',
      'Código de retiro global',
      'Code de retrait global',
      'Globaler Abholcode'
    ],
    '请输入提取码': [
      'Enter Pickup Code',
      '受取コードを入力',
      '추출 코드를 입력하세요',
      '請輸入提取碼',
      'Ingresa el código de retiro',
      'Saisissez le code de retrait',
      'Abholcode eingeben'
    ],
    '支持 4 位 / 6 位提取码或直接粘贴含解密密钥的完整分享链接 · 自动跨模块识别': [
      'Supports 4- or 6-char pickup codes or full share URLs with #key decryption anchor · auto-routes across modules',
      '4桁・6桁コード、または復号キー (#key) 付き共有URLの直接貼り付けに対応・モジュール自動判別',
      '4자리/6자리 추출 코드 또는 복호화 키(#key)가 포함된 전체 공유 링크 붙여넣기 지원 · 모듈 자동 인식',
      '支援 4 位 / 6 位提取碼或直接貼上含解密金鑰的完整分享連結 · 自動跨模組識別',
      'Admite códigos de 4 o 6 caracteres o enlaces completos con clave #key · detección automática de módulo',
      'Accepte les codes à 4 ou 6 caractères ou les liens complets avec clé #key · routage automatique',
      'Unterstützt 4-/6-stellige Codes oder komplette Links inkl. #key-Schlüssel · automatische Modulerkennung'
    ],
    '零知识端到端加密 (可选)': [
      'Zero-Knowledge E2EE (Optional)',
      'ゼロ知識E2E暗号化 (任意)',
      '영지식 종단간 암호화 (선택)',
      '零知識端到端加密 (可選)',
      'Cifrado E2EE de conocimiento cero (Opcional)',
      'Chiffrement E2EE zéro connaissance (Optionnel)',
      'Zero-Knowledge-E2EE (Optional)'
    ],
    '未开启 (标准服务端物理擦除)': [
      'Off (Standard server zero-wipe)',
      'オフ (標準サーバー物理消去)',
      '꺼짐 (표준 서버 물리 삭제)',
      '未開啟 (標準伺服器物理擦除)',
      'Desactivado (Borrado físico estándar)',
      'Désactivé (Effacement physique serveur)',
      'Aus (Standard-Server-Nullüberschreibung)'
    ],
    '已开启 AES-256-GCM 零知识加密': [
      'AES-256-GCM Zero-Knowledge Enabled',
      'AES-256-GCM ゼロ知識暗号化オン',
      'AES-256-GCM 영지식 암호화 켜짐',
      '已開啟 AES-256-GCM 零知識加密',
      'Cifrado AES-256-GCM activo',
      'Chiffrement AES-256-GCM activé',
      'AES-256-GCM Zero-Knowledge aktiv'
    ],
    'AES-256-GCM 零知识加密': [
      'AES-256-GCM Zero-Knowledge E2EE',
      'AES-256-GCM ゼロ知識暗号化',
      'AES-256-GCM 영지식 암호화',
      'AES-256-GCM 零知識加密',
      'Cifrado E2EE AES-256-GCM',
      'Chiffrement E2EE AES-256-GCM',
      'AES-256-GCM Zero-Knowledge-E2EE'
    ],
    'AES-256-GCM 端到端加密': [
      'AES-256-GCM E2EE',
      'AES-256-GCM E2E暗号化',
      'AES-256-GCM 종단간 암호화',
      'AES-256-GCM 端到端加密',
      'Cifrado E2EE AES-256-GCM',
      'Chiffrement E2EE AES-256-GCM',
      'AES-256-GCM-E2EE'
    ],
    '零知识端到端加密已生效（服务器仅存密文）': [
      'Zero-Knowledge E2EE Active (Server stores ciphertext only)',
      'ゼロ知識E2E暗号化が有効です（サーバーは暗号文のみ保持）',
      '영지식 종단간 암호화 적용됨 (서버는 암호문만 저장)',
      '零知識端到端加密已生效（伺服器僅存密文）',
      'Cifrado E2EE activo (el servidor solo guarda texto cifrado)',
      'Chiffrement E2EE actif (le serveur ne stocke que le chiffré)',
      'Zero-Knowledge-E2EE aktiv (Server speichert nur Chiffretext)'
    ],
    '复制解密密钥': [
      'Copy Decryption Key',
      '復号キーをコピー',
      '복호화 키 복사',
      '複製解密金鑰',
      'Copiar clave de descifrado',
      'Copier la clé de déchiffrement',
      'Entschlüsselungsschlüssel kopieren'
    ],
    '复制含密钥提取链接': [
      'Copy Share Link with Key',
      '復号キー付き共有リンクをコピー',
      '복호화 키 포함 링크 복사',
      '複製含金鑰提取連結',
      'Copiar enlace con clave',
      'Copier le lien avec clé',
      'Link inkl. Schlüssel kopieren'
    ],
    '暂存就绪！接收方凭此提取码或扫码即可提取：': [
      'Ready! Share this pickup code or QR code with the recipient:',
      '準備完了！この受取コードまたはQRコードで受け取れます：',
      '준비 완료! 수신자는 이 추출 코드 또는 QR 스캔으로 받을 수 있습니다:',
      '暫存就緒！接收方憑此提取碼或掃碼即可提取：',
      '¡Listo! El destinatario puede retirar con este código o QR:',
      'Prêt ! Le destinataire peut récupérer via ce code ou QR :',
      'Bereit! Empfänger können per Abholcode oder QR-Scan abrufen:'
    ],
    '零知识端到端解密': [
      'Zero-Knowledge Decrypted',
      'ゼロ知識ローカル復号済',
      '영지식 로컬 복호화 완료',
      '零知識端到端解密',
      'Descifrado E2EE local',
      'Déchiffré localement (E2EE)',
      'Lokal E2EE-entschlüsselt'
    ],
    '本地解密': [
      'Decrypt Locally',
      'ローカル復号',
      '로컬 복호화',
      '本機解密',
      'Descifrar localmente',
      'Déchiffrer localement',
      'Lokal entschlüsseln'
    ],
    '解密下载': [
      'Decrypt & Download',
      '復号して保存',
      '복호화 다운로드',
      '解密下載',
      'Descifrar y bajar',
      'Déchiffrer et télécharger',
      'Entschlüsseln & laden'
    ],
    '解密打包所选 (ZIP)': [
      'Decrypt Selected (ZIP)',
      '選択分を復号ZIP保存',
      '선택 항목 복호화 압축 (ZIP)',
      '解密打包所選 (ZIP)',
      'Descifrar selección (ZIP)',
      'Déchiffrer la sélection (ZIP)',
      'Auswahl entschlüsseln (ZIP)'
    ],
    '本地解密并打包全部原图 (ZIP)': [
      'Decrypt & Bundle All Originals (ZIP)',
      '全画像をローカル復号して一括保存 (ZIP)',
      '전체 원본 로컬 복호화 및 ZIP 다운로드',
      '本機解密並打包全部原圖 (ZIP)',
      'Descifrar localmente y descargar todo (ZIP)',
      'Tout déchiffrer localement en archive (ZIP)',
      'Alle Originale lokal entschlüsseln & packen (ZIP)'
    ],
    '端到端加密便签': [
      'E2EE Encrypted Note',
      'E2E暗号化メモ',
      '종단간 암호화 메모',
      '端到端加密便籤',
      'Nota cifrada E2EE',
      'Note chiffrée E2EE',
      'E2EE-verschlüsselte Notiz'
    ],
    '暂存文本并生成安全提取码': [
      'Save Text & Generate Secure Code',
      'テキストを保管して安全コードを生成',
      '텍스트 보관 및 보안 추출 코드 생성',
      '暫存文字並產生安全提取碼',
      'Guardar texto y generar código seguro',
      'Enregistrer et générer un code sécurisé',
      'Text speichern & sicheren Code erzeugen'
    ],
    '上传并生成安全提取码与二维码': [
      'Upload & Generate Secure Code + QR',
      'アップロードして安全コードとQRを生成',
      '업로드 및 보안 추출 코드 · QR 생성',
      '上傳並產生安全提取碼與二維碼',
      'Subir y generar código seguro + QR',
      'Téléverser et générer code sécurisé + QR',
      'Hochladen & sicheren Code + QR erzeugen'
    ],
    '请输入有效的 4 位或 6 位提取码': [
      'Please enter a valid 4- or 6-character pickup code',
      '有効な4桁または6文字の受取コードを入力してください',
      '유효한 4자리 또는 6자리 추출 코드를 입력하세요',
      '請輸入有效的 4 位或 6 位提取碼',
      'Ingresa un código válido de 4 o 6 caracteres',
      'Veuillez saisir un code valide de 4 ou 6 caractères',
      'Bitte gültigen 4- oder 6-stelligen Abholcode eingeben'
    ],
    '请输入完整的 4 位或 6 位提取码': [
      'Please enter a complete 4- or 6-character pickup code',
      '4桁または6文字の受取コードをすべて入力してください',
      '4자리 또는 6자리 추출 코드를 완전히 입력하세요',
      '請輸入完整的 4 位或 6 位提取碼',
      'Ingresa el código completo de 4 o 6 caracteres',
      'Saisissez le code complet à 4 ou 6 caractères',
      'Bitte vollständigen 4- oder 6-stelligen Code eingeben'
    ],
    '：': [':', '：', ':', '：', ':', ' :', ':'],
    '。': ['.', '。', '.', '。', '.', '.', '.']
  };

  window.ViI18nDictUI = UI_PHRASES;
})();
