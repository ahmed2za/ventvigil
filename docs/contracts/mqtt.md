# MQTT contract

Devices publish readings to the broker over TLS with a per-device client
certificate (ADR 3). The broker uses the certificate's common name as the MQTT
identity, and its ACL allows each device only its own topics.

## `devices/<device-id>/readings`

- **Direction:** device to backend
- **QoS:** 1 (at least once). Duplicates are expected and dropped by `seq`.
- **Retain:** false
- **Max size:** 1 KiB

`<device-id>` is `vv-` followed by the 12 lowercase hex digits of the board's
Wi-Fi MAC, for example `vv-a1b2c3d4e5f6`.

```json
{
  "seq": 7,
  "measured_at_ms": 1796731200000,
  "co2_ppm": 812,
  "pm25_ugm3": 4.5,
  "temperature_c": 21.3,
  "humidity_pct": 44,
  "warming_up": false,
  "health": {
    "fw_version": "1.0.0",
    "uptime_s": 120,
    "free_heap_bytes": 150000,
    "rssi": -58,
    "reset_reason": "poweron",
    "buffered": 0
  }
}
```

| Field | Type | Rule |
|-------|------|------|
| `seq` | integer | At least 1, and rises with every reading, also across reboots. Gaps are fine: devices start from the Unix time in seconds. |
| `measured_at_ms` | integer | Unix time in milliseconds, after SNTP sync. At most 60 s ahead of the server. |
| `co2_ppm` | number | 0 to 40,000 |
| `pm25_ugm3` | number | 0 to 1,000 |
| `temperature_c` | number | −10 to 60 |
| `humidity_pct` | number | 0 to 100 |
| `warming_up` | boolean | True while the sensors stabilise after power-on; such readings never raise alerts. |
| `health.*` | | Device self-report. Strings are at most 32 bytes. |

All six top-level measurement fields are required. Unknown fields are
rejected, so a typo fails loudly instead of being ignored.

Buffered readings sent after an outage use the same topic, oldest first, with
their original `seq` and `measured_at_ms`.
