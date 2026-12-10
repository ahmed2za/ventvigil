#include "core/reading.hpp"

#include <algorithm>
#include <cinttypes>
#include <cstdio>

namespace vv {

std::string device_id(const std::array<uint8_t, 6>& mac) {
    char id[16];
    std::snprintf(id, sizeof id, "vv-%02x%02x%02x%02x%02x%02x", mac[0], mac[1], mac[2], mac[3], mac[4], mac[5]);
    return id;
}

bool in_range(const Measurement& m) {
    // Written so that NaN fails.
    const auto within = [](float v, float low, float high) { return v >= low && v <= high; };
    return within(m.co2_ppm, 0, 40000) && within(m.pm25_ugm3, 0, 1000) && within(m.temperature_c, -10, 60) &&
           within(m.humidity_pct, 0, 100);
}

uint64_t next_seq(uint64_t last, int64_t now_ms) {
    return std::max(last + 1, static_cast<uint64_t>(std::max<int64_t>(now_ms, 0) / 1000));
}

std::string encode(const Reading& r, const Health& h) {
    char out[512];
    const int n = std::snprintf(
        out, sizeof out,
        "{\"seq\":%" PRIu64 ",\"measured_at_ms\":%" PRId64
        ",\"co2_ppm\":%.0f,\"pm25_ugm3\":%.1f,\"temperature_c\":%.2f,\"humidity_pct\":%.1f,\"warming_up\":%s,"
        "\"health\":{\"fw_version\":\"%.32s\",\"uptime_s\":%" PRIu32 ",\"free_heap_bytes\":%" PRIu32
        ",\"rssi\":%d,\"reset_reason\":\"%.32s\",\"buffered\":%" PRIu32 "}}",
        r.seq, r.measured_at_ms, r.values.co2_ppm, r.values.pm25_ugm3, r.values.temperature_c, r.values.humidity_pct,
        r.warming_up ? "true" : "false", h.fw_version, h.uptime_s, h.free_heap_bytes, h.rssi, h.reset_reason,
        h.buffered);
    return {out, std::min(static_cast<size_t>(n), sizeof out - 1)};
}

}  // namespace vv
