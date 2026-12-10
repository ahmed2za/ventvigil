package io.github.ahmed2za.ventvigil

import io.github.ahmed2za.ventvigil.domain.Alert
import io.github.ahmed2za.ventvigil.domain.AlertMetric
import io.github.ahmed2za.ventvigil.domain.Device
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Value

val kitchen = HomeRoom("room-03", "Kitchen")

fun reading(
    device: String = "vv-1",
    at: String = "2026-12-10T10:00:00Z",
    co2: Level = Level.GOOD,
    pm25: Level = Level.GOOD,
) = Reading(
    device,
    seq = 1,
    measuredAt = at,
    values = mapOf(
        Metric.CO2 to Value(640.0, co2, "good"),
        Metric.PM25 to Value(62.0, pm25, "good"),
        Metric.TEMPERATURE to Value(21.4, Level.GOOD, "comfortable"),
        Metric.HUMIDITY to Value(46.0, Level.GOOD, "comfortable"),
    ),
)

fun device(latest: Reading? = reading(), offline: Boolean = false, id: String = "vv-1") =
    Device(id, kitchen.id, offline, latest)

fun alert(metric: AlertMetric = AlertMetric.CO2, id: Long = 1) =
    Alert(id, "vv-1", metric, 1038.0, "2026-12-10T10:00:00Z")

fun home(vararg devices: Device, alerts: List<Alert> = emptyList()) =
    Overview(listOf(kitchen), devices.toList(), alerts)
