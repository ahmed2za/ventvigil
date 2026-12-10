package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.RoomLevel
import io.github.ahmed2za.ventvigil.domain.Value
import io.github.ahmed2za.ventvigil.domain.age
import io.github.ahmed2za.ventvigil.domain.instant
import io.github.ahmed2za.ventvigil.domain.message
import io.github.ahmed2za.ventvigil.domain.number
import io.github.ahmed2za.ventvigil.domain.roomOf
import io.github.ahmed2za.ventvigil.domain.status

@Composable
fun RoomScreen(home: Overview, room: HomeRoom, onBack: () -> Unit) {
    val status = home.status(room)
    Scaffold { insets ->
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(insets)
                .padding(16.dp),
        ) {
            TextButton(onClick = onBack) { Text("All rooms") }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(room.name, style = MaterialTheme.typography.titleLarge)
                    LevelText(status.level)
                }
                HatchMark(status.level)
            }
            val latest = status.device?.latest
            when {
                latest != null -> Readings(latest, status.device.id)
                status.device != null -> Note("This sensor has not reported yet.")
                else -> Note("No sensor in this room yet.")
            }
            val alerts = home.alerts.filter { home.roomOf(it) == room }
            if (alerts.isNotEmpty()) {
                SectionTitle("Open alerts")
                alerts.forEach { Text(it.message(room.name), Modifier.padding(bottom = 8.dp)) }
            }
        }
    }
}

@Composable
private fun Readings(reading: Reading, device: String) {
    val now by rememberNow()
    reading.values[Metric.CO2]?.let { co2 ->
        Row(
            Modifier.padding(top = 16.dp, bottom = 16.dp).semantics(mergeDescendants = true) {},
            verticalAlignment = Alignment.Bottom,
        ) {
            Text(Metric.CO2.number(co2.value), fontFamily = Mono, fontSize = 64.sp)
            Text(" ppm CO₂", Modifier.padding(bottom = 12.dp), color = Ink2)
        }
    }
    for (metric in Metric.entries - Metric.CO2) {
        HorizontalDivider()
        reading.values[metric]?.let { MetricRow(metric, it) }
    }
    HorizontalDivider()
    Note("Updated ${age(reading.instant(), now)} by $device")
}

@Composable
private fun MetricRow(metric: Metric, value: Value) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = 12.dp).semantics(mergeDescendants = true) {},
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(metric.label)
            val level = RoomLevel.valueOf(value.level.name)
            Text(value.label, color = level.color, fontSize = 13.sp)
        }
        Text(metric.number(value.value), fontFamily = Mono, fontSize = 22.sp)
        Text(" ${metric.unit}", color = Ink2)
    }
}

@Composable
private fun Note(text: String) {
    Text(text, Modifier.padding(top = 12.dp), color = Ink2, fontSize = 13.sp)
}
