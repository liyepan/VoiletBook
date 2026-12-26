package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.linuxacme.voiletbook.model.Book
import com.linuxacme.voiletbook.model.Bookshelf
import com.linuxacme.voiletbook.model.PickedFile
import com.linuxacme.voiletbook.model.formatFileSize
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun AuthDialog(
    busy: Boolean,
    errorMsg: String?,
    onDismiss: () -> Unit,
    onLogin: (identifier: String, password: String) -> Unit,
    onRegister: (email: String, password: String, nickname: String) -> Unit
) {
    var isRegister by remember { mutableStateOf(false) }
    var identifier by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    var nickname by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(if (isRegister) "注册 VoiletBook 账号" else "登录 VoiletBook", fontWeight = FontWeight.Bold)
            }
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.widthIn(min = 340.dp)) {
                if (!isRegister) {
                    Text("支持使用随机生成的用户名或绑定邮箱登录。", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary)
                    OutlinedTextField(
                        value = identifier,
                        onValueChange = { identifier = it },
                        label = { Text("用户名或邮箱") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                } else {
                    Text("系统将自动为您分配一个随机用户名，您也可以随时使用邮箱登录。", style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary)
                    OutlinedTextField(
                        value = email,
                        onValueChange = { email = it },
                        label = { Text("绑定邮箱") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = nickname,
                        onValueChange = { nickname = it },
                        label = { Text("昵称（可选）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    label = { Text("密码") },
                    visualTransformation = PasswordVisualTransformation(),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                if (!errorMsg.isNullOrBlank()) {
                    Text(errorMsg, style = MaterialTheme.typography.bodySmall, color = VoiletColors.Danger)
                }
                TextButton(
                    onClick = { isRegister = !isRegister },
                    contentPadding = PaddingValues(0.dp)
                ) {
                    Text(if (isRegister) "已有账号？去登录" else "还没有账号？立即注册")
                }
            }
        },
        confirmButton = {
            Button(
                enabled = !busy && password.isNotBlank() && (if (isRegister) email.isNotBlank() else identifier.isNotBlank()),
                onClick = {
                    if (isRegister) onRegister(email.trim(), password, nickname.trim())
                    else onLogin(identifier.trim(), password)
                },
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) {
                Text(if (busy) "请稍候..." else if (isRegister) "注册并登录" else "登录")
            }
        },
        dismissButton = {
            TextButton(enabled = !busy, onClick = onDismiss) { Text("取消") }
        }
    )
}

@Composable
fun UploadBookDialog(
    shelves: List<Bookshelf>,
    pickedFile: PickedFile?,
    busy: Boolean,
    errorMsg: String?,
    onPickFile: () -> Unit,
    onDismiss: () -> Unit,
    onConfirm: (title: String, author: String, shelfId: Long?) -> Unit
) {
    var title by remember(pickedFile?.name) {
        val raw = pickedFile?.name.orEmpty()
        val clean = if (raw.contains(".")) raw.substringBeforeLast(".") else raw
        mutableStateOf(clean)
    }
    var author by remember { mutableStateOf("") }
    var selectedShelfId by remember(shelves) { mutableStateOf(shelves.firstOrNull()?.id) }

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("上传电子书", fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.widthIn(min = 380.dp)) {
                // File Picker Box
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(VoiletColors.SurfaceVariant)
                        .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(12.dp))
                        .clickable(enabled = !busy, onClick = onPickFile)
                        .padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Icon(
                        imageVector = if (pickedFile != null) VoiletIcons.FileDoc else VoiletIcons.Upload,
                        contentDescription = null,
                        tint = VoiletColors.Primary,
                        modifier = Modifier.size(28.dp)
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = pickedFile?.name ?: "点击选择电子书文件",
                            style = MaterialTheme.typography.titleSmall,
                            color = VoiletColors.InkPrimary,
                            fontWeight = FontWeight.SemiBold
                        )
                        Text(
                            text = if (pickedFile != null) formatFileSize(pickedFile.size) else "支持 PDF、EPUB、TXT、MD、MOBI、AZW3",
                            style = MaterialTheme.typography.bodySmall,
                            color = VoiletColors.InkSecondary
                        )
                    }
                }

                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it },
                    label = { Text("书名") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                OutlinedTextField(
                    value = author,
                    onValueChange = { author = it },
                    label = { Text("作者（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )

                // Shelf Selector
                Text("放入书架", style = MaterialTheme.typography.labelLarge, color = VoiletColors.InkPrimary)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    FilterChip(
                        selected = selectedShelfId == null,
                        onClick = { selectedShelfId = null },
                        label = { Text("未分类") }
                    )
                    shelves.take(4).forEach { shelf ->
                        FilterChip(
                            selected = selectedShelfId == shelf.id,
                            onClick = { selectedShelfId = shelf.id },
                            label = { Text(shelf.name) }
                        )
                    }
                }
                if (shelves.size > 4) {
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        shelves.drop(4).take(4).forEach { shelf ->
                            FilterChip(
                                selected = selectedShelfId == shelf.id,
                                onClick = { selectedShelfId = shelf.id },
                                label = { Text(shelf.name) }
                            )
                        }
                    }
                }

                if (!errorMsg.isNullOrBlank()) {
                    Text(errorMsg, style = MaterialTheme.typography.bodySmall, color = VoiletColors.Danger)
                }
            }
        },
        confirmButton = {
            Button(
                enabled = !busy && pickedFile != null && title.isNotBlank(),
                onClick = { onConfirm(title.trim(), author.trim(), selectedShelfId) },
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) {
                Text(if (busy) "正在上传到 WebDAV..." else "开始上传")
            }
        },
        dismissButton = {
            TextButton(enabled = !busy, onClick = onDismiss) { Text("取消") }
        }
    )
}

@Composable
fun DeleteBookDialog(
    book: Book,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("删除书籍", fontWeight = FontWeight.Bold) },
        text = { Text("确定要删除「${book.title}」吗？该操作将同时删除数据库记录与 WebDAV 中的对应文件。") },
        confirmButton = {
            Button(
                onClick = onConfirm,
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Danger)
            ) { Text("确认删除") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}