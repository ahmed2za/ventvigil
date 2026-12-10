package io.github.ahmed2za.ventvigil.domain

/** The status bar notification of one alert. No text means the alert is over. */
data class Notice(val id: Int, val title: String, val text: String?)

fun Overview.notice(event: LiveEvent): Notice? {
    val alert = event.alert ?: return null
    val room = roomOf(alert)?.name
    return Notice(
        id = alert.id.toInt(),
        title = room ?: "VentVigil",
        text = if (event.type == "alert.opened") alert.message(room ?: "your home") else null,
    )
}
