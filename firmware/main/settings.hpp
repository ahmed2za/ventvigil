#pragma once

#include <string>

// Strings in the "ventvigil" namespace of the NVS partition. Empty if missing.
std::string setting(const char* key);
void save_setting(const char* key, const std::string& value);
void erase_setting(const char* key);
