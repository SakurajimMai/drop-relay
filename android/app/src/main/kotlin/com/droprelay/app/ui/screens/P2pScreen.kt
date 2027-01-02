package com.droprelay.app.ui.screens

import android.content.Intent
import androidx.activity.compose.rememberLauncherForActivityResult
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material.icons.outlined.AttachFile
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.QrCode2
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.WifiTethering
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.p2p.P2pChatItemUi
import com.droprelay.app.p2p.P2pConnectionStatus
import com.droprelay.app.ui.DropRelayViewModel
import com.droprelay.app.ui.components.BadgeTone
import com.droprelay.app.ui.components.KettuBadge
import com.droprelay.app.ui.components.KettuCard
import com.droprelay.app.ui.components.KettuPrimaryButton
import com.droprelay.app.ui.components.KettuSecondaryButton
import com.droprelay.app.ui.components.KettuToggleCard
import com.droprelay.app.ui.components.LocalQrCodeCard
import com.droprelay.app.ui.components.StatusDot
import com.droprelay.app.ui.i18n.LocalUiStrings
import com.droprelay.app.ui.theme.LocalKettuPalette

@Composable
fun P2pScreen(viewModel: DropRelayViewModel) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    val context = LocalContext.current
    val p2p by viewModel.p2pState.collectAsState()

    var peerCodeInput by remember { mutableStateOf("") }
    var chatText by remember { mutableStateOf("") }
    var showMyQrDialog by remember { mutableStateOf(false) }
    var showEditNickDialog by remember { mutableStateOf(false) }

    LaunchedEffect(p2p.lastNotice) {
        if (p2p.lastNotice.isNotBlank()) {
            viewModel.showToast(p2p.lastNotice)
        }
    }

    val sendFilesLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments(),
    ) { uris ->
        val picked = uris.mapNotNull { AndroidFileHelper.inspectUri(context, it) }
        if (picked.isNotEmpty()) {
            viewModel.p2pManager.sendFiles(picked)
        }
    }

    if (showMyQrDialog) {
        AlertDialog(
            onDismissRequest = { showMyQrDialog = false },
            containerColor = kt.card,
            title = {
                Text("扫码与本机配对 (${p2p.myDeviceId})", color = kt.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold)
            },
            text = {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    LocalQrCodeCard(
                        content = p2p.pairQrUrl,
                        size = 200.dp,
                        caption = "${p2p.myNickname} · ID ${p2p.myDeviceId}",
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    Text(
                        text = "电脑或另一台手机打开 /p2p 扫码即可建立直连通道",
                        color = kt.muted,
                        fontSize = 12.sp,
                    )
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        copyToClipboard(context, "DropRelay P2P", p2p.pairQrUrl)
                        viewModel.showToast("已复制配对链接")
                        showMyQrDialog = false
                    },
                ) {
                    Text("复制配对链接", color = kt.fox, fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showMyQrDialog = false }) {
                    Text("关闭", color = kt.muted)
                }
            },
        )
    }

    if (showEditNickDialog) {
        var draftNick by remember(p2p.myNickname) { mutableStateOf(p2p.myNickname) }
        AlertDialog(
            onDismissRequest = { showEditNickDialog = false },
            containerColor = kt.card,
            title = { Text("修改设备英文昵称", color = kt.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = draftNick,
                    onValueChange = { draftNick = it },
                    singleLine = true,
                    colors = kettuTextFieldColors(),
                    shape = RoundedCornerShape(12.dp),
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        viewModel.setP2pNickname(draftNick)
                        showEditNickDialog = false
                    },
                ) {
                    Text("保存", color = kt.fox, fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showEditNickDialog = false }) {
                    Text("取消", color = kt.muted)
                }
            },
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .imePadding(),
    ) {
        LazyColumn(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            // 1. My Device Identity & Quick Pairing Card
            item {
                KettuCard(padding = PaddingValues(14.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                StatusDot(online = p2p.status == P2pConnectionStatus.CONNECTED)
                                Text(
                                    text = s["本机设备 ID"],
                                    color = kt.muted,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                )
                                Text(
                                    text = "· ${p2p.myNickname}",
                                    color = kt.text,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.clickable { showEditNickDialog = true },
                                )
                                Icon(
                                    imageVector = Icons.Outlined.Edit,
                                    contentDescription = "Edit Nickname",
                                    tint = kt.muted,
                                    modifier = Modifier
                                        .size(13.dp)
                                        .clickable { showEditNickDialog = true },
                                )
                            }
                            Spacer(modifier = Modifier.height(2.dp))
                            Text(
                                text = p2p.myDeviceId,
                                color = kt.ink,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 25.sp,
                                fontWeight = FontWeight.ExtraBold,
                                letterSpacing = 3.sp,
                                modifier = Modifier.clickable {
                                    copyToClipboard(context, "P2P ID", p2p.myDeviceId)
                                    viewModel.showToast("已复制本机 ID：${p2p.myDeviceId}")
                                },
                            )
                        }

                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            KettuSecondaryButton(
                                text = "配对码",
                                icon = Icons.Outlined.QrCode2,
                                onClick = { showMyQrDialog = true },
                            )
                            KettuSecondaryButton(
                                text = s["扫码"],
                                icon = Icons.Outlined.QrCodeScanner,
                                onClick = { viewModel.setQrScannerVisible(true) },
                            )
                        }
                    }

                    Spacer(modifier = Modifier.height(10.dp))

                    // Manual 6-digit Peer ID pairing input
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedTextField(
                            value = peerCodeInput,
                            onValueChange = { peerCodeInput = it.filter { ch -> ch.isDigit() }.take(6) },
                            placeholder = { Text("输入对方 6 位数字 ID 配对", color = kt.muted, fontSize = 13.sp) },
                            singleLine = true,
                            shape = RoundedCornerShape(12.dp),
                            colors = kettuTextFieldColors(),
                            modifier = Modifier.weight(1f),
                        )
                        KettuPrimaryButton(
                            text = "连接",
                            useFoxAccent = true,
                            onClick = {
                                viewModel.p2pManager.requestPair(peerCodeInput)
                                peerCodeInput = ""
                            },
                        )
                    }

                    Spacer(modifier = Modifier.height(10.dp))

                    // LAN Auto-Discovery & Confirm-Before-Receive Toggles
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        KettuToggleCard(
                            title = s["同局域网自动发现"],
                            icon = Icons.Outlined.WifiTethering,
                            checked = p2p.discoverable,
                            onCheckedChange = viewModel::setP2pDiscoverable,
                        )
                        KettuToggleCard(
                            title = s["接收文件前需我确认"],
                            checked = p2p.confirmBeforeReceive,
                            onCheckedChange = viewModel::setP2pConfirmReceive,
                        )
                    }

                    // Discovered LAN Peers Quick-Connect Chips
                    if (p2p.lanPeers.isNotEmpty()) {
                        Spacer(modifier = Modifier.height(10.dp))
                        Text(
                            text = "附近同网在线设备（点击即配对）：",
                            color = kt.muted,
                            fontSize = 11.5.sp,
                        )
                        Spacer(modifier = Modifier.height(6.dp))
                        Row(
                            modifier = Modifier.horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            p2p.lanPeers.forEach { lp ->
                                KettuBadge(
                                    text = "${lp.nickname} (${lp.id})",
                                    tone = BadgeTone.BLUE,
                                    onClick = { viewModel.p2pManager.requestPair(lp.id, via = "lan") },
                                )
                            }
                        }
                    }

                    // Active Paired Peers Channel Selector
                    if (p2p.pairedPeers.isNotEmpty()) {
                        Spacer(modifier = Modifier.height(10.dp))
                        Row(
                            modifier = Modifier.horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            KettuBadge(
                                text = "群发 (${p2p.pairedPeers.size})",
                                tone = if (p2p.selectedPeerId == "all") BadgeTone.FOX else BadgeTone.NEUTRAL,
                                onClick = { viewModel.p2pManager.selectPeer("all") },
                            )
                            p2p.pairedPeers.forEach { peer ->
                                val modeTag = if (peer.transport == "webrtc") "P2P直连" else "极速中转"
                                KettuBadge(
                                    text = "${peer.nickname} · $modeTag",
                                    tone = if (p2p.selectedPeerId == peer.id) BadgeTone.FOX else BadgeTone.GREEN,
                                    onClick = { viewModel.p2pManager.selectPeer(peer.id) },
                                )
                            }
                        }
                    }
                }
            }

            // 2. Chat & File Transfer Stream
            if (p2p.messages.isEmpty()) {
                item {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 28.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = if (p2p.pairedPeers.isEmpty()) {
                                "扫码或输入对方 6 位 ID 配对后即可点对点秒传文件与消息"
                            } else {
                                "已建立通道，点击下方回形针选择任意大小文件直传"
                            },
                            color = kt.muted,
                            fontSize = 12.5.sp,
                        )
                    }
                }
            } else {
                items(p2p.messages, key = { it.id }) { msg ->
                    P2pMessageBubble(
                        msg = msg,
                        onAccept = { viewModel.p2pManager.acceptIncomingFile(msg.transferId) },
                        onReject = { viewModel.p2pManager.rejectIncomingFile(msg.transferId) },
                        onCancel = { viewModel.p2pManager.cancelTransfer(msg.transferId) },
                        onOpenSaved = { uri ->
                            val openIntent = Intent(Intent.ACTION_VIEW).apply {
                                setDataAndType(uri, msg.fileMime.ifBlank { "*/*" })
                                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                            }
                            runCatching {
                                context.startActivity(Intent.createChooser(openIntent, msg.fileName))
                            }.onFailure {
                                viewModel.showToast("已保存至 Downloads/DropRelay/${msg.fileName}")
                            }
                        },
                    )
                }
            }
        }

        // Bottom Message & Multi-File Send Bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(kt.card)
                .border(1.dp, kt.line)
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            IconButton(
                onClick = {
                    if (p2p.pairedPeers.isEmpty()) {
                        viewModel.showToast("请先连接至少一台设备后再发送文件")
                    } else {
                        sendFilesLauncher.launch(arrayOf("*/*"))
                    }
                },
            ) {
                Icon(Icons.Outlined.AttachFile, contentDescription = "Send File", tint = kt.fox)
            }
            OutlinedTextField(
                value = chatText,
                onValueChange = { chatText = it },
                placeholder = {
                    Text(
                        text = if (p2p.pairedPeers.isEmpty()) "配对设备后可发送消息与文件" else "发送即时文本消息…",
                        color = kt.muted,
                        fontSize = 13.sp,
                    )
                },
                singleLine = true,
                shape = RoundedCornerShape(12.dp),
                colors = kettuTextFieldColors(),
                modifier = Modifier.weight(1f),
            )
            IconButton(
                onClick = {
                    if (chatText.isNotBlank()) {
                        viewModel.p2pManager.sendTextMessage(chatText)
                        chatText = ""
                    }
                },
            ) {
                Icon(Icons.AutoMirrored.Outlined.Send, contentDescription = "Send", tint = kt.ink)
            }
        }
    }
}

