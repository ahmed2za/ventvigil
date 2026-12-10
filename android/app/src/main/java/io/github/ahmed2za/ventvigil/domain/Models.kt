package io.github.ahmed2za.ventvigil.domain

import androidx.room.Entity
import androidx.room.PrimaryKey
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// The API's JSON (docs/contracts/http.md). Rooms, devices and alerts are also
// the tables of the offline cache.

@Serializable
enum class Metric(val label: String, val unit: String, val digits: Int) {
    @SerialName("co2") CO2("CO₂", "ppm", 0),
    @SerialName("pm25") PM25("PM2.5", "µg/m³", 1),
    @SerialName("temperature") TEMPERATURE("Temperature", "°C", 1),
    @SerialName("humidity") HUMIDITY("Humidity", "%", 0),
}

@Serializable
enum class AlertMetric {
    @SerialName("co2") CO2,
    @SerialName("pm25") PM25,
    @SerialName("offline") OFFLINE,
}

/** Ordered from best to worst. */
@Serializable
enum class Level {
    @SerialName("good") GOOD,
    @SerialName("fair") FAIR,
    @SerialName("poor") POOR,
    @SerialName("bad") BAD,
}

@Serializable
data class Value(val value: Double, val level: Level, val label: String)

@Serializable
data class Reading(
    val device: String,
    val seq: Long,
    @SerialName("measured_at") val measuredAt: String,
    val values: Map<Metric, Value>,
)

@Entity(tableName = "rooms")
@Serializable
data class HomeRoom(@PrimaryKey val id: String, val name: String)

@Entity(tableName = "devices")
@Serializable
data class Device(
    @PrimaryKey val id: String,
    val room: String,
    val offline: Boolean,
    val latest: Reading? = null,
)

@Entity(tableName = "alerts")
@Serializable
data class Alert(
    @PrimaryKey val id: Long,
    val device: String,
    val metric: AlertMetric,
    val value: Double,
    @SerialName("opened_at") val openedAt: String,
)

@Serializable
data class Overview(
    val rooms: List<HomeRoom> = emptyList(),
    val devices: List<Device> = emptyList(),
    val alerts: List<Alert> = emptyList(),
)

@Serializable
data class LiveEvent(val type: String, val reading: Reading? = null, val alert: Alert? = null)

@Serializable
data class Session(val token: String, @SerialName("expires_at") val expiresAt: String)
