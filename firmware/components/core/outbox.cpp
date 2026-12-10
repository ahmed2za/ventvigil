#include "core/outbox.hpp"

namespace vv {

void Outbox::push(const Reading& r) {
    slots_[(head_ + size_) % slots_.size()] = r;
    if (size_ < slots_.size()) {
        ++size_;
    } else {
        head_ = (head_ + 1) % slots_.size();
    }
}

std::optional<Reading> Outbox::oldest() const {
    if (size_ == 0) {
        return std::nullopt;
    }
    return slots_[head_];
}

void Outbox::confirm(uint64_t seq) {
    if (size_ > 0 && slots_[head_].seq == seq) {
        head_ = (head_ + 1) % slots_.size();
        --size_;
    }
}

}  // namespace vv
