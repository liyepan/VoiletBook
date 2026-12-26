package com.linuxacme.voiletbook.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.model.Book
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.platform.loadImageBitmap
import com.linuxacme.voiletbook.theme.VoiletColors
import kotlin.math.abs

private data class BookPalette(val top: Color, val bottom: Color, val accent: Color)

private val bookPalettes = listOf(
    BookPalette(Color(0xFF4A3B8C), Color(0xFF2B2058), Color(0xFFD8CCFF)), // Deep Violet
    BookPalette(Color(0xFF265A4A), Color(0xFF16382E), Color(0xFFC5E8DA)), // Forest Emerald
    BookPalette(Color(0xFF7D2E3B), Color(0xFF4B1821), Color(0xFFF7CCD3)), // Burgundy Wine
    BookPalette(Color(0xFF26426B), Color(0xFF162844), Color(0xFFC8DCFA)), // Midnight Navy
    BookPalette(Color(0xFF9E5236), Color(0xFF66311E), Color(0xFFFFD8C8)), // Terracotta
    BookPalette(Color(0xFF285F6B), Color(0xFF173A42), Color(0xFFC4EAEF)), // Slate Teal
    BookPalette(Color(0xFF8C6828), Color(0xFF573E14), Color(0xFFFFE5B4)), // Warm Ochre
    BookPalette(Color(0xFF59385C), Color(0xFF361F38), Color(0xFFEBD0EE)), // Charcoal Plum
)

private fun paletteFor(title: String, id: Long): BookPalette {
    val hash = abs(title.hashCode() * 31 + id.toInt())
    return bookPalettes[hash % bookPalettes.size]
}

@Composable
fun ProceduralBookCover(
    book: Book,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val palette = remember(book.id, book.title) { paletteFor(book.title, book.id) }
    val shape = RoundedCornerShape(topStart = 4.dp, bottomStart = 4.dp, topEnd = 10.dp, bottomEnd = 10.dp)

    Column(
        modifier = modifier.width(134.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Box(
            modifier = Modifier
                .width(126.dp)
                .height(178.dp)
                .shadow(elevation = 8.dp, shape = shape, ambientColor = Color(0x55241F1A), spotColor = Color(0x66241F1A))
                .clip(shape)
                .background(Brush.verticalGradient(listOf(palette.top, palette.bottom)))
                .clickable(onClick = onClick)
        ) {
            // Left book spine crease highlight
            Box(
                modifier = Modifier
                    .fillMaxHeight()
                    .width(12.dp)
                    .background(
                        Brush.horizontalGradient(
                            listOf(Color(0x38000000), Color(0x22FFFFFF), Color(0x18000000), Color.Transparent)
                        )
                    )
            )

            // Subtle inner framing border
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(start = 15.dp, end = 8.dp, top = 9.dp, bottom = 9.dp)
                    .border(0.75.dp, palette.accent.copy(alpha = 0.28f), RoundedCornerShape(4.dp))
                    .padding(horizontal = 8.dp, vertical = 10.dp)
            ) {
                // Format pill at top-left
                Box(
                    modifier = Modifier
                        .align(Alignment.TopStart)
                        .clip(RoundedCornerShape(4.dp))
                        .background(Color.White.copy(alpha = 0.16f))
                        .padding(horizontal = 5.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = book.format.uppercase(),
                        color = palette.accent,
                        fontSize = 9.sp,
                        fontWeight = FontWeight.Bold
                    )
                }

                // Favorite indicator at top-right
                if (book.isFavorite) {
                    Icon(
                        imageVector = Icons.Rounded.Star,
                        contentDescription = "已收藏",
                        tint = VoiletColors.StarGold,
                        modifier = Modifier.align(Alignment.TopEnd).size(15.dp)
                    )
                }

                // Book title centered
                Column(
                    modifier = Modifier.align(Alignment.Center).fillMaxWidth(),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Text(
                        text = book.title,
                        color = Color(0xFFFAF7F2),
                        fontSize = 13.sp,
                        lineHeight = 17.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 4,
                        overflow = TextOverflow.Ellipsis,
                        textAlign = TextAlign.Center
                    )
                    if (book.author.isNotBlank()) {
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = book.author,
                            color = palette.accent.copy(alpha = 0.85f),
                            fontSize = 10.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            textAlign = TextAlign.Center
                        )
                    }
                }

                // Shelf tag at bottom
                if (book.shelfName.isNotBlank()) {
                    Text(
                        text = book.shelfName,
                        color = palette.accent.copy(alpha = 0.65f),
                        fontSize = 9.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.align(Alignment.BottomCenter)
                    )
                }
            }

            // Reading progress bar at very bottom
            if (book.progress > 0.01) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomStart)
                        .fillMaxWidth()
                        .height(3.dp)
                        .background(Color.Black.copy(alpha = 0.35f))
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxHeight()
                            .fillMaxWidth(book.progress.toFloat().coerceIn(0f, 1f))
                            .background(VoiletColors.StarGold)
                    )
                }
            }
        }
    }
}

