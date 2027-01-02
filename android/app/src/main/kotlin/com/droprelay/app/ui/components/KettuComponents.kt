package com.droprelay.app.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.ui.theme.LocalKettuPalette

@Composable
fun KettuCard(
    modifier: Modifier = Modifier,
    padding: PaddingValues = PaddingValues(16.dp),
    containerColor: Color? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val kt = LocalKettuPalette.current
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = containerColor ?: kt.card,
        border = BorderStroke(1.dp, kt.line),
        shadowElevation = if (kt.isDark) 0.dp else 1.dp,
    ) {
        Column(modifier = Modifier.padding(padding), content = content)
    }
}

enum class BadgeTone { NEUTRAL, FOX, BLUE, GREEN, AMBER, RED }

@Composable
fun KettuBadge(
    text: String,
    tone: BadgeTone = BadgeTone.NEUTRAL,
    icon: ImageVector? = null,
    onClick: (() -> Unit)? = null,
) {
    val kt = LocalKettuPalette.current
    val (bg, fg) = when (tone) {
        BadgeTone.NEUTRAL -> kt.ice to kt.text
        BadgeTone.FOX -> kt.foxSoft to kt.fox
        BadgeTone.BLUE -> kt.blueSoft to kt.blue
        BadgeTone.GREEN -> kt.greenSoft to kt.green
        BadgeTone.AMBER -> kt.amberSoft to kt.amber
        BadgeTone.RED -> kt.redSoft to kt.red
    }
    val shape = RoundedCornerShape(999.dp)
    Row(
        modifier = Modifier
            .clip(shape)
            .background(bg)
            .border(1.dp, kt.line, shape)
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
            .padding(horizontal = 10.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        if (icon != null) {
            Icon(imageVector = icon, contentDescription = null, tint = fg, modifier = Modifier.size(13.dp))
        }
        Text(
            text = text,
            color = fg,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * 4dp inset segmented control matching DropRelay Web `.tabs` Kettu design.
 */
@Composable
fun <T> KettuSegmentedRow(
    options: List<Pair<T, String>>,
    selected: T,
    onSelect: (T) -> Unit,
    modifier: Modifier = Modifier,
) {
    val kt = LocalKettuPalette.current
    val outerShape = RoundedCornerShape(14.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(outerShape)
            .background(kt.ice)
            .border(1.dp, kt.line, outerShape)
            .padding(4.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        options.forEach { (value, label) ->
            val isSelected = value == selected
            val itemShape = RoundedCornerShape(10.dp)
            Box(
                modifier = Modifier
                    .weight(1f)
                    .clip(itemShape)
                    .background(if (isSelected) kt.card else Color.Transparent)
                    .then(
                        if (isSelected) Modifier.border(1.dp, kt.line, itemShape) else Modifier,
                    )
                    .clickable { onSelect(value) }
                    .padding(vertical = 9.dp, horizontal = 6.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = label,
                    color = if (isSelected) kt.ink else kt.muted,
                    fontSize = 13.sp,
                    fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
fun KettuToggleCard(
    title: String,
    subtitle: String? = null,
    icon: ImageVector? = null,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val kt = LocalKettuPalette.current
    val shape = RoundedCornerShape(13.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(if (checked) kt.foxSoft.copy(alpha = if (kt.isDark) 0.55f else 0.7f) else kt.soft)
            .border(1.dp, if (checked) kt.fox.copy(alpha = 0.35f) else kt.line, shape)
            .clickable { onCheckedChange(!checked) }
            .padding(horizontal = 12.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = if (checked) kt.fox else kt.muted,
                modifier = Modifier.size(18.dp),
            )
            Spacer(modifier = Modifier.width(10.dp))
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                color = kt.ink,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.SemiBold,
            )
            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    color = kt.muted,
                    fontSize = 11.5.sp,
                    lineHeight = 15.sp,
                )
            }
        }
        Spacer(modifier = Modifier.width(8.dp))
        Switch(
            checked = checked,
            onCheckedChange = onCheckedChange,
            colors = SwitchDefaults.colors(
                checkedThumbColor = Color.White,
                checkedTrackColor = kt.fox,
                uncheckedThumbColor = kt.muted,
                uncheckedTrackColor = kt.iceStrong,
                uncheckedBorderColor = Color.Transparent,
            ),
        )
    }
}

@Composable
fun KettuPrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    icon: ImageVector? = null,
    useFoxAccent: Boolean = false,
) {
    val kt = LocalKettuPalette.current
    val bg = if (useFoxAccent) kt.fox else kt.solid
    val fg = if (useFoxAccent) Color.White else kt.onSolid
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.height(48.dp),
        shape = RoundedCornerShape(13.dp),
        colors = ButtonDefaults.buttonColors(
            containerColor = bg,
            contentColor = fg,
            disabledContainerColor = kt.iceStrong,
            disabledContentColor = kt.muted,
        ),
    ) {
        if (icon != null) {
            Icon(imageVector = icon, contentDescription = null, modifier = Modifier.size(18.dp))
            Spacer(modifier = Modifier.width(7.dp))
        }
        Text(text = text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
    }
}

@Composable
fun KettuSecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    icon: ImageVector? = null,
    danger: Boolean = false,
) {
    val kt = LocalKettuPalette.current
    val fg = if (danger) kt.red else kt.ink
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.height(42.dp),
        shape = RoundedCornerShape(11.dp),
        border = BorderStroke(1.dp, if (danger) kt.red.copy(alpha = 0.35f) else kt.lineStrong),
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = if (danger) kt.redSoft else kt.soft,
            contentColor = fg,
        ),
        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
    ) {
        if (icon != null) {
            Icon(imageVector = icon, contentDescription = null, modifier = Modifier.size(16.dp))
            Spacer(modifier = Modifier.width(5.dp))
        }
        Text(text = text, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
    }
}

/**
 * Renders a 100% locally generated ZXing QR code (safe for `#key=` zero-knowledge links).
 */
@Composable
fun LocalQrCodeCard(
    content: String,
    size: Dp = 196.dp,
    caption: String? = null,
) {
    val kt = LocalKettuPalette.current
    val bitmap = remember(content) {
        runCatching { AndroidFileHelper.generateLocalQrBitmap(content, sizePx = 560) }.getOrNull()
    }
    if (bitmap != null) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier
                .clip(RoundedCornerShape(16.dp))
                .background(Color.White)
                .border(1.dp, kt.lineStrong, RoundedCornerShape(16.dp))
                .padding(12.dp),
        ) {
            Image(
                bitmap = bitmap.asImageBitmap(),
                contentDescription = "Local QR Code",
                contentScale = ContentScale.Fit,
                modifier = Modifier.size(size),
            )
            if (!caption.isNullOrBlank()) {
                Spacer(modifier = Modifier.height(6.dp))
                Text(
                    text = caption,
                    color = Color(0xFF475569),
                    style = MaterialTheme.typography.labelSmall,
                )
            }
        }
    }
}

@Composable
fun StatusDot(online: Boolean) {
    val kt = LocalKettuPalette.current
    Box(
        modifier = Modifier
            .size(7.dp)
            .clip(CircleShape)
            .background(if (online) kt.green else kt.amber),
    )
}
