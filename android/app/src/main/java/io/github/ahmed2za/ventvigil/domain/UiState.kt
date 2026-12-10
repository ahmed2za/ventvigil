package io.github.ahmed2za.ventvigil.domain

enum class Connection { CONNECTING, LIVE, OFFLINE }

data class UiState(
    val signedIn: Boolean,
    val signingIn: Boolean = false,
    val signInError: String? = null,
    val connection: Connection = Connection.CONNECTING,
    val overview: Overview = Overview(),
    val history: History? = null,
)

sealed interface Action {
    data class SessionChanged(val signedIn: Boolean) : Action
    data object SignInStarted : Action
    data class SignInFailed(val error: String) : Action
    data class ConnectionChanged(val connection: Connection) : Action
    data class Loaded(val overview: Overview) : Action
    data class HistoryRequested(val device: String) : Action
    data class HistoryLoaded(val device: String, val readings: List<Reading>) : Action
    data class HistoryFailed(val device: String) : Action
}

fun reduce(state: UiState, action: Action): UiState = when (action) {
    is Action.SessionChanged ->
        if (action.signedIn) {
            state.copy(signedIn = true, signingIn = false, signInError = null)
        } else {
            UiState(signedIn = false)
        }
    Action.SignInStarted -> state.copy(signingIn = true, signInError = null)
    is Action.SignInFailed -> state.copy(signingIn = false, signInError = action.error)
    is Action.ConnectionChanged -> state.copy(connection = action.connection)
    is Action.Loaded ->
        state.copy(overview = action.overview, history = state.history?.following(action.overview))
    is Action.HistoryRequested ->
        // Keep showing what is loaded while the same device loads again.
        state.copy(history = state.historyOf(action.device)?.copy(failed = false) ?: History(action.device))
    is Action.HistoryLoaded -> when (state.historyOf(action.device)) {
        null -> state
        else -> state.copy(history = History(action.device, action.readings).following(state.overview))
    }
    is Action.HistoryFailed -> when (val history = state.historyOf(action.device)) {
        null -> state
        else -> state.copy(history = history.copy(failed = true))
    }
}

fun UiState.historyOf(device: String): History? = history?.takeIf { it.device == device }
