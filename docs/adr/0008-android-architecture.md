# 8. Android: Kotlin, Compose, a manual container and an offline cache

- **Status:** Proposed
- **Date:** 2026-12-08

## Context

The app provisions devices over BLE, shows rooms and alerts, works offline and
receives notifications. It should show current Android practice without
dragging in machinery the app does not need.

## Decision

- Kotlin, Jetpack Compose, Coroutines and Flow, single activity, Navigation
  Compose.
- One `AppContainer` built in the `Application` class wires repositories and
  ViewModels by hand, the same composition-root idea as the backend.
- Screen state is an immutable data class produced by a pure reducer, so it is
  unit-tested without Android.
- Room caches the last known state of rooms and alerts; the UI reads from the
  cache and the network refreshes it, so offline reading falls out for free.
- HTTP through OkHttp with kotlinx.serialization; BLE behind an interface with an
  in-memory fake for tests.

## Alternatives considered

- **Hilt or Koin.** Useful in large apps; here a dozen objects are wired by hand
  in one readable file.
- **Flutter or React Native.** The user chose native Kotlin, which is what
  Android roles ask for and what BLE work needs most.
- **Retrofit.** Fine, but the API is small enough that OkHttp plus serialization
  is less to explain.

## Consequences

- No annotation processing for DI; adding many screens later may justify Hilt.
- Reducer and repository logic is covered by JVM tests; Compose UI gets a small
  number of instrumented tests for the critical flows.
