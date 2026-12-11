package io.github.ahmed2za.ventvigil

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.Device
import io.github.ahmed2za.ventvigil.domain.History
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Outcome
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Release
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.RolloutDevice
import io.github.ahmed2za.ventvigil.domain.RolloutState
import io.github.ahmed2za.ventvigil.domain.UiState
import io.github.ahmed2za.ventvigil.domain.Updates
import io.github.ahmed2za.ventvigil.domain.Value
import io.github.ahmed2za.ventvigil.ui.RoomScreen
import io.github.ahmed2za.ventvigil.ui.RoomsScreen
import io.github.ahmed2za.ventvigil.ui.SignInScreen
import io.github.ahmed2za.ventvigil.ui.UpdatesScreen
import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class ScreensTest {
    @get:Rule
    val compose = createComposeRule()

    @Test
    fun signsInOnceBothFieldsAreFilled() {
        var sent: Pair<String, String>? = null
        compose.setContent {
            SignInScreen(busy = false, error = "wrong email or password") { email, password -> sent = email to password }
        }
        compose.onNodeWithText("wrong email or password").assertIsDisplayed()
        compose.onNodeWithText("Sign in").assertIsNotEnabled()
        compose.onNodeWithText("Email").performTextInput("a@b.c")
        compose.onNodeWithText("Password").performTextInput("secret")
        compose.onNodeWithText("Sign in").performClick()
        assertEquals("a@b.c" to "secret", sent)
    }

    @Test
    fun showsCachedRoomsWhileOffline() {
        val kitchen = HomeRoom("room-01", "Kitchen")
        val at = Instant.now().minusSeconds(600).toString()
        val home = Overview(
            listOf(kitchen),
            listOf(Device("vv-1", kitchen.id, offline = false, Reading("vv-1", 1, at, emptyMap()))),
        )
        var opened: HomeRoom? = null
        compose.setContent {
            RoomsScreen(UiState(true, connection = Connection.OFFLINE, overview = home), { opened = it }, {}, {})
        }
        compose.onNodeWithText("Not connected. Last reading 10 min ago.").assertIsDisplayed()
        compose.onNodeWithText("Kitchen").performClick()
        assertEquals(kitchen, opened)
    }

    @Test
    fun chartsTheChosenMetric() {
        val room = HomeRoom("room-01", "Kitchen")
        val values = mapOf(
            Metric.CO2 to Value(640.0, Level.GOOD, "good"),
            Metric.HUMIDITY to Value(46.0, Level.GOOD, "comfortable"),
        )
        val reading = Reading("vv-1", 1, Instant.now().minusSeconds(60).toString(), values)
        val state = UiState(
            signedIn = true,
            overview = Overview(listOf(room), listOf(Device("vv-1", room.id, offline = false, reading))),
            history = History("vv-1", listOf(reading)),
        )
        val asked = mutableListOf<String>()
        compose.setContent { RoomScreen(state, room, { asked += it }, {}, {}) }
        compose.onNodeWithContentDescription("latest 640 ppm", substring = true).assertExists()
        // The label also names the reading above, so pick the one that can be selected.
        compose.onNode(hasText("Humidity") and isSelectable()).performScrollTo().performClick()
        compose.onNodeWithContentDescription("latest 46 %", substring = true).assertExists()
        assertEquals(listOf("vv-1"), asked)
    }

    @Test
    fun revokesOnlyAfterAsking() {
        val room = HomeRoom("room-01", "Kitchen")
        val home = Overview(listOf(room), listOf(Device("vv-1", room.id, offline = false)))
        val revoked = mutableListOf<String>()
        compose.setContent { RoomScreen(UiState(true, overview = home), room, {}, { revoked += it }, {}) }
        compose.onNodeWithText("Revoke this sensor").performScrollTo().performClick()
        compose.onNodeWithText("Keep it").performClick()
        assertEquals(emptyList<String>(), revoked)
        compose.onNodeWithText("Revoke this sensor").performClick()
        compose.onNodeWithText("Revoke for good").performClick()
        assertEquals(listOf("vv-1"), revoked)
    }

    @Test
    fun startsTheChosenVersion() {
        var started: Pair<String, Int>? = null
        compose.setContent {
            UpdatesScreen(
                Updates(listOf(Release("1.2.0"), Release("1.1.0"))),
                Overview(),
                onStart = { version, budget -> started = version to budget },
                onAdvance = {},
                onStop = {},
                onBack = {},
            )
        }
        compose.onNodeWithText("1.1.0").performClick()
        compose.onNodeWithText("Failures allowed").performTextReplacement("")
        compose.onNodeWithText("Start with 10%").assertIsNotEnabled()
        compose.onNodeWithText("Failures allowed").performTextReplacement("2")
        compose.onNodeWithText("Start with 10%").performClick()
        assertEquals("1.1.0" to 2, started)
    }

    @Test
    fun movesARunningRolloutOn() {
        val room = HomeRoom("room-01", "Kitchen")
        val rollout = Rollout(
            "1.2.0", 10, 0, RolloutState.RUNNING, Instant.now().toString(),
            listOf(RolloutDevice("vv-1", Outcome.UPDATED)),
        )
        val done = mutableListOf<String>()
        compose.setContent {
            UpdatesScreen(
                Updates(listOf(Release("1.2.0")), rollout, error = "vv-1 is still updating"),
                Overview(listOf(room), listOf(Device("vv-1", room.id, offline = false))),
                onStart = { _, _ -> },
                onAdvance = { done += "advance" },
                onStop = { done += "stop" },
                onBack = {},
            )
        }
        compose.onNodeWithText("vv-1 is still updating").assertIsDisplayed()
        compose.onNodeWithText("Kitchen").assertIsDisplayed()
        compose.onNodeWithText("Go to 50%").performScrollTo().performClick()
        compose.onNodeWithText("Stop rollout").performClick()
        assertEquals(listOf("advance", "stop"), done)
    }
}
