package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.History
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Revoking
import io.github.ahmed2za.ventvigil.domain.UiState
import io.github.ahmed2za.ventvigil.domain.Value
import io.github.ahmed2za.ventvigil.domain.age
import io.github.ahmed2za.ventvigil.domain.historyOf
import io.github.ahmed2za.ventvigil.domain.instant
import io.github.ahmed2za.ventvigil.domain.message
import io.github.ahmed2za.ventvigil.domain.number
import io.github.ahmed2za.ventvigil.domain.roomOf
import io.github.ahmed2za.ventvigil.domain.status
import java.time.Instant

@Composable
fun RoomScreen(
    state: UiState,
    room: HomeRoom,
    onLoadHistory: (device: String) -> Unit,
    onRevoke: (device: String) -> Unit,
    onBack: () -> Unit,
) {
    val home = state.overview
    val status = home.status(room)
    val now by rememberNow()
    val device = status.device?.id
    // Loads again after a reconnection, to fill in what was missed.
    LaunchedEffect(device, state.connection == Connection.LIVE) {
        if (device != null) onLoadHistory(device)
    }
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
                latest != null -> Readings(latest, status.device.id, now)
                status.device != null -> Note("This sensor has not reported yet.")
                else -> Note("No sensor in this room yet.")
            }
            if (device != null) HistorySection(state.historyOf(device), now)
            val alerts = home.alerts.filter { home.roomOf(it) == room }
            if (alerts.isNotEmpty()) {
                SectionTitle("Open alerts")
                alerts.forEach { Text(it.message(room.name), Modifier.padding(bottom = 8.dp)) }
            }
            if (device != null) {
                RevokeSection(device, state.revoking?.takeIf { it.device == device }) { onRevoke(device) }
            }
        }
    }
}

@Composable
private fun Readings(reading: Reading, device: String, now: Instant) {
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
private fun HistorySection(history: History?, now: Instant) {
    var metric by rememberSaveable { mutableStateOf(Metric.CO2) }
    SectionTitle("Last 24 hours")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        for (option in Metric.entries) {
            FilterChip(
                selected = option == metric,
                onClick = { metric = option },
                label = { Text(option.label) },
            )
        }
    }
    val readings = history?.readings
    when {
        readings != null -> HistoryChart(readings, metric, now)
        history?.failed == true -> Note("History needs a connection.")
        else -> Note("Loading history...")
    }
}

@Composable
private fun MetricRow(metric: Metric, value: Value) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = 12.dp).semantics(mergeDescendants = true) {},
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(metric.label)
            Text(value.label, color = value.level.color, fontSize = 13.sp)
        }
        Text(metric.number(value.value), fontFamily = Mono, fontSize = 22.sp)
        Text(" ${metric.unit}", color = Ink2)
    }
}

@Composable
private fun RevokeSection(device: String, revoking: Revoking?, onRevoke: () -> Unit) {
    var asking by rememberSaveable(device) { mutableStateOf(false) }
    val busy = revoking != null && revoking.error == null
    TextButton(onClick = { asking = true }, Modifier.padding(top = 24.dp)) {
        Text("Revoke this sensor", color = Bad)
    }
    if (!asking) return
    AlertDialog(
        onDismissRequest = { if (!busy) asking = false },
        title = { Text("Revoke $device?") },
        text = {
            Column {
                Text("It can never connect again, and its room shows no sensor. Past readings are kept.")
                revoking?.error?.let {
                    Text(
                        it,
                        Modifier.padding(top = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onRevoke, enabled = !busy) {
                Text(if (busy) "Revoking..." else "Revoke for good", color = if (busy) Ink2 else Bad)
            }
        },
        dismissButton = { TextButton(onClick = { asking = false }, enabled = !busy) { Text("Keep it") } },
        containerColor = PaperRaised,
    )
}
