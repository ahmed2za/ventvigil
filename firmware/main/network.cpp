#include "network.hpp"

#include <algorithm>
#include <cstring>

#include "esp_check.h"
#include "esp_event.h"
#include "esp_netif.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "sdkconfig.h"
#include "settings.hpp"

#if CONFIG_VENTVIGIL_QEMU

#include "esp_eth.h"
#include "esp_eth_mac_openeth.h"

static void connect() {
    const eth_mac_config_t mac = ETH_MAC_DEFAULT_CONFIG();
    eth_phy_config_t phy = ETH_PHY_DEFAULT_CONFIG();
    phy.autonego_timeout_ms = 100;
    const esp_eth_config_t config = ETH_DEFAULT_CONFIG(esp_eth_mac_new_openeth(&mac), esp_eth_phy_new_generic(&phy));
    esp_eth_handle_t eth = nullptr;
    ESP_ERROR_CHECK(esp_eth_driver_install(&config, &eth));
    const esp_netif_config_t netif = ESP_NETIF_DEFAULT_ETH();
    ESP_ERROR_CHECK(esp_netif_attach(esp_netif_new(&netif), esp_eth_new_netif_glue(eth)));
    ESP_ERROR_CHECK(esp_eth_start(eth));
}

int network_rssi() { return 0; }

#else

#include "esp_wifi.h"

static void connect() {
    esp_netif_create_default_wifi_sta();
    const wifi_init_config_t init = WIFI_INIT_CONFIG_DEFAULT();
    ESP_ERROR_CHECK(esp_wifi_init(&init));
    const auto retry = [](void*, esp_event_base_t, int32_t, void*) { esp_wifi_connect(); };
    ESP_ERROR_CHECK(esp_event_handler_register(WIFI_EVENT, WIFI_EVENT_STA_START, retry, nullptr));
    ESP_ERROR_CHECK(esp_event_handler_register(WIFI_EVENT, WIFI_EVENT_STA_DISCONNECTED, retry, nullptr));

    wifi_config_t config = {};
    const std::string ssid = setting("wifi_ssid");
    const std::string password = setting("wifi_password");
    std::memcpy(config.sta.ssid, ssid.data(), std::min(ssid.size(), sizeof config.sta.ssid));
    std::memcpy(config.sta.password, password.data(), std::min(password.size(), sizeof config.sta.password));
    // Never join an open network that borrows the name.
    config.sta.threshold.authmode = password.empty() ? WIFI_AUTH_OPEN : WIFI_AUTH_WPA2_PSK;
    ESP_ERROR_CHECK(esp_wifi_set_storage(WIFI_STORAGE_RAM));
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_STA));
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_STA, &config));
    ESP_ERROR_CHECK(esp_wifi_start());
}

int network_rssi() {
    int rssi = 0;
    return esp_wifi_sta_get_rssi(&rssi) == ESP_OK ? rssi : 0;
}

#endif

void network_start() {
    ESP_ERROR_CHECK(esp_netif_init());
    ESP_ERROR_CHECK(esp_event_loop_create_default());
    TaskHandle_t self = xTaskGetCurrentTaskHandle();
    const auto got_ip = [](void* task, esp_event_base_t, int32_t, void*) {
        xTaskNotifyGive(static_cast<TaskHandle_t>(task));
    };
    esp_event_handler_instance_t handler = nullptr;
    ESP_ERROR_CHECK(esp_event_handler_instance_register(IP_EVENT, ESP_EVENT_ANY_ID, got_ip, self, &handler));
    connect();
    ulTaskNotifyTake(pdTRUE, portMAX_DELAY);
    ESP_ERROR_CHECK(esp_event_handler_instance_unregister(IP_EVENT, ESP_EVENT_ANY_ID, handler));
}
