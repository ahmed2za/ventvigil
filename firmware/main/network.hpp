#pragma once

// Connects, and returns once the board has an address. Reconnects by itself.
void network_start();

// Wi-Fi signal in dBm, 0 if unknown.
int network_rssi();
