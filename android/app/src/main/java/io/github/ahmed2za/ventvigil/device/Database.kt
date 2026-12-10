package io.github.ahmed2za.ventvigil.device

import androidx.room.Dao
import androidx.room.Database
import androidx.room.Insert
import androidx.room.Query
import androidx.room.RoomDatabase
import androidx.room.Transaction
import androidx.room.TypeConverter
import androidx.room.TypeConverters
import io.github.ahmed2za.ventvigil.data.OverviewCache
import io.github.ahmed2za.ventvigil.domain.Alert
import io.github.ahmed2za.ventvigil.domain.Device
import io.github.ahmed2za.ventvigil.domain.HomeRoom
import io.github.ahmed2za.ventvigil.domain.LiveEvent
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.after
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.serialization.json.Json

@Dao
interface OverviewDao {
    @Query("SELECT * FROM rooms ORDER BY name") fun rooms(): Flow<List<HomeRoom>>
    @Query("SELECT * FROM devices ORDER BY id") fun devices(): Flow<List<Device>>
    @Query("SELECT * FROM alerts ORDER BY openedAt DESC") fun alerts(): Flow<List<Alert>>

    @Query("SELECT * FROM rooms") suspend fun roomsNow(): List<HomeRoom>
    @Query("SELECT * FROM devices") suspend fun devicesNow(): List<Device>
    @Query("SELECT * FROM alerts") suspend fun alertsNow(): List<Alert>

    @Insert suspend fun insert(rooms: List<HomeRoom>, devices: List<Device>, alerts: List<Alert>)

    @Query("DELETE FROM rooms") suspend fun clearRooms()
    @Query("DELETE FROM devices") suspend fun clearDevices()
    @Query("DELETE FROM alerts") suspend fun clearAlerts()

    @Transaction
    suspend fun replace(overview: Overview) {
        clearRooms()
        clearDevices()
        clearAlerts()
        insert(overview.rooms, overview.devices, overview.alerts)
    }

    // shortcut: rewrites every row per event, fine for a home; update single
    // rows if one account ever holds hundreds of devices.
    @Transaction
    suspend fun apply(event: LiveEvent) =
        replace(Overview(roomsNow(), devicesNow(), alertsNow()).after(event))
}

class Converters {
    @TypeConverter fun toJson(reading: Reading?): String? = reading?.let { Json.encodeToString(it) }
    @TypeConverter fun fromJson(json: String?): Reading? = json?.let { Json.decodeFromString<Reading>(it) }
}

@Database(entities = [HomeRoom::class, Device::class, Alert::class], version = 1, exportSchema = false)
@TypeConverters(Converters::class)
abstract class AppDatabase : RoomDatabase() {
    abstract fun overview(): OverviewDao
}

class RoomCache(private val dao: OverviewDao) : OverviewCache {
    override val overview = combine(dao.rooms(), dao.devices(), dao.alerts(), ::Overview)
    override suspend fun replace(overview: Overview) = dao.replace(overview)
    override suspend fun apply(event: LiveEvent) = dao.apply(event)
    override suspend fun clear() = dao.replace(Overview())
}
