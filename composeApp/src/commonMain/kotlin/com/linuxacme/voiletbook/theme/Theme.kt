package com.linuxacme.voiletbook.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.resources.Res
import com.linuxacme.voiletbook.resources.noto_sans_sc_bold
import com.linuxacme.voiletbook.resources.noto_sans_sc_regular
import org.jetbrains.compose.resources.Font

object VoiletColors {
    val Background = Color(0xFFFAF7F2)
    val SidebarBg = Color(0xFFF3EDE3)
    val SidebarBorder = Color(0xFFE6DDD0)
    val Surface = Color(0xFFFFFFFF)
    val SurfaceVariant = Color(0xFFF6F1E8)
    val CardBorder = Color(0xFFEAE1D3)

    val Primary = Color(0xFF6B4EFF)
    val PrimaryDark = Color(0xFF5438DF)
    val PrimarySoft = Color(0xFFEEE9FF)

    val InkPrimary = Color(0xFF241F1A)
    val InkSecondary = Color(0xFF6E655B)
    val InkMuted = Color(0xFF9C9286)

    val StarGold = Color(0xFFE5A00D)
    val WoodLight = Color(0xFFD9B282)
    val WoodMid = Color(0xFFC08E57)
    val WoodDark = Color(0xFF936436)
    val Danger = Color(0xFFD14343)
    val Success = Color(0xFF2E8555)
}

private val LightColorScheme = lightColorScheme(
    primary = VoiletColors.Primary,
    onPrimary = Color.White,
    primaryContainer = VoiletColors.PrimarySoft,
    onPrimaryContainer = VoiletColors.PrimaryDark,
    secondary = VoiletColors.WoodMid,
    onSecondary = Color.White,
    background = VoiletColors.Background,
    onBackground = VoiletColors.InkPrimary,
    surface = VoiletColors.Surface,
    onSurface = VoiletColors.InkPrimary,
    surfaceVariant = VoiletColors.SurfaceVariant,
    onSurfaceVariant = VoiletColors.InkSecondary,
    outline = VoiletColors.CardBorder,
    error = VoiletColors.Danger,
    onError = Color.White
)

@Composable
fun VoiletBookTheme(content: @Composable () -> Unit) {
    val cjkFont = FontFamily(
        Font(Res.font.noto_sans_sc_regular, FontWeight.Normal),
        Font(Res.font.noto_sans_sc_regular, FontWeight.Medium),
        Font(Res.font.noto_sans_sc_bold, FontWeight.SemiBold),
        Font(Res.font.noto_sans_sc_bold, FontWeight.Bold)
    )

    val typography = Typography(
        displaySmall = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Bold, fontSize = 28.sp, lineHeight = 36.sp),
        headlineMedium = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Bold, fontSize = 24.sp, lineHeight = 32.sp),
        headlineSmall = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Bold, fontSize = 20.sp, lineHeight = 28.sp),
        titleLarge = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.SemiBold, fontSize = 18.sp, lineHeight = 26.sp),
        titleMedium = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.SemiBold, fontSize = 15.sp, lineHeight = 22.sp),
        titleSmall = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Medium, fontSize = 13.sp, lineHeight = 18.sp),
        bodyLarge = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Normal, fontSize = 15.sp, lineHeight = 24.sp),
        bodyMedium = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Normal, fontSize = 14.sp, lineHeight = 20.sp),
        bodySmall = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Normal, fontSize = 12.sp, lineHeight = 16.sp),
        labelLarge = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Medium, fontSize = 14.sp, lineHeight = 20.sp),
        labelMedium = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Medium, fontSize = 12.sp, lineHeight = 16.sp),
        labelSmall = TextStyle(fontFamily = cjkFont, fontWeight = FontWeight.Medium, fontSize = 11.sp, lineHeight = 14.sp),
    )

    MaterialTheme(
        colorScheme = LightColorScheme,
        typography = typography,
        content = content
    )
}