package io.github.ahmed2za.ventvigil

import androidx.room.Room
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import io.github.ahmed2za.ventvigil.device.AppDatabase
import io.github.ahmed2za.ventvigil.device.PrefsSessionStore
import io.github.ahmed2za.ventvigil.device.RoomCache
import io.github.ahmed2za.ventvigil.domain.Alert
import io.github.ahmed2za.ventvigil.domain.AlertMetric
import io.github.ahmed2za.ventvigil.domain.Device
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.LiveEvent
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Session
import io.github.ahmed2za.ventvigil.domain.Value
import java.time.Instant
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class CacheTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val reading =
        Reading("vv-1", 1, "2026-12-10T10:00:00Z", mapOf(Metric.CO2 to Value(640.0, Level.GOOD, "good")))
    private val home = Overview(
        listOf(HomeRoom("room-01", "Kitchen")),
        listOf(Device("vv-1", "room-01", offline = false)),
        listOf(Alert(1, "vv-1", AlertMetric.CO2, 1038.0, "2026-12-10T10:00:00Z")),
    )

    @Test
    fun keepsTheHomeAndFollowsEvents() = runBlocking {
        val database = Room.inMemoryDatabaseBuilder(context, AppDatabase::class.java).build()
        val cache = RoomCache(database.overview())
        cache.replace(home)
        assertEquals(home, cache.overview.first())
        cache.apply(LiveEvent("reading", reading = reading))
        assertEquals(reading, cache.overview.first().devices.single().latest)
        cache.clear()
        assertEquals(Overview(), cache.overview.first())
        database.close()
    }

    @Test
    fun remembersTheSessionUntilItExpires() {
        // A prefs file of its own, so the test cannot sign the app out.
        val store = { PrefsSessionStore(context, "session-test") }
        val session = Session("tok", Instant.now().plusSeconds(60).toString())
        store().save(session)
        assertEquals(session, store().session.value)
        store().save(session.copy(expiresAt = Instant.now().minusSeconds(1).toString()))
        assertNull(store().session.value)
        store().save(null)
        assertNull(store().session.value)
    }
}
