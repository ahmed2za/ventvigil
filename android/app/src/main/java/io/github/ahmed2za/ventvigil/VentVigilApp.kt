package io.github.ahmed2za.ventvigil

import android.app.Application
import android.content.Context
import androidx.room.Room
import io.github.ahmed2za.ventvigil.data.Api
import io.github.ahmed2za.ventvigil.data.Repository
import io.github.ahmed2za.ventvigil.device.AppDatabase
import io.github.ahmed2za.ventvigil.device.PrefsSessionStore
import io.github.ahmed2za.ventvigil.device.RoomCache
import io.github.ahmed2za.ventvigil.device.pushToken
import java.util.concurrent.TimeUnit
import okhttp3.OkHttpClient

class VentVigilApp : Application() {
    val container by lazy { AppContainer(this) }
}

class AppContainer(context: Context) {
    // Pings notice a dead connection that TCP alone would keep open for minutes.
    private val http = OkHttpClient.Builder().pingInterval(30, TimeUnit.SECONDS).build()
    private val database = Room.databaseBuilder(context, AppDatabase::class.java, "ventvigil.db").build()

    val repository = Repository(
        api = Api(BuildConfig.SERVER_URL, http),
        cache = RoomCache(database.overview()),
        sessions = PrefsSessionStore(context),
        pushToken = { pushToken(context) },
    )
}
