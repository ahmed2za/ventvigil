#pragma once

#include <array>
#include <cstddef>
#include <cstdint>
#include <optional>

namespace vv {

struct Climate {
    float co2_ppm;
    float temperature_c;
    float humidity_pct;
};

// Decodes the SCD41's answer to read_measurement: three 16-bit words, each
// followed by its CRC. Nothing if a CRC is wrong.
std::optional<Climate> parse_scd41(const std::array<uint8_t, 9>& raw);

// Finds the newest valid PMS5003 frame in what came over the UART, and
// returns its PM2.5 in µg/m³.
std::optional<float> parse_pms5003(const uint8_t* data, size_t size);

}  // namespace vv
