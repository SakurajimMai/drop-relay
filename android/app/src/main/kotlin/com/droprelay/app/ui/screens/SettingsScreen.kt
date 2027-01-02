package com.droprelay.app.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.BuildConfig
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.data.AppThemeMode
import com.droprelay.app.ui.DropRelayViewModel
import com.droprelay.app.ui.components.BadgeTone
import com.droprelay.app.ui.components.KettuBadge
import com.droprelay.app.ui.components.KettuCard
import com.droprelay.app.ui.components.KettuSecondaryButton
import com.droprelay.app.ui.components.KettuSegmentedRow
import com.droprelay.app.ui.i18n.DropRelayI18n
import com.droprelay.app.ui.i18n.LocalUiStrings
import com.droprelay.app.ui.theme.LocalKettuPalette
import kotlinx.coroutines.launch

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SettingsScreen(viewModel: DropRelayViewModel) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current
    val scope = rememberCoroutineScope()

    val stats by viewModel.stats.collectAsState()
    val servers by viewModel.prefs.servers.collectAsState()
    val activeServerId by viewModel.prefs.activeServerId.collectAsState()
    val probes by viewModel.serverProbes.collectAsState()
    val themeMode by viewModel.prefs.themeMode.collectAsState()
    val history by viewModel.prefs.history.collectAsState()

    var showAddServerDialog by remember { mutableStateOf(false) }

    if (showAddServerDialog) {
        var srvName by remember { mutableStateOf("") }
        var srvUrl by remember { mutableStateOf("") }
        var probeHint by remember { mutableStateOf("") }
        var probing by remember { mutableStateOf(false) }

        AlertDialog(
            onDismissRequest = { showAddServerDialog = false },
            containerColor = kt.card,
            title = { Text(s["添加自建服务器"], color = kt.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = srvName,
                        onValueChange = { srvName = it },
                        placeholder = { Text("节点名称（如：家庭 NAS / 正式域名）", color = kt.muted, fontSize = 13.sp) },
                        singleLine = true,
                        shape = RoundedCornerShape(11.dp),
                        colors = kettuTextFieldColors(),
                    )
                    OutlinedTextField(
                        value = srvUrl,
                        onValueChange = {
                            srvUrl = it
                            probeHint = ""
                        },
                        placeholder = { Text("https://drop.example.com 或 192.168.1.10:8090", color = kt.muted, fontSize = 13.sp) },
                        singleLine = true,
                        shape = RoundedCornerShape(11.dp),
                        colors = kettuTextFieldColors(),
                    )
                    if (probeHint.isNotBlank()) {
                        Text(
                            text = probeHint,
                            color = if (probeHint.startsWith("✓")) kt.green else kt.red,
                            fontSize = 12.sp,
                        )
                    }
                    KettuSecondaryButton(
                        text = if (probing) "正在探测连通性…" else "测试服务器连通性",
                        enabled = !probing && srvUrl.isNotBlank(),
                        onClick = {
                            probing = true
                            scope.launch {
                                val res = viewModel.client.probeServer(srvUrl)
                                probing = false
                                probeHint = if (res.reachable) {
                                    "✓ 连接成功 (${res.latencyMs} ms · ${res.stats?.siteTitle ?: "DropRelay"})"
                                } else {
                                    "✗ 连接失败：${res.errorMessage ?: "不可达"}"
                                }
                            }
                        },
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = srvUrl.isNotBlank(),
                    onClick = {
                        viewModel.switchOrAddServer(srvName, srvUrl)
                        showAddServerDialog = false
                    },
                ) {
                    Text("保存并切换", color = kt.fox, fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showAddServerDialog = false }) {
                    Text("取消", color = kt.muted)
                }
            },
        )
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // 1. Caller Per-IP 4D Quota Card (Matches DropRelay Web v1.2.9+)
        item {
            KettuCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = s["当前 IP 配额"],
                        color = kt.ink,
                        fontSize = 15.5.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    KettuBadge(
                        text = stats?.siteTitle ?: "DropRelay",
                        tone = BadgeTone.BLUE,
                    )
                }
                Spacer(modifier = Modifier.height(10.dp))
                val q = stats?.ipQuota
                if (q == null) {
                    Text("正在读取当前节点配额状态…", color = kt.muted, fontSize = 12.5.sp)
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        QuotaProgressRow(
                            label = "在存空间",
                            usedText = AndroidFileHelper.formatBytes(q.activeUsedBytes),
                            limitText = if (q.activeLimitBytes > 0) AndroidFileHelper.formatBytes(q.activeLimitBytes) else "不限",
                            ratio = if (q.activeLimitBytes > 0) q.activeUsedBytes.toFloat() / q.activeLimitBytes.toFloat() else 0f,
                        )
                        QuotaProgressRow(
                            label = "在存条目",
                            usedText = "${q.activeUsedItems} 项",
                            limitText = if (q.activeLimitItems > 0) "${q.activeLimitItems} 项" else "不限",
                            ratio = if (q.activeLimitItems > 0) q.activeUsedItems.toFloat() / q.activeLimitItems.toFloat() else 0f,
                        )
                        QuotaProgressRow(
                            label = "窗口流量 (${q.windowSeconds}s)",
                            usedText = AndroidFileHelper.formatBytes(q.uploadUsedBytes),
                            limitText = if (q.uploadLimitBytes > 0) AndroidFileHelper.formatBytes(q.uploadLimitBytes) else "不限",
                            ratio = if (q.uploadLimitBytes > 0) q.uploadUsedBytes.toFloat() / q.uploadLimitBytes.toFloat() else 0f,
                        )
                        QuotaProgressRow(
                            label = "窗口频次 (${q.windowSeconds}s)",
                            usedText = "${q.uploadUsedCount} 次",
                            limitText = if (q.uploadLimitCount > 0) "${q.uploadLimitCount} 次" else "不限",
                            ratio = if (q.uploadLimitCount > 0) q.uploadUsedCount.toFloat() / q.uploadLimitCount.toFloat() else 0f,
                        )
                    }
                }
            }
        }

        // 2. Multi-Server Node Switcher
        item {
            KettuCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = s["服务器节点"],
                        color = kt.ink,
                        fontSize = 15.5.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        KettuSecondaryButton(
                            text = "测速",
                            icon = Icons.Outlined.Refresh,
                            onClick = viewModel::probeAllServers,
                        )
                        KettuSecondaryButton(
                            text = "添加",
                            icon = Icons.Outlined.Add,
                            onClick = { showAddServerDialog = true },
                        )
                    }
                }
                Spacer(modifier = Modifier.height(10.dp))
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    servers.forEach { srv ->
                        val isActive = srv.id == activeServerId
                        val probe = probes[srv.id]
                        val rowShape = RoundedCornerShape(13.dp)
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(rowShape)
                                .background(if (isActive) kt.foxSoft else kt.soft)
                                .border(1.dp, if (isActive) kt.fox.copy(alpha = 0.4f) else kt.line, rowShape)
                                .clickable { viewModel.selectServer(srv) }
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                imageVector = if (isActive) Icons.Outlined.CheckCircle else Icons.Outlined.Dns,
                                contentDescription = null,
                                tint = if (isActive) kt.fox else kt.muted,
                                modifier = Modifier.size(19.dp),
                            )
                            Spacer(modifier = Modifier.width(10.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Text(
                                        text = srv.name,
                                        color = kt.ink,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    if (srv.isPreset) {
                                        KettuBadge(text = "预设正式服", tone = BadgeTone.FOX)
                                    }
                                }
                                Text(
                                    text = srv.url,
                                    color = kt.muted,
                                    fontSize = 11.5.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            if (probe != null) {
                                KettuBadge(
                                    text = if (probe.reachable) "${probe.latencyMs}ms" else "离线",
                                    tone = if (probe.reachable) BadgeTone.GREEN else BadgeTone.RED,
                                )
                            }
                            if (!srv.isPreset) {
                                IconButton(
                                    onClick = { viewModel.removeServer(srv.id) },
                                    modifier = Modifier.size(30.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.DeleteOutline,
                                        contentDescription = "Remove Server",
                                        tint = kt.muted,
                                        modifier = Modifier.size(17.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        // 3. Appearance & 8-Language Switcher (8 concrete languages only, silent auto-follow default)
        item {
            KettuCard {
                Text(s["外观主题"], color = kt.ink, fontSize = 15.5.sp, fontWeight = FontWeight.Bold)
                Spacer(modifier = Modifier.height(8.dp))
                KettuSegmentedRow(
                    options = listOf(
                        AppThemeMode.LIGHT to s["浅色"],
                        AppThemeMode.DARK to s["深色"],
                        AppThemeMode.SYSTEM to s["跟随系统"],
                    ),
                    selected = themeMode,
                    onSelect = viewModel::setThemeMode,
                )

                Spacer(modifier = Modifier.height(14.dp))
                Text(s["界面语言"], color = kt.ink, fontSize = 15.5.sp, fontWeight = FontWeight.Bold)
                Spacer(modifier = Modifier.height(8.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    DropRelayI18n.SUPPORTED_LANGUAGES.forEach { lang ->
                        KettuBadge(
                            text = lang.nativeLabel,
                            tone = if (s.langCode == lang.code) BadgeTone.FOX else BadgeTone.NEUTRAL,
                            onClick = { viewModel.setLanguage(lang.code) },
                        )
                    }
                }
            }
        }

        // 4. Local Vault & App Info
        item {
            KettuCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "DropRelay Android v${BuildConfig.VERSION_NAME}",
                            color = kt.ink,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Bold,
                        )
                        Text(
                            text = "100% 原生 Kotlin + Jetpack Compose · Android Keystore 加密存储",
                            color = kt.muted,
                            fontSize = 11.5.sp,
                        )
                    }
                    if (history.isNotEmpty()) {
                        KettuSecondaryButton(
                            text = "清空历史 (${history.size})",
                            danger = true,
                            onClick = {
                                viewModel.prefs.clearHistory()
                                viewModel.showToast("已清空本机历史记录")
                            },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun QuotaProgressRow(
    label: String,
    usedText: String,
    limitText: String,
    ratio: Float,
) {
    val kt = LocalKettuPalette.current
    Column {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(text = label, color = kt.text, fontSize = 12.sp, fontWeight = FontWeight.Medium)
            Text(text = "$usedText / $limitText", color = kt.ink, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
        }
        Spacer(modifier = Modifier.height(4.dp))
        LinearProgressIndicator(
            progress = { ratio.coerceIn(0f, 1f) },
            color = if (ratio > 0.85f) kt.red else kt.blue,
            trackColor = kt.iceStrong,
            modifier = Modifier
                .fillMaxWidth()
                .height(6.dp)
                .clip(RoundedCornerShape(99.dp)),
        )
    }
}
