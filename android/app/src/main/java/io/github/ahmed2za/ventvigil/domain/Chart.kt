package io.github.ahmed2za.ventvigil.domain

import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.log10
import kotlin.math.pow

data class Point(val time: Instant, val value: Double)

data class Band(val value: Double, val level: Level)

// Devices publish every 30 s; the line breaks after three missed readings.
private val MAX_GAP: Duration = Duration.ofSeconds(95)

/** Where the rating changes (domain.Rate in the backend). */
val Metric.bands: List<Band>
    get() = when (this) {
        Metric.CO2 -> listOf(Band(800.0, Level.FAIR), Band(1000.0, Level.POOR), Band(1400.0, Level.BAD))
        Metric.PM25 -> listOf(Band(9.0, Level.FAIR), Band(35.4, Level.POOR), Band(55.4, Level.BAD))
        Metric.TEMPERATURE -> listOf(Band(20.0, Level.FAIR), Band(26.0, Level.FAIR))
        Metric.HUMIDITY -> listOf(Band(30.0, Level.FAIR), Band(60.0, Level.FAIR))
    }

/** Lines to draw, broken where the device was silent so an outage shows as a gap. */
fun segments(readings: List<Reading>, metric: Metric): List<List<Point>> {
    val segments = mutableListOf<MutableList<Point>>()
    for (reading in readings) {
        val point = Point(reading.instant(), reading.values[metric]?.value ?: continue)
        val last = segments.lastOrNull()?.last()
        if (last == null || Duration.between(last.time, point.time) > MAX_GAP) segments += mutableListOf<Point>()
        segments.last() += point
    }
    return segments
}

/** The values to fit: the data and any band near it, padded by 10%. */
fun valueRange(points: List<Point>, metric: Metric): ClosedFloatingPointRange<Double> {
    if (points.isEmpty()) return 0.0..metric.bands.last().value * 1.1
    val low = points.minOf { it.value }
    val high = points.maxOf { it.value }
    val near = metric.bands.map { it.value }.filter { it in low * 0.67..high * 1.5 }
    val from = (near + low).min()
    val to = (near + high).max()
    val span = if (to > from) to - from else abs(to).coerceAtLeast(1.0)
    return (from - span * 0.1).coerceAtLeast(0.0)..to + span * 0.1
}

/** Round values, about [count] of them: 1, 2 or 5 times a power of ten. */
fun ticks(range: ClosedFloatingPointRange<Double>, count: Int): List<Double> {
    val raw = (range.endInclusive - range.start) / count
    val power = 10.0.pow(floor(log10(raw)))
    val step = listOf(1.0, 2.0, 5.0, 10.0).map { it * power }.first { it >= raw }
    return generateSequence(ceil(range.start / step) * step) { it + step }
        .takeWhile { it <= range.endInclusive }
        .toList()
}

/** Midnight, 06:00, noon and 18:00 local time, in the 24 hours before [to]. */
fun hourTicks(to: Instant, zone: ZoneId): List<Instant> {
    val last = to.atZone(zone).truncatedTo(ChronoUnit.HOURS)
    return (23L downTo 0).map { last.minusHours(it) }.filter { it.hour % 6 == 0 }.map { it.toInstant() }
}

/** The chart in words, for screen readers. */
fun chartSummary(points: List<Point>, metric: Metric): String {
    if (points.isEmpty()) return "No ${metric.label} readings in the last 24 hours."
    val low = metric.format(points.minOf { it.value })
    val high = metric.format(points.maxOf { it.value })
    return "${metric.label} over the last 24 hours: low $low, high $high, " +
        "latest ${metric.format(points.last().value)}."
}
