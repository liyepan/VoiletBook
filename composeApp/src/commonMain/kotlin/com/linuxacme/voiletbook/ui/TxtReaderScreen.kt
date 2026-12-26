package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowBack
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.model.Book
import kotlinx.coroutines.delay

enum class ReaderThemeMode(val label: String, val bg: Color, val bar: Color, val fg: Color) {
    Paper("纸张", Color(0xFFFAF6EF), Color(0xFFF2EADC), Color(0xFF2B2620)),
    Sepia("护眼", Color(0xFFF4ECD8), Color(0xFFEAE0C8), Color(0xFF3B2F1E)),
    Night("夜间", Color(0xFF18181B), Color(0xFF202024), Color(0xFFE4E4E7))
}

@Composable
fun TxtReaderScreen(
    book: Book,
    textContent: String?,
    loading: Boolean,
    errorMsg: String?,
    onBack: () -> Unit,
    onDownload: () -> Unit,
    onSaveProgress: (Double) -> Unit
) {
    var themeMode by remember { mutableStateOf(ReaderThemeMode.Paper) }
    var fontSizeSp by remember { mutableStateOf(17) }
    val scrollState = rememberScrollState()

    // Auto-save reading progress when scroll settles
    LaunchedEffect(scrollState.value, scrollState.maxValue) {
        if (scrollState.maxValue > 0) {
            delay(1200)
            val pct = scrollState.value.toDouble() / scrollState.maxValue.toDouble()
            onSaveProgress(pct.coerceIn(0.0, 1.0))
        }
    }

    Column(modifier = Modifier.fillMaxSize().background(themeMode.bg)) {
        // Top Reader Toolbar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(54.dp)
                .background(themeMode.bar)
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.weight(1f)) {
                IconButton(onClick = onBack) {
                    Icon(Icons.Rounded.ArrowBack, contentDescription = "返回书库", tint = themeMode.fg)
                }
                Spacer(Modifier.width(6.dp))
                Text(
                    text = book.title,
                    color = themeMode.fg,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                TextButton(onClick = { fontSizeSp = (fontSizeSp - 2).coerceAtLeast(13) }) { Text("A-", color = themeMode.fg) }
                TextButton(onClick = { fontSizeSp = (fontSizeSp + 2).coerceAtMost(28) }) { Text("A+", color = themeMode.fg) }
                ReaderThemeMode.entries.forEach { mode ->
                    val active = themeMode == mode
                    Surface(
                        onClick = { themeMode = mode },
                        shape = RoundedCornerShape(8.dp),
                        color = if (active) themeMode.fg.copy(alpha = 0.14f) else Color.Transparent
                    ) {
                        Text(
                            text = mode.label,
                            color = themeMode.fg,
                            style = MaterialTheme.typography.labelMedium,
                            modifier = Modifier.padding(horizontal = 9.dp, vertical = 5.dp)
                        )
                    }
                }
                IconButton(onClick = onDownload) {
                    Icon(VoiletIcons.Download, contentDescription = "下载", tint = themeMode.fg)
                }
            }
        }

        // Reading Body
        Box(modifier = Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.TopCenter) {
            when {
                loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator()
                }
                errorMsg != null -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    Text(errorMsg, color = themeMode.fg)
                }
                else -> Column(
                    modifier = Modifier
                        .widthIn(max = 780.dp)
                        .fillMaxHeight()
                        .verticalScroll(scrollState)
                        .padding(horizontal = 32.dp, vertical = 28.dp)
                ) {
                    Text(
                        text = textContent.orEmpty(),
                        color = themeMode.fg,
                        fontSize = fontSizeSp.sp,
                        lineHeight = (fontSizeSp * 1.75f).sp
                    )
                    Spacer(Modifier.height(64.dp))
                }
            }
        }
    }
}