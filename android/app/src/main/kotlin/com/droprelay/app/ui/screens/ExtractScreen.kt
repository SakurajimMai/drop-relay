package com.droprelay.app.ui.screens

import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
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
import com.droprelay.app.ui.components.BadgeTone
import com.droprelay.app.ui.components.KettuBadge
import com.droprelay.app.ui.components.KettuCard
import com.droprelay.app.ui.components.KettuPrimaryButton
import com.droprelay.app.ui.components.KettuSecondaryButton
import com.droprelay.app.ui.i18n.LocalUiStrings
import com.droprelay.app.ui.theme.LocalKettuPalette
import com.droprelay.kit.model.ExtractedRelayBundle
import com.droprelay.kit.model.FileEntryView

@Composable
fun ExtractScreen(viewModel: DropRelayViewModel) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    val context = LocalContext.current
    val state by viewModel.extractState.collectAsState()

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            KettuCard {
                Text(
                    text = "取件与本地零知识解密",
                    color = kt.ink,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = "支持 4/6 位提取码、完整加密分享链接（自动解析 #key=）与扫码取件",
                    color = kt.muted,
                    fontSize = 12.sp,
                )
                Spacer(modifier = Modifier.height(12.dp))

                OutlinedTextField(
                    value = state.rawInput,
                    onValueChange = viewModel::updateExtractInput,
                    placeholder = { Text(s["输入提取码或粘贴分享链接"], color = kt.muted, fontSize = 13.5.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    colors = kettuTextFieldColors(),
                    trailingIcon = {
                        Row {
                            IconButton(
                                onClick = {
                                    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                    val txt = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString()?.trim().orEmpty()
                                    if (txt.isNotBlank()) {
                                        viewModel.updateExtractInput(txt)
                                        viewModel.submitExtract()
                                    } else {
                                        viewModel.showToast("剪贴板为空")
                                    }
                                },
                            ) {
                                Icon(Icons.Outlined.ContentPaste, contentDescription = "Paste", tint = kt.muted)
                            }
                            IconButton(onClick = { viewModel.setQrScannerVisible(true) }) {
                                Icon(Icons.Outlined.QrCodeScanner, contentDescription = s["扫码"], tint = kt.fox)
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                )

                if (state.requiresPassword) {
                    Spacer(modifier = Modifier.height(10.dp))
                    OutlinedTextField(
                        value = state.passwordInput,
                        onValueChange = viewModel::updateExtractPassword,
                        placeholder = { Text("输入该分享的访问提取密码", color = kt.muted, fontSize = 13.5.sp) },
                        singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        shape = RoundedCornerShape(12.dp),
                        colors = kettuTextFieldColors(),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                if (state.extracted?.needsE2eeKey == true) {
                    Spacer(modifier = Modifier.height(10.dp))
                    OutlinedTextField(
                        value = state.e2eeKeyInput,
                        onValueChange = viewModel::updateExtractE2eeKey,
                        placeholder = { Text("粘贴端到端解密密钥 (#key=...) 或完整加密链接", color = kt.muted, fontSize = 13.sp) },
                        singleLine = true,
                        leadingIcon = { Icon(Icons.Outlined.Key, contentDescription = null, tint = kt.fox) },
                        shape = RoundedCornerShape(12.dp),
                        colors = kettuTextFieldColors(),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                if (state.errorMessage.isNotBlank()) {
                    Spacer(modifier = Modifier.height(8.dp))
                    Text(
                        text = state.errorMessage,
                        color = kt.red,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                    )
                }

                Spacer(modifier = Modifier.height(12.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    KettuPrimaryButton(
                        text = when {
                            state.loading -> "提取中…"
                            state.extracted?.needsE2eeKey == true -> "本地解密内容"
                            else -> s["立即取件"]
                        },
                        useFoxAccent = true,
                        enabled = !state.loading,
                        onClick = viewModel::submitExtract,
                        modifier = Modifier.weight(1f),
                    )
                    if (state.extracted != null || state.rawInput.isNotBlank()) {
                        KettuSecondaryButton(
                            text = s["清空"],
                            onClick = viewModel::clearExtractedView,
                        )
                    }
                }
            }
        }

        // Saved Download Banner
        state.lastSaved?.let { saved ->
            item {
                KettuCard(
                    containerColor = kt.greenSoft,
                    padding = PaddingValues(horizontal = 14.dp, vertical = 11.dp),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "已保存至系统下载目录",
                                color = kt.green,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = "Downloads/DropRelay/${saved.displayName}",
                                color = kt.ink,
                                fontSize = 12.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Spacer(modifier = Modifier.width(8.dp))
                        KettuSecondaryButton(
                            text = "打开",
                            icon = Icons.AutoMirrored.Outlined.OpenInNew,
                            onClick = {
                                val openIntent = Intent(Intent.ACTION_VIEW).apply {
                                    setDataAndType(saved.uri, saved.mimeType)
                                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                                }
                                runCatching {
                                    context.startActivity(Intent.createChooser(openIntent, saved.displayName))
                                }.onFailure {
                                    viewModel.showToast("已保存在系统「下载/DropRelay」文件夹中")
                                }
                            },
                        )
                    }
                }
            }
        }

        // Extracted Content Display
        val bundle = state.extracted
        if (bundle != null && !bundle.needsE2eeKey) {
            item {
                ExtractedMetadataHeader(
                    bundle = bundle,
                    downloadingId = state.downloadingFileId,
                    downloadPct = state.downloadPercent,
                    onDownloadZip = viewModel::saveExtractedZip,
                )
            }

            if (bundle.item.kind == "txt") {
                item {
                    val txt = bundle.textContent.orEmpty()
                    KettuCard {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = bundle.item.title.ifBlank { "文本内容" },
                                color = kt.ink,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Bold,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                KettuSecondaryButton(
                                    text = "复制全文",
                                    icon = Icons.Outlined.ContentCopy,
                                    onClick = {
                                        copyToClipboard(context, "DropRelay Note", txt)
                                        viewModel.showToast("已复制文本内容")
                                    },
                                )
                                KettuSecondaryButton(
                                    text = s["系统分享"],
                                    icon = Icons.Outlined.Share,
                                    onClick = { sharePlainText(context, txt) },
                                )
                            }
                        }
                        Spacer(modifier = Modifier.height(10.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(kt.codeBg)
                                .border(1.dp, kt.line, RoundedCornerShape(12.dp))
                                .padding(12.dp),
                        ) {
                            SelectionContainer {
                                Text(
                                    text = txt,
                                    style = TextStyle(
                                        fontFamily = FontFamily.Monospace,
                                        fontSize = 13.sp,
                                        lineHeight = 19.sp,
                                        color = kt.ink,
                                    ),
                                )
                            }
                        }
                    }
                }
            } else if (bundle.item.kind == "img") {
                items(bundle.item.files, key = { it.id }) { imgFile ->
                    DecryptedGalleryImageCard(
                        viewModel = viewModel,
                        bundle = bundle,
                        file = imgFile,
                        isDownloading = state.downloadingFileId == imgFile.id,
                        onSave = {
                            viewModel.saveExtractedSingleFile(imgFile.id, imgFile.name, imgFile.mimeType)
                        },
                    )
                }
            } else {
                items(bundle.item.files, key = { it.id }) { file ->
                    KettuCard(padding = PaddingValues(13.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Description,
                                contentDescription = null,
                                tint = kt.blue,
                                modifier = Modifier.size(22.dp),
                            )
                            Spacer(modifier = Modifier.width(10.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = file.name,
                                    color = kt.ink,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                val shaHint = if (file.sha256.length >= 10) " · SHA256 ${file.sha256.take(8)}" else ""
                                Text(
                                    text = AndroidFileHelper.formatBytes(file.size) + shaHint,
                                    color = kt.muted,
                                    fontSize = 11.5.sp,
                                )
                            }
                            Spacer(modifier = Modifier.width(8.dp))
                            KettuPrimaryButton(
                                text = if (state.downloadingFileId == file.id) "${state.downloadPercent}%" else s["保存到下载"],
                                icon = Icons.Outlined.Download,
                                enabled = state.downloadingFileId == null,
                                onClick = {
                                    viewModel.saveExtractedSingleFile(file.id, file.name, file.mimeType)
                                },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ExtractedMetadataHeader(
    bundle: ExtractedRelayBundle,
    downloadingId: String?,
    downloadPct: Int,
    onDownloadZip: () -> Unit,
) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    val item = bundle.item

    KettuCard {
        Row(
            modifier = Modifier.horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            KettuBadge(text = "提取码 ${item.code}", tone = BadgeTone.FOX)
            if (item.e2ee) {
                KettuBadge(text = "AES-256-GCM 已本地解密", tone = BadgeTone.GREEN)
            }
            if (item.burnedNow) {
                KettuBadge(text = "阅后即焚 · 云端已销毁", tone = BadgeTone.RED)
            } else if (item.remainingSeconds > 0L) {
                KettuBadge(text = "剩余 ${AndroidFileHelper.formatDurationSeconds(item.remainingSeconds)}", tone = BadgeTone.BLUE)
            }
        }

        if (item.title.isNotBlank()) {
            Spacer(modifier = Modifier.height(8.dp))
            Text(
                text = item.title,
                color = kt.ink,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
            )
        }

        Spacer(modifier = Modifier.height(4.dp))
        Text(
            text = "共 ${item.fileCount.coerceAtLeast(1)} 项 · 总大小 ${AndroidFileHelper.formatBytes(item.totalSize)}",
            color = kt.muted,
            fontSize = 12.sp,
        )

        if (item.kind != "txt" && item.files.size > 1) {
            Spacer(modifier = Modifier.height(12.dp))
            KettuPrimaryButton(
                text = if (downloadingId == "zip") "打包下载中 $downloadPct%…" else s["打包下载全部 (.zip)"],
                icon = Icons.Outlined.FolderZip,
                useFoxAccent = true,
                enabled = downloadingId == null,
                onClick = onDownloadZip,
                modifier = Modifier.fillMaxWidth(),
            )
        }

        if (downloadingId != null) {
            Spacer(modifier = Modifier.height(10.dp))
            LinearProgressIndicator(
                progress = { (downloadPct / 100f).coerceIn(0f, 1f) },
                color = kt.fox,
                trackColor = kt.iceStrong,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(6.dp)
                    .clip(RoundedCornerShape(99.dp)),
            )
        }
    }
}

@Composable
private fun DecryptedGalleryImageCard(
    viewModel: DropRelayViewModel,
    bundle: ExtractedRelayBundle,
    file: FileEntryView,
    isDownloading: Boolean,
    onSave: () -> Unit,
) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    var bitmap by remember(bundle.item.code, file.id) { mutableStateOf<Bitmap?>(null) }
    var failed by remember(bundle.item.code, file.id) { mutableStateOf(false) }

    LaunchedEffect(bundle.item.code, file.id, bundle.e2eeKeyString) {
        val loaded = viewModel.loadGalleryBitmap(bundle, file.id)
        if (loaded != null) bitmap = loaded else failed = true
    }

    KettuCard(padding = PaddingValues(12.dp)) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 180.dp, max = 320.dp)
                .clip(RoundedCornerShape(12.dp))
                .background(kt.soft),
            contentAlignment = Alignment.Center,
        ) {
            when {
                bitmap != null -> {
                    Image(
                        bitmap = bitmap!!.asImageBitmap(),
                        contentDescription = file.name,
                        contentScale = ContentScale.Fit,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                failed -> {
                    Text(text = "图片预览加载失败，可直接下载原图", color = kt.muted, fontSize = 12.5.sp)
                }
                else -> {
                    CircularProgressIndicator(color = kt.fox, modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                }
            }
        }
        Spacer(modifier = Modifier.height(10.dp))
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = file.name,
                    color = kt.ink,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = AndroidFileHelper.formatBytes(file.size),
                    color = kt.muted,
                    fontSize = 11.5.sp,
                )
            }
            KettuSecondaryButton(
                text = if (isDownloading) "保存中…" else s["保存到下载"],
                icon = Icons.Outlined.Download,
                enabled = !isDownloading,
                onClick = onSave,
            )
        }
    }
}
