#pragma once

#include <string>

// What the device proves itself with, in PEM. Both TLS ends keep using these
// strings, so they must outlive the connection.
struct Identity {
    std::string certificate;  // with its chain
    std::string key;
    std::string ca;  // what it trusts the broker by
};

// Loads the stored identity. If setup left an enrolment code, trades it for a
// new one first. Retries until it has one.
Identity identity_get(const std::string& device_id);
