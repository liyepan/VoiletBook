package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.linuxacme.voiletbook.model.Book
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun FavoritesScreen(
    currentUser: User?,
    favorites: List<Book>,
    loading: Boolean,
    onRefresh: () -> Unit,
    onBookClick: (Book) -> Unit,
    onGoAllBooks: () -> Unit,
    onOpenLogin: () -> Unit
) {
    var search by remember { mutableStateOf("") }
    val filtered = remember(favorites, search) {
        if (search.isBlank()) favorites
        else favorites.filter { it.title.contains(search, true) || it.author.contains(search, true) }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 32.dp, vertical = 26.dp)
    ) {
        // Top Header
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text(
                    text = "收藏夹 · 我的书架",
                    style = MaterialTheme.typography.headlineMedium,
                    color = VoiletColors.InkPrimary
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    text = if (currentUser != null) "欢迎回来，${currentUser.displayName} · 共收藏 ${favorites.size} 本好书" else "登录后可将喜爱的书籍摆上专属书架",
                    style = MaterialTheme.typography.bodyMedium,
                    color = VoiletColors.InkSecondary
                )
            }

            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = search,
                    onValueChange = { search = it },
                    placeholder = { Text("搜索收藏书籍...") },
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

        Spacer(Modifier.height(28.dp))

        if (loading && favorites.isEmpty()) {
            Box(modifier = Modifier.fillMaxWidth().height(260.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = VoiletColors.Primary)
            }
        } else if (currentUser == null) {
            EmptyBookshelfCard(
                title = "登录后开启你的私人书房",
                subtitle = "使用用户名或邮箱登录，收藏的电子书会以书架形式展示在这里，并自动同步阅读进度。",
                actionText = "立即登录 / 注册",
                onAction = onOpenLogin
            )
        } else if (filtered.isEmpty()) {
            EmptyBookshelfCard(
                title = if (search.isBlank()) "书架还是空的" else "未找到匹配的收藏书籍",
                subtitle = if (search.isBlank()) "前往「所有书籍」点击右侧星号按钮，即可把喜欢的书摆到主页书架上。" else "试试更换关键词搜索。",
                actionText = "浏览所有书籍",
                onAction = onGoAllBooks
            )
        } else {
            WoodenBookshelfRows(
                books = filtered,
                onBookClick = onBookClick
            )
        }
    }
}

@Composable
fun EmptyBookshelfCard(
    title: String,
    subtitle: String,
    actionText: String? = null,
    onAction: (() -> Unit)? = null
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(18.dp))
            .background(VoiletColors.Surface)
            .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(18.dp))
            .padding(vertical = 56.dp, horizontal = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Box(
            modifier = Modifier
                .size(64.dp)
                .clip(RoundedCornerShape(18.dp))
                .background(VoiletColors.PrimarySoft),
            contentAlignment = Alignment.Center
        ) {
            Icon(VoiletIcons.BookOpen, null, tint = VoiletColors.Primary, modifier = Modifier.size(32.dp))
        }
        Spacer(Modifier.height(16.dp))
        Text(title, style = MaterialTheme.typography.titleLarge, color = VoiletColors.InkPrimary, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(8.dp))
        Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = VoiletColors.InkSecondary)
        if (actionText != null && onAction != null) {
            Spacer(Modifier.height(20.dp))
            Button(
                onClick = onAction,
                shape = RoundedCornerShape(11.dp),
                colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
            ) {
                Text(actionText, fontWeight = FontWeight.SemiBold)
            }
        }
    }
}