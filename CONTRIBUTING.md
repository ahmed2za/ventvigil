# Contributing

This is a personal portfolio project, but issues and suggestions are welcome.

## Setup

Requirements: Go 1.27, Node 26, Docker with Compose. For the Android
app, JDK 21 and the Android SDK (Android Studio brings both).

```sh
cp .env.example .env    # then change every value
docker compose up -d --build
cd web && npm ci && npm run dev
```

## Before you open a pull request

Backend (from `backend/`):

```sh
gofmt -l .              # prints nothing
go vet ./...
go test -race -p 1 -coverpkg=./internal/... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1   # 90% or more
```

The Postgres and MQTT adapter tests run when `VENTVIGIL_TEST_DATABASE_URL`,
`VENTVIGIL_TEST_MQTT_URL` and `VENTVIGIL_TEST_PKI_DIR` are set; CI sets all
three. They share one database, hence `-p 1`.

Web (from `web/`):

```sh
npm run lint
npm run typecheck
npm run coverage
```

Android (from `android/`):

```sh
./gradlew lintDebug testDebugUnitTest koverVerifyDebug
./gradlew connectedDebugAndroidTest    # needs a phone or an emulator
```

CI builds the device tests but does not run them, so run them yourself after
touching a screen or the cache.

Firmware (from `firmware/`):

```sh
cmake -S test -B build/test && cmake --build build/test && ctest --test-dir build/test
```

CI also checks the format with clang-format 21, builds the image and runs it in
QEMU. `docker compose up qemu` does that last part on your machine.

Coverage below 90% fails CI. Every behaviour change comes with a test.

## Conventions

- [Conventional Commits](https://www.conventionalcommits.org/), one concern per
  commit: `feat(web): ...`, `fix(backend): ...`, `docs: ...`.
- The domain package imports the standard library only. Frameworks and drivers
  stay in adapters.
- A decision that is hard to reverse gets an ADR in `docs/adr/`.
- Keep the HTTP and MQTT contracts in `docs/contracts/` in step with the code.
