package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.linuxacme.voiletbook.model.Book
import com.linuxacme.voiletbook.model.Bookshelf
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun ShelvesScreen(
    currentUser: User?,
    shelves: List<Bookshelf>,
    allBooks: List<Book>,
    onBookClick: (Book) -> Unit,
    onCreateShelf: (String, String) -> Unit,
    onRenameShelf: (Long, String, String) -> Unit,
    onDeleteShelf: (Long) -> Unit
) {
    var selectedShelf by remember { mutableStateOf<Bookshelf?>(null) }
    var showCreateDialog by remember { mutableStateOf(false) }
    var editingShelf by remember { mutableStateOf<Bookshelf?>(null) }
    var deletingShelf by remember { mutableStateOf<Bookshelf?>(null) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 32.dp, vertical = 26.dp)
    ) {
        val active = selectedShelf
        if (active != null) {
            // Shelf Detail View
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = { selectedShelf = null }) {
                        Icon(Icons.Rounded.ArrowBack, contentDescription = "返回", tint = VoiletColors.InkPrimary)
                    }
                    Spacer(Modifier.width(6.dp))
                    Column {
                        Text(active.name, style = MaterialTheme.typography.headlineMedium, color = VoiletColors.InkPrimary)
                        if (active.description.isNotBlank()) {
                            Text(active.description, style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
                        }
                    }
                }
            }
            Spacer(Modifier.height(26.dp))
            val shelfBooks = remember(allBooks, active) {
                allBooks.filter { it.shelfId == active.id }.sortedBy { it.title.lowercase() }
            }
            if (shelfBooks.isEmpty()) {
                EmptyBookshelfCard(
                    title = "「${active.name}」书架暂无书籍",
                    subtitle = "管理员上传书籍时可以选择放入此书架。"
                )
            } else {
                WoodenBookshelfRows(books = shelfBooks, onBookClick = onBookClick)
            }
        } else {
            // All Shelves Overview
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Column {
                    Text("书架分类", style = MaterialTheme.typography.headlineMedium, color = VoiletColors.InkPrimary)
                    Spacer(Modifier.height(4.dp))
                    Text("按主题整理书库 · 共 ${shelves.size} 个书架", style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
                }
                if (currentUser?.isAdmin == true) {
                    Button(
                        onClick = { showCreateDialog = true },
                        shape = RoundedCornerShape(11.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                    ) {
                        Icon(Icons.Rounded.Add, null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("新建书架", fontWeight = FontWeight.SemiBold)
                    }
                }
            }

            Spacer(Modifier.height(24.dp))

            if (shelves.isEmpty()) {
                EmptyBookshelfCard(
                    title = "还没有书架分类",
                    subtitle = "管理员可以点击右上角「新建书架」来创建分类。"
                )
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    shelves.forEach { shelf ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(VoiletColors.Surface)
                                .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(14.dp))
                                .clickable { selectedShelf = shelf }
                                .padding(horizontal = 18.dp, vertical = 16.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(46.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(VoiletColors.PrimarySoft),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(VoiletIcons.Shelves, null, tint = VoiletColors.Primary, modifier = Modifier.size(24.dp))
                            }
                            Spacer(Modifier.width(16.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(shelf.name, style = MaterialTheme.typography.titleMedium, color = VoiletColors.InkPrimary, fontWeight = FontWeight.SemiBold)
                                if (shelf.description.isNotBlank()) {
                                    Text(
                                        text = shelf.description,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = VoiletColors.InkSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(VoiletColors.SurfaceVariant)
                                    .padding(horizontal = 10.dp, vertical = 5.dp)
                            ) {
                                Text("${shelf.bookCount} 本", style = MaterialTheme.typography.labelMedium, color = VoiletColors.InkSecondary)
                            }
                            if (currentUser?.isAdmin == true) {
                                Spacer(Modifier.width(6.dp))
                                IconButton(onClick = { editingShelf = shelf }) {
                                    Icon(Icons.Rounded.Edit, contentDescription = "编辑", tint = VoiletColors.InkSecondary, modifier = Modifier.size(19.dp))
                                }
                                IconButton(onClick = { deletingShelf = shelf }) {
                                    Icon(Icons.Rounded.Delete, contentDescription = "删除", tint = VoiletColors.Danger, modifier = Modifier.size(19.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showCreateDialog) {
        ShelfEditDialog(
            title = "新建书架",
            initialName = "",
            initialDesc = "",
            onDismiss = { showCreateDialog = false },
            onConfirm = { name, desc ->
                showCreateDialog = false
                onCreateShelf(name, desc)
            }
        )
    }
    editingShelf?.let { target ->
        ShelfEditDialog(
            title = "编辑书架",
            initialName = target.name,
            initialDesc = target.description,
            onDismiss = { editingShelf = null },
            onConfirm = { name, desc ->
                editingShelf = null
                onRenameShelf(target.id, name, desc)
            }
        )
    }
    deletingShelf?.let { target ->
        AlertDialog(
            onDismissRequest = { deletingShelf = null },
            title = { Text("删除书架") },
            text = { Text("确认删除书架「${target.name}」吗？书架中的书籍不会被删除，将自动变为未分类。") },
            confirmButton = {
                Button(
                    onClick = {
                        deletingShelf = null
                        onDeleteShelf(target.id)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Danger)
                ) { Text("确认删除") }
            },
            dismissButton = {
                TextButton(onClick = { deletingShelf = null }) { Text("取消") }
            }
        )
    }
}

@Composable
private fun ShelfEditDialog(
    title: String,
    initialName: String,
    initialDesc: String,
    onDismiss: () -> Unit,
    onConfirm: (String, String) -> Unit
) {
    var name by remember { mutableStateOf(initialName) }
    var desc by remember { mutableStateOf(initialDesc) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title, fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    label = { Text("书架名称") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                OutlinedTextField(
                    value = desc,
                    onValueChange = { desc = it },
                    label = { Text("简介（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
            }
        },
        confirmButton = {
            Button(
                enabled = name.isNotBlank(),
                onClick = { onConfirm(name.trim(), desc.trim()) },
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) { Text("保存") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}