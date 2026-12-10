package io.github.ahmed2za.ventvigil.device

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import io.github.ahmed2za.ventvigil.MainActivity
import io.github.ahmed2za.ventvigil.R
import io.github.ahmed2za.ventvigil.VentVigilApp
import io.github.ahmed2za.ventvigil.domain.Notice
import kotlin.coroutines.resume
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.suspendCancellableCoroutine

/** False when the app was built without google-services.json. */
fun pushAvailable(context: Context) = FirebaseApp.getApps(context).isNotEmpty()

suspend fun pushToken(context: Context): String? {
    if (!pushAvailable(context)) return null
    return suspendCancellableCoroutine { continuation ->
        FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
            continuation.resume(if (task.isSuccessful) task.result else null)
        }
    }
}

// Firebase calls both methods off the main thread and may stop the process
// once they return, so they wait for the work to finish.
class PushService : FirebaseMessagingService() {
    private val repository get() = (application as VentVigilApp).container.repository

    override fun onNewToken(token: String) = runBlocking { repository.registerPush() }

    override fun onMessageReceived(message: RemoteMessage) {
        val event = message.data["event"] ?: return
        runBlocking { repository.receivePush(event) }?.let { Notifications(this).show(it) }
    }
}

class Notifications(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)

    fun show(notice: Notice) {
        if (notice.text == null) {
            manager.cancel(notice.id)
            return
        }
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, "Air quality alerts", NotificationManager.IMPORTANCE_HIGH),
        )
        val open = PendingIntent.getActivity(
            context,
            0,
            Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE,
        )
        val notification = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_alert)
            .setContentTitle(notice.title)
            .setContentText(notice.text)
            .setStyle(Notification.BigTextStyle().bigText(notice.text))
            .setContentIntent(open)
            .setAutoCancel(true)
            .build()
        manager.notify(notice.id, notification)
    }

    fun clear() = manager.cancelAll()

    private companion object {
        const val CHANNEL = "alerts"
    }
}
