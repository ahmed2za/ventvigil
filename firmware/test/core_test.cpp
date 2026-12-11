#include <gtest/gtest.h>

#include <cmath>
#include <vector>

#include "core/outbox.hpp"
#include "core/reading.hpp"
#include "core/sensors.hpp"
#include "core/version.hpp"

namespace vv {
namespace {

constexpr Measurement kAir{812, 4.5F, 21.3F, 44};

Reading reading(uint64_t seq) { return {seq, 1796731200000, kAir, false}; }

TEST(DeviceId, IsTheMacInLowercaseHex) {
    EXPECT_EQ(device_id({0xA1, 0xB2, 0xC3, 0xD4, 0xE5, 0x06}), "vv-a1b2c3d4e506");
}

// The same text is decoded by the backend in payload_test.go.
TEST(Encode, MatchesTheContract) {
    EXPECT_EQ(encode(reading(7), {"1.0.0", 120, 150000, -58, "poweron", 3}),
              R"({"seq":7,"measured_at_ms":1796731200000,"co2_ppm":812,"pm25_ugm3":4.5,"temperature_c":21.30,)"
              R"("humidity_pct":44.0,"warming_up":false,"health":{"fw_version":"1.0.0","uptime_s":120,)"
              R"("free_heap_bytes":150000,"rssi":-58,"reset_reason":"poweron","buffered":3}})");
}

TEST(Encode, HoldsTheLongestMessage) {
    const std::string name(40, 'x');
    const std::string out = encode({UINT64_MAX, INT64_MIN, {40000, 1000, -10, 100}, true},
                                   {name.c_str(), UINT32_MAX, UINT32_MAX, INT32_MIN, name.c_str(), UINT32_MAX});
    EXPECT_EQ(out.substr(out.size() - 2), "}}");
    EXPECT_NE(out.find("\"warming_up\":true"), std::string::npos);
    EXPECT_NE(out.find('"' + std::string(32, 'x') + '"'), std::string::npos);
}

TEST(InRange, ChecksEveryValue) {
    EXPECT_TRUE(in_range(kAir));
    for (const Measurement& m : std::vector<Measurement>{{-1, 4, 21, 44},
                                                         {40001, 4, 21, 44},
                                                         {812, -1, 21, 44},
                                                         {812, 1001, 21, 44},
                                                         {812, 4, -11, 44},
                                                         {812, 4, 61, 44},
                                                         {812, 4, 21, -1},
                                                         {812, 4, 21, 101},
                                                         {NAN, 4, 21, 44}}) {
        EXPECT_FALSE(in_range(m)) << m.co2_ppm << ' ' << m.pm25_ugm3 << ' ' << m.temperature_c << ' ' << m.humidity_pct;
    }
}

TEST(NextSeq, FollowsTheClockAndNeverFalls) {
    EXPECT_EQ(next_seq(0, 1796731200999), 1796731200U);
    EXPECT_EQ(next_seq(1796731200, 1796731200000), 1796731201U);
    EXPECT_EQ(next_seq(1796731200, 1796730000000), 1796731201U);
    EXPECT_EQ(next_seq(0, -5), 1U);
}

TEST(Outbox, ReturnsReadingsOldestFirst) {
    Outbox box(3);
    EXPECT_FALSE(box.oldest());
    box.push(reading(1));
    box.push(reading(2));
    EXPECT_EQ(box.oldest()->seq, 1U);
    EXPECT_EQ(box.size(), 2U);
    box.confirm(1);
    EXPECT_EQ(box.oldest()->seq, 2U);
    box.confirm(2);
    EXPECT_FALSE(box.oldest());
    box.confirm(2);
    EXPECT_EQ(box.size(), 0U);
}

TEST(Outbox, DropsTheOldestWhenFull) {
    Outbox box(3);
    for (uint64_t seq = 1; seq <= 5; ++seq) {
        box.push(reading(seq));
    }
    EXPECT_EQ(box.size(), 3U);
    EXPECT_EQ(box.oldest()->seq, 3U);
    // 2 was confirmed after it had already been dropped.
    box.confirm(2);
    EXPECT_EQ(box.oldest()->seq, 3U);
}

// The example in Sensirion's SCD4x datasheet: 500 ppm, 25 °C, 37 %RH.
constexpr std::array<uint8_t, 9> kScd41{0x01, 0xf4, 0x33, 0x66, 0x67, 0xa2, 0x5e, 0xb9, 0x3c};

TEST(Scd41, DecodesTheDatasheetExample) {
    const auto c = parse_scd41(kScd41);
    ASSERT_TRUE(c);
    EXPECT_FLOAT_EQ(c->co2_ppm, 500);
    EXPECT_NEAR(c->temperature_c, 25, 0.1);
    EXPECT_NEAR(c->humidity_pct, 37, 0.1);
}

TEST(Scd41, RejectsACorruptWord) {
    for (size_t i = 0; i < kScd41.size(); ++i) {
        auto raw = kScd41;
        raw[i] ^= 0x10;
        EXPECT_FALSE(parse_scd41(raw)) << "byte " << i;
    }
}

std::vector<uint8_t> pms_frame(uint8_t pm25) {
    std::vector<uint8_t> f(32);
    f[0] = 0x42;
    f[1] = 0x4d;
    f[3] = 28;
    f[13] = pm25;
    unsigned sum = 0;
    for (size_t i = 0; i < 30; ++i) {
        sum += f[i];
    }
    f[30] = static_cast<uint8_t>(sum >> 8);
    f[31] = static_cast<uint8_t>(sum);
    return f;
}

TEST(Pms5003, FindsTheNewestFrameAmongNoise) {
    std::vector<uint8_t> in{0x42, 0x00};
    for (const uint8_t pm25 : std::vector<uint8_t>{9, 12}) {
        const auto f = pms_frame(pm25);
        in.insert(in.end(), f.begin(), f.end());
    }
    in.insert(in.end(), {0x42, 0x4d, 0x00});
    EXPECT_EQ(parse_pms5003(in.data(), in.size()), 12.0F);
}

TEST(Pms5003, RejectsBadFrames) {
    EXPECT_FALSE(parse_pms5003(nullptr, 0));
    EXPECT_FALSE(parse_pms5003(pms_frame(9).data(), 31));
    for (const size_t i : {0, 1, 3, 13, 31}) {
        auto f = pms_frame(9);
        f[i] ^= 1;
        EXPECT_FALSE(parse_pms5003(f.data(), f.size())) << "byte " << i;
    }
}

TEST(Version, Newer) {
    EXPECT_TRUE(newer("1.2.4", "1.2.3"));
    EXPECT_TRUE(newer("1.10.0", "1.9.9"));
    EXPECT_FALSE(newer("1.2.3", "1.2.3"));
    EXPECT_FALSE(newer("1.2.3", "1.3.0"));
    for (const char* bad : {"", "2", "2.0", "2.0.0.0", "v2.0.0", "2.0.0-dirty", "2.-1.0", " 2.0.0", "2..0"}) {
        EXPECT_FALSE(newer(bad, "1.0.0")) << bad;
        EXPECT_FALSE(newer("1.0.0", bad)) << bad;
    }
}

}  // namespace
}  // namespace vv
