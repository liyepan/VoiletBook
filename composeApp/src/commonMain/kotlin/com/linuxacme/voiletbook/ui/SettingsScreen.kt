package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.linuxacme.voiletbook.model.SystemInfo
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.model.WebDAVConfig
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun SettingsScreen(
    currentUser: User?,
    systemInfo: SystemInfo,
    webdavConfig: WebDAVConfig?,
    webdavStatusMsg: String?,
    webdavStatusOk: Boolean?,
    onOpenLogin: () -> Unit,
    onLogout: () -> Unit,
    onUpdateNickname: (String) -> Unit,
    onPickAvatar: () -> Unit,
    onSaveWebDAV: (url: String, user: String, pass: String, dir: String) -> Unit,
    onTestWebDAV: (url: String, user: String, pass: String, dir: String) -> Unit
) {
    var nickname by remember(currentUser?.nickname) { mutableStateOf(currentUser?.nickname.orEmpty()) }
    var wdUrl by remember(webdavConfig?.url) { mutableStateOf(webdavConfig?.url.orEmpty()) }
    var wdUser by remember(webdavConfig?.username) { mutableStateOf(webdavConfig?.username.orEmpty()) }
    var wdPass by remember { mutableStateOf("") }
    var wdDir by remember(webdavConfig?.baseDir) { mutableStateOf(webdavConfig?.baseDir?.ifBlank { "/VoiletBook" } ?: "/VoiletBook") }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 32.dp, vertical = 26.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        Column {
            Text("设置", style = MaterialTheme.typography.headlineMedium, color = VoiletColors.InkPrimary)
            Spacer(Modifier.height(4.dp))
            Text("管理个人资料与 WebDAV 电子书存储服务", style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
        }

        // 1. Account & Profile Card
        SettingsCard(title = "个人资料") {
            if (currentUser == null) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text("当前尚未登录，登录后可自定义头像昵称并同步收藏。", style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
                    Button(
                        onClick = onOpenLogin,
                        colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                    ) { Text("登录 / 注册") }
                }
            } else {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                    UserAvatarCircle(user = currentUser, size = 60.dp)
                    Column(modifier = Modifier.weight(1f)) {
                        Text(currentUser.displayName, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        Text("用户名: @${currentUser.username}  ·  邮箱: ${currentUser.email}", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary)
                    }
                    OutlinedButton(onClick = onPickAvatar) {
                        Icon(Icons.Rounded.AccountCircle, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("更换头像")
                    }
                    OutlinedButton(
                        onClick = onLogout,
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = VoiletColors.Danger)
                    ) { Text("退出登录") }
                }
                Spacer(Modifier.height(14.dp))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    OutlinedTextField(
                        value = nickname,
                        onValueChange = { nickname = it },
                        label = { Text("昵称") },
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                    Button(
                        onClick = { if (nickname.isNotBlank()) onUpdateNickname(nickname.trim()) },
                        colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                    ) { Text("保存昵称") }
                }
            }
        }

        // 2. WebDAV Configuration Card
        SettingsCard(title = "WebDAV 图书存储配置") {
            if (currentUser?.isAdmin != true) {
                val statusText = if (systemInfo.webdavConfigured) "WebDAV 存储已由管理员配置就绪。" else "WebDAV 尚未配置，请使用管理员账号登录进行配置。"
                Text(statusText, style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
            } else {
                Text(
                    text = "WebDAV 账号与密码会加密保存在 SQLite 数据库中；普通用户只需登录 VoiletBook 即可无缝阅读，无需知晓 WebDAV 凭据。",
                    style = MaterialTheme.typography.bodySmall,
                    color = VoiletColors.InkSecondary
                )
                Spacer(Modifier.height(14.dp))
                OutlinedTextField(
                    value = wdUrl,
                    onValueChange = { wdUrl = it },
                    label = { Text("WebDAV 服务器地址 (URL)") },
                    placeholder = { Text("例如 https://dav.example.com/dav") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.fillMaxWidth()) {
                    OutlinedTextField(
                        value = wdUser,
                        onValueChange = { wdUser = it },
                        label = { Text("WebDAV 用户名") },
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                    OutlinedTextField(
                        value = wdPass,
                        onValueChange = { wdPass = it },
                        label = { Text("WebDAV 密码") },
                        placeholder = { Text(if (webdavConfig?.hasPassword == true) "已保存（留空保持不变）" else "请输入密码") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                }
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = wdDir,
                    onValueChange = { wdDir = it },
                    label = { Text("存储目录路径") },
                    placeholder = { Text("/VoiletBook") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                if (!webdavStatusMsg.isNullOrBlank()) {
                    Spacer(Modifier.height(10.dp))
                    val tint = if (webdavStatusOk == true) VoiletColors.Success else VoiletColors.Danger
                    Text(webdavStatusMsg, style = MaterialTheme.typography.bodySmall, color = tint, fontWeight = FontWeight.Medium)
                }
                Spacer(Modifier.height(14.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    OutlinedButton(onClick = { onTestWebDAV(wdUrl.trim(), wdUser.trim(), wdPass, wdDir.trim()) }) {
                        Icon(Icons.Rounded.Refresh, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("测试连接")
                    }
                    Button(
                        onClick = {
                            onSaveWebDAV(wdUrl.trim(), wdUser.trim(), wdPass, wdDir.trim())
                            wdPass = ""
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                    ) {
                        Icon(Icons.Rounded.Check, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("保存配置")
                    }
                }
            }
        }

        // 3. System Info Card
        SettingsCard(title = "系统信息") {
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                StatTile("版本", "v${systemInfo.version}")
                StatTile("藏书总数", "${systemInfo.totalBooks} 本")
                StatTile("书架分类", "${systemInfo.totalShelves} 个")
                StatTile("WebDAV 状态", if (systemInfo.webdavConfigured) "已配置" else "未配置")
            }
        }
    }
}

@Composable
private fun SettingsCard(title: String, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(VoiletColors.Surface)
            .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(16.dp))
            .padding(20.dp)
    ) {
        Text(title, style = MaterialTheme.typography.titleMedium, color = VoiletColors.InkPrimary, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(14.dp))
        content()
    }
}

@Composable
private fun StatTile(label: String, value: String) {
    Column(
        modifier = Modifier
            .clip(RoundedCornerShape(10.dp))
            .background(VoiletColors.SurfaceVariant)
            .padding(horizontal = 16.dp, vertical = 10.dp)
    ) {
        Text(label, style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkMuted)
        Spacer(Modifier.height(2.dp))
        Text(value, style = MaterialTheme.typography.titleMedium, color = VoiletColors.InkPrimary, fontWeight = FontWeight.SemiBold)
    }
}