# 9. How alerts reach the phone

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

Opening and clearing an alert must notify the Android app within 30 s. Android
restricts background work, so the app cannot simply keep a socket open.

## Options

1. **Firebase Cloud Messaging (FCM).** The standard. Reliable and battery
   friendly. Needs a Google Firebase project and its config file, and the
   backend needs a service-account key (kept out of the repo).
2. **Self-hosted ntfy (UnifiedPush).** Runs in Docker Compose next to the
   backend, no Google account. The phone needs the ntfy app installed, and
   delivery depends on that app staying alive.
3. **Background polling with WorkManager.** No extra service, but Android's
   minimum period is 15 minutes, far beyond 30 s.

## Decision

Use Firebase Cloud Messaging (option 1).

- The app registers its FCM token with the backend after sign-in; the backend
  stores it per owner session and deletes it on sign-out or when FCM reports it
  invalid.
- The backend sends data messages through the FCM HTTP v1 API on alert open and
  clear. The message carries the alert alone, never readings history, and the
  app writes the text. An opened alert goes out at high priority. A cleared one
  removes the notification at normal priority, since Android demotes apps whose
  urgent messages show nothing; on a sleeping phone it can arrive late.
- The service-account key and the app's `google-services.json` come from the
  environment and CI secrets; neither is committed. Without them the backend
  logs that push is disabled and everything else keeps working.

## Consequences

- Depends on Google Play services on the phone and a Firebase project.
- The notification path is behind a `Notifier` port, so tests use a fake and the
  smoke test does not need Firebase.
