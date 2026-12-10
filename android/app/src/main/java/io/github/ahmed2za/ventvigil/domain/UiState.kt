package io.github.ahmed2za.ventvigil.domain

enum class Connection { CONNECTING, LIVE, OFFLINE }

data class UiState(
    val signedIn: Boolean,
    val signingIn: Boolean = false,
    val signInError: String? = null,
    val connection: Connection = Connection.CONNECTING,
    val overview: Overview = Overview(),
)

sealed interface Action {
    data class SessionChanged(val signedIn: Boolean) : Action
    data object SignInStarted : Action
    data class SignInFailed(val error: String) : Action
    data class ConnectionChanged(val connection: Connection) : Action
    data class Loaded(val overview: Overview) : Action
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
    is Action.Loaded -> state.copy(overview = action.overview)
}
