package io.github.ahmed2za.ventvigil.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import kotlinx.serialization.Serializable

@Serializable
private object RoomsRoute

@Serializable
private object UpdatesRoute

@Serializable
private data class RoomRoute(val id: String)

@Composable
fun MainScreen(viewModel: MainViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    if (!state.signedIn) {
        SignInScreen(state.signingIn, state.signInError, viewModel::signIn)
        return
    }
    val nav = rememberNavController()
    NavHost(nav, startDestination = RoomsRoute) {
        composable<RoomsRoute> {
            RoomsScreen(
                state,
                onOpenRoom = { nav.navigate(RoomRoute(it.id)) },
                onOpenUpdates = { nav.navigate(UpdatesRoute) { launchSingleTop = true } },
                onSignOut = viewModel::signOut,
            )
        }
        composable<RoomRoute> { entry ->
            val id = entry.toRoute<RoomRoute>().id
            state.overview.rooms.find { it.id == id }?.let { room ->
                RoomScreen(
                    state,
                    room,
                    onLoadHistory = viewModel::loadHistory,
                    onRevoke = viewModel::revoke,
                    onBack = { nav.popBackStack() },
                )
            }
        }
        composable<UpdatesRoute> {
            val lifecycle = LocalLifecycleOwner.current.lifecycle
            LaunchedEffect(lifecycle) {
                lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { viewModel.watchUpdates() }
            }
            UpdatesScreen(
                state.updates,
                state.overview,
                onStart = viewModel::startRollout,
                onAdvance = viewModel::advanceRollout,
                onStop = viewModel::stopRollout,
                onBack = { nav.popBackStack() },
            )
        }
    }
}
