# 5. Signed firmware, staged rollouts and automatic rollback

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

A bad firmware image pushed to every device at once can take the whole fleet
offline, and an unsigned update channel lets anyone who reaches it run code on
the devices.

## Decision

- **Device side:** two OTA app partitions. ESP-IDF verifies the image signature
  before it will boot it (signed app images). After reboot the new image has
  five minutes to get one reading confirmed by the broker, which takes working
  sensors, network and certificate. Only then does it mark itself valid. If it
  runs out of time or crashes, the board returns to the previous image (ESP-IDF
  app rollback) and does not install that version again.
- **Backend side:** a release is accepted only if its signature verifies against
  the release public key. A rollout moves through owner-advanced stages
  (for example 10%, then 50%, then 100%). Each stage has a failure budget; crossing it
  halts the rollout automatically and stops offering the image.
- A device asks the backend every minute whether there is an update for it. The
  answer and the image are not secret and need no login: the device installs
  only an image that is signed and newer than its own.
- There is no separate outcome message. Every reading carries the firmware
  version, and the backend calls an update failed when a device that is online
  still reports the old one after ten minutes.
- Downgrades are refused. To undo a release, publish the old code under a higher
  version number.

## Alternatives considered

- **Push to all devices at once.** Simple and dangerous.
- **Full secure boot and flash encryption.** Right for production hardware, but
  they burn eFuses irreversibly and cannot be shown in simulation; documented
  as the production step in `SECURITY.md`.
- **A third-party OTA service.** Hides the part worth showing.

## Consequences

- The rollout logic (stage selection, failure budget, halting) is pure domain
  code and is unit-tested against simulated device outcomes.
- The signing key must stay out of the repo. CI makes a throwaway one for every
  run. Whoever loses the real key can no longer update the devices remotely.
- The bootloader does not check signatures (that is secure boot), so somebody
  with the board and a cable can still flash their own program.
