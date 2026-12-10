idf_component_register(
    SRCS "main.cpp" "identity.cpp" "network.cpp" "sensors.cpp" "settings.cpp"
    PRIV_REQUIRES core esp_app_format esp_driver_i2c esp_driver_uart esp_eth esp_event esp_http_client
        esp_netif esp_wifi mbedtls nvs_flash)
