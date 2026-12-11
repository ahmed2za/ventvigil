package io.github.ahmed2za.ventvigil.domain

import java.time.Instant

/** The overview after a live event. Devices it does not know yet arrive with the next full load. */
fun Overview.after(event: LiveEvent): Overview {
    val reading = event.reading
    val alert = event.alert
    return when {
        event.type == "reading" && reading != null ->
            withDevice(reading.device) {
                if (it.latest == null || it.latest.instant() <= reading.instant()) {
                    it.copy(latest = reading, offline = false)
                } else {
                    it
                }
            }
        event.type == "alert.opened" && alert != null ->
            copy(alerts = alerts.filter { it.id != alert.id } + alert).withOffline(alert, true)
        event.type == "alert.cleared" && alert != null ->
            copy(alerts = alerts.filter { it.id != alert.id }).withOffline(alert, false)
        else -> this
    }
}

private fun Overview.withOffline(alert: Alert, offline: Boolean) =
    if (alert.metric == AlertMetric.OFFLINE) withDevice(alert.device) { it.copy(offline = offline) } else this

private fun Overview.withDevice(id: String, change: (Device) -> Device) =
    copy(devices = devices.map { if (it.id == id) change(it) else it })

fun Reading.instant(): Instant = Instant.parse(measuredAt)

/** When the newest reading was measured, or null before the first one. */
fun Overview.lastReading(): Instant? = devices.mapNotNull { it.latest?.instant() }.maxOrNull()

fun Overview.roomOf(alert: Alert): HomeRoom? = roomOf(alert.device)

fun Overview.roomOf(device: String): HomeRoom? {
    val room = devices.find { it.id == device }?.room
    return rooms.find { it.id == room }
}
