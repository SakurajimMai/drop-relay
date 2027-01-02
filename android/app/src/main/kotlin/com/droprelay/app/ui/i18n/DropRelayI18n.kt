package com.droprelay.app.ui.i18n

import androidx.compose.runtime.staticCompositionLocalOf
import java.util.Locale

data class LangOption(
    val code: String,
    val nativeLabel: String,
    val shortBadge: String,
)

/**
 * Embedded 8-language zero-reload i18n dictionary matching DropRelay Web (`zh-CN`, `en`, `ja`, `ko`, `zh-TW`, `es`, `fr`, `de`).
 * Silently follows system locale by default; dropdown displays only the 8 concrete languages.
 */
object DropRelayI18n {
    val SUPPORTED_LANGUAGES: List<LangOption> = listOf(
        LangOption("zh-CN", "简体中文", "简"),
        LangOption("en", "English", "EN"),
        LangOption("ja", "日本語", "JA"),
        LangOption("ko", "한국어", "KO"),
        LangOption("zh-TW", "繁體中文", "繁"),
        LangOption("es", "Español", "ES"),
        LangOption("fr", "Français", "FR"),
        LangOption("de", "Deutsch", "DE"),
    )

    fun resolveActiveLanguage(manualOverride: String, systemLocale: Locale = Locale.getDefault()): String {
        val cleanManual = manualOverride.trim()
        if (SUPPORTED_LANGUAGES.any { it.code.equals(cleanManual, ignoreCase = true) }) {
            return SUPPORTED_LANGUAGES.first { it.code.equals(cleanManual, ignoreCase = true) }.code
        }
        val lang = systemLocale.language.lowercase()
        val country = systemLocale.country.uppercase()
        val script = systemLocale.script.lowercase()
        return when (lang) {
            "zh" -> if (country in setOf("TW", "HK", "MO") || script == "hant") "zh-TW" else "zh-CN"
            "ja" -> "ja"
            "ko" -> "ko"
            "es" -> "es"
            "fr" -> "fr"
            "de" -> "de"
            "en" -> "en"
            else -> "en"
        }
    }