@Composable
private fun P2pMessageBubble(
    msg: P2pChatItemUi,
    onAccept: () -> Unit,
    onReject: () -> Unit,
    onCancel: () -> Unit,
    onOpenSaved: (android.net.Uri) -> Unit,
) {
    val kt = LocalKettuPalette.current
    Column(
        modifier = Modifier.fillMaxWidth(),
        horizontalAlignment = if (msg.outgoing) Alignment.End else Alignment.Start,
    ) {
        Text(
            text = if (msg.outgoing) "我 → ${msg.peerNickname}" else msg.peerNickname,
            color = kt.muted,
            fontSize = 11.sp,
            modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
        )
        val bubbleBg = if (msg.outgoing) kt.foxSoft else kt.card
        val shape = RoundedCornerShape(15.dp)

        Column(
            modifier = Modifier
                .fillMaxWidth(0.88f)
                .clip(shape)
                .background(bubbleBg)
                .border(1.dp, kt.line, shape)
                .padding(12.dp),
        ) {
            if (!msg.isFile) {
                Text(text = msg.text, color = kt.ink, fontSize = 13.5.sp)
            } else {
                Text(
                    text = msg.fileName,
                    color = kt.ink,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(modifier = Modifier.height(3.dp))
                val statusLabel = when (msg.status) {
                    "awaiting_confirm" -> if (msg.outgoing) "等待对方确认接收…" else "请求向您发送文件"
                    "streaming" -> "${if (msg.outgoing) "发送中" else "接收中"} ${msg.progressPercent}% ${msg.speedLabel}"
                    "done" -> "${if (msg.outgoing) "发送完成" else "已保存至下载"} ${msg.speedLabel}".trim()
                    "rejected" -> "已拒绝或已取消"
                    else -> msg.speedLabel.ifBlank { "传输异常" }
                }
                Text(
                    text = "${AndroidFileHelper.formatBytes(msg.fileSize)} · $statusLabel",
                    color = when (msg.status) {
                        "done" -> kt.green
                        "rejected", "error" -> kt.red
                        else -> kt.text
                    },
                    fontSize = 11.5.sp,
                )

                if (msg.status == "streaming") {
                    Spacer(modifier = Modifier.height(8.dp))
                    LinearProgressIndicator(
                        progress = { (msg.progressPercent / 100f).coerceIn(0f, 1f) },
                        color = kt.fox,
                        trackColor = kt.iceStrong,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(6.dp)
                            .clip(RoundedCornerShape(99.dp)),
                    )
                }

                if (!msg.outgoing && msg.status == "awaiting_confirm") {
                    Spacer(modifier = Modifier.height(10.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        KettuPrimaryButton(
                            text = "确认接收",
                            icon = Icons.Outlined.Check,
                            useFoxAccent = true,
                            onClick = onAccept,
                            modifier = Modifier.weight(1f),
                        )
                        KettuSecondaryButton(
                            text = "拒绝",
                            icon = Icons.Outlined.Close,
                            danger = true,
                            onClick = onReject,
                        )
                    }
                } else if (msg.status == "streaming" || (msg.outgoing && msg.status == "awaiting_confirm")) {
                    Spacer(modifier = Modifier.height(8.dp))
                    KettuSecondaryButton(
                        text = "取消传输",
                        danger = true,
                        onClick = onCancel,
                    )
                } else if (!msg.outgoing && msg.status == "done" && msg.savedUri != null) {
                    Spacer(modifier = Modifier.height(8.dp))
                    KettuSecondaryButton(
                        text = "打开文件",
                        icon = Icons.AutoMirrored.Outlined.OpenInNew,
                        onClick = { onOpenSaved(msg.savedUri) },
                    )
                }
            }
        }
    }
}
