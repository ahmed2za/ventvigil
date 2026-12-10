package io.github.ahmed2za.ventvigil.domain

import io.github.ahmed2za.ventvigil.device
import io.github.ahmed2za.ventvigil.home
import io.github.ahmed2za.ventvigil.reading
import java.time.Instant
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class HistoryTest {
    private val first = reading(at = "2026-12-10T10:00:00Z")
    private val second = reading(at = "2026-12-10T10:00:30Z")

    private fun points(vararg values: Double) = values.map { Point(Instant.EPOCH, it) }

    @Test
    fun `history loads and follows live readings`() {
        var state = reduce(UiState(true, overview = home(device(first))), Action.HistoryRequested("vv-1"))
        assertEquals(History("vv-1"), state.history)
        state = reduce(state, Action.HistoryLoaded("vv-1", emptyList()))
        assertEquals(listOf(first), state.history?.readings)
        state = reduce(state, Action.Loaded(home(device(second))))
        state = reduce(state, Action.Loaded(home(device(second))))
        assertEquals(listOf(first, second), state.history?.readings)
    }

    @Test
    fun `a failed reload keeps the loaded history`() {
        val loaded = UiState(true, history = History("vv-1", listOf(first)))
        val failed = reduce(reduce(loaded, Action.HistoryRequested("vv-1")), Action.HistoryFailed("vv-1"))
        assertEquals(History("vv-1", listOf(first), failed = true), failed.history)
        assertEquals(loaded, reduce(failed, Action.HistoryRequested("vv-1")))
    }

    @Test
    fun `answers for another device are ignored`() {
        val state = reduce(UiState(true, history = History("vv-1", listOf(first))), Action.HistoryRequested("vv-2"))
        assertEquals(History("vv-2"), state.history)
        assertEquals(state, reduce(state, Action.HistoryLoaded("vv-1", listOf(first))))
        assertEquals(state, reduce(state, Action.HistoryFailed("vv-1")))
        assertEquals(state, reduce(state, Action.Loaded(Overview())))
    }

    @Test
    fun `the line breaks where the device was silent`() {
        val late = reading(at = "2026-12-10T10:05:00Z")
        val lengths = segments(listOf(first, second, late), Metric.CO2).map { it.size }
        assertEquals(listOf(2, 1), lengths)
        assertEquals(emptyList<Any>(), segments(listOf(first.copy(values = emptyMap())), Metric.CO2))
    }

    @Test
    fun `the range takes in nearby bands only`() {
        val co2 = valueRange(points(600.0, 700.0), Metric.CO2)
        assertEquals(560.0, co2.start, 0.01)
        assertEquals(1040.0, co2.endInclusive, 0.01)
        assertEquals(0.0..66.0, valueRange(emptyList(), Metric.HUMIDITY))
    }

    @Test
    fun `a flat line still has a range`() {
        for (value in listOf(0.0, 2.0)) {
            val range = valueRange(points(value), Metric.PM25)
            assertTrue(range.endInclusive > range.start)
        }
    }

    @Test
    fun `ticks are round`() {
        assertEquals(listOf(600.0, 800.0, 1000.0), ticks(555.0..1045.0, 4))
    }

    @Test
    fun `hours are local`() {
        val hours = hourTicks(Instant.parse("2026-12-10T10:30:00Z"), ZoneId.of("Europe/Istanbul"))
        val expected = listOf("2026-12-09T15:00:00Z", "2026-12-09T21:00:00Z", "2026-12-10T03:00:00Z", "2026-12-10T09:00:00Z")
        assertEquals(expected.map(Instant::parse), hours)
    }

    @Test
    fun `describes the chart in words`() {
        assertEquals("No CO₂ readings in the last 24 hours.", chartSummary(emptyList(), Metric.CO2))
        assertEquals(
            "CO₂ over the last 24 hours: low 500 ppm, high 900 ppm, latest 700 ppm.",
            chartSummary(points(500.0, 900.0, 700.0), Metric.CO2),
        )
    }
}
