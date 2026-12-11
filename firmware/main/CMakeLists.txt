idf_component_register(
    SRCS "main.cpp" "identity.cpp" "network.cpp" "sensors.cpp" "settings.cpp" "update.cpp"
    PRIV_REQUIRES app_update core esp_app_format esp_driver_i2c esp_driver_uart esp_eth esp_event esp_http_client
        esp_netif esp_timer esp_wifi mbedtls nvs_flash)
