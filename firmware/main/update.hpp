#pragma once

#include <string>

// Call first. A program that was just installed is on trial: if it does not
// prove itself in time, or crashes, the board goes back to the previous one.
void update_watch();

// The program has proved itself.
void update_confirm();

// Looks for new programs in the background.
void update_start(const std::string& device_id);
