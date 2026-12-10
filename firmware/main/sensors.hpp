#pragma once

#include <optional>

#include "core/reading.hpp"

void sensors_start();

// Takes about two seconds. Nothing if a sensor does not answer.
std::optional<vv::Measurement> sensors_read();
