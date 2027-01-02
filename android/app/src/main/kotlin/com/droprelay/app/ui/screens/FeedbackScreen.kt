package com.droprelay.app.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AddComment
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.ui.DropRelayViewModel
import com.droprelay.app.ui.components.BadgeTone
import com.droprelay.app.ui.components.KettuBadge
import com.droprelay.app.ui.components.KettuCard
import com.droprelay.app.ui.components.KettuPrimaryButton
import com.droprelay.app.ui.components.KettuSecondaryButton
import com.droprelay.app.ui.theme.LocalKettuPalette
import com.droprelay.kit.model.FeedbackItem

@Composable
fun FeedbackScreen(viewModel: DropRelayViewModel) {
    val kt = LocalKettuPalette.current
    val state by viewModel.feedbackState.collectAsState()
    var showCreateDialog by remember { mutableStateOf(false) }

    if (showCreateDialog) {
        CreateFeedbackDialog(
            submitting = state.submitting,
            maxChars = state.maxChars,
            onDismiss = { showCreateDialog = false },
            onSubmit = { cat, title, content, nick, contact ->
                viewModel.submitFeedback(cat, title, content, nick, contact) {
                    showCreateDialog = false
                }
            },
        )
    }

    val displayedItems = if (state.filter == "mine") state.mine else state.items

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            KettuCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "建议与问题反馈墙",
                        color = kt.ink,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier.weight(1f),
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        KettuSecondaryButton(
                            text = "刷新",
                            icon = Icons.Outlined.Refresh,
                            onClick = { viewModel.loadFeedback() },
                        )
                        if (state.enabled) {
                            KettuPrimaryButton(
                                text = "提建议",
                                icon = Icons.Outlined.AddComment,
                                useFoxAccent = true,
                                onClick = { showCreateDialog = true },
                            )
                        }
                    }
                }
                Spacer(modifier = Modifier.height(6.dp))
                Text(
                    text = "公开建议 ${state.stats.public} · 已采纳 ${state.stats.adopted} · 已回复 ${state.stats.replied}",
                    color = kt.muted,
                    fontSize = 12.sp,
                )

                Spacer(modifier = Modifier.height(10.dp))
                Row(
                    modifier = Modifier.horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    listOf(
                        "all" to "全部公开",
                        "adopted" to "已采纳",
                        "replied" to "官方已回复",
                        "mine" to "我的提交 (${state.mine.size})",
                    ).forEach { (key, label) ->
                        KettuBadge(
                            text = label,
                            tone = if (state.filter == key) BadgeTone.FOX else BadgeTone.NEUTRAL,
                            onClick = { viewModel.setFeedbackFilter(key) },
                        )
                    }
                }
            }
        }

        if (displayedItems.isEmpty() && !state.loading) {
            item {
                KettuCard {
                    Text(
                        text = if (state.filter == "mine") "本机暂无已提交的反馈记录" else "暂无符合筛选条件的公开建议",
                        color = kt.muted,
                        fontSize = 13.sp,
                    )
                }
            }
        } else {
            items(displayedItems, key = { "${state.filter}_${it.id}" }) { fb ->
                FeedbackItemCard(fb)
            }
        }
    }
}

@Composable
private fun FeedbackItemCard(fb: FeedbackItem) {
    val kt = LocalKettuPalette.current
    KettuCard(padding = PaddingValues(14.dp)) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val catLabel = when (fb.category) {
                "bug" -> "问题反馈"
                "ux" -> "体验优化"
                "other" -> "其他"
                else -> "功能建议"
            }
            KettuBadge(text = catLabel, tone = BadgeTone.BLUE)
            when (fb.status) {
                "adopted" -> KettuBadge(text = "已采纳", tone = BadgeTone.GREEN)
                "replied" -> KettuBadge(text = "已回复", tone = BadgeTone.FOX)
                else -> KettuBadge(text = "待处理", tone = BadgeTone.NEUTRAL)
            }
            if (fb.isMine) {
                KettuBadge(text = "我的", tone = BadgeTone.AMBER)
            }
        }

        if (fb.title.isNotBlank()) {
            Spacer(modifier = Modifier.height(8.dp))
            Text(text = fb.title, color = kt.ink, fontSize = 14.5.sp, fontWeight = FontWeight.Bold)
        }
        Spacer(modifier = Modifier.height(4.dp))
        Text(text = fb.content, color = kt.text, fontSize = 13.sp, lineHeight = 19.sp)

        Spacer(modifier = Modifier.height(6.dp))
        Text(
            text = "${fb.nickname.ifBlank { "匿名游客" }} · ${fb.createdAt.take(16).replace('T', ' ')}",
            color = kt.muted,
            fontSize = 11.sp,
        )

        if (fb.adminReply.isNotBlank()) {
            Spacer(modifier = Modifier.height(10.dp))
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(11.dp))
                    .background(kt.foxSoft)
                    .border(1.dp, kt.fox.copy(alpha = 0.25f), RoundedCornerShape(11.dp))
                    .padding(10.dp),
            ) {
                Text("官方回复", color = kt.fox, fontSize = 11.5.sp, fontWeight = FontWeight.Bold)
                Spacer(modifier = Modifier.height(3.dp))
                Text(fb.adminReply, color = kt.ink, fontSize = 12.5.sp)
            }
        }
    }
}

@Composable
private fun CreateFeedbackDialog(
    submitting: Boolean,
    maxChars: Int,
    onDismiss: () -> Unit,
    onSubmit: (category: String, title: String, content: String, nickname: String, contact: String) -> Unit,
) {
    val kt = LocalKettuPalette.current
    var category by remember { mutableStateOf("feature") }
    var title by remember { mutableStateOf("") }
    var content by remember { mutableStateOf("") }
    var nickname by remember { mutableStateOf("") }
    var contact by remember { mutableStateOf("") }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = kt.card,
        title = { Text("提交功能建议或问题反馈", color = kt.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf(
                        "feature" to "建议",
                        "bug" to "Bug",
                        "ux" to "体验",
                        "other" to "其他",
                    ).forEach { (k, label) ->
                        KettuBadge(
                            text = label,
                            tone = if (category == k) BadgeTone.FOX else BadgeTone.NEUTRAL,
                            onClick = { category = k },
                        )
                    }
                }
                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it.take(80) },
                    placeholder = { Text("简短标题（可选）", color = kt.muted, fontSize = 13.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(11.dp),
                    colors = kettuTextFieldColors(),
                )
                OutlinedTextField(
                    value = content,
                    onValueChange = { content = it.take(maxChars) },
                    placeholder = { Text("详细描述您的需求或问题复现步骤…", color = kt.muted, fontSize = 13.sp) },
                    minLines = 4,
                    maxLines = 6,
                    shape = RoundedCornerShape(11.dp),
                    colors = kettuTextFieldColors(),
                )
                OutlinedTextField(
                    value = nickname,
                    onValueChange = { nickname = it.take(32) },
                    placeholder = { Text("称呼（可选，默认匿名游客）", color = kt.muted, fontSize = 12.5.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(11.dp),
                    colors = kettuTextFieldColors(),
                )
            }
        },
        confirmButton = {
            TextButton(
                enabled = !submitting && content.isNotBlank(),
                onClick = { onSubmit(category, title, content, nickname, contact) },
            ) {
                Text(if (submitting) "提交中…" else "立即提交", color = kt.fox, fontWeight = FontWeight.Bold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消", color = kt.muted)
            }
        },
    )
}
