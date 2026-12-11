package io.github.ahmed2za.ventvigil.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class Release(val version: String)

@Serializable
enum class Outcome(val label: String) {
    @SerialName("pending") PENDING("Waiting"),
    @SerialName("updated") UPDATED("Updated"),
    @SerialName("failed") FAILED("Failed"),
}

@Serializable
enum class RolloutState(val label: String) {
    @SerialName("running") RUNNING("Rolling out"),
    @SerialName("halted") HALTED("Stopped"),
    @SerialName("completed") COMPLETED("Finished"),
}

@Serializable
data class RolloutDevice(val device: String, val outcome: Outcome)

@Serializable
data class Rollout(
    val version: String,
    val percent: Int,
    /** How many failures it survives. */
    val budget: Int,
    val state: RolloutState,
    @SerialName("started_at") val startedAt: String,
    val devices: List<RolloutDevice>,
)

/** Percent of the sensors; the backend moves through the same ones. */
val STAGES = listOf(10, 50, 100)

fun Rollout.nextStage(): Int? = STAGES.find { it > percent }

data class Updates(
    /** Newest first, or null before they load. */
    val releases: List<Release>? = null,
    val rollout: Rollout? = null,
    val loadFailed: Boolean = false,
    val busy: Boolean = false,
    val error: String? = null,
)

/** A sensor being revoked. It is done when the sensor leaves the overview. */
data class Revoking(val device: String, val error: String? = null)
