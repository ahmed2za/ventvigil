#pragma once

#include <array>
#include <cstdint>
#include <string>

namespace vv {

struct Measurement {
    float co2_ppm;
    float pm25_ugm3;
    float temperature_c;
    float humidity_pct;
};

struct Reading {
    uint64_t seq;
    int64_t measured_at_ms;
    Measurement values;
    bool warming_up;
};

struct Health {
    const char* fw_version;
    uint32_t uptime_s;
    uint32_t free_heap_bytes;
    int rssi;
    const char* reset_reason;
    uint32_t buffered;
};

// The device id the backend knows this board by.
std::string device_id(const std::array<uint8_t, 6>& mac);

// Whether the backend would accept the values; see docs/contracts/mqtt.md.
bool in_range(const Measurement& m);

// Sequence numbers follow the clock, so they keep rising after a reboot or a
// wiped flash without being stored.
uint64_t next_seq(uint64_t last, int64_t now_ms);

// The JSON body of one MQTT message.
std::string encode(const Reading& r, const Health& h);

}  // namespace vv
