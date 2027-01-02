package com.droprelay.app

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CloudUpload
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.droprelay.app.data.AppThemeMode
import com.droprelay.app.ui.AppTab
import com.droprelay.app.ui.DropRelayViewModel
import com.droprelay.app.ui.components.QrScannerSheet
import com.droprelay.app.ui.components.StatusDot
import com.droprelay.app.ui.i18n.DropRelayI18n
import com.droprelay.app.ui.i18n.LocalUiStrings
import com.droprelay.app.ui.i18n.UiStrings
import com.droprelay.app.ui.screens.ExtractScreen
import com.droprelay.app.ui.screens.FeedbackScreen
import com.droprelay.app.ui.screens.P2pScreen
import com.droprelay.app.ui.screens.RelayScreen
import com.droprelay.app.ui.screens.SettingsScreen
import com.droprelay.app.ui.theme.DropRelayTheme
import com.droprelay.app.ui.theme.LocalKettuPalette

class MainActivity : ComponentActivity() {
    private val viewModel: DropRelayViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) {
            viewModel.handleIncomingIntent(intent)
        }
        setContent {
            val themeMode by viewModel.prefs.themeMode.collectAsState()
            val manualLang by viewModel.prefs.manualLanguage.collectAsState()
            val sysDark = isSystemInDarkTheme()
            val isDark = when (themeMode) {
                AppThemeMode.LIGHT -> false
                AppThemeMode.DARK -> true
                AppThemeMode.SYSTEM -> sysDark
            }

            LaunchedEffect(isDark) {
                enableEdgeToEdge(
                    statusBarStyle = if (isDark) {
                        SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
                    } else {
                        SystemBarStyle.light(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT)
                    },
                    navigationBarStyle = if (isDark) {
                        SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
                    } else {
                        SystemBarStyle.light(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT)
                    },
                )
            }

            val resolvedLang = remember(manualLang) {
                DropRelayI18n.resolveActiveLanguage(manualLang)
            }

            CompositionLocalProvider(LocalUiStrings provides UiStrings(resolvedLang)) {
                DropRelayTheme(themeMode = themeMode) {
                    DropRelayRootScaffold(viewModel = viewModel, isDark = isDark)
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        viewModel.handleIncomingIntent(intent)
    }
}

@Composable
private fun DropRelayRootScaffold(
    viewModel: DropRelayViewModel,
    isDark: Boolean,
) {
    val kt = LocalKettuPalette.current
    val s = LocalUiStrings.current

    val currentTab by viewModel.currentTab.collectAsState()
    val servers by viewModel.prefs.servers.collectAsState()
    val activeServerId by viewModel.prefs.activeServerId.collectAsState()
    val serverOnline by viewModel.serverOnline.collectAsState()
    val toastMsg by viewModel.toastMessage.collectAsState()
    val showQrScanner by viewModel.showQrScanner.collectAsState()

    val activeServer = remember(servers, activeServerId) {
        servers.firstOrNull { it.id == activeServerId } ?: servers.first()
    }

    val snackbarHostState = remember { SnackbarHostState() }
    var showLangMenu by remember { mutableStateOf(false) }

    LaunchedEffect(toastMsg) {
        val msg = toastMsg
        if (!msg.isNullOrBlank()) {
            viewModel.consumeToast()
            snackbarHostState.showSnackbar(msg)
        }
    }

    if (showQrScanner) {
        QrScannerSheet(
            onDismiss = { viewModel.setQrScannerVisible(false) },
            onResult = { decoded ->
                viewModel.setQrScannerVisible(false)
                viewModel.handleSmartInput(decoded)
            },
            onError = { err ->
                viewModel.showToast(err)
            },
        )
    }

    Scaffold(
        containerColor = kt.page,
        snackbarHost = { SnackbarHost(hostState = snackbarHostState) },
        topBar = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(kt.card)
                    .statusBarsPadding(),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    // Brand + Active Server Capsule
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.weight(1f),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(32.dp)
                                .clip(RoundedCornerShape(9.dp))
                                .background(kt.fox),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.CloudUpload,
                                contentDescription = null,
                                tint = Color.White,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                        Spacer(modifier = Modifier.width(9.dp))
                        Column(
                            modifier = Modifier.clickable { viewModel.selectTab(AppTab.SETTINGS) },
                        ) {
                            Text(
                                text = "DropRelay",
                                color = kt.ink,
                                fontSize = 16.sp,
                                fontWeight = FontWeight.ExtraBold,
                                letterSpacing = (-0.3).sp,
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp),
                            ) {
                                StatusDot(online = serverOnline == true)
                                Text(
                                    text = activeServer.url.removePrefix("https://").removePrefix("http://"),
                                    color = kt.muted,
                                    fontSize = 11.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }

                    // Top Right Actions: Scan QR, Theme Toggle, 8-Language Picker (No AUTO row!)
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        IconButton(onClick = { viewModel.setQrScannerVisible(true) }) {
                            Icon(
                                imageVector = Icons.Outlined.QrCodeScanner,
                                contentDescription = s["扫码"],
                                tint = kt.fox,
                                modifier = Modifier.size(21.dp),
                            )
                        }
                        IconButton(
                            onClick = {
                                viewModel.setThemeMode(if (isDark) AppThemeMode.LIGHT else AppThemeMode.DARK)
                            },
                        ) {
                            Icon(
                                imageVector = if (isDark) Icons.Outlined.LightMode else Icons.Outlined.DarkMode,
                                contentDescription = s["外观主题"],
                                tint = kt.ink,
                                modifier = Modifier.size(20.dp),
                            )
                        }
                        Box {
                            IconButton(onClick = { showLangMenu = true }) {
                                Icon(
                                    imageVector = Icons.Outlined.Language,
                                    contentDescription = s["界面语言"],
                                    tint = kt.ink,
                                    modifier = Modifier.size(20.dp),
                                )
                            }
                            DropdownMenu(
                                expanded = showLangMenu,
                                onDismissRequest = { showLangMenu = false },
                                containerColor = kt.card,
                            ) {
                                DropRelayI18n.SUPPORTED_LANGUAGES.forEach { lang ->
                                    val selected = lang.code == s.langCode
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = lang.nativeLabel,
                                                color = if (selected) kt.fox else kt.ink,
                                                fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
                                                fontSize = 13.5.sp,
                                            )
                                        },
                                        onClick = {
                                            showLangMenu = false
                                            viewModel.setLanguage(lang.code)
                                        },
                                    )
                                }
                            }
                        }
                    }
                }
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(kt.line)
                        .padding(top = 1.dp),
                )
            }
        },
        bottomBar = {
            Column {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(kt.line)
                        .padding(top = 1.dp),
                )
                NavigationBar(
                    containerColor = kt.card,
                    tonalElevation = 0.dp,
                ) {
                    val navItems = listOf(
                        Triple(AppTab.RELAY, s["快传"], Icons.Outlined.CloudUpload),
                        Triple(AppTab.EXTRACT, s["取件"], Icons.Outlined.Download),
                        Triple(AppTab.P2P, s["飞传"], Icons.Outlined.SwapHoriz),
                        Triple(AppTab.FEEDBACK, s["反馈"], Icons.Outlined.Forum),
                        Triple(AppTab.SETTINGS, s["设置"], Icons.Outlined.Settings),
                    )
                    navItems.forEach { (tab, label, icon) ->
                        val selected = currentTab == tab
                        NavigationBarItem(
                            selected = selected,
                            onClick = { viewModel.selectTab(tab) },
                            icon = { Icon(imageVector = icon, contentDescription = label, modifier = Modifier.size(21.dp)) },
                            label = {
                                Text(
                                    text = label,
                                    fontSize = 11.5.sp,
                                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                                    maxLines = 1,
                                )
                            },
                            colors = NavigationBarItemDefaults.colors(
                                selectedIconColor = kt.fox,
                                selectedTextColor = kt.fox,
                                indicatorColor = kt.foxSoft,
                                unselectedIconColor = kt.muted,
                                unselectedTextColor = kt.muted,
                            ),
                        )
                    }
                }
            }
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .background(kt.page),
        ) {
            when (currentTab) {
                AppTab.RELAY -> RelayScreen(viewModel)
                AppTab.EXTRACT -> ExtractScreen(viewModel)
                AppTab.P2P -> P2pScreen(viewModel)
                AppTab.FEEDBACK -> FeedbackScreen(viewModel)
                AppTab.SETTINGS -> SettingsScreen(viewModel)
            }
        }
    }
}
