package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.model.Book
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.model.formatFileSize
import com.linuxacme.voiletbook.theme.VoiletColors

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun AllBooksScreen(
    currentUser: User?,
    books: List<Book>,
    loading: Boolean,
    onRefresh: () -> Unit,
    onBookClick: (Book) -> Unit,
    onToggleFavorite: (Book) -> Unit,
    onRequestDelete: (Book) -> Unit
) {
    var search by remember { mutableStateOf("") }
    val sortedBooks = remember(books, search) {
        books
            .filter { search.isBlank() || it.title.contains(search, true) || it.author.contains(search, true) }
            .sortedBy { it.title.lowercase() }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 32.dp, vertical = 26.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text("所有书籍", style = MaterialTheme.typography.headlineMedium, color = VoiletColors.InkPrimary)
                Spacer(Modifier.height(4.dp))
                val hint = if (currentUser?.isAdmin == true) "按书名排序 · 共 ${sortedBooks.size} 本 · 长按书籍可删除" else "按书名排序 · 共 ${sortedBooks.size} 本"
                Text(hint, style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = search,
                    onValueChange = { search = it },
                    placeholder = { Text("按书名或作者筛选...") },
                    leadingIcon = { Icon(Icons.Rounded.Search, null, tint = VoiletColors.InkMuted) },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.width(240.dp)
                )
                IconButton(onClick = onRefresh) {
                    Icon(Icons.Rounded.Refresh, contentDescription = "刷新", tint = VoiletColors.InkSecondary)
                }
            }
        }

        Spacer(Modifier.height(22.dp))

        if (loading && books.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = VoiletColors.Primary)
            }
        } else if (sortedBooks.isEmpty()) {
            EmptyBookshelfCard(
                title = if (search.isBlank()) "书库暂无书籍" else "没有找到匹配的书籍",
                subtitle = if (currentUser?.isAdmin == true) "点击左下角「上传书籍」添加 PDF、EPUB 或 TXT 电子书。" else "等待管理员上传电子书后即可在线阅读。"
            )
        } else {
            LazyColumn(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                contentPadding = PaddingValues(bottom = 24.dp)
            ) {
                items(sortedBooks, key = { it.id }) { book ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(VoiletColors.Surface)
                            .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(14.dp))
                            .combinedClickable(
                                onClick = { onBookClick(book) },
                                onLongClick = {
                                    if (currentUser?.isAdmin == true) {
                                        onRequestDelete(book)
                                    }
                                }
                            )
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        // Small procedural cover
                        MiniBookCover(book = book)

                        Spacer(Modifier.width(14.dp))

                        // Title & metadata
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = book.title,
                                style = MaterialTheme.typography.titleMedium,
                                color = VoiletColors.InkPrimary,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Spacer(Modifier.height(5.dp))
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                MetaBadge(text = book.format.uppercase(), bg = VoiletColors.PrimarySoft, fg = VoiletColors.Primary)
                                if (book.shelfName.isNotBlank()) {
                                    MetaBadge(text = book.shelfName, bg = VoiletColors.SurfaceVariant, fg = VoiletColors.InkSecondary)
                                }
                                if (book.author.isNotBlank()) {
                                    Text(book.author, style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkSecondary, maxLines = 1)
                                }
                                Text(formatFileSize(book.fileSize), style = MaterialTheme.typography.bodySmall, color = VoiletColors.InkMuted)
                            }
                        }

                        // Rightmost Star Favorite Button
                        IconButton(onClick = { onToggleFavorite(book) }) {
                            Icon(
                                imageVector = if (book.isFavorite) Icons.Rounded.Star else VoiletIcons.StarOutline,
                                contentDescription = if (book.isFavorite) "取消收藏" else "加入收藏",
                                tint = if (book.isFavorite) VoiletColors.StarGold else VoiletColors.InkMuted,
                                modifier = Modifier.size(26.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun MetaBadge(text: String, bg: Color, fg: Color) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(6.dp))
            .background(bg)
            .padding(horizontal = 6.dp, vertical = 2.dp)
    ) {
        Text(text = text, fontSize = 11.sp, color = fg, fontWeight = FontWeight.Medium)
    }
}