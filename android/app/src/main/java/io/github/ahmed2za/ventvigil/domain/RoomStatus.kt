package io.github.ahmed2za.ventvigil.domain

enum class RoomLevel(val label: String) {
    GOOD("Good"),
    FAIR("Fair"),
    POOR("Poor"),
    BAD("Bad"),
    OFFLINE("No signal"),
    EMPTY("No sensor"),
}

data class RoomStatus(
    val level: RoomLevel,
    /** The metric to show next to the room: its worst, or CO2 when all is well. */
    val metric: Metric?,
    val device: Device?,
)

fun Overview.status(room: HomeRoom): RoomStatus {
    val inRoom = devices.filter { it.room == room.id }
    val reporting = inRoom.filter { it.latest != null }
    if (reporting.isEmpty()) return RoomStatus(RoomLevel.EMPTY, null, inRoom.firstOrNull())
    val online = reporting.filter { !it.offline }
    if (online.isEmpty()) return RoomStatus(RoomLevel.OFFLINE, null, reporting.first())

    // maxBy keeps the first of equals, so CO2 wins ties.
    val (device, metric) = online.flatMap { d -> Metric.entries.map { d to it } }
        .maxBy { (d, m) -> d.levelOf(m) }
    return RoomStatus(RoomLevel.valueOf(device.levelOf(metric).name), metric, device)
}

private fun Device.levelOf(metric: Metric) = latest?.values?.get(metric)?.level ?: Level.GOOD
