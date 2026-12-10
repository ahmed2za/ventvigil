package io.github.ahmed2za.ventvigil

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import android.os.Build
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import io.github.ahmed2za.ventvigil.device.Notifications
import io.github.ahmed2za.ventvigil.domain.Notice
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class NotificationsTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val context = instrumentation.targetContext
    private val manager = context.getSystemService(NotificationManager::class.java)

    @Test
    fun showsAnAlertUntilItClears() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            instrumentation.uiAutomation
                .grantRuntimePermission(context.packageName, Manifest.permission.POST_NOTIFICATIONS)
        }
        val notifications = Notifications(context)
        notifications.show(Notice(ID, "Kitchen", "Open a window."))
        waitFor(listOf("Kitchen"))
        notifications.show(Notice(ID, "Kitchen", null))
        waitFor(emptyList())
    }

    // Posting is asynchronous.
    private fun waitFor(titles: List<String>) {
        val shown = {
            manager.activeNotifications.filter { it.id == ID }
                .map { it.notification.extras.getString(Notification.EXTRA_TITLE) }
        }
        val deadline = System.currentTimeMillis() + 5_000
        while (shown() != titles && System.currentTimeMillis() < deadline) Thread.sleep(50)
        assertEquals(titles, shown())
    }

    private companion object {
        const val ID = -1
    }
}