@Composable
fun MiniBookCover(
    book: Book,
    modifier: Modifier = Modifier
) {
    val palette = remember(book.id, book.title) { paletteFor(book.title, book.id) }
    val shape = RoundedCornerShape(topStart = 2.dp, bottomStart = 2.dp, topEnd = 6.dp, bottomEnd = 6.dp)
    Box(
        modifier = modifier
            .width(42.dp)
            .height(58.dp)
            .shadow(3.dp, shape)
            .clip(shape)
            .background(Brush.verticalGradient(listOf(palette.top, palette.bottom)))
    ) {
        Box(
            modifier = Modifier
                .fillMaxHeight()
                .width(5.dp)
                .background(Color.Black.copy(alpha = 0.25f))
        )
        Column(
            modifier = Modifier.fillMaxSize().padding(start = 7.dp, end = 4.dp, top = 5.dp, bottom = 4.dp),
            verticalArrangement = Arrangement.SpaceBetween,
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            Text(
                text = book.title.take(4),
                color = Color(0xFFFAF7F2),
                fontSize = 8.sp,
                lineHeight = 10.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center
            )
            Text(
                text = book.format.uppercase(),
                color = palette.accent,
                fontSize = 7.sp,
                fontWeight = FontWeight.Bold
            )
        }
    }
}

@Composable
fun WoodenBookshelfRows(
    books: List<Book>,
    onBookClick: (Book) -> Unit,
    modifier: Modifier = Modifier
) {
    BoxWithConstraints(modifier = modifier.fillMaxWidth()) {
        val perRow = ((maxWidth.value - 16f) / 154f).toInt().coerceIn(2, 7)
        val rows = remember(books, perRow) { books.chunked(perRow) }

        Column(verticalArrangement = Arrangement.spacedBy(28.dp)) {
            rows.forEach { rowBooks ->
                Column(modifier = Modifier.fillMaxWidth()) {
                    // Books standing on the shelf
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp),
                        horizontalArrangement = Arrangement.spacedBy(22.dp),
                        verticalAlignment = Alignment.Bottom
                    ) {
                        rowBooks.forEach { book ->
                            ProceduralBookCover(book = book, onClick = { onBookClick(book) })
                        }
                    }

                    // Wooden shelf plank
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(16.dp)
                            .shadow(6.dp, RoundedCornerShape(4.dp), ambientColor = Color(0x554E341B), spotColor = Color(0x664E341B))
                            .clip(RoundedCornerShape(4.dp))
                            .background(
                                Brush.verticalGradient(
                                    listOf(VoiletColors.WoodLight, VoiletColors.WoodMid, VoiletColors.WoodDark)
                                )
                            )
                    )
                    // Under-shelf shadow trim
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp)
                            .height(6.dp)
                            .background(
                                Brush.verticalGradient(
                                    listOf(Color(0x284E341B), Color.Transparent)
                                )
                            )
                    )
                }
            }
        }
    }
}

@Composable
fun UserAvatarCircle(
    user: User?,
    size: Dp = 42.dp,
    modifier: Modifier = Modifier
) {
    var bitmap by remember(user?.avatarUrl) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(user?.avatarUrl) {
        val url = user?.avatarUrl.orEmpty()
        bitmap = if (url.isNotBlank()) loadImageBitmap(url) else null
    }

    Box(
        modifier = modifier
            .size(size)
            .clip(CircleShape)
            .background(
                Brush.linearGradient(listOf(VoiletColors.Primary, Color(0xFF9A7BFF)))
            ),
        contentAlignment = Alignment.Center
    ) {
        val bmp = bitmap
        if (bmp != null) {
            Image(
                bitmap = bmp,
                contentDescription = "用户头像",
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize()
            )
        } else {
            val initial = user?.displayName?.firstOrNull()?.uppercaseChar()?.toString() ?: "V"
            Text(
                text = initial,
                color = Color.White,
                fontSize = (size.value * 0.42f).sp,
                fontWeight = FontWeight.Bold
            )
        }
    }
}