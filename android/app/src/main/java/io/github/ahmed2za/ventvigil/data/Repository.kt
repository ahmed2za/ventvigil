package io.github.ahmed2za.ventvigil.data

import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.LiveEvent
import io.github.ahmed2za.ventvigil.domain.Notice
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Release
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.Session
import io.github.ahmed2za.ventvigil.domain.notice
import java.io.IOException
import java.time.Instant
import java.time.temporal.ChronoUnit
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow

/** The last known state of the home, readable without a network. */
interface OverviewCache {
    val overview: Flow<Overview>
    suspend fun replace(overview: Overview)
    suspend fun apply(event: LiveEvent)
    suspend fun clear()
}

interface SessionStore {
    val session: StateFlow<Session?>
    fun save(session: Session?)
}

class Repository(
    private val api: Api,
    private val cache: OverviewCache,
    private val sessions: SessionStore,
    /** The address push alerts reach this phone at, or null while there is none. */
    private val pushToken: suspend () -> String?,
) {
    val session: StateFlow<Session?> = sessions.session
    val overview: Flow<Overview> = cache.overview

    suspend fun signIn(email: String, password: String) = sessions.save(api.signIn(email, password))

    suspend fun signOut() {
        val token = session.value?.token ?: return
        sessions.save(null)
        cache.clear()
        try {
            api.signOut(token)
        } catch (_: IOException) {
            // Signed out on this phone either way; the server expires the token.
        }
    }

    /** Asks the server to send alerts to this phone. Safe to repeat. */
    suspend fun registerPush() {
        val token = session.value?.token ?: return
        try {
            api.registerPush(token, pushToken() ?: return)
        } catch (_: IOException) {
            // Tried again on the next connection.
        }
    }

    /** Takes in an alert that arrived as a push message and says what to show for it. */
    suspend fun receivePush(message: String): Notice? {
        // The server can still be sending if the phone was offline at sign-out.
        if (session.value == null) return null
        val event = api.event(message) ?: return null
        cache.apply(event)
        return overview.first().notice(event)
    }

    /** The device's last 24 hours, oldest first. */
    suspend fun history(device: String): List<Reading> {
        val token = session.value?.token ?: return emptyList()
        // The API takes whole seconds.
        val now = Instant.now().truncatedTo(ChronoUnit.SECONDS)
        return api.history(token, device, now.minus(1, ChronoUnit.DAYS), now)
    }

    suspend fun revoke(device: String) {
        val token = token()
        api.revoke(token, device)
        // Nothing announces a revoked device, so load the home without it.
        cache.replace(api.overview(token))
    }

    suspend fun releases(): List<Release> = api.releases(token())

    suspend fun rollout(): Rollout? = api.rollout(token())

    suspend fun startRollout(version: String, budget: Int): Rollout = api.startRollout(token(), version, budget)

    suspend fun advanceRollout(): Rollout = api.advanceRollout(token())

    suspend fun stopRollout(): Rollout = api.stopRollout(token())

    private fun token(): String = session.value?.token ?: throw IOException("Signed out")

    /** Keeps the cache in step with the server while collected, reconnecting as needed. */
    fun stayConnected(token: String): Flow<Connection> = flow {
        var attempt = 0
        while (true) {
            emit(Connection.CONNECTING)
            try {
                api.events(token).collect { message ->
                    when (message) {
                        LiveMessage.Opened -> {
                            cache.replace(api.overview(token))
                            attempt = 0
                            emit(Connection.LIVE)
                        }
                        is LiveMessage.Event -> cache.apply(message.event)
                    }
                }
            } catch (e: IOException) {
                if (e is ApiException && e.status == 401) {
                    // Dropping the session cancels the collector, so clear first.
                    cache.clear()
                    sessions.save(null)
                    return@flow
                }
            }
            emit(Connection.OFFLINE)
            delay(backoff(attempt++, Math.random()))
        }
    }
}

/** From 1 s up to 30 s, with up to 50% jitter so clients do not reconnect in lockstep. */
internal fun backoff(attempt: Int, random: Double): Long {
    val base = minOf(30_000L, 1000L shl minOf(attempt, 5))
    return (base * (0.5 + random / 2)).toLong()
}
