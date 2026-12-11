#include "core/version.hpp"

#include <array>
#include <cstdio>
#include <optional>

namespace vv {

namespace {

std::optional<std::array<unsigned, 3>> parse(const std::string& s) {
    std::array<unsigned, 3> v{};
    int end = 0;
    if (std::sscanf(s.c_str(), "%5u.%5u.%5u%n", &v[0], &v[1], &v[2], &end) != 3 ||
        static_cast<size_t>(end) != s.size() || s.find_first_not_of("0123456789.") != std::string::npos) {
        return std::nullopt;
    }
    return v;
}

}  // namespace

bool newer(const std::string& a, const std::string& b) {
    const auto x = parse(a);
    const auto y = parse(b);
    return x && y && *x > *y;
}

}  // namespace vv
