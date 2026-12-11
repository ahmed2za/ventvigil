package io.github.ahmed2za.ventvigil.data

import io.github.ahmed2za.ventvigil.alert
import io.github.ahmed2za.ventvigil.device
import io.github.ahmed2za.ventvigil.domain.Connection
import io.github.ahmed2za.ventvigil.domain.Level
import io.github.ahmed2za.ventvigil.domain.LiveEvent
import io.github.ahmed2za.ventvigil.domain.Notice
import io.github.ahmed2za.ventvigil.domain.Outcome
import io.github.ahmed2za.ventvigil.domain.Overview
import io.github.ahmed2za.ventvigil.domain.Reading
import io.github.ahmed2za.ventvigil.domain.Release
import io.github.ahmed2za.ventvigil.domain.Rollout
import io.github.ahmed2za.ventvigil.domain.RolloutDevice
import io.github.ahmed2za.ventvigil.domain.RolloutState
import io.github.ahmed2za.ventvigil.domain.Session
import io.github.ahmed2za.ventvigil.domain.after
import io.github.ahmed2za.ventvigil.home
import io.github.ahmed2za.ventvigil.reading
import java.io.IOException
import java.time.Duration
import java.time.Instant
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class RepositoryTest {
    private val server = MockWebServer()
    private val cache = FakeCache()
    private val sessions = FakeSessions(Session("tok", "2026-12-17T10:00:00Z"))
    private var phone: String? = "phone"
    private lateinit var repository: Repository

    @Before
    fun start() {
        server.start()
        val api = Api(server.url("").toString().trimEnd('/'), OkHttpClient())
        repository = Repository(api, cache, sessions) { phone }
    }

    @After
    fun stop() = server.close()

    @Test
    fun `signs in and keeps the session`() = run {
        respond(201, """{"token": "new", "expires_at": "2026-12-17T10:00:00Z"}""")
        repository.signIn("a@b.c", "secret")
        assertEquals("new", repository.session.value?.token)
        val request = server.takeRequest()
        assertEquals("POST /api/v1/sessions", "${request.method} ${request.url.encodedPath}")
        assertEquals("""{"email":"a@b.c","password":"secret"}""", request.body?.utf8())
    }

    @Test
    fun `reports the error the server gives`() {
        respond(429, """{"error": "too many attempts"}""")
        val e = assertThrows(ApiException::class.java) { run { repository.signIn("a", "b") } }
        assertEquals(429 to "too many attempts", e.status to e.message)
    }

    @Test
    fun `survives answers from something else`() {
        respond(502, "<html>")
        val e = assertThrows(ApiException::class.java) { run { repository.signIn("a", "b") } }
        assertEquals("Request failed (502)", e.message)
        respond(200, "<html>")
        assertThrows(IOException::class.java) { run { repository.signIn("a", "b") } }
    }

    @Test
    fun `signing out forgets the home even when the server is away`() = run {
        cache.replace(home(device()))
        respond(500, "")
        repository.signOut()
        assertNull(repository.session.value)
        assertEquals(Overview(), repository.overview.first())
        assertEquals("Bearer tok", server.takeRequest().headers["Authorization"])
        repository.signOut()
        assertEquals(1, server.requestCount)
    }

    @Test
    fun `loads the home when connected, then follows events`() = run {
        val newer = reading(at = "2026-12-10T10:01:00Z", co2 = Level.POOR)
        val socket = openSocket()
        respond(200, Json.encodeToString(home(device())))

        val connections = mutableListOf<Connection>()
        val job = launch { repository.stayConnected("tok").collect { connections += it } }
        cache.overview.first { it == home(device()) }
        socket.send("not json")
        socket.send(Json.encodeToString(LiveEvent("reading", reading = newer)))
        cache.overview.first { it == home(device(newer)) }
        job.cancel()

        assertEquals(listOf(Connection.CONNECTING, Connection.LIVE), connections)
        assertEquals("ventvigil.v1, bearer.tok", server.takeRequest().headers["Sec-WebSocket-Protocol"])
        assertEquals("Bearer tok", server.takeRequest().headers["Authorization"])
    }

    @Test
    fun `keeps the cached home while reconnecting`() = run {
        cache.replace(home(device()))
        respond(503, "")
        val seen = repository.stayConnected("tok").take(2).toList()
        assertEquals(listOf(Connection.CONNECTING, Connection.OFFLINE), seen)
        assertEquals(home(device()), cache.overview.first())
    }

    @Test
    fun `reconnects after the server closes the stream`() = run {
        val socket = openSocket()
        respond(200, Json.encodeToString(home()))
        openSocket()
        respond(200, Json.encodeToString(home(device())))
        val seen = mutableListOf<Connection>()
        repository.stayConnected("tok").take(5).collect {
            seen += it
            if (seen.size == 2) socket.close()
        }
        val (connecting, live, offline) = listOf(Connection.CONNECTING, Connection.LIVE, Connection.OFFLINE)
        assertEquals(listOf(connecting, live, offline, connecting, live), seen)
        assertEquals(home(device()), cache.overview.first())
    }

    @Test
    fun `asks for a day of history`() = run {
        respond(200, """{"readings": [${Json.encodeToString(reading())}]}""")
        assertEquals(listOf(reading()), repository.history("vv-1"))
        val url = server.takeRequest().url
        assertEquals("/api/v1/devices/vv-1/readings", url.encodedPath)
        val (from, to) = listOf("from", "to").map { Instant.parse(url.queryParameter(it)) }
        assertEquals(Duration.ofHours(24), Duration.between(from, to))
        assertEquals(0, to.nano)

        sessions.save(null)
        assertEquals(emptyList<Reading>(), repository.history("vv-1"))
    }

    @Test
    fun `revokes a device and loads the home without it`() = run {
        cache.replace(home(device()))
        respond(204, "")
        respond(200, Json.encodeToString(home()))
        repository.revoke("vv-1")
        assertEquals("POST /api/v1/devices/vv-1/revoke", nextCall())
        assertEquals(home(), cache.overview.first())

        respond(500, """{"error": "try again"}""")
        assertTrue(runCatching { repository.revoke("vv-1") }.exceptionOrNull() is ApiException)
        assertEquals(home(), cache.overview.first())
    }

    @Test
    fun `runs a rollout`() = run {
        val rollout = Rollout(
            "1.1.0", 10, 1, RolloutState.RUNNING, "2026-12-10T10:00:00Z",
            listOf(RolloutDevice("vv-1", Outcome.PENDING)),
        )
        respond(200, """{"releases": [{"version": "1.1.0", "size": 9}]}""")
        assertEquals(listOf(Release("1.1.0")), repository.releases())
        assertEquals("GET /api/v1/firmware", nextCall())

        repeat(4) { respond(200, Json.encodeToString(rollout)) }
        assertEquals(rollout, repository.startRollout("1.1.0", 1))
        val start = server.takeRequest()
        assertEquals("POST /api/v1/rollout", "${start.method} ${start.url.encodedPath}")
        assertEquals("""{"version":"1.1.0","budget":1}""", start.body?.utf8())
        assertEquals(rollout, repository.advanceRollout())
        assertEquals("POST /api/v1/rollout/advance", nextCall())
        assertEquals(rollout, repository.stopRollout())
        assertEquals("POST /api/v1/rollout/halt", nextCall())
        assertEquals(rollout, repository.rollout())
    }

    @Test
    fun `there may be no rollout yet`() = run {
        respond(404, """{"error": "not found"}""")
        assertNull(repository.rollout())
        respond(500, "")
        assertTrue(runCatching { repository.rollout() }.exceptionOrNull() is ApiException)
        sessions.save(null)
        assertTrue(runCatching { repository.rollout() }.exceptionOrNull() is IOException)
        assertEquals(2, server.requestCount)
    }

    @Test
    fun `registers the phone for push alerts`() = run {
        respond(204, "")
        repository.registerPush()
        val request = server.takeRequest()
        assertEquals("PUT /api/v1/sessions/push-token", "${request.method} ${request.url.encodedPath}")
        assertEquals("Bearer tok", request.headers["Authorization"])
        assertEquals("""{"token":"phone"}""", request.body?.utf8())

        respond(500, "")
        repository.registerPush()
        phone = null
        repository.registerPush()
        sessions.save(null)
        repository.registerPush()
        assertEquals(2, server.requestCount)
    }

    @Test
    fun `a push alert updates the home and the status bar`() = run {
        cache.replace(home(device()))
        val opened = Json.encodeToString(LiveEvent("alert.opened", alert = alert(id = 7)))
        assertEquals(
            Notice(7, "Kitchen", "CO₂ 1,038 ppm in Kitchen: open a window."),
            repository.receivePush(opened),
        )
        assertEquals(listOf(alert(id = 7)), cache.overview.first().alerts)

        val cleared = Json.encodeToString(LiveEvent("alert.cleared", alert = alert(id = 7)))
        assertEquals(Notice(7, "Kitchen", null), repository.receivePush(cleared))
        assertEquals(home(device()), cache.overview.first())
    }

    @Test
    fun `a push alert from an unknown device still shows`() = run {
        val opened = Json.encodeToString(LiveEvent("alert.opened", alert = alert()))
        assertEquals(
            Notice(1, "VentVigil", "CO₂ 1,038 ppm in your home: open a window."),
            repository.receivePush(opened),
        )
    }

    @Test
    fun `ignores push messages it cannot use`() = run {
        assertNull(repository.receivePush("not json"))
        assertNull(repository.receivePush(Json.encodeToString(LiveEvent("something.new"))))
        sessions.save(null)
        assertNull(repository.receivePush(Json.encodeToString(LiveEvent("alert.opened", alert = alert()))))
        assertEquals(Overview(), cache.overview.first())
    }

    @Test
    fun `an ended session signs out`() = run {
        cache.replace(home(device()))
        respond(401, """{"error": "unauthorized"}""")
        assertEquals(listOf(Connection.CONNECTING), repository.stayConnected("tok").toList())
        assertNull(repository.session.value)
        assertEquals(Overview(), cache.overview.first())
    }

    @Test
    fun `backs off up to 30 s with jitter`() {
        assertEquals(1000, backoff(0, 1.0))
        assertEquals(500, backoff(0, 0.0))
        assertEquals(30_000, backoff(50, 1.0))
    }

    private fun run(block: suspend CoroutineScope.() -> Unit) = runBlocking { withTimeout(10_000, block) }

    private fun respond(code: Int, body: String) =
        server.enqueue(MockResponse.Builder().code(code).body(body).build())

    private fun nextCall() = server.takeRequest().let { "${it.method} ${it.url.encodedPath}" }

    private fun openSocket(): ServerSocket {
        val socket = ServerSocket()
        server.enqueue(MockResponse.Builder().webSocketUpgrade(socket).build())
        return socket
    }
}

private class ServerSocket : WebSocketListener() {
    private val opened = CompletableFuture<WebSocket>()

    override fun onOpen(webSocket: WebSocket, response: Response) {
        opened.complete(webSocket)
    }

    fun send(text: String) = opened.get(5, TimeUnit.SECONDS).send(text)
    fun close() = opened.get(5, TimeUnit.SECONDS).close(1013, null)
}

private class FakeCache : OverviewCache {
    override val overview = MutableStateFlow(Overview())
    override suspend fun replace(overview: Overview) {
        this.overview.value = overview
    }
    override suspend fun apply(event: LiveEvent) = overview.update { it.after(event) }
    override suspend fun clear() = replace(Overview())
}

private class FakeSessions(session: Session?) : SessionStore {
    override val session = MutableStateFlow(session)
    override fun save(session: Session?) {
        this.session.value = session
    }
}
