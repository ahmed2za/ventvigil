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
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.Device
import io.github.ahmed2za.ventvigil.domain.History
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.Metric
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.UiState
import io.github.ahmed2za.ventvigil.domain.Value
import io.github.ahmed2za.ventvigil.ui.RoomScreen
import io.github.ahmed2za.ventvigil.ui.RoomsScreen
import io.github.ahmed2za.ventvigil.ui.SignInScreen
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
            RoomsScreen(UiState(true, connection = Connection.OFFLINE, overview = home), { opened = it }, {})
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
        compose.setContent { RoomScreen(state, room, { asked += it }, {}) }
        compose.onNodeWithContentDescription("latest 640 ppm", substring = true).assertExists()
        // The label also names the reading above, so pick the one that can be selected.
        compose.onNode(hasText("Humidity") and isSelectable()).performScrollTo().performClick()
        compose.onNodeWithContentDescription("latest 46 %", substring = true).assertExists()
        assertEquals(listOf("vv-1"), asked)
    }
}
