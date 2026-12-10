#pragma once

#include <cstddef>
#include <optional>
#include <vector>

#include "core/reading.hpp"

namespace vv {

// Outbox keeps readings until the broker confirms them, oldest first. When it
// is full the oldest reading makes way. It is not thread-safe.
class Outbox {
   public:
    explicit Outbox(size_t capacity) : slots_(capacity) {}

    void push(const Reading& r);
    std::optional<Reading> oldest() const;
    // Drops the oldest reading if it is still the one that was confirmed: the
    // buffer may have overflowed while the message was on its way.
    void confirm(uint64_t seq);
    size_t size() const { return size_; }

   private:
    std::vector<Reading> slots_;
    size_t head_ = 0;
    size_t size_ = 0;
};

}  // namespace vv
