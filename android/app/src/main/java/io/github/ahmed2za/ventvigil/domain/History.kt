package io.github.ahmed2za.ventvigil.domain

/** The last 24 hours of one device. Readings are null until they load. */
data class History(val device: String, val readings: List<Reading>? = null, val failed: Boolean = false)

/** The history with the device's newest live reading added. */
fun History.following(overview: Overview): History {
    val latest = overview.devices.find { it.id == device }?.latest
    val last = readings?.lastOrNull()
    return if (readings == null || latest == null || last != null && last.instant() >= latest.instant()) {
        this
    } else {
        copy(readings = readings + latest)
    }
}
