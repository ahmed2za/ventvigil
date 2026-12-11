package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.RoomLevel
import java.time.Instant
import kotlinx.coroutines.delay

/** The room as the floor plan draws it: hatched more densely the worse the air is. */
@Composable
fun HatchMark(level: RoomLevel, modifier: Modifier = Modifier) {
    Canvas(modifier.size(40.dp)) {
        clipRect {
            when (level) {
                RoomLevel.FAIR -> hatch(level, gap = 12.dp.toPx())
                RoomLevel.POOR -> hatch(level, gap = 6.dp.toPx())
                RoomLevel.BAD -> {
                    hatch(level, gap = 6.dp.toPx())
                    hatch(level, gap = 6.dp.toPx(), mirrored = true)
                }
                else -> Unit
            }
        }
        val dashed = level == RoomLevel.OFFLINE || level == RoomLevel.EMPTY
        drawRect(
            color = if (dashed) Ink2 else Ink,
            style = Stroke(
                width = 2.dp.toPx(),
                pathEffect = if (dashed) PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 4.dp.toPx())) else null,
            ),
        )
    }
}

private fun DrawScope.hatch(level: RoomLevel, gap: Float, mirrored: Boolean = false) {
    var x = -size.height
    while (x < size.width) {
        val top = if (mirrored) x else x + size.height
        val bottom = if (mirrored) x + size.height else x
        drawLine(level.color, Offset(top, 0f), Offset(bottom, size.height), strokeWidth = 1.5.dp.toPx())
        x += gap
    }
}

@Composable
fun LevelText(level: RoomLevel, modifier: Modifier = Modifier) {
    Text(level.label.uppercase(), modifier, color = level.color, style = Caps)
}

@Composable
fun SectionTitle(text: String) {
    Text(
        text.uppercase(),
        Modifier.padding(top = 24.dp, bottom = 8.dp).semantics { heading() },
        color = Ink2,
        style = Caps,
    )
}

@Composable
fun Note(text: String) {
    Text(text, Modifier.padding(top = 12.dp), color = Ink2, fontSize = 13.sp)
}

/** The current time, often enough for "5 min ago". */
@Composable
fun rememberNow(): State<Instant> = produceState(Instant.now()) {
    while (true) {
        delay(5_000)
        value = Instant.now()
    }
}
