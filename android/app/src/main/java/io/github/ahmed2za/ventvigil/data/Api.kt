package io.github.ahmed2za.ventvigil.data

import io.github.ahmed2za.ventvigil.domain.LiveEvent
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Release
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.Session
import java.io.IOException
import java.time.Instant
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.buffer
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

class ApiException(val status: Int, message: String) : IOException(message)

sealed interface LiveMessage {
    data object Opened : LiveMessage
    data class Event(val event: LiveEvent) : LiveMessage
}

@Serializable
private data class Credentials(val email: String, val password: String)

@Serializable
private data class PushToken(val token: String)

@Serializable
private data class HistoryBody(val readings: List<Reading>)

@Serializable
private data class ReleasesBody(val releases: List<Release>)

@Serializable
private data class StartBody(val version: String, val budget: Int)

@Serializable
private data class ErrorBody(val error: String)

class Api(private val server: String, private val client: OkHttpClient) {
    private val json = Json { ignoreUnknownKeys = true }

    suspend fun signIn(email: String, password: String): Session {
        val body = json.encodeToString(Credentials(email, password))
        return decode(call(request("sessions").post(jsonBody(body))))
    }

    suspend fun signOut(token: String) {
        call(request("sessions", token).delete())
    }

    suspend fun registerPush(token: String, pushToken: String) {
        call(request("sessions/push-token", token).put(jsonBody(json.encodeToString(PushToken(pushToken)))))
    }

    /** The event in a push message, or null if it is not one this version knows. */
    fun event(text: String): LiveEvent? = try {
        json.decodeFromString(text)
    } catch (_: SerializationException) {
        null
    }

    suspend fun overview(token: String): Overview = decode(call(request("overview", token)))

    suspend fun history(token: String, device: String, from: Instant, to: Instant): List<Reading> {
        val body = call(request("devices/$device/readings?from=$from&to=$to", token))
        // A day can be thousands of readings, too many to parse on the main thread.
        return withContext(Dispatchers.Default) { decode<HistoryBody>(body).readings }
    }

    /** Shuts a device out for good. Safe to repeat. */
    suspend fun revoke(token: String, device: String) {
        call(request("devices/$device/revoke", token).post(jsonBody("")))
    }

    /** Newest first. */
    suspend fun releases(token: String): List<Release> =
        decode<ReleasesBody>(call(request("firmware", token))).releases

    /** The latest rollout, or null if there never was one. */
    suspend fun rollout(token: String): Rollout? = try {
        decode<Rollout>(call(request("rollout", token)))
    } catch (e: ApiException) {
        if (e.status != 404) throw e
        null
    }

    suspend fun startRollout(token: String, version: String, budget: Int): Rollout =
        decode(call(request("rollout", token).post(jsonBody(json.encodeToString(StartBody(version, budget))))))

    suspend fun advanceRollout(token: String): Rollout =
        decode(call(request("rollout/advance", token).post(jsonBody(""))))

    suspend fun stopRollout(token: String): Rollout =
        decode(call(request("rollout/halt", token).post(jsonBody(""))))

    /** Opens the event stream. The flow fails with an IOException when the connection ends. */
    fun events(token: String): Flow<LiveMessage> = callbackFlow {
        val request = request("events")
            .header("Sec-WebSocket-Protocol", "ventvigil.v1, bearer.$token")
            .build()
        val listener = object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                trySend(LiveMessage.Opened)
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                // A malformed frame is dropped; the stream itself is still good.
                event(text)?.let { trySend(LiveMessage.Event(it)) }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                close(IOException("Closed by the server ($code)"))
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                close(ApiException(response?.code ?: 0, t.message ?: "Connection failed"))
            }
        }
        val socket = client.newWebSocket(request, listener)
        awaitClose { socket.cancel() }
    }.buffer(Channel.UNLIMITED)

    private fun jsonBody(body: String) = body.toRequestBody("application/json".toMediaType())

    private fun request(path: String, token: String? = null) =
        Request.Builder().url("$server/api/v1/$path").apply {
            if (token != null) header("Authorization", "Bearer $token")
        }

    private suspend fun call(request: Request.Builder): String = runInterruptible(Dispatchers.IO) {
        client.newCall(request.build()).execute().use { response ->
            val body = response.body.string()
            if (!response.isSuccessful) throw ApiException(response.code, errorMessage(response.code, body))
            body
        }
    }

    private fun errorMessage(status: Int, body: String): String = try {
        json.decodeFromString<ErrorBody>(body).error
    } catch (_: SerializationException) {
        "Request failed ($status)"
    }

    private inline fun <reified T> decode(body: String): T = try {
        json.decodeFromString(body)
    } catch (e: SerializationException) {
        throw IOException("Unexpected answer from the server", e)
    }
}
