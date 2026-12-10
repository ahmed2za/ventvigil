package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.bands
import io.github.ahmed2za.ventvigil.domain.chartSummary
import io.github.ahmed2za.ventvigil.domain.hourTicks
import io.github.ahmed2za.ventvigil.domain.number
import io.github.ahmed2za.ventvigil.domain.segments
import io.github.ahmed2za.ventvigil.domain.ticks
import io.github.ahmed2za.ventvigil.domain.valueRange
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val AxisText = TextStyle(color = Ink2, fontFamily = Mono, fontSize = 11.sp)
private val HourFormat = DateTimeFormatter.ofPattern("HH:mm")

/** The last 24 hours of one metric, with dashed lines where its rating changes. */
@Composable
fun HistoryChart(readings: List<Reading>, metric: Metric, now: Instant) {
    val segments = remember(readings, metric) { segments(readings, metric) }
    val points = remember(segments) { segments.flatten() }
    val range = remember(points) { valueRange(points, metric) }
    val summary = remember(points) { chartSummary(points, metric) }
    val measurer = rememberTextMeasurer()
    val zone = ZoneId.systemDefault()

    Canvas(Modifier.fillMaxWidth().height(200.dp).semantics { contentDescription = summary }) {
        val left = 44.dp.toPx()
        val right = size.width - 44.dp.toPx()
        val bottom = size.height - 24.dp.toPx()
        val top = 8.dp.toPx()
        val from = now.minus(Duration.ofDays(1))
        val dayMillis = Duration.ofDays(1).toMillis()

        fun x(time: Instant) = left + (right - left) * Duration.between(from, time).toMillis() / dayMillis
        fun y(value: Double) =
            (bottom - (bottom - top) * (value - range.start) / (range.endInclusive - range.start)).toFloat()

        for (value in ticks(range, 4)) {
            drawLine(Rule.copy(alpha = 0.5f), Offset(left, y(value)), Offset(right, y(value)))
            label(measurer, metric.number(value), left - 6.dp.toPx(), y(value), alignX = 1f)
        }
        for (hour in hourTicks(now, zone)) {
            label(measurer, HourFormat.format(hour.atZone(zone)), x(hour), size.height - 8.dp.toPx(), alignX = 0.5f)
        }
        val dashes = PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 3.dp.toPx()))
        for (band in metric.bands.filter { it.value in range }) {
            val at = y(band.value)
            drawLine(band.level.color, Offset(left, at), Offset(right, at), 1.dp.toPx(), pathEffect = dashes)
            label(measurer, metric.number(band.value), right + 6.dp.toPx(), at, alignX = 0f, color = band.level.color)
        }
        for (segment in segments) {
            val line = segment.filter { it.time >= from }
            if (line.size == 1) drawCircle(Ink, 1.5.dp.toPx(), Offset(x(line[0].time), y(line[0].value)))
            val path = Path()
            line.forEachIndexed { i, point ->
                if (i == 0) path.moveTo(x(point.time), y(point.value)) else path.lineTo(x(point.time), y(point.value))
            }
            drawPath(path, Ink, style = Stroke(1.75.dp.toPx()))
        }
    }
}

/** Text centred on [y]; [alignX] is 0 to start at [x], 0.5 to centre on it and 1 to end there. */
private fun DrawScope.label(
    measurer: TextMeasurer,
    text: String,
    x: Float,
    y: Float,
    alignX: Float,
    color: Color = Ink2,
) {
    val layout = measurer.measure(text, AxisText)
    drawText(layout, color, Offset(x - layout.size.width * alignX, y - layout.size.height / 2f))
}
