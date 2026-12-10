package io.github.ahmed2za.ventvigil.domain

import io.github.ahmed2za.ventvigil.alert
import io.github.ahmed2za.ventvigil.device
import io.github.ahmed2za.ventvigil.home
import io.github.ahmed2za.ventvigil.kitchen
import io.github.ahmed2za.ventvigil.reading
import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DomainTest {
    private val newer = reading(at = "2026-12-10T10:01:00Z")

    @Test
    fun `a reading updates its device and brings it back online`() {
        val after = home(device(offline = true)).after(LiveEvent("reading", reading = newer))
        assertEquals(device(newer), after.devices.single())
    }

    @Test
    fun `a first reading is kept and a late one ignored`() {
        val event = LiveEvent("reading", reading = reading())
        assertEquals(reading(), home(device(latest = null)).after(event).devices.single().latest)
        assertEquals(newer, home(device(newer)).after(event).devices.single().latest)
    }

    @Test
    fun `alerts open once and clear`() {
        val open = LiveEvent("alert.opened", alert = alert())
        val opened = home(device()).after(open).after(open)
        assertEquals(listOf(alert()), opened.alerts)
        assertEquals(home(device()), opened.after(LiveEvent("alert.cleared", alert = alert())))
    }

    @Test
    fun `an offline alert marks the device`() {
        val lost = alert(AlertMetric.OFFLINE)
        val opened = home(device()).after(LiveEvent("alert.opened", alert = lost))
        assertEquals(true, opened.devices.single().offline)
        val cleared = opened.after(LiveEvent("alert.cleared", alert = lost))
        assertEquals(false, cleared.devices.single().offline)
    }

    @Test
    fun `unknown events and devices change nothing`() {
        val before = home(device())
        for (type in listOf("mystery", "reading", "alert.opened", "alert.cleared")) {
            assertEquals(before, before.after(LiveEvent(type)))
        }
        assertEquals(before, before.after(LiveEvent("reading", reading = reading("vv-9"))))
    }

    @Test
    fun `finds the newest reading and the room of an alert`() {
        val home = home(device(), device(newer, id = "vv-2"))
        assertEquals(Instant.parse("2026-12-10T10:01:00Z"), home.lastReading())
        assertNull(Overview().lastReading())
        assertEquals(kitchen, home.roomOf(alert()))
        assertNull(home.roomOf(alert().copy(device = "vv-9")))
    }

    @Test
    fun `a room is as bad as its worst metric`() {
        val status = home(device(reading(co2 = Level.FAIR, pm25 = Level.BAD))).status(kitchen)
        assertEquals(RoomLevel.BAD, status.level)
        assertEquals(Metric.PM25, status.metric)
    }

    @Test
    fun `a good room shows CO2`() {
        val status = home(device()).status(kitchen)
        assertEquals(RoomLevel.GOOD to Metric.CO2, status.level to status.metric)
    }

    @Test
    fun `rooms without a signal or sensor say so`() {
        assertEquals(RoomLevel.OFFLINE, home(device(offline = true)).status(kitchen).level)
        assertEquals(RoomLevel.EMPTY, home(device(latest = null)).status(kitchen).level)
        assertEquals(RoomLevel.EMPTY, home().status(kitchen).level)
    }

    @Test
    fun `formats values`() {
        assertEquals("1,250 ppm", Metric.CO2.format(1250.0))
        assertEquals("6.0 µg/m³", Metric.PM25.format(6.0))
    }

    @Test
    fun `describes ages`() {
        val now = Instant.parse("2026-12-10T10:00:00Z")
        val ages = listOf(-3L, 40, 300, 7200, 200_000).map { age(now.minusSeconds(it), now) }
        assertEquals(listOf("just now", "40 s ago", "5 min ago", "2 h ago", "2 d ago"), ages)
    }

    @Test
    fun `alerts say what to do`() {
        assertEquals("CO₂ 1,038 ppm in Kitchen: open a window.", alert().message("Kitchen"))
        for (metric in AlertMetric.entries) {
            assertTrue("in Kitchen" in alert(metric).message("Kitchen"))
        }
    }

    @Test
    fun `reduces sign-in`() {
        val start = reduce(UiState(false, signInError = "old"), Action.SignInStarted)
        assertEquals(UiState(false, signingIn = true), start)
        assertEquals(UiState(false, signInError = "no"), reduce(start, Action.SignInFailed("no")))
        assertEquals(UiState(true), reduce(start, Action.SessionChanged(true)))
    }

    @Test
    fun `signing out forgets everything`() {
        var state = reduce(UiState(true), Action.Loaded(home(device())))
        state = reduce(state, Action.ConnectionChanged(Connection.LIVE))
        assertEquals(UiState(true, connection = Connection.LIVE, overview = home(device())), state)
        assertEquals(UiState(false), reduce(state, Action.SessionChanged(false)))
    }
}
