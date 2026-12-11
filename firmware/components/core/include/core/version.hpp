#pragma once

#include <string>

namespace vv {

// Whether a comes after b. Versions look like 1.2.3; anything else is never newer.
bool newer(const std::string& a, const std::string& b);

}  // namespace vv
