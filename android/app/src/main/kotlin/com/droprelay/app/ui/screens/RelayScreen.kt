package com.droprelay.app.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowOutward
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.CloudUpload
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.DeleteForever
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.EnhancedEncryption
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.LocalFireDepartment
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.ui.DropRelayViewModel
import com.droprelay.app.ui.RelayMode
import com.droprelay.app.ui.components.BadgeTone
import com.droprelay.app.ui.components.KettuBadge
import com.droprelay.app.ui.components.KettuCard
import com.droprelay.app.ui.components.KettuPrimaryButton
import com.droprelay.app.ui.components.KettuSecondaryButton
import com.droprelay.app.ui.components.KettuSegmentedRow
import com.droprelay.app.ui.components.KettuToggleCard
import com.droprelay.app.ui.components.LocalQrCodeCard
import com.droprelay.app.ui.i18n.LocalUiStrings
import com.droprelay.app.ui.theme.LocalKettuPalette
import com.droprelay.kit.model.CreatedRelayBundle

private val TTL_OPTIONS = listOf(
    600 to "10m",
    1800 to "30m",
    3600 to "1h",
    21600 to "6h",
    86400 to "24h",
    259200 to "3d",
    604800 to "7d",
)

@Composable
fun RelayScreen(viewModel: DropRelayViewModel) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    val context = LocalContext.current

    val form by viewModel.relayForm.collectAsState()
    val stats by viewModel.stats.collectAsState()
    val history by viewModel.prefs.history.collectAsState()

    var quickCode by remember { mutableStateOf("") }

    val filePicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments(),
    ) { uris ->
        if (uris.isNotEmpty()) viewModel.addRelayFiles(uris)
    }

    val imagePicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.PickMultipleVisualMedia(),
    ) { uris ->
        if (uris.isNotEmpty()) viewModel.addRelayFiles(uris)
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // Optional Server Announcement
        val announcement = stats?.announcement?.trim().orEmpty()
        if (announcement.isNotEmpty()) {
            item {
                KettuCard(
                    containerColor = kt.foxSoft,
                    padding = PaddingValues(horizontal = 14.dp, vertical = 10.dp),
                ) {
                    Text(
                        text = announcement,
                        color = kt.fox,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                    )
                }
            }
        }

        // 1. Instant Quick Extract & QR Scan Bar
        item {
            KettuCard(padding = PaddingValues(12.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = quickCode,
                        onValueChange = { quickCode = it },
                        placeholder = {
                            Text(
                                text = s["输入提取码或粘贴分享链接"],
                                fontSize = 13.sp,
                                color = kt.muted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        },
                        singleLine = true,
                        shape = RoundedCornerShape(12.dp),
                        colors = kettuTextFieldColors(),
                        trailingIcon = {
                            IconButton(onClick = { viewModel.setQrScannerVisible(true) }) {
                                Icon(
                                    imageVector = Icons.Outlined.QrCodeScanner,
                                    contentDescription = s["扫码"],
                                    tint = kt.fox,
                                )
                            }
                        },
                        modifier = Modifier.weight(1f),
                    )
                    KettuPrimaryButton(
                        text = s["立即取件"],
                        onClick = {
                            if (quickCode.isNotBlank()) {
                                val target = quickCode
                                quickCode = ""
                                viewModel.handleSmartInput(target)
                            } else {
                                viewModel.setQrScannerVisible(true)
                            }
                        },
                    )
                }
            }
        }

        // 2. Created Share Result Card (Local QR + Copy Link/Code + System Share + Destroy)
        form.createdResult?.let { bundle ->
            item {
                CreatedResultCard(
                    bundle = bundle,
                    onCopyLink = {
                        copyToClipboard(context, "DropRelay Share Link", bundle.shareUrl)
                        viewModel.showToast("已复制分享链接")
                    },
                    onCopyCode = {
                        copyToClipboard(context, "DropRelay PIN", bundle.item.code)
                        viewModel.showToast("已复制提取码：${bundle.item.code}")
                    },
                    onShareSystem = {
                        sharePlainText(context, bundle.shareUrl)
                    },
                    onDestroy = {
                        viewModel.destroyRelayItem(bundle.item.code, bundle.manageToken)
                    },
                    onDismiss = viewModel::dismissCreatedResult,
                )
            }
        }

        // 3. Main Relay Upload Composer Card
        item {
            KettuCard {
                KettuSegmentedRow(
                    options = listOf(
                        RelayMode.FILES to s["文件中转"],
                        RelayMode.IMAGES to s["图片快传"],
                        RelayMode.TEXT to s["阅后即焚文本"],
                    ),
                    selected = form.mode,
                    onSelect = viewModel::setRelayMode,
                )

                Spacer(modifier = Modifier.height(12.dp))

                // Spec Pills Row
                val lim = stats?.stats
                Row(
                    modifier = Modifier.horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    val maxSingle = when (form.mode) {
                        RelayMode.FILES -> AndroidFileHelper.formatBytes(lim?.maxFileSize ?: (2L * 1024 * 1024 * 1024))
                        RelayMode.IMAGES -> AndroidFileHelper.formatBytes(lim?.maxImageSize ?: (25L * 1024 * 1024))
                        RelayMode.TEXT -> AndroidFileHelper.formatBytes(lim?.maxTextBytes ?: (512L * 1024))
                    }
                    KettuBadge(text = "上限 $maxSingle", tone = BadgeTone.NEUTRAL)
                    if (form.e2eeEnabled) {
                        KettuBadge(text = "AES-256-GCM 零知识加密", tone = BadgeTone.GREEN)
                    }
                    if (form.burnAfterRead) {
                        KettuBadge(text = s["阅后即焚"], tone = BadgeTone.FOX)
                    }
                }

                Spacer(modifier = Modifier.height(12.dp))

                if (form.mode == RelayMode.TEXT) {
                    OutlinedTextField(
                        value = form.textContent,
                        onValueChange = viewModel::updateRelayText,
                        placeholder = {
                            Text(text = s["输入需要中转的文本、代码片段或临时凭据…"], color = kt.muted, fontSize = 13.5.sp)
                        },
                        textStyle = TextStyle(
                            fontFamily = FontFamily.Monospace,
                            fontSize = 13.5.sp,
                            color = kt.ink,
                        ),
                        minLines = 5,
                        maxLines = 10,
                        shape = RoundedCornerShape(14.dp),
                        colors = kettuTextFieldColors(),
                        modifier = Modifier.fillMaxWidth(),
                    )
                } else {
                    val dropShape = RoundedCornerShape(15.dp)
                    if (form.selectedFiles.isEmpty()) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(dropShape)
                                .background(kt.soft)
                                .border(1.dp, kt.lineStrong, dropShape)
                                .clickable {
                                    if (form.mode == RelayMode.IMAGES) {
                                        imagePicker.launch(
                                            PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly),
                                        )
                                    } else {
                                        filePicker.launch(arrayOf("*/*"))
                                    }
                                }
                                .padding(vertical = 26.dp, horizontal = 16.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(46.dp)
                                    .clip(RoundedCornerShape(13.dp))
                                    .background(kt.foxSoft),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    imageVector = if (form.mode == RelayMode.IMAGES) Icons.Outlined.Image else Icons.Outlined.CloudUpload,
                                    contentDescription = null,
                                    tint = kt.fox,
                                    modifier = Modifier.size(24.dp),
                                )
                            }
                            Spacer(modifier = Modifier.height(10.dp))
                            Text(
                                text = if (form.mode == RelayMode.IMAGES) s["选择图片"] else s["选择文件"],
                                color = kt.ink,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                            )
                            Spacer(modifier = Modifier.height(4.dp))
                            Text(
                                text = "支持 8~32MB 自适应分片断点续传与系统分享菜单直接投递",
                                color = kt.muted,
                                fontSize = 12.sp,
                            )
                        }
                    } else {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(dropShape)
                                .background(kt.soft)
                                .border(1.dp, kt.line, dropShape)
                                .padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                val totalBytes = form.selectedFiles.sumOf { it.size }
                                Text(
                                    text = "${form.selectedFiles.size} 项 · ${AndroidFileHelper.formatBytes(totalBytes)}",
                                    color = kt.ink,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.SemiBold,
                                )
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    KettuSecondaryButton(
                                        text = s["继续添加"],
                                        icon = Icons.Outlined.Add,
                                        onClick = {
                                            if (form.mode == RelayMode.IMAGES) {
                                                imagePicker.launch(
                                                    PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly),
                                                )
                                            } else {
                                                filePicker.launch(arrayOf("*/*"))
                                            }
                                        },
                                    )
                                    KettuSecondaryButton(
                                        text = s["清空"],
                                        onClick = viewModel::clearRelaySelection,
                                    )
                                }
                            }
                            form.selectedFiles.forEach { file ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(kt.card)
                                        .border(1.dp, kt.line, RoundedCornerShape(10.dp))
                                        .padding(horizontal = 10.dp, vertical = 7.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Description,
                                        contentDescription = null,
                                        tint = kt.blue,
                                        modifier = Modifier.size(17.dp),
                                    )
                                    Spacer(modifier = Modifier.width(8.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = file.name,
                                            color = kt.ink,
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Text(
                                            text = AndroidFileHelper.formatBytes(file.size),
                                            color = kt.muted,
                                            fontSize = 11.sp,
                                        )
                                    }
                                    IconButton(
                                        onClick = { viewModel.removeRelayFile(file.uri) },
                                        modifier = Modifier.size(28.dp),
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Close,
                                            contentDescription = "Remove",
                                            tint = kt.muted,
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.height(12.dp))

                // Optional Title
                OutlinedTextField(
                    value = form.title,
                    onValueChange = viewModel::updateRelayTitle,
                    placeholder = { Text(text = s["可选标题或备注"], color = kt.muted, fontSize = 13.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    colors = kettuTextFieldColors(),
                    modifier = Modifier.fillMaxWidth(),
                )

                Spacer(modifier = Modifier.height(10.dp))

                // TTL Selector Pills
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = "${s["有效期"]}:",
                        color = kt.muted,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                    TTL_OPTIONS.forEach { (sec, label) ->
                        val active = form.ttlSeconds == sec
                        KettuBadge(
                            text = label,
                            tone = if (active) BadgeTone.FOX else BadgeTone.NEUTRAL,
                            onClick = { viewModel.updateRelayTtl(sec) },
                        )
                    }
                }

                Spacer(modifier = Modifier.height(10.dp))

                // Security Toggles
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    KettuToggleCard(
                        title = s["端到端加密 (E2EE)"],
                        subtitle = s["密钥仅存于 #key= 链接片段，服务器零知情"],
                        icon = Icons.Outlined.EnhancedEncryption,
                        checked = form.e2eeEnabled,
                        onCheckedChange = viewModel::updateRelayE2ee,
                    )
                    KettuToggleCard(
                        title = s["阅后即焚"],
                        subtitle = s["提取或下载 1 次后立即物理销毁"],
                        icon = Icons.Outlined.LocalFireDepartment,
                        checked = form.burnAfterRead,
                        onCheckedChange = viewModel::updateRelayBurn,
                    )
                    KettuToggleCard(
                        title = s["访问密码保护"],
                        icon = Icons.Outlined.Lock,
                        checked = form.passwordEnabled,
                        onCheckedChange = viewModel::updateRelayPasswordEnabled,
                    )
                    if (form.passwordEnabled) {
                        OutlinedTextField(
                            value = form.password,
                            onValueChange = viewModel::updateRelayPassword,
                            placeholder = { Text("设置 4~64 位访问提取密码", color = kt.muted, fontSize = 13.sp) },
                            singleLine = true,
                            visualTransformation = PasswordVisualTransformation(),
                            shape = RoundedCornerShape(12.dp),
                            colors = kettuTextFieldColors(),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                if (form.errorMessage.isNotBlank()) {
                    Spacer(modifier = Modifier.height(10.dp))
                    Text(
                        text = form.errorMessage,
                        color = kt.red,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                    )
                }

                // Live Chunked Upload Progress Bar
                if (form.uploading) {
                    val prog = form.uploadProgress
                    Spacer(modifier = Modifier.height(12.dp))
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(kt.soft)
                            .border(1.dp, kt.line, RoundedCornerShape(12.dp))
                            .padding(12.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            val pct = if (prog != null && prog.totalBytes > 0L) {
                                ((prog.uploadedBytes * 100L) / prog.totalBytes).toInt().coerceIn(0, 100)
                            } else {
                                0
                            }
                            Text(
                                text = if (prog?.phase == "committing") "正在校验与合并分片…" else "上传中 $pct%",
                                color = kt.ink,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                            )
                            if (prog != null && prog.bytesPerSecond > 0L) {
                                Text(
                                    text = "${AndroidFileHelper.formatBytes(prog.bytesPerSecond)}/s",
                                    color = kt.fox,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Bold,
                                )
                            }
                        }
                        Spacer(modifier = Modifier.height(8.dp))
                        if (prog != null && prog.totalBytes > 0L) {
                            LinearProgressIndicator(
                                progress = { (prog.uploadedBytes.toFloat() / prog.totalBytes.toFloat()).coerceIn(0f, 1f) },
                                color = kt.fox,
                                trackColor = kt.iceStrong,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(7.dp)
                                    .clip(RoundedCornerShape(99.dp)),
                            )
                        } else {
                            LinearProgressIndicator(
                                color = kt.fox,
                                trackColor = kt.iceStrong,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(7.dp)
                                    .clip(RoundedCornerShape(99.dp)),
                            )
                        }
                        Spacer(modifier = Modifier.height(8.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = prog?.let {
                                    "${AndroidFileHelper.formatBytes(it.uploadedBytes)} / ${AndroidFileHelper.formatBytes(it.totalBytes)}"
                                } ?: "处理中…",
                                color = kt.muted,
                                fontSize = 11.5.sp,
                            )
                            KettuSecondaryButton(
                                text = "取消",
                                danger = true,
                                onClick = viewModel::cancelActiveUpload,
                            )
                        }
                    }
                } else {
                    Spacer(modifier = Modifier.height(14.dp))
                    val actionLabel = when (form.mode) {
                        RelayMode.TEXT -> if (form.e2eeEnabled) s["创建加密文本"] else s["创建文本分享"]
                        else -> if (form.e2eeEnabled) s["开始加密上传"] else s["开始上传"]
                    }
                    KettuPrimaryButton(
                        text = actionLabel,
                        icon = Icons.Outlined.CloudUpload,
                        useFoxAccent = true,
                        enabled = stats?.allowUpload != false,
                        onClick = viewModel::submitRelayUpload,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }

        // 4. Recent Local Encrypted History
        if (history.isNotEmpty()) {
            item {
                Text(
                    text = s["最近记录"],
                    color = kt.muted,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(horizontal = 4.dp),
                )
            }
            items(history.take(8), key = { it.id }) { entry ->
                KettuCard(padding = PaddingValues(horizontal = 14.dp, vertical = 11.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.clickable {
                            viewModel.handleSmartInput(entry.shareUrl.ifBlank { entry.code })
                        },
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                KettuBadge(
                                    text = entry.code,
                                    tone = if (entry.direction == "upload") BadgeTone.FOX else BadgeTone.BLUE,
                                )
                                if (entry.e2ee) {
                                    KettuBadge(text = "E2EE", tone = BadgeTone.GREEN)
                                }
                                Text(
                                    text = entry.title,
                                    color = kt.ink,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Spacer(modifier = Modifier.height(3.dp))
                            Text(
                                text = "${entry.kind.uppercase()} · ${AndroidFileHelper.formatBytes(entry.totalSize)} · ${entry.serverUrl.removePrefix("http://").removePrefix("https://")}",
                                color = kt.muted,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        IconButton(
                            onClick = {
                                copyToClipboard(context, "DropRelay Share", entry.shareUrl)
                                viewModel.showToast("已复制分享链接")
                            },
                        ) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = "Copy", tint = kt.muted, modifier = Modifier.size(18.dp))
                        }
                        IconButton(
                            onClick = { viewModel.handleSmartInput(entry.shareUrl.ifBlank { entry.code }) },
                        ) {
                            Icon(Icons.Outlined.ArrowOutward, contentDescription = "Open", tint = kt.ink, modifier = Modifier.size(18.dp))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CreatedResultCard(
    bundle: CreatedRelayBundle,
    onCopyLink: () -> Unit,
    onCopyCode: () -> Unit,
    onShareSystem: () -> Unit,
    onDestroy: () -> Unit,
    onDismiss: () -> Unit,
) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    KettuCard(containerColor = kt.card) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                KettuBadge(text = "创建成功", tone = BadgeTone.GREEN)
                if (bundle.item.e2ee) {
                    KettuBadge(text = "本地零知识二维码", tone = BadgeTone.FOX)
                }
            }
            IconButton(onClick = onDismiss, modifier = Modifier.size(28.dp)) {
                Icon(Icons.Outlined.Close, contentDescription = "Close", tint = kt.muted, modifier = Modifier.size(18.dp))
            }
        }

        Spacer(modifier = Modifier.height(10.dp))
        Column(
            modifier = Modifier.fillMaxWidth(),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = bundle.item.code,
                color = kt.ink,
                fontFamily = FontFamily.Monospace,
                fontSize = 32.sp,
                fontWeight = FontWeight.ExtraBold,
                letterSpacing = 4.sp,
            )
            Text(
                text = "提取码 · 有效期 ${AndroidFileHelper.formatDurationSeconds(bundle.item.ttlSeconds.toLong())}",
                color = kt.muted,
                fontSize = 12.sp,
            )
            Spacer(modifier = Modifier.height(12.dp))
            LocalQrCodeCard(
                content = bundle.shareUrl,
                size = 180.dp,
                caption = if (bundle.item.e2ee) "含 #key= 解密密钥 · 浏览器本地生成" else "扫码直接取件",
            )
        }

        Spacer(modifier = Modifier.height(14.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            KettuPrimaryButton(
                text = s["复制链接"],
                icon = Icons.Outlined.ContentCopy,
                useFoxAccent = true,
                onClick = onCopyLink,
                modifier = Modifier.weight(1f),
            )
            KettuPrimaryButton(
                text = s["系统分享"],
                icon = Icons.Outlined.Share,
                onClick = onShareSystem,
                modifier = Modifier.weight(1f),
            )
        }
        Spacer(modifier = Modifier.height(8.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            KettuSecondaryButton(
                text = s["复制提取码"],
                onClick = onCopyCode,
                modifier = Modifier.weight(1f),
            )
            if (bundle.manageToken.isNotBlank()) {
                KettuSecondaryButton(
                    text = s["立即销毁"],
                    icon = Icons.Outlined.DeleteForever,
                    danger = true,
                    onClick = onDestroy,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
fun kettuTextFieldColors() = OutlinedTextFieldDefaults.colors(
    focusedTextColor = LocalKettuPalette.current.ink,
    unfocusedTextColor = LocalKettuPalette.current.ink,
    focusedContainerColor = LocalKettuPalette.current.card,
    unfocusedContainerColor = LocalKettuPalette.current.soft,
    focusedBorderColor = LocalKettuPalette.current.blue,
    unfocusedBorderColor = LocalKettuPalette.current.lineStrong,
    cursorColor = LocalKettuPalette.current.fox,
)

fun copyToClipboard(context: Context, label: String, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
    cm.setPrimaryClip(ClipData.newPlainText(label, text))
}

fun sharePlainText(context: Context, text: String) {
    val send = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, text)
    }
    context.startActivity(Intent.createChooser(send, "DropRelay 分享"))
}
