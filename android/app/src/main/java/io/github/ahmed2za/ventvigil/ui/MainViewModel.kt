package io.github.ahmed2za.ventvigil.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.ahmed2za.ventvigil.data.ApiException
import io.github.ahmed2za.ventvigil.data.Repository
import io.github.ahmed2za.ventvigil.domain.Action
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.UiState
import io.github.ahmed2za.ventvigil.domain.reduce
import java.io.IOException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

class MainViewModel(private val repository: Repository) : ViewModel() {
    private val mutableState = MutableStateFlow(UiState(signedIn = repository.session.value != null))
    val state: StateFlow<UiState> = mutableState

    private var historyJob: Job? = null

    init {
        viewModelScope.launch {
            repository.session.collect { dispatch(Action.SessionChanged(it != null)) }
        }
        viewModelScope.launch {
            repository.overview.collect { dispatch(Action.Loaded(it)) }
        }
    }

    /** Runs while the app is on screen. */
    suspend fun stayConnected() {
        repository.session.collectLatest { session ->
            if (session != null) {
                repository.stayConnected(session.token).collect {
                    dispatch(Action.ConnectionChanged(it))
                    if (it == Connection.LIVE) viewModelScope.launch { repository.registerPush() }
                }
            }
        }
    }

    fun signIn(email: String, password: String) {
        dispatch(Action.SignInStarted)
        viewModelScope.launch {
            try {
                repository.signIn(email.trim(), password)
            } catch (e: IOException) {
                dispatch(Action.SignInFailed(e.explain()))
            }
        }
    }

    fun loadHistory(device: String) {
        historyJob?.cancel()
        dispatch(Action.HistoryRequested(device))
        historyJob = viewModelScope.launch {
            try {
                dispatch(Action.HistoryLoaded(device, repository.history(device)))
            } catch (_: IOException) {
                dispatch(Action.HistoryFailed(device))
            }
        }
    }

    /** Runs while the updates are on screen. */
    suspend fun watchUpdates() {
        while (true) {
            try {
                dispatch(Action.UpdatesLoaded(repository.releases(), repository.rollout()))
            } catch (_: IOException) {
                dispatch(Action.UpdatesFailed)
            }
            delay(5_000)
        }
    }

    fun startRollout(version: String, budget: Int) = changeRollout { repository.startRollout(version, budget) }

    fun advanceRollout() = changeRollout { repository.advanceRollout() }

    fun stopRollout() = changeRollout { repository.stopRollout() }

    private fun changeRollout(change: suspend () -> Rollout) {
        dispatch(Action.RolloutStarted)
        viewModelScope.launch {
            try {
                dispatch(Action.RolloutChanged(change()))
            } catch (e: IOException) {
                dispatch(Action.RolloutFailed(e.explain()))
            }
        }
    }

    fun revoke(device: String) {
        dispatch(Action.RevokeStarted(device))
        viewModelScope.launch {
            try {
                repository.revoke(device)
            } catch (e: IOException) {
                dispatch(Action.RevokeFailed(device, e.explain()))
            }
        }
    }

    fun signOut() {
        viewModelScope.launch { repository.signOut() }
    }

    private fun IOException.explain() =
        (this as? ApiException)?.message ?: "Cannot reach the server. Check your connection."

    private fun dispatch(action: Action) = mutableState.update { reduce(it, action) }
}
