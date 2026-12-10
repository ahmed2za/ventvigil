package io.github.ahmed2za.ventvigil.domain

import java.time.Duration
import java.time.Instant
import java.util.Locale

fun Metric.number(value: Double): String = String.format(Locale.ENGLISH, "%,.${digits}f", value)

fun Metric.format(value: Double): String = "${number(value)} $unit"

/** "just now", "40 s ago", "5 min ago", "3 h ago", "2 d ago". */
fun age(then: Instant, now: Instant): String {
    val s = Duration.between(then, now).seconds
    return when {
        s < 5 -> "just now"
        s < 60 -> "$s s ago"
        s < 3600 -> "${s / 60} min ago"
        s < 48 * 3600 -> "${s / 3600} h ago"
        else -> "${s / 86400} d ago"
    }
}

/** What the occupant should do, in one sentence. */
fun Alert.message(room: String): String = when (metric) {
    AlertMetric.CO2 -> "CO₂ ${Metric.CO2.format(value)} in $room: open a window."
    AlertMetric.PM25 -> "PM2.5 ${Metric.PM25.format(value)} in $room: ventilate and look for smoke or cooking."
    AlertMetric.OFFLINE -> "The sensor in $room stopped reporting: check its power and Wi-Fi."
}
