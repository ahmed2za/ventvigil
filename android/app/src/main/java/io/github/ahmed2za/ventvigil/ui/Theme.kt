package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.shape.CornerSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Surface
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.RoomLevel

// The dashboard's drawing colours (web/src/styles/tokens.css).
val Paper = Color(0xFFF4F1E8)
val PaperRaised = Color(0xFFFBF9F3)
val Ink = Color(0xFF23272B)
val Ink2 = Color(0xFF4F545B)
val Rule = Color(0xFFA9A597)
val Fair = Color(0xFF7A5600)
val Poor = Color(0xFFA33D00)
val Bad = Color(0xFFA3121E)
val LiveGreen = Color(0xFF2F6B3A)

val RoomLevel.color: Color
    get() = when (this) {
        RoomLevel.FAIR -> Fair
        RoomLevel.POOR -> Poor
        RoomLevel.BAD -> Bad
        else -> Ink2
    }

val Level.color: Color get() = RoomLevel.valueOf(name).color

val Mono = FontFamily.Monospace
val Caps = TextStyle(fontSize = 13.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 1.sp)

@Composable
fun VentVigilTheme(content: @Composable () -> Unit) {
    val square = RoundedCornerShape(CornerSize(0.dp))
    MaterialTheme(
        colorScheme = lightColorScheme(
            primary = Ink,
            onPrimary = Paper,
            secondaryContainer = Ink,
            onSecondaryContainer = Paper,
            background = Paper,
            onBackground = Ink,
            surface = Paper,
            onSurface = Ink,
            onSurfaceVariant = Ink2,
            outline = Ink,
            outlineVariant = Rule,
            error = Bad,
        ),
        shapes = Shapes(square, square, square, square, square),
        typography = Typography(
            titleLarge = TextStyle(fontSize = 24.sp, fontWeight = FontWeight.SemiBold),
            bodyLarge = TextStyle(fontSize = 16.sp),
            bodyMedium = TextStyle(fontSize = 14.sp),
        ),
    ) {
        Surface(content = content)
    }
}
