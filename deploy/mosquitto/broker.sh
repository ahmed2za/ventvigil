#!/bin/sh
# Mosquitto reads the revocation list only as it starts, and a revoked device
# that is already connected would stay. So restart it when the list changes.
list=/mosquitto/crl/crl.pem
broker=

trap 'kill "$broker"; wait "$broker"; exit 0' TERM INT

while :; do
  loaded=$(cksum <"$list") || exit 1
  mosquitto -c /mosquitto/config/mosquitto.conf &
  broker=$!
  while now=$(cksum <"$list") && [ "$now" = "$loaded" ]; do
    # Stop with the broker, so that Docker sees it.
    kill -0 "$broker" 2>/dev/null || exit 1
    sleep 2 &
    wait $!
  done
  echo "revocation list changed, restarting"
  kill "$broker"
  wait "$broker"
done
