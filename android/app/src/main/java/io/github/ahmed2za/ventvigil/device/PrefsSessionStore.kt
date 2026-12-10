package io.github.ahmed2za.ventvigil.device

import android.content.Context
import androidx.core.content.edit
import io.github.ahmed2za.ventvigil.data.SessionStore
import io.github.ahmed2za.ventvigil.domain.Session
import java.time.Instant
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.json.Json

/** Keeps the session in app-private storage, which the manifest excludes from backups. */
class PrefsSessionStore(context: Context, file: String = "session") : SessionStore {
    private val prefs = context.getSharedPreferences(file, Context.MODE_PRIVATE)
    private val state = MutableStateFlow(load())

    override val session: StateFlow<Session?> = state

    override fun save(session: Session?) {
        prefs.edit {
            if (session == null) remove(KEY) else putString(KEY, Json.encodeToString(session))
        }
        state.value = session
    }

    private fun load(): Session? = prefs.getString(KEY, null)
        ?.let { Json.decodeFromString<Session>(it) }
        ?.takeIf { Instant.parse(it.expiresAt) > Instant.now() }

    private companion object {
        const val KEY = "session"
    }
}
