#include "core/sensors.hpp"

namespace vv {

namespace {

// Sensirion's CRC-8: polynomial 0x31, initial value 0xff.
uint8_t crc8(uint8_t a, uint8_t b) {
    uint8_t crc = 0xff;
    for (const uint8_t byte : {a, b}) {
        crc ^= byte;
        for (int bit = 0; bit < 8; ++bit) {
            crc = static_cast<uint8_t>(crc & 0x80 ? crc << 1 ^ 0x31 : crc << 1);
        }
    }
    return crc;
}

uint16_t word(const uint8_t* p) { return static_cast<uint16_t>(p[0] << 8 | p[1]); }

constexpr size_t kPmsFrame = 32;

bool valid_pms(const uint8_t* f) {
    if (f[0] != 0x42 || f[1] != 0x4d || word(f + 2) != kPmsFrame - 4) {
        return false;
    }
    uint16_t sum = 0;
    for (size_t i = 0; i < kPmsFrame - 2; ++i) {
        sum = static_cast<uint16_t>(sum + f[i]);
    }
    return sum == word(f + kPmsFrame - 2);
}

}  // namespace

std::optional<Climate> parse_scd41(const std::array<uint8_t, 9>& raw) {
    for (size_t i = 0; i < raw.size(); i += 3) {
        if (crc8(raw[i], raw[i + 1]) != raw[i + 2]) {
            return std::nullopt;
        }
    }
    return Climate{static_cast<float>(word(&raw[0])), -45.0f + 175.0f * static_cast<float>(word(&raw[3])) / 65535.0f,
                   100.0f * static_cast<float>(word(&raw[6])) / 65535.0f};
}

std::optional<float> parse_pms5003(const uint8_t* data, size_t size) {
    for (size_t end = size; end >= kPmsFrame; --end) {
        const uint8_t* frame = data + end - kPmsFrame;
        if (valid_pms(frame)) {
            return static_cast<float>(word(frame + 12));  // PM2.5, atmospheric
        }
    }
    return std::nullopt;
}

}  // namespace vv
