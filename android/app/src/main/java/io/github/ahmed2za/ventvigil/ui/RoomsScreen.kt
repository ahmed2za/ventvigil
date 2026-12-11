package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.Alert
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.RoomStatus
import io.github.ahmed2za.ventvigil.domain.UiState
import io.github.ahmed2za.ventvigil.domain.age
import io.github.ahmed2za.ventvigil.domain.format
import io.github.ahmed2za.ventvigil.domain.lastReading
import io.github.ahmed2za.ventvigil.domain.message
import io.github.ahmed2za.ventvigil.domain.roomOf
import io.github.ahmed2za.ventvigil.domain.status
import java.time.Instant

@Composable
fun RoomsScreen(
    state: UiState,
    onOpenRoom: (HomeRoom) -> Unit,
    onOpenUpdates: () -> Unit,
    onSignOut: () -> Unit,
) {
    val now by rememberNow()
    val home = state.overview
    Scaffold { insets ->
        LazyColumn(
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = insets.calculateTopPadding() + 8.dp,
                bottom = insets.calculateBottomPadding() + 24.dp,
            ),
        ) {
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("VentVigil", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
                    TextButton(onClick = onOpenUpdates) { Text("Updates") }
                    TextButton(onClick = onSignOut) { Text("Sign out") }
                }
                ConnectionLine(state, now)
            }
            if (home.rooms.isEmpty()) {
                item { Text(emptyMessage(state.connection), Modifier.padding(top = 32.dp)) }
            } else {
                item { SectionTitle("Open alerts") }
                if (home.alerts.isEmpty()) item { Text("No open alerts.", color = Ink2) }
                items(home.alerts, key = { "alert-${it.id}" }) { alert ->
                    val room = home.roomOf(alert)
                    AlertRow(alert, room?.name ?: "an unassigned room", now) { room?.let(onOpenRoom) }
                }
                item { SectionTitle("Rooms") }
                items(home.rooms, key = { it.id }) { room ->
                    RoomRow(room, home.status(room)) { onOpenRoom(room) }
                    HorizontalDivider()
                }
            }
        }
    }
}

private fun emptyMessage(connection: Connection) = when (connection) {
    Connection.CONNECTING -> "Loading rooms..."
    Connection.LIVE -> "No rooms yet."
    Connection.OFFLINE -> "Cannot reach the server. Trying again..."
}

@Composable
private fun ConnectionLine(state: UiState, now: Instant) {
    val live = state.connection == Connection.LIVE
    val last = state.overview.lastReading()
    val text = when {
        live -> "Live"
        last == null -> "Connecting..."
        else -> "Not connected. Last reading ${age(last, now)}."
    }
    Row(
        Modifier.semantics { liveRegion = LiveRegionMode.Polite },
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Canvas(Modifier.size(10.dp)) { drawCircle(if (live) LiveGreen else Rule) }
        Text(text, color = Ink2)
    }
}

@Composable
private fun AlertRow(alert: Alert, room: String, now: Instant, onClick: () -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .padding(bottom = 8.dp)
            .border(1.5.dp, Ink)
            .background(PaperRaised)
            .clickable(onClick = onClick)
            .padding(12.dp),
    ) {
        Text(alert.message(room))
        Text("Opened ${age(Instant.parse(alert.openedAt), now)}", color = Ink2, fontSize = 13.sp)
    }
}

@Composable
private fun RoomRow(room: HomeRoom, status: RoomStatus, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).padding(vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        HatchMark(status.level)
        Column(Modifier.weight(1f)) {
            Text(room.name, style = MaterialTheme.typography.bodyLarge)
            LevelText(status.level)
        }
        val value = status.metric?.let { status.device?.latest?.values?.get(it) }
        if (value != null) {
            Column(horizontalAlignment = Alignment.End) {
                Text(status.metric.label, color = Ink2, fontSize = 13.sp)
                Text(status.metric.format(value.value), fontFamily = Mono, fontSize = 18.sp)
            }
        }
    }
}