    // Tuple order: [en, ja, ko, zh-TW, es, fr, de] (zh-CN is the key)
    private val DICT: Map<String, Array<String>> = mapOf(
        "快传" to arrayOf("Relay", "中継", "릴레이", "快傳", "Envío", "Relais", "Relay"),
        "取件" to arrayOf("Extract", "受取", "받기", "取件", "Recibir", "Extraire", "Abrufen"),
        "飞传" to arrayOf("P2P", "P2P転送", "P2P 전송", "飛傳", "P2P", "P2P", "P2P"),
        "反馈" to arrayOf("Feedback", "要望", "피드백", "回饋", "Sugerencias", "Avis", "Feedback"),
        "设置" to arrayOf("Settings", "設定", "설정", "設定", "Ajustes", "Réglages", "Optionen"),
        "文件中转" to arrayOf("Files", "ファイル", "파일", "檔案中轉", "Archivos", "Fichiers", "Dateien"),
        "图片快传" to arrayOf("Images", "画像", "이미지", "圖片快傳", "Imágenes", "Images", "Bilder"),
        "阅后即焚文本" to arrayOf("Burn Text", "秘密テキスト", "비밀 텍스트", "閱後即焚文字", "Texto secreto", "Texte secret", "Geheimtext"),
        "输入提取码或粘贴分享链接" to arrayOf("Enter PIN or paste share link", "受取コードまたは共有URLを入力", "인증 코드 또는 공유 링크 입력", "輸入提取碼或貼上分享連結", "Código PIN o enlace compartido", "Code PIN ou lien de partage", "PIN-Code oder Freigabelink"),
        "立即取件" to arrayOf("Extract", "受け取る", "받기", "立即取件", "Extraire", "Ouvrir", "Abrufen"),
        "选择文件" to arrayOf("Select Files", "ファイル選択", "파일 선택", "選擇檔案", "Elegir archivos", "Choisir fichiers", "Dateien wählen"),
        "选择图片" to arrayOf("Select Images", "画像を選択", "이미지 선택", "選擇圖片", "Elegir imágenes", "Choisir images", "Bilder wählen"),
        "继续添加" to arrayOf("Add More", "追加", "추가", "繼續新增", "Añadir más", "Ajouter", "Weitere"),
        "清空" to arrayOf("Clear", "クリア", "비우기", "清空", "Limpiar", "Vider", "Leeren"),
        "开始加密上传" to arrayOf("Encrypt & Upload", "暗号化して送信", "암호화 업로드", "開始加密上傳", "Cifrar y subir", "Chiffrer & envoyer", "Verschlüsselt senden"),
        "开始上传" to arrayOf("Start Upload", "アップロード", "업로드 시작", "開始上傳", "Subir ahora", "Envoyer", "Hochladen"),
        "创建加密文本" to arrayOf("Create Encrypted Note", "暗号化メモを作成", "암호화 메모 생성", "建立加密文字", "Crear nota cifrada", "Créer note chiffrée", "Verschlüsselte Notiz"),
        "创建文本分享" to arrayOf("Create Text Share", "テキスト共有を作成", "텍스트 공유 생성", "建立文字分享", "Compartir texto", "Partager texte", "Text teilen"),
        "端到端加密 (E2EE)" to arrayOf("End-to-End Encryption", "E2EE ゼロ知識暗号化", "종단간 암호화 (E2EE)", "端到端加密 (E2EE)", "Cifrado E2EE", "Chiffrement E2EE", "E2EE-Verschlüsselung"),
        "密钥仅存于 #key= 链接片段，服务器零知情" to arrayOf("Key stays in #key= fragment; zero server knowledge", "鍵は #key= のみに保持されサーバーには送信されません", "키는 #key= 에만 유지되며 서버로 전송되지 않습니다", "金鑰僅存於 #key= 連結片段，伺服器零知情", "La clave solo vive en #key=", "Clé gardée dans #key= localement", "Schlüssel bleibt lokal im #key=-Fragment"),
        "阅后即焚" to arrayOf("Burn After Read", "1回限りで消去", "읽은 후 즉시 파기", "閱後即焚", "Quemar tras leer", "Détruire après lecture", "Nach Lesen löschen"),
        "提取或下载 1 次后立即物理销毁" to arrayOf("Destroyed immediately after 1st download", "1回の取得後に完全消去されます", "1회 다운로드 후 즉시 영구 삭제", "提取或下載 1 次後立即物理銷毀", "Se destruye tras 1 descarga", "Détruit dès le 1er téléchargement", "Nach 1. Abruf sofort gelöscht"),
        "访问密码保护" to arrayOf("Password Lock", "パスワード保護", "비밀번호 잠금", "訪問密碼保護", "Proteger con clave", "Mot de passe", "Passwortschutz"),
        "有效期" to arrayOf("Expires In", "有効期限", "유효 기간", "有效期", "Caducidad", "Expiration", "Gültigkeit"),
        "可选标题或备注" to arrayOf("Optional batch title", "タイトル（任意）", "제목 (선택)", "可選標題或備註", "Título opcional", "Titre optionnel", "Optionaler Titel"),
        "输入需要中转的文本、代码片段或临时凭据…" to arrayOf("Paste text, code snippet, or temporary credentials…", "テキスト、コード、一時認証情報を入力…", "전송할 텍스트, 코드 또는 임시 자격 증명 입력…", "輸入需要中轉的文字、程式碼或臨時憑證…", "Escribe texto, código o credenciales…", "Collez texte, code ou identifiants…", "Text, Code oder Zugangsdaten eingeben…"),
        "最近记录" to arrayOf("Recent History", "最近の履歴", "최근 기록", "最近記錄", "Historial reciente", "Historique récent", "Verlauf"),
        "复制链接" to arrayOf("Copy Link", "リンクをコピー", "링크 복사", "複製連結", "Copiar enlace", "Copier le lien", "Link kopieren"),
        "复制提取码" to arrayOf("Copy PIN", "コードをコピー", "코드 복사", "複製提取碼", "Copiar PIN", "Copier le PIN", "PIN kopieren"),
        "系统分享" to arrayOf("Share", "共有", "공유", "系統分享", "Compartir", "Partager", "Teilen"),
        "立即销毁" to arrayOf("Destroy Now", "今すぐ消去", "즉시 파기", "立即銷毀", "Destruir ahora", "Détruire", "Sofort löschen"),
        "扫码" to arrayOf("Scan QR", "QR読取", "QR 스캔", "掃碼", "Escanear QR", "Scanner QR", "QR scannen"),
        "保存到下载" to arrayOf("Save to Downloads", "ダウンロード保存", "다운로드 저장", "儲存至下載", "Guardar", "Télécharger", "Speichern"),
        "打包下载全部 (.zip)" to arrayOf("Download All (.zip)", "一括保存 (.zip)", "전체 다운로드 (.zip)", "打包下載全部 (.zip)", "Descargar todo (.zip)", "Tout télécharger (.zip)", "Alle laden (.zip)"),
        "局域网飞传" to arrayOf("LAN P2P Direct", "LAN P2Pダイレクト", "LAN P2P 직송", "區域網飛傳", "Transferencia P2P", "Transfert P2P", "LAN-P2P-Direkt"),
        "本机设备 ID" to arrayOf("My Device ID", "この端末のID", "내 기기 ID", "本機設備 ID", "ID de este dispositivo", "ID de l'appareil", "Meine Geräte-ID"),
        "同局域网自动发现" to arrayOf("LAN Auto-Discovery", "同一LAN自動検出", "동일 LAN 자동 검색", "同區域網自動發現", "Autodescubrimiento LAN", "Découverte auto LAN", "LAN-Auto-Erkennung"),
        "接收文件前需我确认" to arrayOf("Confirm Before Receive", "受信前に確認する", "수신 전 확인", "接收檔案前需我確認", "Confirmar al recibir", "Confirmer réception", "Vor Empfang fragen"),
        "当前 IP 配额" to arrayOf("Current IP Quota", "現在のIPクォータ", "현재 IP 할당량", "目前 IP 配額", "Cuota de IP actual", "Quota IP actuel", "Aktuelles IP-Kontingent"),
        "服务器节点" to arrayOf("Server Nodes", "サーバーノード", "서버 노드", "伺服器節點", "Servidores", "Serveurs", "Serverknoten"),
        "添加自建服务器" to arrayOf("Add Custom Server", "サーバーを追加", "사용자 서버 추가", "新增自建伺服器", "Añadir servidor", "Ajouter un serveur", "Server hinzufügen"),
        "外观主题" to arrayOf("Appearance", "外観テーマ", "테마 설정", "外觀主題", "Apariencia", "Apparence", "Erscheinungsbild"),
        "浅色" to arrayOf("Light", "ライト", "라이트", "淺色", "Claro", "Clair", "Hell"),
        "深色" to arrayOf("Dark", "ダーク", "다크", "深色", "Oscuro", "Sombre", "Dunkel"),
        "跟随系统" to arrayOf("System", "システム", "시스템", "跟隨系統", "Sistema", "Système", "System"),
        "界面语言" to arrayOf("Language", "表示言語", "언어", "介面語言", "Idioma", "Langue", "Sprache"),
    )

    fun tr(langCode: String, zhCnKey: String): String {
        if (langCode == "zh-CN") return zhCnKey
        val tuple = DICT[zhCnKey] ?: return zhCnKey
        val idx = when (langCode) {
            "en" -> 0
            "ja" -> 1
            "ko" -> 2
            "zh-TW" -> 3
            "es" -> 4
            "fr" -> 5
            "de" -> 6
            else -> -1
        }
        return if (idx in tuple.indices) tuple[idx] else zhCnKey
    }
}

class UiStrings(val langCode: String) {
    operator fun get(zhKey: String): String = DropRelayI18n.tr(langCode, zhKey)
}

val LocalUiStrings = staticCompositionLocalOf { UiStrings("zh-CN") }
