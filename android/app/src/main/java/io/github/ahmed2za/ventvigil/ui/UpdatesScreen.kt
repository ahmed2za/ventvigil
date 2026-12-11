package io.github.ahmed2za.ventvigil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.ahmed2za.ventvigil.domain.Outcome
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Release
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.RolloutState
import io.github.ahmed2za.ventvigil.domain.STAGES
import io.github.ahmed2za.ventvigil.domain.Updates
import io.github.ahmed2za.ventvigil.domain.age
import io.github.ahmed2za.ventvigil.domain.nextStage
import io.github.ahmed2za.ventvigil.domain.roomOf
import java.time.Instant

@Composable
fun UpdatesScreen(
    updates: Updates,
    home: Overview,
    onStart: (version: String, budget: Int) -> Unit,
    onAdvance: () -> Unit,
    onStop: () -> Unit,
    onBack: () -> Unit,
) {
    val now by rememberNow()
    Scaffold { insets ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(insets)
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
        ) {
            TextButton(onClick = onBack) { Text("All rooms") }
            Text("Updates", Modifier.semantics { heading() }, style = MaterialTheme.typography.titleLarge)
            val error = updates.error ?: if (updates.loadFailed) "Cannot load the updates. Trying again..." else null
            if (error != null) {
                Text(
                    error,
                    Modifier.padding(top = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
                    color = MaterialTheme.colorScheme.error,
                )
            }
            val rollout = updates.rollout
            val releases = updates.releases
            when {
                releases == null -> if (!updates.loadFailed) Note("Loading updates...")
                rollout != null -> RolloutSection(rollout, home, now, updates.busy, onAdvance, onStop)
                releases.isEmpty() -> Note("No versions yet. Upload one from the dashboard.")
                else -> Note("No update has been rolled out yet.")
            }
            if (!releases.isNullOrEmpty() && rollout?.state != RolloutState.RUNNING) {
                StartSection(releases, updates.busy, onStart)
            }
        }
    }
}

@Composable
private fun RolloutSection(
    rollout: Rollout,
    home: Overview,
    now: Instant,
    busy: Boolean,
    onAdvance: () -> Unit,
    onStop: () -> Unit,
) {
    SectionTitle("Version ${rollout.version}")
    Text(
        rollout.state.label.uppercase(),
        color = if (rollout.state == RolloutState.HALTED) Bad else Ink,
        style = Caps,
    )
    Note("Started ${age(Instant.parse(rollout.startedAt), now)}")
    Row(Modifier.padding(vertical = 16.dp)) {
        for (stage in STAGES) {
            val current = stage == rollout.percent
            Text(
                "$stage%",
                Modifier
                    .weight(1f)
                    .background(if (current) Ink else PaperRaised)
                    .border(1.dp, Rule)
                    .padding(12.dp)
                    .semantics { selected = current },
                color = if (current) Paper else Ink2,
                fontFamily = Mono,
            )
        }
    }
    for ((device, outcome) in rollout.devices) {
        HorizontalDivider()
        Row(
            Modifier.fillMaxWidth().padding(vertical = 12.dp).semantics(mergeDescendants = true) {},
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Text(home.roomOf(device)?.name ?: "No room")
                Text(device, color = Ink2, fontFamily = Mono, fontSize = 13.sp)
            }
            Text(
                outcome.label.uppercase(),
                color = if (outcome == Outcome.FAILED) Bad else Ink2,
                style = Caps,
            )
        }
    }
    HorizontalDivider()
    if (rollout.state != RolloutState.RUNNING) return
    Note(
        "A sensor that is switched on takes the update within a few minutes. " + when (rollout.budget) {
            0 -> "One failure stops the rollout."
            else -> "More than ${rollout.budget} failed stops the rollout."
        },
    )
    FlowRow(Modifier.padding(top = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        rollout.nextStage()?.let {
            Button(onClick = onAdvance, enabled = !busy, shape = MaterialTheme.shapes.small) { Text("Go to $it%") }
        }
        OutlinedButton(onClick = onStop, enabled = !busy, shape = MaterialTheme.shapes.small) { Text("Stop rollout") }
    }
}

@Composable
private fun StartSection(releases: List<Release>, busy: Boolean, onStart: (version: String, budget: Int) -> Unit) {
    val newest = releases.first().version
    // A newer upload becomes the chosen version.
    var version by rememberSaveable(newest) { mutableStateOf(newest) }
    var budget by rememberSaveable { mutableStateOf("0") }
    val allowed = budget.toIntOrNull()?.takeIf { it >= 0 }
    SectionTitle("Start a rollout")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        for (release in releases) {
            FilterChip(
                selected = release.version == version,
                onClick = { version = release.version },
                label = { Text(release.version) },
            )
        }
    }
    OutlinedTextField(
        value = budget,
        onValueChange = { budget = it },
        modifier = Modifier.padding(vertical = 8.dp),
        label = { Text("Failures allowed") },
        isError = allowed == null,
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
    )
    Button(
        onClick = { allowed?.let { onStart(version, it) } },
        enabled = allowed != null && !busy,
        shape = MaterialTheme.shapes.small,
    ) {
        Text("Start with ${STAGES.first()}%")
    }
}
