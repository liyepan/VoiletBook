package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun UsersScreen(
    currentUser: User?,
    users: List<User>,
    loading: Boolean,
    onRefresh: () -> Unit,
    onCreateUser: (email: String, password: String, nickname: String) -> Unit,
    onResetPassword: (user: User, password: String) -> Unit,
    onDeleteUser: (user: User) -> Unit
) {
    if (currentUser?.isAdmin != true) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Text("仅管理员可以访问用户管理", color = VoiletColors.InkSecondary)
        }
        return
    }
    var showCreate by remember { mutableStateOf(false) }
    var resetTarget by remember { mutableStateOf<User?>(null) }
    var deleteTarget by remember { mutableStateOf<User?>(null) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 32.dp, vertical = 26.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text("用户管理", style = MaterialTheme.typography.headlineMedium, color = VoiletColors.InkPrimary)
                Spacer(Modifier.height(4.dp))
                Text("共 " + users.size + " 个账号 · 由管理员创建账号并分配密码，公开注册已关闭", style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                IconButton(onClick = onRefresh) {
                    Icon(Icons.Rounded.Refresh, contentDescription = "刷新", tint = VoiletColors.InkSecondary)
                }
                Button(
                    onClick = { showCreate = true },
                    shape = RoundedCornerShape(11.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                ) {
                    Icon(Icons.Rounded.Add, null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("新建用户", fontWeight = FontWeight.SemiBold)
                }
            }
        }

        Spacer(Modifier.height(22.dp))

        if (loading && users.isEmpty()) {
            Box(Modifier.fillMaxWidth().height(200.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = VoiletColors.Primary)
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                users.forEach { u ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(VoiletColors.Surface)
                            .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(14.dp))
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        UserAvatarCircle(user = u, size = 42.dp)
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    u.displayName,
                                    style = MaterialTheme.typography.titleMedium,
                                    color = VoiletColors.InkPrimary,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Spacer(Modifier.width(8.dp))
                                Box(
                                    Modifier
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(if (u.isAdmin) VoiletColors.PrimarySoft else VoiletColors.SurfaceVariant)
                                        .padding(horizontal = 6.dp, vertical = 2.dp)
                                ) {
                                    Text(
                                        if (u.isAdmin) "管理员" else "普通用户",
                                        fontSize = 11.sp,
                                        color = if (u.isAdmin) VoiletColors.Primary else VoiletColors.InkSecondary,
                                        fontWeight = FontWeight.Medium
                                    )
                                }
                            }
                            Spacer(Modifier.height(3.dp))
                            Text(
                                "@" + u.username + "  ·  " + u.email,
                                style = MaterialTheme.typography.bodySmall,
                                color = VoiletColors.InkMuted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        if (u.isAdmin) {
                            Text("由环境变量管理", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkMuted)
                        } else {
                            OutlinedButton(onClick = { resetTarget = u }) {
                                Icon(Icons.Rounded.Lock, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("重置密码")
                            }
                            Spacer(Modifier.width(6.dp))
                            IconButton(onClick = { deleteTarget = u }) {
                                Icon(Icons.Rounded.Delete, contentDescription = "删除用户", tint = VoiletColors.Danger)
                            }
                        }
                    }
                }
            }
        }
    }

    if (showCreate) {
        CreateUserDialog(
            onDismiss = { showCreate = false },
            onConfirm = { email, password, nickname ->
                showCreate = false
                onCreateUser(email, password, nickname)
            }
        )
    }
    resetTarget?.let { target ->
        ResetPasswordDialog(
            user = target,
            onDismiss = { resetTarget = null },
            onConfirm = { pw ->
                resetTarget = null
                onResetPassword(target, pw)
            }
        )
    }
    deleteTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { deleteTarget = null },
            title = { Text("删除用户", fontWeight = FontWeight.Bold) },
            text = { Text("确定要删除用户「" + target.displayName + "」(@" + target.username + ") 吗？该用户的收藏与阅读进度也会一并删除。") },
            confirmButton = {
                Button(
                    onClick = { deleteTarget = null; onDeleteUser(target) },
                    colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Danger)
                ) { Text("确认删除") }
            },
            dismissButton = { TextButton(onClick = { deleteTarget = null }) { Text("取消") } }
        )
    }
}

@Composable
private fun CreateUserDialog(
    onDismiss: () -> Unit,
    onConfirm: (String, String, String) -> Unit
) {
    var email by remember { mutableStateOf("") }
    var nickname by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var confirm by remember { mutableStateOf("") }
    val mismatch = confirm.isNotEmpty() && confirm != password
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("新建用户", fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.widthIn(min = 360.dp)) {
                Text("系统会自动为新用户分配随机用户名（vb_xxxxxxxx），用户可使用用户名或邮箱登录。", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary)
                OutlinedTextField(value = email, onValueChange = { email = it }, label = { Text("邮箱") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(value = nickname, onValueChange = { nickname = it }, label = { Text("昵称（可选）") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(value = password, onValueChange = { password = it }, label = { Text("密码（至少 6 位）") }, visualTransformation = PasswordVisualTransformation(), singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(value = confirm, onValueChange = { confirm = it }, label = { Text("确认密码") }, visualTransformation = PasswordVisualTransformation(), singleLine = true, isError = mismatch, modifier = Modifier.fillMaxWidth())
                if (mismatch) Text("两次输入的密码不一致", style = MaterialTheme.typography.bodySmall, color = VoiletColors.Danger)
            }
        },
        confirmButton = {
            Button(
                enabled = email.isNotBlank() && password.length >= 6 && confirm == password,
                onClick = { onConfirm(email.trim(), password, nickname.trim()) },
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) { Text("创建") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("取消") } }
    )
}

@Composable
private fun ResetPasswordDialog(
    user: User,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit
) {
    var password by remember { mutableStateOf("") }
    var confirm by remember { mutableStateOf("") }
    val mismatch = confirm.isNotEmpty() && confirm != password
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("重置密码", fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.widthIn(min = 340.dp)) {
                Text("为「" + user.displayName + "」(@" + user.username + ") 设置新密码。", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary)
                OutlinedTextField(value = password, onValueChange = { password = it }, label = { Text("新密码（至少 6 位）") }, visualTransformation = PasswordVisualTransformation(), singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(value = confirm, onValueChange = { confirm = it }, label = { Text("确认新密码") }, visualTransformation = PasswordVisualTransformation(), singleLine = true, isError = mismatch, modifier = Modifier.fillMaxWidth())
                if (mismatch) Text("两次输入的密码不一致", style = MaterialTheme.typography.bodySmall, color = VoiletColors.Danger)
            }
        },
        confirmButton = {
            Button(
                enabled = password.length >= 6 && confirm == password,
                onClick = { onConfirm(password) },
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) { Text("保存") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("取消") } }
    )
}
