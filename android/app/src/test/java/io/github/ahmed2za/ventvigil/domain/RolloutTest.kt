package io.github.ahmed2za.ventvigil.domain

import io.github.ahmed2za.ventvigil.device
import io.github.ahmed2za.ventvigil.home
import io.github.ahmed2za.ventvigil.kitchen
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class RolloutTest {
    private val rollout = Rollout("1.1.0", 10, 0, RolloutState.RUNNING, "2026-12-10T10:00:00Z", emptyList())

    @Test
    fun `steps through the stages`() {
        assertEquals(listOf(50, 100, null), STAGES.map { rollout.copy(percent = it).nextStage() })
    }

    @Test
    fun `knows the room of a sensor`() {
        assertEquals(kitchen, home(device()).roomOf("vv-1"))
        assertNull(home(device()).roomOf("vv-9"))
    }

    @Test
    fun `a failed load keeps what is on screen`() {
        val releases = listOf(Release("1.1.0"))
        val loaded = reduce(UiState(true), Action.UpdatesLoaded(releases, rollout))
        assertEquals(Updates(releases, rollout), loaded.updates)
        val failed = reduce(loaded, Action.UpdatesFailed)
        assertEquals(Updates(releases, rollout, loadFailed = true), failed.updates)
        assertEquals(loaded, reduce(failed, Action.UpdatesLoaded(releases, rollout)))
    }

    @Test
    fun `a refused change keeps its reason until the next try`() {
        val refused = listOf(Action.RolloutStarted, Action.RolloutFailed("not yet"), Action.UpdatesLoaded(emptyList(), rollout))
            .fold(UiState(true), ::reduce)
        assertEquals(Updates(emptyList(), rollout, error = "not yet"), refused.updates)

        val again = reduce(refused, Action.RolloutStarted)
        assertEquals(Updates(emptyList(), rollout, busy = true), again.updates)
        val wider = rollout.copy(percent = 50)
        assertEquals(Updates(emptyList(), wider), reduce(again, Action.RolloutChanged(wider)).updates)
    }

    @Test
    fun `a revocation ends when the sensor leaves the home`() {
        val start = UiState(true, overview = home(device()))
        val asked = reduce(start, Action.RevokeStarted("vv-1"))
        assertEquals(Revoking("vv-1"), asked.revoking)
        val failed = reduce(asked, Action.RevokeFailed("vv-1", "try again"))
        assertEquals(Revoking("vv-1", "try again"), failed.revoking)
        assertEquals(failed, reduce(failed, Action.Loaded(home(device()))))

        val done = reduce(asked, Action.Loaded(home()))
        assertNull(done.revoking)
        assertEquals(done, reduce(done, Action.RevokeFailed("vv-1", "answer lost")))
    }
}
